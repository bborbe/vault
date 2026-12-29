// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/pkg/domain"
)

// Package-level compiled regex patterns for performance.
var (
	frontmatterRegex      = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n`)
	fixDuplicateKeysRegex = regexp.MustCompile(`(?s)^(---\n)(.*?)(\n---\n)(.*)$`)
	keyRegex              = regexp.MustCompile(`^([a-z_]+):\s*`)
	priorityRegex         = regexp.MustCompile(`(?m)^priority:\s*['"]?([a-z]+)['"]?\s*$`)
	statusRegex           = regexp.MustCompile(`(?m)^status:\s*['"]?([a-z_]+)['"]?\s*$`)
	phaseRegex            = regexp.MustCompile(`(?m)^phase:\s*['"]?([a-z_]+)['"]?\s*$`)
	checkboxRegex         = regexp.MustCompile(`(?m)^[\s]*[-*]\s+\[([ xX])\]`)
	// The two goals regexes are line-bounded on purpose: no `s` (dotall) flag, so
	// `.`/`[^\n]` cannot span lines, and `[ \t]` instead of `\s` because `\s`
	// matches `\n` and would let the key separator cross a line boundary. This
	// keeps the captured list inside the `goals:` block and stops at the next
	// top-level key, so later lists (themes:, metrics_sessions:, ...) are never
	// mistaken for goal entries.
	goalsInlineRegex = regexp.MustCompile(`(?m)^goals:[ \t]*\[(.*?)\]`)
	// This regex used to be `(?ms)^goals:\s*\n((?:\s*-\s*.+\n?)+)`. The dotall
	// `.+` swallowed every following frontmatter line, so the goal reader ran
	// past the end of the goals list into later keys and produced 4662 false
	// ORPHAN_GOAL findings across 1450 distinct values on the private-personal
	// vault (2026-11-17). `[^\n]*` bounds each item to a single line.
	goalsMultilineRegex = regexp.MustCompile(`(?m)^goals:[ \t]*\n((?:[ \t]*-[ \t]*[^\n]*\n?)+)`)
	goalItemRegex       = regexp.MustCompile(`(?m)^\s*-\s*['"]?(.+?)['"]?\s*$`)
	dateRegex           = regexp.MustCompile(
		`(?m)^(planned_date|defer_date|due_date):\s*['"]?([^\s'"]+)?['"]?\s*$`,
	)
	// createdRegex and completedStatusRegex tolerate a trailing YAML comment and
	// restrict value-adjacent whitespace to [ \t]. The shared statusRegex above
	// anchors on \s*$ and therefore misses `status: completed  # done`; these two
	// are deliberately separate so that fixing this rule's false negative does not
	// silently change what every other rule reports. \s would also match a newline,
	// letting a bare `created:` capture the next line's first token as its value.
	createdRegex = regexp.MustCompile(
		`(?m)^created:[ \t]*(.*?)[ \t]*(?:#.*)?$`,
	)
	completedStatusRegex = regexp.MustCompile(
		`(?m)^status:[ \t]*['"]?([a-z_]+)['"]?[ \t]*(?:#.*)?$`,
	)
	// phaseWithCommentRegex is completedStatusRegex's phase counterpart, for the
	// same reason: the shared phaseRegex anchors on \s*$ and therefore misses
	// `phase: todo  # inbox`. Such a row is a legal deadlock — task approve reads
	// the phase through the normalizing accessor and repairs it — so a rule that
	// stayed silent on it would leave the state unreported.
	phaseWithCommentRegex = regexp.MustCompile(
		`(?m)^phase:[ \t]*['"]?([a-z_]+)['"]?[ \t]*(?:#.*)?$`,
	)
	// approvedRecordRegex matches the key line, not its value: an empty
	// `approved_by:` still records an approval, so presence is what matters.
	approvedRecordRegex = regexp.MustCompile(`(?m)^approved_(by|at):`)
)

// booleanFields is the set of frontmatter keys whose stored shape is expected
// to be a bare YAML boolean. Membership is the only operation, so a map is the
// right container. The set was measured across the private-personal vaults.
var booleanFields = map[string]struct{}{
	"flag":               {},
	"running":            {},
	"manager_pin":        {},
	"goal_loop":          {},
	"auto_abort_prior":   {},
	"spawn_notification": {},
	"shipping":           {},
	"reviewed":           {},
	"fixture":            {},
	"needs_review":       {},
	"fresh":              {},
	"awaiting_input":     {},
	"level_shipping":     {},
}

//counterfeiter:generate -o ../../mocks/lint-operation.go --fake-name LintOperation . LintOperation
type LintOperation interface {
	Execute(
		ctx context.Context,
		pageType PageType,
		vaultPath string,
		tasksDir string,
		goalsDir string,
		fix bool,
	) ([]LintIssue, error)
	ExecuteFile(
		ctx context.Context,
		pageType PageType,
		filePath string,
		taskName string,
		vaultName string,
	) ([]LintIssue, error)
}

// NewLintOperation creates a new lint operation whose "today" comes from the supplied
// clock, so a date-sensitive rule is deterministic under test.
func NewLintOperation(currentDateTime libtime.CurrentDateTime) LintOperation {
	return &lintOperation{currentDateTime: currentDateTime}
}

type lintOperation struct {
	currentDateTime libtime.CurrentDateTime
}

// IssueType represents the type of lint issue found.
type IssueType string

const (
	IssueTypeMissingFrontmatter          IssueType = "MISSING_FRONTMATTER"
	IssueTypeInvalidPriority             IssueType = "INVALID_PRIORITY"
	IssueTypeDuplicateKey                IssueType = "DUPLICATE_KEY"
	IssueTypeInvalidStatus               IssueType = "INVALID_STATUS"
	IssueTypeOrphanGoal                  IssueType = "ORPHAN_GOAL"
	IssueTypeStatusCheckboxMismatch      IssueType = "STATUS_CHECKBOX_MISMATCH"
	IssueTypeStatusPhaseMismatch         IssueType = "STATUS_PHASE_MISMATCH"
	IssueTypeMissingTaskIdentifier       IssueType = "MISSING_TASK_IDENTIFIER"
	IssueTypeStatusDateMismatch          IssueType = "STATUS_DATE_MISMATCH"
	IssueTypeInvalidTaskIdentifier       IssueType = "INVALID_TASK_IDENTIFIER"
	IssueTypeBlockedByScalar             IssueType = "BLOCKED_BY_SCALAR"
	IssueTypeQuotedBoolean               IssueType = "QUOTED_BOOLEAN"
	IssueTypeCompletedGoalMissingCreated IssueType = "COMPLETED_GOAL_MISSING_CREATED"
	IssueTypeApprovedRecordInTodoInbox   IssueType = "APPROVED_RECORD_IN_TODO_INBOX"
	IssueTypeExpiredDeferDate            IssueType = "EXPIRED_DEFER_DATE"
	IssueTypeLevelTaskMissingFunGate     IssueType = "LEVEL_TASK_MISSING_FUN_GATE"
	IssueTypeLevelGoalMissingFunGate     IssueType = "LEVEL_GOAL_MISSING_FUN_GATE"
	IssueTypeInvalidAssignee             IssueType = "INVALID_ASSIGNEE"
)

// PageTypeGoal is the lint page type `vault-cli goal lint` passes. The
// completed-goal start-date rule runs only for it; every other page type skips
// the rule rather than guessing that a `completed` status means a goal.
//
// PageTypeTask is the lint page type that carries the task-identifier invariants.
// The two identifier checks (MISSING_TASK_IDENTIFIER, INVALID_TASK_IDENTIFIER) run
// only when the caller passes this value. Any other page type — including an
// unrecognised one — skips them. Identifier checks fail open on purpose: a caller
// that forgets its page type gets no identifier checking rather than a false error
// on every file it lints.

// invalidStatusMessage is the INVALID_STATUS description format.
const invalidStatusMessage = "status is %q, expected one of: next, in_progress, backlog, completed, hold, aborted"

// LintIssue represents a single lint issue found in a file.
type LintIssue struct {
	FilePath    string
	IssueType   IssueType
	Description string
	Fixable     bool
	Fixed       bool
}

// LintIssueJSON represents a lint issue in JSON format.
type LintIssueJSON struct {
	File        string `json:"file"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Fixed       bool   `json:"fixed,omitempty"`
}

// Execute scans all task files for lint issues and optionally fixes them.
func (l *lintOperation) Execute(
	ctx context.Context,
	pageType PageType,
	vaultPath string,
	tasksDir string,
	goalsDir string,
	fix bool,
) ([]LintIssue, error) {
	tasksDirPath := filepath.Join(vaultPath, tasksDir)

	// Walk through all .md files in the tasks directory
	var issues []LintIssue
	err := filepath.Walk(tasksDirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return errors.Wrapf(ctx, err, "walk %s", tasksDirPath)
		}
		if info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}

		fileIssues, err := l.lintFile(ctx, string(pageType), vaultPath, goalsDir, path, fix)
		if err != nil {
			return errors.Wrap(ctx, err, fmt.Sprintf("lint file %s", path))
		}
		issues = append(issues, fileIssues...)
		return nil
	})
	if err != nil {
		return nil, errors.Wrap(ctx, err, "walk tasks directory")
	}

	return issues, nil
}

// ExecuteFile lints a single file and returns any lint issues found.
func (l *lintOperation) ExecuteFile(
	ctx context.Context,
	pageType PageType,
	filePath string,
	taskName string,
	vaultName string,
) ([]LintIssue, error) {
	issues, err := l.lintFile(ctx, string(pageType), "", "", filePath, false)
	if err != nil {
		return nil, errors.Wrap(ctx, err, fmt.Sprintf("lint file %s", filePath))
	}
	return issues, nil
}

// ValidateIssueJSON is the per-issue structure used in validate JSON output.
type ValidateIssueJSON struct {
	Type        string `json:"type"`
	IssueType   string `json:"issue_type"`
	Description string `json:"description"`
}

// ValidateResult is the structured result from ExecuteFile used in CLI JSON output.
type ValidateResult struct {
	Name   string              `json:"name"`
	Vault  string              `json:"vault"`
	Issues []ValidateIssueJSON `json:"issues"`
}

// lintFile checks a single file for lint issues and optionally fixes them.
func (l *lintOperation) lintFile(
	ctx context.Context,
	pageType string,
	vaultPath string,
	goalsDir string,
	filePath string,
	fix bool,
) ([]LintIssue, error) {
	content, err := os.ReadFile(filePath) //#nosec G304 -- user-controlled vault path
	if err != nil {
		return nil, errors.Wrap(ctx, err, "read file")
	}

	// Handle missing frontmatter first
	matches := frontmatterRegex.FindSubmatch(content)
	if len(matches) < 2 {
		return l.handleMissingFrontmatterCase(pageType, vaultPath, goalsDir, filePath, content, fix)
	}

	// Collect all lint issues from the frontmatter and content
	issues := l.collectLintIssues(
		pageType,
		vaultPath,
		goalsDir,
		filePath,
		string(matches[1]),
		content,
	)

	// Fix issues if requested
	if fix && len(issues) > 0 {
		issues, err = l.fixIssues(ctx, filePath, string(content), issues)
		if err != nil {
			return nil, errors.Wrap(ctx, err, "fix issues")
		}
	}

	return issues, nil
}

// handleMissingFrontmatterCase handles files without frontmatter
func (l *lintOperation) handleMissingFrontmatterCase(
	pageType string,
	vaultPath string,
	goalsDir string,
	filePath string,
	content []byte,
	fix bool,
) ([]LintIssue, error) {
	issue, updatedContent, shouldReturn := l.handleMissingFrontmatter(filePath, content, fix)
	issues := make([]LintIssue, 0, 2) //nolint:mnd
	issues = append(issues, issue)

	if shouldReturn {
		return issues, nil
	}

	// After fixing frontmatter, re-parse and continue with other checks
	matches := frontmatterRegex.FindSubmatch(updatedContent)
	if len(matches) < 2 {
		return issues, nil
	}

	// Collect additional issues from the now-valid frontmatter
	additionalIssues := l.collectLintIssues(
		pageType,
		vaultPath,
		goalsDir,
		filePath,
		string(matches[1]),
		updatedContent,
	)
	return append(issues, additionalIssues...), nil
}

// collectLintIssues runs all lint checks and returns found issues
//
//nolint:funlen // moved verbatim from vault-cli; length is pre-existing
func (l *lintOperation) collectLintIssues(
	pageType string,
	vaultPath string,
	goalsDir string,
	filePath string,
	frontmatterYAML string,
	content []byte,
) []LintIssue {
	issues := make([]LintIssue, 0, 4)
	add := func(issueType IssueType, desc string, fixable bool) {
		issues = append(issues, LintIssue{
			FilePath:    filePath,
			IssueType:   issueType,
			Description: desc,
			Fixable:     fixable,
		})
	}

	// Check for duplicate keys
	for _, key := range l.detectDuplicateKeys(frontmatterYAML) {
		add(IssueTypeDuplicateKey, fmt.Sprintf("key %q defined multiple times", key), true)
	}

	// Check for invalid priority
	if priorityIssue, invalidPriorityValue := l.detectInvalidPriority(frontmatterYAML); priorityIssue {
		add(
			IssueTypeInvalidPriority,
			fmt.Sprintf("priority is %q, expected int", invalidPriorityValue),
			true,
		)
	}

	// Check for invalid status
	if statusIssue, invalidStatusValue := l.detectInvalidStatus(frontmatterYAML); statusIssue {
		add(IssueTypeInvalidStatus, fmt.Sprintf(invalidStatusMessage, invalidStatusValue), false)
	}

	// Check for status/phase mismatch
	if mismatchIssue, mismatchDesc := l.detectStatusPhaseMismatch(frontmatterYAML); mismatchIssue {
		add(IssueTypeStatusPhaseMismatch, mismatchDesc, false)
	}

	// Check for status/date mismatch (calendar-as-commitment rule)
	if mismatchIssue, mismatchDesc := l.detectStatusDateMismatch(frontmatterYAML); mismatchIssue {
		add(IssueTypeStatusDateMismatch, mismatchDesc, true)
	}

	issues = append(issues, l.expiredDeferDateIssues(pageType, filePath, frontmatterYAML)...)
	issues = append(issues, l.invalidAssigneeIssues(pageType, filePath, frontmatterYAML)...)
	issues = append(
		issues,
		l.approvedRecordInTodoInboxIssues(pageType, filePath, frontmatterYAML)...)

	// Check for orphan goals
	for _, goalName := range l.detectOrphanGoals(vaultPath, goalsDir, frontmatterYAML) {
		add(IssueTypeOrphanGoal, fmt.Sprintf("goal not found: %s", goalName), false)
	}

	// Check for status/checkbox mismatch
	if mismatchIssue, mismatchDesc, mismatchFixable := l.detectStatusCheckboxMismatch(
		frontmatterYAML,
		string(content),
	); mismatchIssue {
		add(IssueTypeStatusCheckboxMismatch, mismatchDesc, mismatchFixable)
	}

	// Check for a scalar-shaped blocked_by — the malformed shape every reader
	// discards. Non-fixable on purpose: the repair is a deliberate operator
	// action (`set ""` or `clear`, then `add`), and an automatic rewrite would
	// either guess the intended list or silently drop the entry.
	if blockedByIssue, blockedByDesc := l.detectBlockedByScalar(frontmatterYAML); blockedByIssue {
		add(IssueTypeBlockedByScalar, blockedByDesc, false)
	}

	// Check for a completed goal with no start date. Non-fixable on purpose:
	// there is no derivable value for a missing start date, and a bulk stamp
	// across a set is worse than a visible gap.
	if missingIssue, missingDesc := l.detectCompletedGoalMissingCreated(
		pageType,
		frontmatterYAML,
	); missingIssue {
		add(IssueTypeCompletedGoalMissingCreated, missingDesc, false)
	}

	// Check for known boolean fields stored as quoted strings.
	for _, field := range l.detectQuotedBooleans(frontmatterYAML) {
		add(
			IssueTypeQuotedBoolean,
			fmt.Sprintf("field %q is a quoted string, expected a bare bool", field),
			true,
		)
	}

	// Identifier checks are task-only — see PageTypeTask.
	issues = append(issues, l.taskIdentifierIssues(pageType, filePath, frontmatterYAML)...)

	// A level-shipping page must carry the measured-fun gate line before it closes.
	issues = append(
		issues,
		l.levelFunGateIssues(pageType, filePath, frontmatterYAML, string(content))...)

	return issues
}

// handleMissingFrontmatter handles the case when a file is missing frontmatter.
// Returns: (issue, updatedContent, shouldReturn)
func (l *lintOperation) handleMissingFrontmatter(
	filePath string,
	content []byte,
	fix bool,
) (LintIssue, []byte, bool) {
	issue := LintIssue{
		FilePath:    filePath,
		IssueType:   IssueTypeMissingFrontmatter,
		Description: "no frontmatter block found",
		Fixable:     true,
		Fixed:       false,
	}

	if !fix {
		return issue, content, true // Can't check further without frontmatter
	}

	// Fix missing frontmatter
	newContent, fixed := l.fixMissingFrontmatter(string(content))
	if !fixed {
		return issue, content, true
	}

	content = []byte(newContent)
	issue.Fixed = true

	// Write the fixed content to file
	//#nosec G304,G703 -- user-controlled vault path
	if err := os.WriteFile(filePath, content, 0600); err != nil {
		// If write fails, return the issue as unfixed
		issue.Fixed = false
		return issue, content, true
	}

	return issue, content, false // Continue checking other issues
}

// detectDuplicateKeys detects duplicate YAML keys in frontmatter.
func (l *lintOperation) detectDuplicateKeys(frontmatterYAML string) []string {
	lines := strings.Split(frontmatterYAML, "\n")
	keysSeen := make(map[string]int)
	var duplicates []string

	for _, line := range lines {
		matches := keyRegex.FindStringSubmatch(line)
		if len(matches) >= 2 {
			key := matches[1]
			keysSeen[key]++
			if keysSeen[key] == 2 {
				duplicates = append(duplicates, key)
			}
		}
	}

	return duplicates
}

// detectInvalidPriority detects if priority field is a string instead of int.
func (l *lintOperation) detectInvalidPriority(frontmatterYAML string) (bool, string) {
	matches := priorityRegex.FindStringSubmatch(frontmatterYAML)
	if len(matches) >= 2 {
		priorityValue := matches[1]
		// Check if it's a known string value
		validStringPriorities := []string{"high", "must", "should", "medium", "low"}
		for _, valid := range validStringPriorities {
			if priorityValue == valid {
				return true, priorityValue
			}
		}
	}
	return false, ""
}

// detectInvalidStatus detects if status field has an invalid value.
// Returns: (issueFound, invalidValue)
func (l *lintOperation) detectInvalidStatus(frontmatterYAML string) (bool, string) {
	matches := statusRegex.FindStringSubmatch(frontmatterYAML)
	if len(matches) >= 2 {
		statusValue := matches[1]
		_, ok := domain.NormalizeTaskStatus(statusValue)
		if ok {
			return false, "" // canonical or known alias — accepted silently
		}
		return true, statusValue // truly unknown, not fixable
	}
	return false, ""
}

// detectOrphanGoals detects goals that reference non-existent goal files.
// Returns list of missing goal names.
func (l *lintOperation) detectOrphanGoals(
	vaultPath string,
	goalsDir string,
	frontmatterYAML string,
) []string {
	if vaultPath == "" || goalsDir == "" {
		return nil // Skip if no vault path or no goals dir (single file validation)
	}

	// Extract goals field (YAML list) - try inline format first
	matches := goalsInlineRegex.FindStringSubmatch(frontmatterYAML)
	if len(matches) >= 2 {
		return l.parseInlineGoalsList(vaultPath, goalsDir, matches[1])
	}

	// Try multi-line YAML list format
	matches = goalsMultilineRegex.FindStringSubmatch(frontmatterYAML)
	if len(matches) >= 2 {
		return l.parseMultilineGoalsList(vaultPath, goalsDir, matches[1])
	}

	return nil
}

// parseInlineGoalsList parses inline goals list format: [goal1, goal2]
func (l *lintOperation) parseInlineGoalsList(
	vaultPath string,
	goalsDir string,
	goalsList string,
) []string {
	var orphanGoals []string
	for _, item := range strings.Split(goalsList, ",") {
		item = strings.TrimSpace(item)
		item = strings.Trim(item, `"'`)
		goalName := l.extractGoalName(item)
		if goalName == "" {
			continue
		}
		if !l.goalFileExists(vaultPath, goalsDir, goalName) {
			orphanGoals = append(orphanGoals, goalName)
		}
	}
	return orphanGoals
}

