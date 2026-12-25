// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
)

// GoalTaskLinkWriterRules is printed on every non-quiet run, mirroring the
// writer rules the Python script committed to.
const GoalTaskLinkWriterRules = `writer rules:
  w1. ADDITIVE IN MEMBERSHIP ONLY -- a row is never removed (reverse gaps are the
      instrument's to report); since 2026-12-08 the BOX of an existing row is rewritten (w8)
  w2. only NON-TERMINAL tasks gain a row (rule d)
  w3. a task is written to every goal it declares that EXISTS; a dangling parent is
      skipped silently (rule a)
  w4. the row is ` + "`- [ ] [[<filename stem>]]`" + ` -- ` + "`- [ ]`" + ` is the open-row convention
      (rule (g) counts every marker); the LITERAL stem per rule (f)
  w5. the row goes at the END of the FIRST ` + "`# Tasks`" + ` section; if none exists the
      section is created above ` + "`# Related`" + `, else at end of file
  w6. idempotent -- a row already resolving to this task is never duplicated
  w7. NEVER a vault-wide ROW BACKFILL -- the whole-vault sweep that ADDS rows is the
      aborted backfill; ` + "`--sync-boxes`" + ` is vault-wide but adds nothing (w8)
  w8. THE BOX FOLLOWS THE TASK'S ` + "`status`" + `: ` + "`completed`" + ` reads ` + "`- [x]`" + `, the box is the ONLY
      thing changed, and the writer NEVER UNTICKS (aborted / non-terminal rows untouched).
      Runs on the hook path (--task/--goal) AND the periodic pass (--sync-boxes)`

var (
	gtlStatusRe   = regexp.MustCompile(`(?m)^status:[ \t]*(.*)$`)
	gtlWikilinkRe = regexp.MustCompile(`\[\[([^\[\]]+)\]\]`)
	gtlRowRe      = regexp.MustCompile(
		`^[ \t]*-[ \t]*\[([^\]]*)\][ \t]*(\[\[[^\[\]]+\]\].*)?$`,
	)
	gtlTasksHeadingRe   = regexp.MustCompile(`^#[ \t]+Tasks[ \t]*$`)
	gtlAnyHeadingRe     = regexp.MustCompile(`^#[ \t]`)
	gtlTickRowRe        = regexp.MustCompile(`^([ \t]*-[ \t]*\[)([ xX/v-]?)(\].*)$`)
	gtlGoalsKeyRe       = regexp.MustCompile(`^goals:[ \t]*(.*)$`)
	gtlListLineRe       = regexp.MustCompile(`^[ \t]*-[ \t]*`)
	gtlTerminalStatuses = map[string]struct{}{"completed": {}, "aborted": {}}
)

// GoalTaskLinkInputError reports a usage or input problem; the CLI maps it to
// exit code 2, the exit the Python script used for the same conditions.
type GoalTaskLinkInputError struct {
	Message string
}

// Error returns the human-readable input error message.
func (e GoalTaskLinkInputError) Error() string { return e.Message }

// GoalTaskLinkSyncOptions configures one run of the goal-side writer.
type GoalTaskLinkSyncOptions struct {
	TasksDir  string
	GoalsDir  string
	TaskFiles []string
	Goal      string
	SyncBoxes bool
	DryRun    bool
	Quiet     bool
}

// GoalTaskLinkSyncResult is the outcome of one writer run.
type GoalTaskLinkSyncResult struct {
	Vault         string   `json:"vault"`
	Scope         string   `json:"scope"`
	Mode          string   `json:"mode"`
	DryRun        bool     `json:"dry_run"`
	SyncedAtUTC   string   `json:"synced_at_utc"`
	SyncedAtLocal string   `json:"synced_at_local"`
	TasksExamined int      `json:"tasks_examined"`
	Changes       []string `json:"changes"`
}

// GoalTaskLinkSyncOperation writes the goal side of the goal<->task relation.
//
//counterfeiter:generate -o ../../mocks/goal-task-link-sync-operation.go --fake-name GoalTaskLinkSyncOperation . GoalTaskLinkSyncOperation
type GoalTaskLinkSyncOperation interface {
	Execute(
		ctx context.Context,
		vaultPath string,
		options GoalTaskLinkSyncOptions,
	) (GoalTaskLinkSyncResult, error)
}

