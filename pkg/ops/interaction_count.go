// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/domain"
)

//counterfeiter:generate -o ../../mocks/interaction-counter.go --fake-name InteractionCounter . InteractionCounter

// SessionOperatorPrompts is the operator-prompt count for one session id.
// Missing is true when the session has no transcript on disk; OperatorPrompts is
// then 0 and must not be read as a count of zero prompts.
type SessionOperatorPrompts struct {
	SessionID       string `json:"session_id"`
	OperatorPrompts int    `json:"operator_prompts"`
	Missing         bool   `json:"missing"`
}

// InteractionCounter counts user interactions from a task's recorded Claude session logs.
type InteractionCounter interface {
	// Count returns the total number of type:"user" entries across the session JSONL
	// logs for the given session ids. Missing, unreadable, malformed, or unsafe session
	// ids contribute 0. It never returns an error and never blocks completion.
	Count(ctx context.Context, sessionIDs []string) int

	// CountOperatorPrompts returns the number of entries across the session JSONL
	// logs for the given session ids that the operator typed: user turns that are
	// not tool results, not isMeta injections, not non-human turn origins or
	// non-operator prompt sources, and not one of the known non-prompt text
	// prefixes (legacy noise, attention-board answers, shell input, rendered prompt
	// echoes), plus the operator's queued_command attachments typed while a
	// session was working. Missing, unreadable, malformed, or unsafe session ids
	// contribute 0. It never returns an error and never blocks completion.
	CountOperatorPrompts(ctx context.Context, sessionIDs []string) int

	// CountOperatorPromptsBySession returns one result per distinct, safe session
	// id, in the order first seen. A session whose transcript does not exist is
	// reported with Missing true; an unsafe id is skipped.
	CountOperatorPromptsBySession(ctx context.Context, sessionIDs []string) []SessionOperatorPrompts
}

// NewInteractionCounter creates an InteractionCounter that reads session logs under
// projectsDir/<encoded sessionDir>/. projectsDir is the Claude Code projects base
// (typically <home>/.claude/projects); sessionDir is the cwd the sessions were started
// in (the vault path or its session_project_dir override).
func NewInteractionCounter(projectsDir string, sessionDir string) InteractionCounter {
	return &interactionCounter{projectsDir: projectsDir, sessionDir: sessionDir}
}

type interactionCounter struct {
	projectsDir string
	sessionDir  string
}

// Count returns the total number of user turns across the session logs for the
// given session ids, counting each distinct id once. An unsafe id is skipped
// before any path is built.
func (c *interactionCounter) Count(ctx context.Context, sessionIDs []string) int {
	return c.sum(ctx, sessionIDs, countUserTurnsInSessionLog)
}

// CountOperatorPrompts returns the number of operator-typed prompts across the
// session logs for the given session ids, counting each distinct id once.
func (c *interactionCounter) CountOperatorPrompts(
	ctx context.Context,
	sessionIDs []string,
) int {
	return c.sum(ctx, sessionIDs, countOperatorPromptsInSessionLog)
}