// parseMultilineGoalsList parses multi-line goals list format
func (l *lintOperation) parseMultilineGoalsList(
	vaultPath string,
	goalsDir string,
	yamlList string,
) []string {
	var orphanGoals []string
	for _, line := range strings.Split(yamlList, "\n") {
		itemMatches := goalItemRegex.FindStringSubmatch(line)
		if len(itemMatches) < 2 {
			continue
		}
		goalName := l.extractGoalName(itemMatches[1])
		if goalName == "" {
			continue
		}
		if !l.goalFileExists(vaultPath, goalsDir, goalName) {
			orphanGoals = append(orphanGoals, goalName)
		}
	}
	return orphanGoals
}

// extractGoalName strips wikilink brackets and whitespace from a goal name.
//
// It also unescapes YAML single-quote doubling. A single-quoted YAML scalar
// represents one apostrophe as two consecutive apostrophes, so a goal name that
// contains an apostrophe (for example "attention-controller Is the Fleet's
// Single Source of Session State") is written doubled in the frontmatter.
// Without the unescape the file lookup misses and ORPHAN_GOAL fires falsely.
func (l *lintOperation) extractGoalName(raw string) string {
	goalName := strings.TrimPrefix(raw, "[[")
	goalName = strings.TrimSuffix(goalName, "]]")
	goalName = strings.ReplaceAll(goalName, "''", "'")
	return strings.TrimSpace(goalName)
}