// NewGoalTaskLinkSyncOperation creates a new GoalTaskLinkSyncOperation.
func NewGoalTaskLinkSyncOperation(
	currentDateTime libtime.CurrentDateTime,
) GoalTaskLinkSyncOperation {
	return &goalTaskLinkSyncOperation{currentDateTime: currentDateTime}
}

type goalTaskLinkSyncOperation struct {
	currentDateTime libtime.CurrentDateTime
}

// Execute runs the writer in one of its three modes: --sync-boxes, --task FILE
// (repeatable) or --goal TITLE.
func (o *goalTaskLinkSyncOperation) Execute(
	ctx context.Context,
	vaultPath string,
	options GoalTaskLinkSyncOptions,
) (GoalTaskLinkSyncResult, error) {
	now := o.currentDateTime.Now().Time()
	result := GoalTaskLinkSyncResult{
		Vault:         vaultPath,
		Mode:          "WRITE",
		DryRun:        options.DryRun,
		SyncedAtUTC:   now.UTC().Format("2006-01-02T15:04:05Z"),
		SyncedAtLocal: now.In(time.Local).Format("2006-01-02T15:04:05-0700"),
		Changes:       []string{},
	}
	if options.DryRun {
		result.Mode = "DRY RUN (nothing written)"
	}

	tasksDir := options.TasksDir
	if tasksDir == "" {
		tasksDir = "25 Tasks"
	}
	goalsDir := options.GoalsDir
	if goalsDir == "" {
		goalsDir = "24 Goals"
	}
	tasksPath := filepath.Join(vaultPath, tasksDir)
	if info, err := os.Stat(tasksPath); err != nil || !info.IsDir() {
		return result, GoalTaskLinkInputError{
			Message: fmt.Sprintf("error: tasks dir not found: %s", tasksPath),
		}
	}
	known, err := gtlKnownStems(ctx, tasksPath)
	if err != nil {
		return result, err
	}

	if options.SyncBoxes {
		if len(options.TaskFiles) > 0 {
			return result, GoalTaskLinkInputError{Message: "error: --sync-boxes takes no --task"}
		}
		changes, err := gtlSyncAllBoxes(ctx, vaultPath, goalsDir, known, options.DryRun)
		if err != nil {
			return result, err
		}
		result.Scope = "--sync-boxes"
		result.Changes = changes
		result.TasksExamined = len(known)
		return result, nil
	}

	targets, scope, err := gtlTargets(ctx, vaultPath, goalsDir, known, options)
	if err != nil {
		return result, err
	}
	result.Scope = scope
	allChanges := []string{}
	for _, taskFile := range targets {
		if err := gtlCheckCancelled(ctx); err != nil {
			return result, err
		}
		changes, err := gtlSyncTask(ctx, taskFile, vaultPath, goalsDir, known, options.DryRun)
		if err != nil {
			return result, err
		}
		allChanges = append(allChanges, changes...)
	}
	result.Changes = allChanges
	result.TasksExamined = len(targets)
	return result, nil
}

// gtlTargets resolves the task files a non---sync-boxes run touches.
func gtlTargets(
	ctx context.Context,
	vaultPath string,
	goalsDir string,
	known map[string]string,
	options GoalTaskLinkSyncOptions,
) ([]string, string, error) {
	if len(options.TaskFiles) > 0 {
		return gtlTaskFileTargets(ctx, options.TaskFiles)
	}
	return gtlGoalTargets(ctx, vaultPath, goalsDir, known, options.Goal)
}

func gtlTaskFileTargets(ctx context.Context, taskFiles []string) ([]string, string, error) {
	targets := make([]string, 0, len(taskFiles))
	for _, raw := range taskFiles {
		abs, err := gtlResolveTaskPath(ctx, raw)
		if err != nil {
			return nil, "", err
		}
		targets = append(targets, abs)
	}
	return targets, fmt.Sprintf("--task x%d", len(targets)), nil
}

