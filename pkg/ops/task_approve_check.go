// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
)

// duplicateSearchWindow is how long a finished task still counts as a
// duplicate hit: a task finished within the last 30 days refuses the approval.
const duplicateSearchWindow = 30 * 24 * time.Hour

const (
	// checkRecordEmDash is the U+2014 em dash separating record fields.
	checkRecordEmDash = "—"
	// checkRecordEmSep is the preferred field separator: space, em dash, space.
	checkRecordEmSep = " " + checkRecordEmDash + " "
	// checkRecordHySep is the accepted alternative field separator.
	checkRecordHySep = " - "
)

var (
	// checkRecordDateRegex matches the ISO date leading a # Check record.
	checkRecordDateRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	// checkSourceRegex matches a file path and line number evidence token.
	checkSourceRegex = regexp.MustCompile(`^\S+:\d+$`)
	// checkWikilinkRegex matches one [[Name]] wikilink hit.
	checkWikilinkRegex = regexp.MustCompile(`\[\[([^\[\]]+)\]\]`)
)

// callerIsClaudeSession reports whether the current process runs inside a
// Claude Code session. Detection is by environment only — the approver name is
// not evidence of the caller.
func callerIsClaudeSession() bool {
	return os.Getenv("CLAUDE_CODE_SESSION_ID") != "" || os.Getenv("CLAUDECODE") != ""
}

// checkRecord is one parsed bullet from a task page's # Check section.
type checkRecord struct {
	kind string
	body string
}

// parseCheckRecord parses a single line into its record kind and body. Lines
// that are not dated bullets of a known kind are not records.
func parseCheckRecord(line string) (checkRecord, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "- ") {
		return checkRecord{}, false
	}
	date, rest, ok := cutCheckToken(trimmed[2:])
	if !ok || !checkRecordDateRegex.MatchString(date) {
		return checkRecord{}, false
	}
	rest, ok = cutCheckRecordSeparator(rest)
	if !ok {
		return checkRecord{}, false
	}
	for _, kind := range []string{"premise", "duplicate search"} {
		prefix := kind + ": "
		if strings.HasPrefix(rest, prefix) {
			return checkRecord{
				kind: kind,
				body: strings.TrimSpace(rest[len(prefix):]),
			}, true
		}
	}
	return checkRecord{}, false
}

// cutCheckToken splits s at the first space into token and remainder.
func cutCheckToken(s string) (string, string, bool) {
	index := strings.IndexByte(s, ' ')
	if index < 0 {
		return "", "", false
	}
	return s[:index], strings.TrimLeft(s[index+1:], " \t"), true
}

// cutCheckRecordSeparator strips a leading "— " or "- " separator from s.
func cutCheckRecordSeparator(s string) (string, bool) {
	if strings.HasPrefix(s, checkRecordEmDash+" ") {
		return strings.TrimSpace(s[len(checkRecordEmDash)+1:]), true
	}
	if strings.HasPrefix(s, "- ") {
		return strings.TrimSpace(s[2:]), true
	}
	return "", false
}

// cutCheckFieldSeparator splits s at its first " — " or " - " separator.
func cutCheckFieldSeparator(s string) (string, string, bool) {
	if index := strings.Index(s, checkRecordEmSep); index >= 0 {
		return strings.TrimSpace(s[:index]),
			strings.TrimSpace(s[index+len(checkRecordEmSep):]),
			true
	}
	if index := strings.Index(s, checkRecordHySep); index >= 0 {
		return strings.TrimSpace(s[:index]),
			strings.TrimSpace(s[index+len(checkRecordHySep):]),
			true
	}
	return "", "", false
}

// cutCheckBackticked reads a backticked span from the start of s.
func cutCheckBackticked(s string) (string, string, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "`") {
		return "", "", false
	}
	s = s[1:]
	end := strings.IndexByte(s, '`')
	if end < 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:end]), s[end+1:], true
}

// parsePremiseRecord reports whether a premise record carries valid evidence:
// either a command and its output, or a source path and line.
func parsePremiseRecord(body string) bool {
	claim, rest, ok := cutCheckFieldSeparator(body)
	if !ok || claim == "" {
		return false
	}
	switch {
	case strings.HasPrefix(rest, "command: "):
		return validCommandEvidence(rest[len("command: "):])
	case strings.HasPrefix(rest, "source: "):
		return validSourceEvidence(rest[len("source: "):])
	default:
		return false
	}
}

// validCommandEvidence reports whether s holds a non-empty backticked command
// followed by a non-empty output.
func validCommandEvidence(s string) bool {
	command, rest, ok := cutCheckBackticked(s)
	if !ok || command == "" {
		return false
	}
	rest, ok = cutCheckRecordSeparator(strings.TrimSpace(rest))
	if !ok || !strings.HasPrefix(rest, "output:") {
		return false
	}
	return strings.TrimSpace(strings.TrimPrefix(rest, "output:")) != ""
}

// validSourceEvidence reports whether s holds a backticked path:line token.
func validSourceEvidence(s string) bool {
	token, _, ok := cutCheckBackticked(s)
	return ok && token != "" && checkSourceRegex.MatchString(token)
}

// duplicateSearchRecord is a parsed duplicate-search record.
type duplicateSearchRecord struct {
	hits  []string
	none  bool
	valid bool
}