// goalFileExists checks if a goal file exists in the vault
func (l *lintOperation) goalFileExists(vaultPath string, goalsDir string, goalName string) bool {
	goalPath := filepath.Join(vaultPath, goalsDir, goalName+".md")
	//#nosec G304,G703 -- user-controlled vault path
	_, err := os.Stat(goalPath)
	return !os.IsNotExist(err)
}

// detectStatusCheckboxMismatch detects mismatches between status and checkbox completion.
// Returns: (issueFound, description, isFixable)
func (l *lintOperation) detectStatusCheckboxMismatch(
	frontmatterYAML string,
	content string,
) (bool, string, bool) {
	// Skip if task is recurring
	if strings.Contains(frontmatterYAML, "recurring:") {
		return false, "", false
	}

	// Extract status
	statusMatches := statusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) < 2 {
		return false, "", false
	}
	status := statusMatches[1]

	// Find all checkboxes in content
	checkboxMatches := checkboxRegex.FindAllStringSubmatch(content, -1)

	if len(checkboxMatches) == 0 {
		return false, "", false // No checkboxes
	}

	// Count checked and total checkboxes
	totalCheckboxes := len(checkboxMatches)
	checkedCheckboxes := 0
	for _, match := range checkboxMatches {
		if len(match) >= 2 && (match[1] == "x" || match[1] == "X") {
			checkedCheckboxes++
		}
	}

	// Case 1: status=completed but not all checkboxes are checked
	if status == "completed" && checkedCheckboxes < totalCheckboxes {
		unchecked := totalCheckboxes - checkedCheckboxes
		return true, fmt.Sprintf(
			"status is completed but %d/%d checkboxes unchecked",
			unchecked,
			totalCheckboxes,
		), false
	}

	// Case 2: all checkboxes checked but status is not completed
	if checkedCheckboxes == totalCheckboxes && status != "completed" {
		return true, fmt.Sprintf(
			"all checkboxes checked but status is %s",
			status,
		), true
	}

	return false, "", false
}