func gtlResolveTaskPath(ctx context.Context, raw string) (string, error) {
	p := gtlExpandUser(raw)
	if !filepath.IsAbs(p) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", errors.Wrapf(ctx, err, "get cwd")
		}
		p = filepath.Join(cwd, p)
	}
	if info, err := os.Stat(p); err != nil || info.IsDir() {
		return "", GoalTaskLinkInputError{
			Message: fmt.Sprintf("error: task file not found: %s", p),
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", errors.Wrapf(ctx, err, "abs %s", p)
	}
	return abs, nil
}

func gtlGoalTargets(
	ctx context.Context,
	vaultPath string,
	goalsDir string,
	known map[string]string,
	goal string,
) ([]string, string, error) {
	if goal == "" {
		goal = "Fleet Communication"
	}
	goalFile := filepath.Join(vaultPath, goalsDir, goal+".md")
	if info, err := os.Stat(goalFile); err != nil || info.IsDir() {
		return nil, "", GoalTaskLinkInputError{
			Message: fmt.Sprintf("error: goal file not found: %s", goalFile),
		}
	}
	names := make([]string, 0, len(known))
	for stem := range known {
		names = append(names, stem)
	}
	sort.Strings(names)
	targets := make([]string, 0)
	for _, stem := range names {
		if err := gtlCheckCancelled(ctx); err != nil {
			return nil, "", err
		}
		p := known[stem]
		fm, ok, err := gtlReadFrontmatter(ctx, p)
		if err != nil {
			return nil, "", err
		}
		if gtlDeclaresGoal(fm, ok, goal) {
			targets = append(targets, p)
		}
	}
	return targets, "--goal " + goal, nil
}

func gtlCheckCancelled(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.Wrap(ctx, ctx.Err(), "context cancelled")
	default:
		return nil
	}
}

func gtlKnownStems(ctx context.Context, tasksPath string) (map[string]string, error) {
	known := make(map[string]string)
	err := filepath.WalkDir(tasksPath, func(
		path string,
		entry fs.DirEntry,
		walkErr error,
	) error {
		if walkErr != nil {
			return walkErr
		}
		if err := gtlCheckCancelled(ctx); err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		stem := strings.TrimSuffix(entry.Name(), ".md")
		if existing, ok := known[stem]; ok {
			// Prefer the live path (directly under tasksPath) over an archived one.
			if filepath.Dir(path) == tasksPath && filepath.Dir(existing) != tasksPath {
				known[stem] = path
			}
			return nil
		}
		known[stem] = path
		return nil
	})
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read tasks dir %s", tasksPath)
	}
	return known, nil
}

func gtlExpandUser(raw string) string {
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(raw, "~"))
		}
	}
	return raw
}

// gtlNormaliseNewlines converts CRLF and bare CR to LF, mirroring the
// universal-newline read Python's Path.read_text applied before any write.
func gtlNormaliseNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func gtlSplitLines(s string) []string {
	return strings.Split(gtlNormaliseNewlines(s), "\n")
}