// parseDuplicateSearchRecord parses the body of a duplicate-search record.
func parseDuplicateSearchRecord(body string) duplicateSearchRecord {
	query, rest, ok := cutCheckFieldSeparator(body)
	if !ok || query == "" {
		return duplicateSearchRecord{}
	}
	if !strings.HasPrefix(rest, "hits:") {
		return duplicateSearchRecord{}
	}
	value := strings.TrimSpace(strings.TrimPrefix(rest, "hits:"))
	if strings.EqualFold(value, "none") {
		return duplicateSearchRecord{none: true, valid: true}
	}
	hits, ok := parseWikilinkHits(value)
	if !ok {
		return duplicateSearchRecord{}
	}
	return duplicateSearchRecord{hits: hits, valid: true}
}

// parseWikilinkHits parses a comma-separated list of [[Name]] wikilinks. Any
// other content makes the value malformed.
func parseWikilinkHits(value string) ([]string, bool) {
	matches := checkWikilinkRegex.FindAllStringSubmatch(value, -1)
	if len(matches) == 0 {
		return nil, false
	}
	hits := make([]string, 0, len(matches))
	for _, match := range matches {
		name := strings.TrimSpace(match[1])
		if name == "" {
			return nil, false
		}
		hits = append(hits, name)
	}
	stripped := checkWikilinkRegex.ReplaceAllString(value, "")
	stripped = strings.TrimSpace(strings.Trim(strings.TrimSpace(stripped), ","))
	if stripped != "" {
		return nil, false
	}
	return hits, true
}

// checkApprovalCheckSection enforces the # Check section on a task page being
// approved from inside a Claude Code session: a dated premise record with
// evidence and a dated duplicate-search record with no open or recently
// finished hit.
func (o *taskApproveOperation) checkApprovalCheckSection(
	ctx context.Context,
	vaultPath string,
	taskName string,
	task *domain.Task,
	now time.Time,
) error {
	doc := normaliseDocument(string(task.Content))
	var lines []string
	if body, ok := frontmatterBody(doc); ok {
		lines, _ = findSection(body, "# Check")
	}
	var premiseBody, duplicateBody string
	var hasPremise, hasDuplicate bool
	for _, line := range lines {
		record, ok := parseCheckRecord(line)
		if !ok {
			continue
		}
		switch record.kind {
		case "premise":
			if !hasPremise {
				premiseBody, hasPremise = record.body, true
			}
		case "duplicate search":
			if !hasDuplicate {
				duplicateBody, hasDuplicate = record.body, true
			}
		}
	}

	if !hasPremise {
		return errors.Errorf(
			ctx,
			"refusing to approve %q: the page has no premise record — add a dated bullet to its # Check section: - YYYY-MM-DD — premise: <claim> — command: `<command>` — output: <output> (or source: `<path>:<line>`)",
			taskName,
		)
	}
	if !parsePremiseRecord(premiseBody) {
		return errors.Errorf(
			ctx,
			"refusing to approve %q: the premise record carries no evidence — add the command and its output, or a source path and line (source: `<path>:<line>`)",
			taskName,
		)
	}
	if !hasDuplicate {
		return errors.Errorf(
			ctx,
			"refusing to approve %q: the page has no duplicate-search record — add a dated bullet to its # Check section: - YYYY-MM-DD — duplicate search: <query> — hits: none",
			taskName,
		)
	}
	search := parseDuplicateSearchRecord(duplicateBody)
	if !search.valid {
		return errors.Errorf(
			ctx,
			"refusing to approve %q: the duplicate-search record's hits are neither none nor [[...]] wikilinks",
			taskName,
		)
	}
	if search.none {
		return nil
	}
	return o.checkDuplicateHits(ctx, vaultPath, taskName, search.hits, now)
}

// checkDuplicateHits refuses an approval whose duplicate-search hits name an
// open task or a task finished within the last 30 days.
func (o *taskApproveOperation) checkDuplicateHits(
	ctx context.Context,
	vaultPath string,
	taskName string,
	hits []string,
	now time.Time,
) error {
	tasks, err := o.taskStorage.ListTasks(ctx, vaultPath)
	if err != nil {
		return errors.Wrap(ctx, err, "list tasks")
	}
	byName := make(map[string]*domain.Task, len(tasks))
	for _, task := range tasks {
		if task == nil {
			continue
		}
		byName[task.Name] = task
	}
	for _, hit := range hits {
		if hit == taskName {
			continue
		}
		other, ok := byName[hit]
		if !ok || other == nil {
			continue
		}
		status := other.Status()
		if status != domain.TaskStatusCompleted && status != domain.TaskStatusAborted {
			return errors.Errorf(
				ctx,
				"refusing to approve %q: the duplicate search hits open task [[%s]] — the same work already exists",
				taskName,
				hit,
			)
		}
		completed := other.CompletedDate()
		if completed == nil || now.Sub(completed.Time()) > duplicateSearchWindow {
			continue
		}
		return errors.Errorf(
			ctx,
			"refusing to approve %q: the duplicate search hits [[%s]], finished %s — the same work already exists",
			taskName,
			hit,
			completed.String(),
		)
	}
	return nil
}