// detectBlockedByScalar reports a blocked_by value that is a non-empty scalar —
// the legacy malformed shape. A scalar reads as an empty list in every reader
// (see domain.blockedByList), so the dependency it names is invisible; the rule
// exists to make that divergence visible instead of silent (spec 050).
//
// A YAML list, the empty string and an absent key are all legal and are not
// reported: the empty string is the documented clear, which reads as an empty
// list rather than as malformed data.
//
// The check fails open on unparseable frontmatter: a file whose YAML does not
// parse is already reported by the duplicate-key and invalid-value checks, and
// inventing a second issue for it here would be a different rule wearing this
// one's name.
func (l *lintOperation) detectBlockedByScalar(frontmatterYAML string) (bool, string) {
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &raw); err != nil {
		return false, ""
	}
	value, ok := raw["blocked_by"]
	if !ok {
		return false, ""
	}
	if !domain.BlockedByIsScalar(value) {
		return false, ""
	}
	return true, fmt.Sprintf(
		"blocked_by is %v, expected a YAML list — a scalar reads as an empty list, so the dependency is invisible",
		value,
	)
}

// detectCompletedGoalMissingCreated reports a completed goal whose frontmatter
// carries no non-empty created: key. Without a start date a completed goal has
// a completion date and no duration, so its cycle time cannot be read at all.
//
// The rule is goal-only: tasks carry created_date, and themes and objectives
// are out of scope. completed is the canonical goal status and the legacy goal
// aliases (active, on_hold) are not completed states. A bare created: with no
// value counts as missing — the key alone records no date.
func (l *lintOperation) detectCompletedGoalMissingCreated(
	pageType string,
	frontmatterYAML string,
) (bool, string) {
	if pageType != string(PageTypeGoal) {
		return false, ""
	}
	statusMatches := completedStatusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) < 2 || statusMatches[1] != string(domain.GoalStatusCompleted) {
		return false, ""
	}
	if matches := createdRegex.FindStringSubmatch(frontmatterYAML); len(matches) >= 2 &&
		hasStartDateValue(matches[1]) {
		return false, ""
	}
	return true, "goal is completed but carries no created: key (cycle time is unmeasurable without a start date)"
}