func gtlStripQuotes(s string) string {
	s = strings.TrimSpace(s)
	for len(s) >= 2 && s[0] == s[len(s)-1] && (s[0] == '\'' || s[0] == '"') {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func gtlNormalise(link string) string {
	s := link
	if i := strings.Index(s, "|"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return gtlStripQuotes(s)
}

func gtlResolve(link string, known map[string]string) string {
	literal := gtlStripQuotes(link)
	if _, ok := known[literal]; ok {
		return literal
	}
	return gtlNormalise(link)
}

func gtlWikilinks(s string) []string {
	matches := gtlWikilinkRe.FindAllStringSubmatch(s, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

func gtlStatusOfFrontmatter(fm string) string {
	m := gtlStatusRe.FindStringSubmatch(fm)
	if m == nil {
		return ""
	}
	return gtlStripQuotes(m[1])
}

func gtlParseGoals(fm string) []string {
	out := make([]string, 0)
	lines := gtlSplitLines(fm)
	for i, line := range lines {
		m := gtlGoalsKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rest := strings.TrimSpace(m[1])
		if rest != "" {
			out = append(out, gtlWikilinks(rest)...)
			continue
		}
		for _, nxt := range lines[i+1:] {
			if !gtlListLineRe.MatchString(nxt) {
				break
			}
			out = append(out, gtlWikilinks(nxt)...)
		}
		break
	}
	return out
}

func gtlParseRows(goalText string) ([]string, []string) {
	links := make([]string, 0)
	skipped := make([]string, 0)
	inTasks := false
	for _, line := range gtlSplitLines(goalText) {
		if gtlTasksHeadingRe.MatchString(line) {
			inTasks = true
			continue
		}
		if inTasks && gtlAnyHeadingRe.MatchString(line) {
			inTasks = false
			continue
		}
		if !inTasks {
			continue
		}
		m := gtlRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		marker, rest := m[1], m[2]
		links = append(links, gtlWikilinks(rest)...)
		if marker != " " && marker != "x" {
			skipped = append(skipped, marker)
		}
	}
	return links, skipped
}

func gtlGoalMembers(goalText string, known map[string]string) map[string]struct{} {
	links, _ := gtlParseRows(goalText)
	members := make(map[string]struct{}, len(links))
	for _, link := range links {
		members[gtlResolve(link, known)] = struct{}{}
	}
	return members
}

// gtlReadFrontmatter reads only the YAML frontmatter block at the head of path,
// under the same shape gtlParseFrontmatter accepts. A vault-wide pass touches
// every task file and needs only its `status:`, so reading the whole body
// would spend the run on bytes the writer never looks at.
func gtlReadFrontmatter(ctx context.Context, path string) (string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, errors.Wrapf(ctx, err, "open %s", path)
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	first, err := reader.ReadString('\n')
	if err != nil || !strings.HasSuffix(first, "\n") || strings.TrimRight(first, "\r\n") != "---" {
		return "", false, nil
	}
	var block strings.Builder
	for {
		line, readErr := reader.ReadString('\n')
		closing := strings.TrimRight(line, "\r\n") == "---" &&
			(strings.HasSuffix(line, "\n") || readErr == io.EOF)
		if closing {
			return strings.TrimSuffix(block.String(), "\n"), true, nil
		}
		if readErr != nil {
			// No closing `---` line: not a frontmatter block.
			return "", false, nil
		}
		block.WriteString(strings.TrimRight(line, "\r\n"))
		block.WriteString("\n")
	}
}

func gtlTaskStatus(fm string, ok bool) string {
	if !ok {
		return ""
	}
	return gtlStatusOfFrontmatter(fm)
}

// gtlDeclaresGoal reports whether the task's frontmatter names goal, at any
// status. `--goal` needs completed tasks too: writer rule w8 ticks their rows
// on that path, and gtlSyncTaskGoal adds no row for a terminal task.
func gtlDeclaresGoal(fm string, ok bool, goal string) bool {
	if !ok {
		return false
	}
	for _, link := range gtlParseGoals(fm) {
		if gtlNormalise(link) == goal {
			return true
		}
	}
	return false
}

func gtlInsertAt(lines []string, index int, insert []string) []string {
	out := make([]string, 0, len(lines)+len(insert))
	out = append(out, lines[:index]...)
	out = append(out, insert...)
	out = append(out, lines[index:]...)
	return out
}

func gtlInsertRow(text string, stem string) string {
	row := "- [ ] [[" + stem + "]]"
	lines := strings.Split(text, "\n")
	heading := -1
	for i, ln := range lines {
		if gtlTasksHeadingRe.MatchString(ln) {
			heading = i
			break
		}
	}
	if heading == -1 {
		return gtlInsertRowWithoutSection(lines, row)
	}
	end := len(lines)
	for i := heading + 1; i < len(lines); i++ {
		if gtlAnyHeadingRe.MatchString(lines[i]) {
			end = i
			break
		}
	}
	last := -1
	for i := end - 1; i > heading; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			last = i
			break
		}
	}
	if last == -1 {
		return strings.Join(gtlInsertAt(lines, heading+1, []string{"", row}), "\n")
	}
	lines = gtlInsertAt(lines, last+1, []string{row})
	if last+2 < len(lines) && gtlAnyHeadingRe.MatchString(lines[last+2]) {
		lines = gtlInsertAt(lines, last+2, []string{""})
	}
	return strings.Join(lines, "\n")
}

// gtlInsertRowWithoutSection creates a `# Tasks` section above `# Related`,
// else at the end of the file (writer rule w5).
func gtlInsertRowWithoutSection(lines []string, row string) string {
	related := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "# Related" {
			related = i
			break
		}
	}
	block := []string{"# Tasks", "", row, ""}
	if related != -1 {
		return strings.Join(gtlInsertAt(lines, related, block), "\n")
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	lines = append(lines, "")
	lines = append(lines, block...)
	return strings.Join(lines, "\n")
}

// gtlLeadingWikilink returns the row's leading wikilink: the first wikilink in
// the row's content, and only when nothing but spaces precedes it. Every later
// wikilink in the row is prose and never decides the box.
func gtlLeadingWikilink(rest string) (string, bool) {
	loc := gtlWikilinkRe.FindStringSubmatchIndex(rest)
	if loc == nil {
		return "", false
	}
	if len(rest) < 2 || strings.Trim(rest[1:loc[0]], " \t") != "" {
		return "", false
	}
	return rest[loc[2]:loc[3]], true
}

func gtlTickRows(
	goalText string,
	shouldTick func(string) bool,
	known map[string]string,
) (string, int) {
	lines := strings.Split(goalText, "\n")
	inTasks := false
	ticked := 0
	for i, line := range lines {
		if gtlTasksHeadingRe.MatchString(line) {
			inTasks = true
			continue
		}
		if inTasks && gtlAnyHeadingRe.MatchString(line) {
			inTasks = false
			continue
		}
		if !inTasks {
			continue
		}
		m := gtlTickRowRe.FindStringSubmatch(line)
		if m == nil || m[2] == "x" || m[2] == "X" {
			continue
		}
		rest := m[3]
		link, ok := gtlLeadingWikilink(rest)
		if !ok {
			continue
		}
		if !shouldTick(gtlResolve(link, known)) {
			continue
		}
		lines[i] = m[1] + "x" + rest
		ticked++
	}
	return strings.Join(lines, "\n"), ticked
}

func gtlWriteFile(ctx context.Context, path string, content string) error {
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //#nosec G703 -- path is a goal file resolved from the vault's goals dir
		return errors.Wrapf(ctx, err, "write %s", path)
	}
	return nil
}

func gtlSyncTask(
	ctx context.Context,
	taskFile string,
	vaultPath string,
	goalsDir string,
	known map[string]string,
	dryRun bool,
) ([]string, error) {
	changes := make([]string, 0)
	fm, ok, err := gtlReadFrontmatter(ctx, taskFile)
	if err != nil {
		return nil, err
	}
	if !ok {
		return changes, nil
	}
	status := gtlStatusOfFrontmatter(fm)
	stem := strings.TrimSuffix(filepath.Base(taskFile), ".md")
	for _, link := range gtlParseGoals(fm) {
		goalChanges, err := gtlSyncTaskGoal(
			ctx, gtlNormalise(link), stem, status, vaultPath, goalsDir, known, dryRun,
		)
		if err != nil {
			return nil, err
		}
		changes = append(changes, goalChanges...)
	}
	return changes, nil
}

func gtlSyncTaskGoal(
	ctx context.Context,
	title string,
	stem string,
	status string,
	vaultPath string,
	goalsDir string,
	known map[string]string,
	dryRun bool,
) ([]string, error) {
	if title == "" || title == "." || title == ".." || strings.ContainsAny(title, `/\`) {
		return nil, nil
	}
	goalFile := filepath.Join(vaultPath, goalsDir, title+".md")
	if info, err := os.Stat(goalFile); err != nil || info.IsDir() {
		return nil, nil
	}
	goalBytes, err := os.ReadFile(goalFile)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read goal %s", goalFile)
	}
	goalText := gtlNormaliseNewlines(string(goalBytes))
	changes := make([]string, 0, 1)
	if status == "completed" {
		tickedText, tickChanges, err := gtlTickTaskGoal(
			ctx, goalFile, goalText, title, stem, known, dryRun,
		)
		if err != nil {
			return nil, err
		}
		changes = append(changes, tickChanges...)
		goalText = tickedText
	}
	if _, terminal := gtlTerminalStatuses[status]; terminal {
		return changes, nil
	}
	if _, member := gtlGoalMembers(goalText, known)[stem]; member {
		return changes, nil
	}
	changes = append(changes, fmt.Sprintf("  + %s  <- %s", title, stem))
	if !dryRun {
		if err := gtlWriteFile(ctx, goalFile, gtlInsertRow(goalText, stem)); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// gtlTickTaskGoal ticks this task's existing rows on one goal page (rule w8).
func gtlTickTaskGoal(
	ctx context.Context,
	goalFile string,
	goalText string,
	title string,
	stem string,
	known map[string]string,
	dryRun bool,
) (string, []string, error) {
	tickedText, ticked := gtlTickRows(goalText, func(s string) bool { return s == stem }, known)
	if ticked == 0 {
		return goalText, nil, nil
	}
	if !dryRun {
		if err := gtlWriteFile(ctx, goalFile, tickedText); err != nil {
			return goalText, nil, err
		}
	}
	return tickedText, []string{fmt.Sprintf("  x %s  <- %s", title, stem)}, nil
}

func gtlSyncAllBoxes(
	ctx context.Context,
	vaultPath string,
	goalsDir string,
	known map[string]string,
	dryRun bool,
) ([]string, error) {
	statusByStem, err := gtlStatusByStem(ctx, known)
	if err != nil {
		return nil, err
	}
	goalsPath := filepath.Join(vaultPath, goalsDir)
	entries, err := os.ReadDir(goalsPath)
	if err != nil {
		return nil, GoalTaskLinkInputError{
			Message: fmt.Sprintf("error: goals dir not found: %s", goalsPath),
		}
	}
	changes := make([]string, 0)
	for _, entry := range entries {
		if err := gtlCheckCancelled(ctx); err != nil {
			return nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		change, err := gtlSyncGoalBoxes(
			ctx,
			vaultPath,
			goalsDir,
			entry.Name(),
			statusByStem,
			known,
			dryRun,
		)
		if err != nil {
			return nil, err
		}
		if change != "" {
			changes = append(changes, change)
		}
	}
	return changes, nil
}

func gtlStatusByStem(
	ctx context.Context,
	known map[string]string,
) (map[string]string, error) {
	statusByStem := make(map[string]string, len(known))
	for stem, path := range known {
		if err := gtlCheckCancelled(ctx); err != nil {
			return nil, err
		}
		fm, ok, err := gtlReadFrontmatter(ctx, path)
		if err != nil {
			return nil, err
		}
		statusByStem[stem] = gtlTaskStatus(fm, ok)
	}
	return statusByStem, nil
}

func gtlSyncGoalBoxes(
	ctx context.Context,
	vaultPath string,
	goalsDir string,
	entryName string,
	statusByStem map[string]string,
	known map[string]string,
	dryRun bool,
) (string, error) {
	goalFile := filepath.Join(vaultPath, goalsDir, entryName)
	goalBytes, err := os.ReadFile(goalFile)
	if err != nil {
		return "", errors.Wrapf(ctx, err, "read goal %s", goalFile)
	}
	newText, ticked := gtlTickRows(
		gtlNormaliseNewlines(string(goalBytes)),
		func(s string) bool { return statusByStem[s] == "completed" },
		known,
	)
	if ticked == 0 {
		return "", nil
	}
	if !dryRun {
		if err := gtlWriteFile(ctx, goalFile, newText); err != nil {
			return "", err
		}
	}
	suffix := "s"
	if ticked == 1 {
		suffix = ""
	}
	return fmt.Sprintf(
		"  x %s  (%d row%s)",
		strings.TrimSuffix(entryName, ".md"),
		ticked,
		suffix,
	), nil
}