// CountOperatorPromptsBySession returns one result per distinct, safe session id,
// in the order first seen. A session whose transcript file does not exist is
// reported with Missing true, never as a count of 0.
func (c *interactionCounter) CountOperatorPromptsBySession(
	ctx context.Context,
	sessionIDs []string,
) []SessionOperatorPrompts {
	results := make([]SessionOperatorPrompts, 0, len(sessionIDs))
	seen := make(map[string]struct{}, len(sessionIDs))
	for _, id := range sessionIDs {
		select {
		case <-ctx.Done():
			return results
		default:
		}
		if !isSafeSessionID(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		path, ok := c.sessionLogPath(id)
		if !ok {
			results = append(results, SessionOperatorPrompts{SessionID: id, Missing: true})
			continue
		}
		results = append(results, SessionOperatorPrompts{
			SessionID:       id,
			OperatorPrompts: countOperatorPromptsInSessionLog(ctx, path),
		})
	}
	return results
}

// sessionLogPath returns the transcript path for a safe session id: the vault's
// own project dir first, then any project dir under projectsDir — a session
// named on a task page can live in another project folder. The second lookup
// walks the project dir entries directly so a session id can never act as a
// glob pattern.
func (c *interactionCounter) sessionLogPath(id string) (string, bool) {
	own := filepath.Join(c.projectsDir, encodeProjectDir(c.sessionDir), id+".jsonl")
	if _, err := os.Stat(own); err == nil {
		return own, true
	}
	entries, err := os.ReadDir(c.projectsDir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(c.projectsDir, entry.Name(), id+".jsonl")
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
	}
	return "", false
}

// sum walks the distinct, safe session ids in order and adds one per-file count
// for each. countFile is either the all-user counter or the operator-prompt
// counter, so both measures share the same traversal rules.
func (c *interactionCounter) sum(
	ctx context.Context,
	sessionIDs []string,
	countFile func(context.Context, string) int,
) int {
	total := 0
	seen := make(map[string]struct{}, len(sessionIDs))
	for _, id := range sessionIDs {
		select {
		case <-ctx.Done():
			return total
		default:
		}
		if !isSafeSessionID(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		path, ok := c.sessionLogPath(id)
		if !ok {
			continue
		}
		total += countFile(ctx, path)
	}
	return total
}

// isSafeSessionID reports whether id can be used as a file basename inside the
// encoded project directory. This is the spec's path-traversal guard: a session id
// from the task must never escape the encoded project directory.
func isSafeSessionID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	if strings.ContainsAny(id, `/\`) {
		return false
	}
	if strings.Contains(id, "..") {
		return false
	}
	return true
}

// encodeProjectDir encodes a session cwd the way Claude Code encodes it for the
// projects directory: every "/" (including a leading one) becomes "-" and every
// other character outside [A-Za-z0-9-] becomes "-". E.g.
// /Users/bborbe/Documents/vault -> -Users-bborbe-Documents-vault.
func encodeProjectDir(path string) string {
	var b strings.Builder
	b.Grow(len(path))
	for _, r := range path {
		switch {
		case r == '/':
			b.WriteByte('-')
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// countUserTurnsInSessionLog counts the type:"user" lines in one session JSONL log.
// A missing, unreadable, or malformed log contributes 0 and never fails; the log is
// streamed line by line so a very large session never loads fully into memory.
func countUserTurnsInSessionLog(ctx context.Context, path string) int {
	f, err := os.Open(
		path,
	) //#nosec G304 -- session ids are validated by isSafeSessionID; read-only best-effort
	if err != nil {
		return 0
	}
	defer f.Close()

	count := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return count
		default:
		}
		var entry struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.Type == "user" {
			count++
		}
	}
	return count
}

// operatorPromptSources are the promptSource values that identify an
// operator-typed prompt. Every other non-empty value (notably "system") is
// excluded.
var operatorPromptSources = map[string]struct{}{
	"typed":               {},
	"queued":              {},
	"suggestion_accepted": {},
}

// operatorPromptNoisePrefixes are the legacy transcript rows that carry none of
// the signal fields and are not operator prompts. They apply to legacy rows only:
// a modern row whose text starts with one of these still counts. Slash-command
// markers are deliberately absent: <command-name> and <command-message> rows are
// operator-typed and count.
var operatorPromptNoisePrefixes = []string{
	"<local-command-caveat>",
	"Caveat: The messages below",
	"This session is being continued",
	"[Request interrupted by user]",
	"<task-notification>",
	"Another Claude session sent a message:",
	"[Request interrupted by user for tool use]",
}

// operatorPromptAlwaysNoisePrefixes are transcript rows that pass every signal
// check — no toolUseResult, no tool_result block, isMeta not set, turnOrigin
// "human", promptSource "typed"/"queued" — but are not prompts the operator
// typed. Unlike operatorPromptNoisePrefixes these apply to modern rows as well
// as legacy ones: measured on the 2026-10-18 sample, attention-board answers and
// rendered prompt echoes carry turnOrigin "human" and promptSource
// "typed"/"queued", with origin.kind "human", and no structural field
// distinguishes them from a genuine prompt, so the text prefix is the only
// discriminator. Shell input rows were legacy in the same sample; the prefix is
// listed here so a modern row carrying it is excluded too.
//
// Measured on the 2026-12-31 sample, the messages a machine puts into a pane —
// the attention watcher's "attention gate:" and "attention cleared:" lines, the
// idle nudge's "Fleet wake", the "PARK NOW" prompt, the "Parked gate wake:"
// wake and the "[manager-first]" wake — carry the same turnOrigin "human",
// promptSource "typed"/"queued" and origin.kind "human" as a genuine prompt,
// so the prefix is again the only discriminator.
//
// Command output on a modern row (turnOrigin "human", promptSource absent) and
// the machine-written readiness-gate template ("FIRST STEP — readiness gate")
// also pass every signal check; measured on 2026-12-30, e5f244bf line 2678 was
// a <local-command-stdout> "Goal set: …" row and ffd96118 line 13 was the
// readiness-gate template. Command output is never a prompt, whatever shape the
// row carries, so the two command-output prefixes moved here from the legacy
// list.
var operatorPromptAlwaysNoisePrefixes = []string{
	"Operator answer, via attention board:",
	"<bash-input>",
	"<bash-stdout>",
	"<local-command-stdout>",
	"FIRST STEP — readiness gate",
	"\u276f ",
	"Fleet wake",
	"attention gate:",
	"attention cleared:",
	"PARK NOW",
	"Parked gate wake:",
	"[manager-first]",
}

// operatorPromptRoundCommands are the supervisor round commands a detached
// sweep gate types into a manager's pane. Measured on the 2026-12-31 sample, a
// round-command row carries <command-name>/supervisor:goal-drive</command-name>
// with turnOrigin "human" and origin.kind "human" — identical to a slash
// command the operator typed — so the command name is the only discriminator.
// The scheduled wakeup shape of the same commands is already excluded by its
// turnOrigin "scheduled"; the arm commands (/supervisor:goal-loop and siblings)
// are operator-typed and stay counted.
var operatorPromptRoundCommands = map[string]struct{}{
	"/supervisor:topic-drive":  {},
	"/supervisor:goal-drive":   {},
	"/supervisor:fleet-drive":  {},
	"/supervisor:worker-drive": {},
}

// isOperatorPromptRoundCommand reports whether text is a slash-command row
// naming one of the supervisor round commands.
func isOperatorPromptRoundCommand(text string) bool {
	name, ok := operatorPromptCommandName(text)
	if !ok {
		return false
	}
	_, round := operatorPromptRoundCommands[name]
	return round
}

// operatorPromptExcludedCommands are the housekeeping commands that never count
// as operator prompts, whoever sent them (operator decision 2026-12-31): the
// compaction trio attention-controller types after one click on a card
// (/vault-cli:prepare-compact, /compact, /vault-cli:post-compact) and
// /reload-plugins. Both transcript shapes carry the command name in a
// <command-name> tag, and the legacy shape also carries the bare command text
// alone in the message content.
var operatorPromptExcludedCommands = map[string]struct{}{
	"/vault-cli:prepare-compact": {},
	"/compact":                   {},
	"/vault-cli:post-compact":    {},
	"/reload-plugins":            {},
}

// isOperatorPromptExcludedCommand reports whether text is one of the excluded
// housekeeping commands: a slash-command row naming one of them, or a legacy
// row whose whole text is the bare command itself.
func isOperatorPromptExcludedCommand(text string) bool {
	if name, ok := operatorPromptCommandName(text); ok {
		_, excluded := operatorPromptExcludedCommands[name]
		return excluded
	}
	_, excluded := operatorPromptExcludedCommands[strings.TrimSpace(text)]
	return excluded
}

// operatorPromptCommandName returns the slash-command name carried in the
// <command-name> tag of a transcript row's text.
func operatorPromptCommandName(text string) (string, bool) {
	const (
		openTag  = "<command-name>"
		closeTag = "</command-name>"
	)
	start := strings.Index(text, openTag)
	if start < 0 {
		return "", false
	}
	rest := text[start+len(openTag):]
	end := strings.Index(rest, closeTag)
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:end]), true
}

// operatorPromptAttachment is the subset of an attachment row the operator-prompt
// predicate reads. A message the operator types while a session is working is
// recorded as a queued_command attachment with origin kind "human" and
// humanTurn true — not as a type:"user" row.
type operatorPromptAttachment struct {
	Type   string          `json:"type"`
	Prompt json.RawMessage `json:"prompt"`
	Origin struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	HumanTurn bool `json:"humanTurn"`
}

// operatorPromptEntry is the subset of a session JSONL line the operator-prompt
// predicate reads. A field left absent decodes to its zero value; ToolUseResult
// is a RawMessage so presence (including a literal null) is distinguishable.
type operatorPromptEntry struct {
	Type             string                    `json:"type"`
	IsMeta           bool                      `json:"isMeta"`
	IsCompactSummary bool                      `json:"isCompactSummary"`
	TurnOrigin       string                    `json:"turnOrigin"`
	PromptSource     string                    `json:"promptSource"`
	Timestamp        string                    `json:"timestamp"`
	ToolUseResult    json.RawMessage           `json:"toolUseResult"`
	Attachment       *operatorPromptAttachment `json:"attachment"`
	Message          struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// operatorPromptDedupWindow is how far apart a queued_command attachment and a
// user row carrying the same text may be and still be one message. Measured on
// the 2026-12-30 sample: the same message appeared as an attachment and a user
// row 9 s, 70 s, 76 s and 86 s apart, while two separate "approve" messages sat
// 45 minutes apart.
const operatorPromptDedupWindow = 5 * time.Minute

// countOperatorPromptsInSessionLog counts the operator-typed prompts in one
// session JSONL log: the user prompts the predicate accepts plus the human
// queued_command attachments, counting a queued message recorded both as an
// attachment and as a nearby user row once. A missing, unreadable, or malformed
// log contributes 0 and never fails; the log is streamed line by line so a very
// large session never loads fully into memory.
func countOperatorPromptsInSessionLog(ctx context.Context, path string) int {
	f, err := os.Open(
		path,
	) //#nosec G304 -- session ids are validated by isSafeSessionID; read-only best-effort
	if err != nil {
		return 0
	}
	defer f.Close()

	count := 0
	pendingQueued := make(map[string][]time.Time)
	countedUser := make(map[string][]time.Time)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return count
		default:
		}
		var entry operatorPromptEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		switch entry.Type {
		case "user":
			if !isOperatorPrompt(entry) {
				continue
			}
			text, _ := operatorPromptText(entry.Message.Content)
			text = strings.TrimSpace(text)
			ts := parseOperatorPromptTimestamp(entry.Timestamp)
			if consumeQueuedPrompt(pendingQueued, text, ts) {
				continue
			}
			count++
			countedUser[text] = append(countedUser[text], ts)
		case "attachment":
			if !isOperatorPromptAttachment(entry) {
				continue
			}
			text := operatorPromptAttachmentText(entry.Attachment)
			ts := parseOperatorPromptTimestamp(entry.Timestamp)
			if hasNearbyUserPrompt(countedUser, text, ts) {
				continue
			}
			count++
			pendingQueued[text] = append(pendingQueued[text], ts)
		}
	}
	return count
}

// isOperatorPromptAttachment reports whether an attachment row is a prompt the
// operator typed while the session was working: a queued_command attachment with
// origin kind "human" and humanTurn true, applying the same noise and command
// rules as a user prompt.
func isOperatorPromptAttachment(entry operatorPromptEntry) bool {
	attachment := entry.Attachment
	if attachment == nil || attachment.Type != "queued_command" {
		return false
	}
	if attachment.Origin.Kind != "human" || !attachment.HumanTurn {
		return false
	}
	text, hasToolResult := operatorPromptText(attachment.Prompt)
	if hasToolResult {
		return false
	}
	if hasOperatorPromptNoisePrefix(text, operatorPromptAlwaysNoisePrefixes) {
		return false
	}
	if isOperatorPromptRoundCommand(text) {
		return false
	}
	if isOperatorPromptExcludedCommand(text) {
		return false
	}
	return true
}

// operatorPromptAttachmentText returns the trimmed text of a queued_command
// attachment's prompt.
func operatorPromptAttachmentText(attachment *operatorPromptAttachment) string {
	if attachment == nil {
		return ""
	}
	text, _ := operatorPromptText(attachment.Prompt)
	return strings.TrimSpace(text)
}

// parseOperatorPromptTimestamp parses a row timestamp; an absent or malformed
// timestamp returns the zero time.
func parseOperatorPromptTimestamp(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	ts, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}
	}
	return ts
}

// withinOperatorPromptDedupWindow reports whether two row timestamps are close
// enough to be the same message. Two zero timestamps match (text-only fallback);
// one zero and one set do not.
func withinOperatorPromptDedupWindow(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return a.IsZero() && b.IsZero()
	}
	diff := a.Sub(b)
	if diff < 0 {
		diff = -diff
	}
	return diff <= operatorPromptDedupWindow
}

// consumeQueuedPrompt removes and reports whether a counted queued_command
// attachment with the same text sits within the dedup window of ts.
func consumeQueuedPrompt(pending map[string][]time.Time, text string, ts time.Time) bool {
	for i, queuedTS := range pending[text] {
		if !withinOperatorPromptDedupWindow(queuedTS, ts) {
			continue
		}
		pending[text] = append(pending[text][:i], pending[text][i+1:]...)
		return true
	}
	return false
}

// hasNearbyUserPrompt reports whether a counted user prompt with the same text
// sits within the dedup window of ts.
func hasNearbyUserPrompt(counted map[string][]time.Time, text string, ts time.Time) bool {
	for _, userTS := range counted[text] {
		if withinOperatorPromptDedupWindow(userTS, ts) {
			return true
		}
	}
	return false
}

// isOperatorPrompt reports whether one type:"user" entry is a prompt the
// operator typed, applying the measured predicate.
func isOperatorPrompt(entry operatorPromptEntry) bool {
	if len(entry.ToolUseResult) > 0 {
		return false
	}
	text, hasToolResult := operatorPromptText(entry.Message.Content)
	if hasToolResult {
		return false
	}
	if entry.IsMeta {
		return false
	}
	if entry.IsCompactSummary {
		return false
	}
	if entry.TurnOrigin != "" && entry.TurnOrigin != "human" {
		return false
	}
	if entry.PromptSource != "" {
		if _, ok := operatorPromptSources[entry.PromptSource]; !ok {
			return false
		}
	}
	if hasOperatorPromptNoisePrefix(text, operatorPromptAlwaysNoisePrefixes) {
		return false
	}
	if isOperatorPromptRoundCommand(text) {
		return false
	}
	if isOperatorPromptExcludedCommand(text) {
		return false
	}
	legacy := entry.TurnOrigin == "" && entry.PromptSource == ""
	if legacy && hasOperatorPromptNoisePrefix(text, operatorPromptNoisePrefixes) {
		return false
	}
	return true
}

// operatorPromptText returns the entry's text and whether its content carries a
// tool_result block. Content may be a plain string or an array of blocks; only
// text blocks contribute to the returned text.
func operatorPromptText(content json.RawMessage) (string, bool) {
	if len(content) == 0 {
		return "", false
	}
	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		return text, false
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(content, &blocks); err != nil {
		return "", false
	}
	var builder strings.Builder
	for _, block := range blocks {
		if block.Type == "tool_result" {
			return "", true
		}
		if block.Type == "text" {
			builder.WriteString(block.Text)
		}
	}
	return builder.String(), false
}

// hasOperatorPromptNoisePrefix reports whether text starts with one of the given
// non-operator prefixes, after trimming surrounding whitespace.
func hasOperatorPromptNoisePrefix(text string, prefixes []string) bool {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range prefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

// metricsSessionIDs extracts the session ids from metrics_sessions entries.
func metricsSessionIDs(sessions []domain.MetricsSession) []string {
	ids := make([]string, 0, len(sessions))
	for _, s := range sessions {
		ids = append(ids, s.SessionID)
	}
	return ids
}

// earliestStartedAt returns the minimum StartedAt across the sessions. Callers
// guarantee a non-empty slice; an empty slice returns the zero value rather than
// panicking.
func earliestStartedAt(sessions []domain.MetricsSession) libtime.DateOrDateTime {
	if len(sessions) == 0 {
		return libtime.DateOrDateTime{}
	}
	earliest := sessions[0].StartedAt
	for _, s := range sessions[1:] {
		if s.StartedAt.Before(earliest) {
			earliest = s.StartedAt
		}
	}
	return earliest
}