// yamlNullLiterals are the spellings YAML reads as null. They are non-empty
// strings, so a plain emptiness check would accept them as a start date — the
// exact condition this rule exists to catch.
var yamlNullLiterals = map[string]struct{}{
	"~": {}, "null": {}, "Null": {}, "NULL": {},
}

// hasStartDateValue reports whether a captured created: value records a date.
// Presence-only by design: a malformed date is a different rule's concern, but a
// YAML null records nothing at all and is therefore indistinguishable from a
// missing key.
func hasStartDateValue(raw string) bool {
	value := strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), `"'`))
	if value == "" {
		return false
	}
	_, isNull := yamlNullLiterals[value]
	return !isNull
}

// quotedBooleanKey reports whether line is a top-level frontmatter line whose
// key is a known boolean field and whose value is a quoted boolean literal.
// It returns the key and the unquoted literal so the detector and the fixer
// cannot drift apart.
func quotedBooleanKey(line string) (key, literal string, ok bool) {
	// Top-level keys only: an indented `flag: "true"` inside a nested mapping
	// is another key's child and must not fire.
	if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
		return "", "", false
	}
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	if _, exists := booleanFields[key]; !exists {
		return "", "", false
	}
	value := strings.TrimSpace(line[idx+1:])
	switch value {
	case `"true"`, `"false"`, `'true'`, `'false'`:
		return key, strings.Trim(value, "\"'"), true
	}
	return "", "", false
}

// detectQuotedBooleans returns the boolean fields stored as quoted strings, in
// the order they appear in the frontmatter block.
func (l *lintOperation) detectQuotedBooleans(frontmatterYAML string) []string {
	var fields []string
	for _, line := range strings.Split(frontmatterYAML, "\n") {
		if key, _, ok := quotedBooleanKey(line); ok {
			fields = append(fields, key)
		}
	}
	return fields
}

// detectStatusPhaseMismatch detects mismatches between status and phase fields.
// Returns: (issueFound, description)
func (l *lintOperation) detectStatusPhaseMismatch(frontmatterYAML string) (bool, string) {
	// Parse phase
	phaseMatches := phaseRegex.FindStringSubmatch(frontmatterYAML)
	if len(phaseMatches) < 2 {
		return false, "" // No phase key — no validation
	}
	phase := domain.TaskPhase(phaseMatches[1])

	// Parse status
	statusMatches := statusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) < 2 {
		return false, ""
	}
	status := domain.TaskStatus(statusMatches[1])

	// Rule 1: completed/aborted status requires phase=done
	if (status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted) &&
		phase != domain.TaskPhaseDone {
		return true, fmt.Sprintf(
			"status is %s but phase is %s (expected done or no phase)",
			status,
			phase,
		)
	}

	// Rule 2: phase=done requires a terminal status (completed or aborted)
	if phase == domain.TaskPhaseDone &&
		status != domain.TaskStatusCompleted && status != domain.TaskStatusAborted {
		return true, fmt.Sprintf(
			"phase is done but status is %s (expected completed or aborted)",
			status,
		)
	}

	// Rule 3: backlog/hold status incompatible with active phases
	activePhases := []domain.TaskPhase{
		domain.TaskPhaseExecution,
		domain.TaskPhaseInProgress,
		domain.TaskPhaseAIReview,
		domain.TaskPhaseHumanReview,
	}
	if status == domain.TaskStatusBacklog || status == domain.TaskStatusHold {
		for _, active := range activePhases {
			if phase == active {
				return true, fmt.Sprintf(
					"status is %s but phase is %s (active phase incompatible with inactive status)",
					status,
					phase,
				)
			}
		}
	}

	return false, ""
}

// detectStatusDateMismatch detects tasks whose status is next or backlog
// while any of planned_date, defer_date, or due_date is set.
// Per spec 017: calendar dates are commitments; only in_progress and terminal
// statuses are compatible with a date on an unstarted task.
// Returns: (issueFound, description)
func (l *lintOperation) detectStatusDateMismatch(frontmatterYAML string) (bool, string) {
	// Parse status
	statusMatches := statusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) < 2 {
		return false, ""
	}
	status := domain.TaskStatus(statusMatches[1])

	// Only flag inactive statuses; completed/aborted/hold/in_progress are out of scope
	if status != domain.TaskStatusNext && status != domain.TaskStatusBacklog {
		return false, ""
	}

	// Check for any date field with a non-empty value
	// Match: `field: <value>` where value is non-empty (not just whitespace, not empty)
	matches := dateRegex.FindAllStringSubmatch(frontmatterYAML, -1)
	for _, m := range matches {
		if len(m) >= 3 && m[2] != "" {
			return true, fmt.Sprintf(
				"status is %s but %s is set (calendar dates are commitments; expected in_progress)",
				status, m[1],
			)
		}
	}
	return false, ""
}

// expiredDeferDateIssues returns the EXPIRED_DEFER_DATE issue for a task page left at
// in_progress with a defer_date whose day has already passed. The page-type gate lives
// here because collectLintIssues is shared by six lint commands, and the wording is
// task-specific.
func (l *lintOperation) expiredDeferDateIssues(
	pageType string,
	filePath string,
	frontmatterYAML string,
) []LintIssue {
	if pageType == string(PageTypeTask) {
		if expired, desc := l.detectExpiredDeferDate(frontmatterYAML); expired {
			return []LintIssue{{
				FilePath:    filePath,
				IssueType:   IssueTypeExpiredDeferDate,
				Description: desc,
				Fixable:     false,
				Fixed:       false,
			}}
		}
	}
	return nil
}

// invalidAssigneeIssues returns the INVALID_ASSIGNEE issue for a task page whose
// frontmatter assignee cannot name a person or an agent. The rule is task-scoped
// because goals and other page types do not share the assignee contract.
func (l *lintOperation) invalidAssigneeIssues(
	pageType string,
	filePath string,
	frontmatterYAML string,
) []LintIssue {
	if pageType != string(PageTypeTask) {
		return nil
	}
	if invalid, desc := detectInvalidAssignee(frontmatterYAML); invalid {
		return []LintIssue{{
			FilePath:    filePath,
			IssueType:   IssueTypeInvalidAssignee,
			Description: desc,
			Fixable:     false,
			Fixed:       false,
		}}
	}
	return nil
}

// detectInvalidAssignee reports a task assignee that cannot be a person or an
// agent name: a value ending in " Manager", a value containing a wikilink, or a
// value whose first character is neither a letter nor a digit. A missing key,
// empty value and YAML null are out of scope — an empty assignee is the
// unclaimed inbox or a parked task, both legal states.
func detectInvalidAssignee(frontmatterYAML string) (bool, string) {
	var fm struct {
		Assignee string `yaml:"assignee"`
	}
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &fm); err != nil {
		return false, ""
	}
	value := strings.TrimSpace(fm.Assignee)
	if value == "" {
		return false, ""
	}
	if !isInvalidAssignee(value) {
		return false, ""
	}
	return true, fmt.Sprintf(
		"assignee is %q — assignee must be the operator, another person, or a Kubernetes agent's name",
		value,
	)
}

// isInvalidAssignee reports whether a trimmed, non-empty assignee value cannot
// be a person or an agent name.
func isInvalidAssignee(value string) bool {
	if strings.HasSuffix(value, " Manager") || strings.Contains(value, "[[") {
		return true
	}
	first, _ := utf8.DecodeRuneInString(value)
	return !unicode.IsLetter(first) && !unicode.IsDigit(first)
}

// approvedRecordInTodoInboxIssues returns the APPROVED_RECORD_IN_TODO_INBOX
// issue for a task carrying an approval record while its phase is still todo —
// the state in which `task approve` used to refuse and every other verb refused
// the phase. The rule is task-scoped: goal and topic approval carry the same
// guard pair, but they are out of scope for this spec.
//
// A terminal row (status completed or aborted) is reported non-fixable: advancing
// its phase would produce the `status: completed` + `phase: planning` pair that
// checkPhaseRegression exists to refuse. The description names the status so the
// operator can decide whether to re-open the row deliberately.
func (l *lintOperation) approvedRecordInTodoInboxIssues(
	pageType string,
	filePath string,
	frontmatterYAML string,
) []LintIssue {
	if pageType != string(PageTypeTask) {
		return nil
	}

	phaseMatches := phaseWithCommentRegex.FindStringSubmatch(frontmatterYAML)
	if len(phaseMatches) < 2 {
		return nil
	}
	phase, ok := domain.NormalizeTaskPhase(phaseMatches[1])
	if !ok || phase != domain.TaskPhaseTodo {
		return nil
	}

	if !approvedRecordRegex.MatchString(frontmatterYAML) {
		return nil
	}

	// completedStatusRegex is used instead of statusRegex because it tolerates a
	// trailing YAML comment. A terminal row must never be classified as fixable,
	// so the tolerant matcher is the safe one here.
	//
	// The captured value is normalized before the terminal test, never compared
	// raw. Legacy aliases are accepted on disk — `done` is an alias for
	// `completed` — and `task approve` reads the status through the normalizing
	// accessor. A raw comparison here would call a `status: done` row
	// non-terminal, mark it fixable, and have `--fix` produce exactly the
	// terminal+planning pair `task approve` refuses on the same row.
	statusMatches := completedStatusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) >= 2 {
		status, statusOK := domain.NormalizeTaskStatus(statusMatches[1])
		if statusOK &&
			(status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted) {
			return []LintIssue{{
				FilePath:  filePath,
				IssueType: IssueTypeApprovedRecordInTodoInbox,
				Description: fmt.Sprintf(
					"task carries an approval record at phase %q but status is %q; advancing the phase would re-open terminal work, so neither `task approve` nor `--fix` will do it — decide deliberately whether the finished row is mis-phased",
					string(domain.TaskPhaseTodo),
					status,
				),
				Fixable: false,
				Fixed:   false,
			}}
		}
	}

	return []LintIssue{{
		FilePath:  filePath,
		IssueType: IssueTypeApprovedRecordInTodoInbox,
		Description: fmt.Sprintf(
			"task carries an approval record at phase %q (the approval inbox); `vault-cli task approve` advances it to %q",
			string(domain.TaskPhaseTodo),
			string(domain.TaskPhasePlanning),
		),
		Fixable: true,
		Fixed:   false,
	}}
}

// deferDateExempt reports whether a task's defer_date is a schedule date rather than a
// snooze. The expired-defer rule uses it: a recurring task's date is when the next
// instance is due, so a past one is not a lapsed park.
func deferDateExempt(createdBy, recurring string) bool {
	return createdBy == "recurring-task-creator" || strings.TrimSpace(recurring) != ""
}

// detectExpiredDeferDate detects a task left at status in_progress with a defer_date
// that has already passed. The state is a dead park: the date has gone, nothing moves
// the task, and the session closer refuses to close it — so it reads as live work
// while no rotation can reach it.
//
// The date test is date-only in local time, matching the vault-side regression probe
// (`defer_date < today`), so a defer later TODAY is not expired. An unparseable value is
// not reported: the rule cannot vouch for the date it cannot read, and guessing would
// make the finding wrong rather than absent. No other rule covers that shape either —
// STATUS_DATE_MISMATCH only flags a date field being *set* on a next/backlog task, it
// never parses one — so a malformed defer_date on an in_progress task is deliberately
// left unreported rather than claimed.
func (l *lintOperation) detectExpiredDeferDate(frontmatterYAML string) (bool, string) {
	var fm struct {
		Status    string `yaml:"status"`
		DeferDate string `yaml:"defer_date"`
		CreatedBy string `yaml:"created_by"`
		Recurring string `yaml:"recurring"`
	}
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &fm); err != nil {
		return false, ""
	}
	if domain.TaskStatus(fm.Status) != domain.TaskStatusInProgress {
		return false, ""
	}
	if deferDateExempt(fm.CreatedBy, fm.Recurring) {
		return false, ""
	}
	deferDate := strings.TrimSpace(fm.DeferDate)
	if len(deferDate) < 10 {
		return false, ""
	}
	// A full RFC3339 instant is compared on its day, which is the probe's own rule.
	parsed, err := time.Parse("2006-01-02", deferDate[:10])
	if err != nil {
		return false, ""
	}
	today, err := time.Parse("2006-01-02", l.currentDateTime.Now().Format("2006-01-02"))
	if err != nil {
		return false, ""
	}
	if !parsed.Before(today) {
		return false, ""
	}
	return true, fmt.Sprintf(
		"status is in_progress but defer_date %s has already passed — the task is neither deferred nor running; finish it, re-defer to a future date, or hold it with a reason",
		deferDate,
	)
}

// taskIdentifierIssues returns the identifier issues for a file, but only when the
// lint entry point declared the task page type. Goals, themes, objectives and vision
// items have no identifier concept, so a missing or non-UUID task_identifier on them
// is inert rather than an error.
func (l *lintOperation) taskIdentifierIssues(
	pageType string,
	filePath string,
	frontmatterYAML string,
) []LintIssue {
	if pageType != string(PageTypeTask) {
		return nil
	}
	issues := l.missingTaskIdentifierIssues(filePath, frontmatterYAML)
	return append(issues, l.invalidTaskIdentifierIssues(filePath, frontmatterYAML)...)
}

// missingTaskIdentifierIssues returns a lint issue if task_identifier is absent or empty.
func (l *lintOperation) missingTaskIdentifierIssues(filePath, frontmatterYAML string) []LintIssue {
	if !l.detectMissingTaskIdentifier(frontmatterYAML) {
		return nil
	}
	return []LintIssue{{
		FilePath:    filePath,
		IssueType:   IssueTypeMissingTaskIdentifier,
		Description: "task_identifier is missing; run: vault-cli task backfill-identifiers",
		Fixable:     false,
		Fixed:       false,
	}}
}

// detectMissingTaskIdentifier returns true if task_identifier is absent or empty.
func (l *lintOperation) detectMissingTaskIdentifier(frontmatterYAML string) bool {
	var fm struct {
		TaskIdentifier string `yaml:"task_identifier"`
	}
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &fm); err != nil {
		return false // Cannot parse; other checks will surface the error
	}
	return fm.TaskIdentifier == ""
}

// invalidTaskIdentifierIssues returns a lint issue if task_identifier is set
// to a value that does not parse as a UUID. Empty values are out of scope —
// they are covered by IssueTypeMissingTaskIdentifier (see missingTaskIdentifierIssues).
// Non-fixable on purpose: auto-fix would silently mint a fresh UUID, recreating
// the hidden creation site that causes concurrent-write merge conflicts on
// legacy tasks. Operator must replace the value with a real UUIDv4.
func (l *lintOperation) invalidTaskIdentifierIssues(filePath, frontmatterYAML string) []LintIssue {
	var fm struct {
		TaskIdentifier string `yaml:"task_identifier"`
	}
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &fm); err != nil {
		return nil // Cannot parse; other checks will surface the error
	}
	if fm.TaskIdentifier == "" {
		return nil // Empty value is covered by MISSING_TASK_IDENTIFIER
	}
	if _, err := uuid.Parse(fm.TaskIdentifier); err == nil {
		return nil // Valid UUID — no issue
	}
	return []LintIssue{{
		FilePath:  filePath,
		IssueType: IssueTypeInvalidTaskIdentifier,
		Description: fmt.Sprintf(
			"task_identifier %q is not a valid UUID; replace with a fresh UUIDv4",
			fm.TaskIdentifier,
		),
		Fixable: false,
		Fixed:   false,
	}}
}

// fixIssues fixes fixable issues in the file.
func (l *lintOperation) fixIssues(
	ctx context.Context,
	filePath string,
	content string,
	issues []LintIssue,
) ([]LintIssue, error) {
	modified := false
	updatedContent := content

	apply := func(i int, fixFn func(string) (string, bool)) {
		newContent, fixed := fixFn(updatedContent)
		if !fixed {
			return
		}
		updatedContent = newContent
		issues[i].Fixed = true
		modified = true
	}

	// QUOTED_BOOLEAN is a whole-file fix: one rewrite clears every quoted
	// boolean in the file, so it runs once rather than once per issue.
	if hasFixableQuotedBoolean(issues) {
		if newContent, fixed := l.fixQuotedBooleans(updatedContent); fixed {
			updatedContent = newContent
			modified = true
			for i := range issues {
				if issues[i].IssueType == IssueTypeQuotedBoolean {
					issues[i].Fixed = true
				}
			}
		}
	}

	for i := range issues {
		if !issues[i].Fixable {
			continue
		}
		switch issues[i].IssueType {
		case IssueTypeInvalidPriority:
			apply(i, l.fixInvalidPriority)
		case IssueTypeDuplicateKey:
			apply(i, l.fixDuplicateKeys)
		case IssueTypeInvalidStatus:
			apply(i, l.fixInvalidStatus)
		case IssueTypeStatusCheckboxMismatch:
			apply(i, l.fixStatusCheckboxMismatch)
		case IssueTypeStatusDateMismatch:
			apply(i, l.fixStatusDateMismatch)
		case IssueTypeApprovedRecordInTodoInbox:
			apply(i, l.fixApprovedRecordInTodoInbox)
		}
	}

	// Write fixed content back to file
	if modified {
		if err := os.WriteFile(filePath, []byte(updatedContent), 0600); err != nil { //#nosec G304,G703 -- user-controlled vault path
			return issues, errors.Wrapf(ctx, err, "write file %s", filePath)
		}
	}

	return issues, nil
}

// hasFixableQuotedBoolean reports whether issues contains a fixable
// QUOTED_BOOLEAN issue, i.e. whether the whole-file rewrite should run.
func hasFixableQuotedBoolean(issues []LintIssue) bool {
	for i := range issues {
		if issues[i].Fixable && issues[i].IssueType == IssueTypeQuotedBoolean {
			return true
		}
	}
	return false
}

// fixQuotedBooleans unquotes known boolean frontmatter values in place. It
// rewrites only the offending value lines and leaves every other byte — key
// order, indentation, unrelated quoting, the body — untouched. It never
// re-serialises the block: a yaml round-trip would churn unrelated lines.
func (l *lintOperation) fixQuotedBooleans(content string) (string, bool) {
	matches := fixDuplicateKeysRegex.FindStringSubmatch(content)
	if len(matches) < 5 {
		return content, false
	}

	frontmatterStart := matches[1]
	frontmatterYAML := matches[2]
	frontmatterEnd := matches[3]
	body := matches[4]

	lines := strings.Split(frontmatterYAML, "\n")
	modified := false
	for i, line := range lines {
		key, literal, ok := quotedBooleanKey(line)
		if !ok {
			continue
		}
		lines[i] = key + ": " + literal
		modified = true
	}

	if !modified {
		return content, false
	}

	return frontmatterStart + strings.Join(lines, "\n") + frontmatterEnd + body, true
}

// fixInvalidPriority converts string priority values to integers.
func (l *lintOperation) fixInvalidPriority(content string) (string, bool) {
	priorityMap := map[string]int{
		"high":   1,
		"must":   1,
		"medium": 2,
		"should": 2,
		"low":    3,
	}

	// Match priority field with string value
	matches := priorityRegex.FindStringSubmatch(content)
	if len(matches) >= 2 {
		oldValue := matches[1]
		if newValue, ok := priorityMap[oldValue]; ok {
			newContent := priorityRegex.ReplaceAllString(
				content,
				fmt.Sprintf("priority: %d", newValue),
			)
			return newContent, true
		}
	}

	return content, false
}

// fixInvalidStatus migrates old status values to new ones.
func (l *lintOperation) fixInvalidStatus(content string) (string, bool) {
	// Match status field with any value
	matches := statusRegex.FindStringSubmatch(content)
	if len(matches) >= 2 {
		oldValue := matches[1]
		newValue, ok := domain.NormalizeTaskStatus(oldValue)

		// Only fix if normalization gives a different valid value
		if ok && newValue != domain.TaskStatus(oldValue) {
			newContent := statusRegex.ReplaceAllString(
				content,
				fmt.Sprintf("status: %s", newValue),
			)
			return newContent, true
		}
	}

	return content, false
}

// fixStatusCheckboxMismatch sets status to completed when all checkboxes are checked.
func (l *lintOperation) fixStatusCheckboxMismatch(content string) (string, bool) {
	// Extract frontmatter
	matches := frontmatterRegex.FindSubmatch([]byte(content))
	if len(matches) < 2 {
		return content, false
	}

	frontmatterYAML := string(matches[1])

	// Skip if recurring
	if strings.Contains(frontmatterYAML, "recurring:") {
		return content, false
	}

	// Extract status
	statusMatches := statusRegex.FindStringSubmatch(frontmatterYAML)
	if len(statusMatches) < 2 {
		return content, false
	}
	status := statusMatches[1]

	if status == "completed" {
		return content, false // Already completed
	}

	// Check if all checkboxes are checked
	checkboxMatches := checkboxRegex.FindAllStringSubmatch(content, -1)

	if len(checkboxMatches) == 0 {
		return content, false // No checkboxes
	}

	allChecked := true
	for _, match := range checkboxMatches {
		if len(match) >= 2 && match[1] != "x" && match[1] != "X" {
			allChecked = false
			break
		}
	}

	if !allChecked {
		return content, false
	}

	// All checkboxes are checked, set status to completed
	newContent := statusRegex.ReplaceAllString(
		content,
		"status: completed",
	)
	return newContent, true
}

// fixStatusDateMismatch promotes status from next/backlog to in_progress
// when a date field is set. Per spec 017: calendar-as-commitment rule auto-fixes
// the status, never strips the date. Idempotent on in_progress (no rewrite).
func (l *lintOperation) fixStatusDateMismatch(content string) (string, bool) {
	matches := statusRegex.FindStringSubmatch(content)
	if len(matches) < 2 {
		return content, false
	}
	current := matches[1]
	if current != "next" && current != "backlog" {
		return content, false
	}
	newContent := statusRegex.ReplaceAllString(content, "status: in_progress")
	return newContent, true
}

// fixApprovedRecordInTodoInbox advances phase todo -> planning in place,
// leaving every other byte — including the approval record — untouched. It
// rewrites the phase line inside the frontmatter block only and never
// re-serialises the block, so a body line reading `phase: todo` is left alone.
func (l *lintOperation) fixApprovedRecordInTodoInbox(content string) (string, bool) {
	// Scoped to the frontmatter block, unlike fixInvalidStatus: this rule's fix is
	// reachable from a state the older whole-file fixers never touched, and a task
	// body legitimately contains lines like `phase: todo` inside fenced examples.
	// Rewriting those would corrupt the body for no reason the rule asks for.
	bounds := frontmatterRegex.FindStringSubmatchIndex(content)
	if len(bounds) < 4 {
		return content, false
	}
	block := content[bounds[2]:bounds[3]]

	matches := phaseWithCommentRegex.FindStringSubmatch(block)
	if len(matches) < 2 {
		return content, false
	}
	phase, ok := domain.NormalizeTaskPhase(matches[1])
	if !ok || phase != domain.TaskPhaseTodo {
		return content, false
	}
	fixedBlock := phaseWithCommentRegex.ReplaceAllString(
		block,
		"phase: "+string(domain.TaskPhasePlanning),
	)
	return content[:bounds[2]] + fixedBlock + content[bounds[3]:], true
}

// fixMissingFrontmatter prepends minimal frontmatter to files without frontmatter.
func (l *lintOperation) fixMissingFrontmatter(content string) (string, bool) {
	minimalFrontmatter := "---\nstatus: backlog\n---\n"
	newContent := minimalFrontmatter + content
	return newContent, true
}

// fixDuplicateKeys removes duplicate top-level YAML keys from frontmatter,
// keeping the last occurrence. The last occurrence is the value vault-cli
// itself writes at the key's alphabetically sorted position; earlier
// occurrences come from external writers that prepend at line 1.
func (l *lintOperation) fixDuplicateKeys(content string) (string, bool) {
	// Extract frontmatter
	matches := fixDuplicateKeysRegex.FindStringSubmatch(content)
	if len(matches) < 5 {
		return content, false
	}

	frontmatterStart := matches[1]
	frontmatterYAML := matches[2]
	frontmatterEnd := matches[3]
	body := matches[4]

	// Count occurrences per key so the last one can be kept.
	lines := strings.Split(frontmatterYAML, "\n")
	remaining := make(map[string]int)
	for _, line := range lines {
		if lineMatches := keyRegex.FindStringSubmatch(line); len(lineMatches) >= 2 {
			remaining[lineMatches[1]]++
		}
	}

	// Keep only the last occurrence of each key: drop a key line while more
	// occurrences of that key still follow.
	newLines := make([]string, 0, len(lines))
	modified := false
	for _, line := range lines {
		if lineMatches := keyRegex.FindStringSubmatch(line); len(lineMatches) >= 2 {
			key := lineMatches[1]
			if remaining[key] > 1 {
				remaining[key]--
				modified = true
				continue
			}
		}
		newLines = append(newLines, line)
	}

	if !modified {
		return content, false
	}

	// Reconstruct content
	newFrontmatter := strings.Join(newLines, "\n")
	newContent := frontmatterStart + newFrontmatter + frontmatterEnd + body

	// Validate that the new YAML is still valid
	var testMap map[string]interface{}
	if err := yaml.Unmarshal([]byte(newFrontmatter), &testMap); err != nil {
		return content, false // Don't apply fix if it creates invalid YAML
	}

	return newContent, true
}
