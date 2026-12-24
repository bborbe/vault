// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

// CountMismatch reports one figure written in a page's Status Summary that
// disagrees with the figure derived from disk. For SC and DoD, Written and
// Derived are ratios rendered as "<numerator>/<denominator>" so a numerator and
// denominator are reported together. For the child figures they are plain
// integers rendered as decimal strings.
type CountMismatch struct {
	Line    string `json:"line"`
	Written string `json:"written"`
	Derived string `json:"derived"`
	Field   string `json:"field"`
}

// CountsResult holds the read-only figures derived for a goal or topic page.
// Every figure is computed from the task files and the page itself; none is
// read from the page's prose. Mismatches carries the Status Summary figures
// that disagree with disk, and is empty when every recognized figure agrees.
// Skipped names the task files that could not be read or parsed, so a figure
// derived from an incomplete task set is never presented as complete.
type CountsResult struct {
	Name           string          `json:"name"`
	FilePath       string          `json:"file_path"`
	ChildTotal     int             `json:"child_total"`
	ChildCompleted int             `json:"child_completed"`
	ChildAborted   int             `json:"child_aborted"`
	ChildOpen      int             `json:"child_open"`
	SCTicked       int             `json:"sc_ticked"`
	SCTotal        int             `json:"sc_total"`
	DoDTicked      int             `json:"dod_ticked"`
	DoDTotal       int             `json:"dod_total"`
	Mismatches     []CountMismatch `json:"mismatches"`
	Skipped        []string        `json:"skipped"`
}

// CountsOperation derives the counts for a single named goal or topic page.
// It is read-only: it never writes, creates or modifies a file.
//
//counterfeiter:generate -o ../../mocks/counts-operation.go --fake-name CountsOperation . CountsOperation
type CountsOperation interface {
	Execute(ctx context.Context, vaultPath, name string) (CountsResult, error)
}

// NewGoalCountsOperation creates a CountsOperation for goal pages.
func NewGoalCountsOperation(
	goalStorage storage.GoalStorage,
	taskStorage storage.TaskStorage,
) CountsOperation {
	return &goalCountsOperation{goalStorage: goalStorage, taskStorage: taskStorage}
}

type goalCountsOperation struct {
	goalStorage storage.GoalStorage
	taskStorage storage.TaskStorage
}

// Execute derives the child and section counts for the named goal.
func (o *goalCountsOperation) Execute(
	ctx context.Context,
	vaultPath, name string,
) (CountsResult, error) {
	goal, err := o.goalStorage.FindGoalByName(ctx, vaultPath, name)
	if err != nil {
		return CountsResult{}, errors.Wrap(ctx, err, "find goal")
	}
	tasks, skipped, err := o.taskStorage.ListTasksTolerant(ctx, vaultPath)
	if err != nil {
		return CountsResult{}, errors.Wrap(ctx, err, "list tasks")
	}

	target := normaliseGoalLink(name)
	children := make([]*domain.Task, 0, len(tasks))
	for _, task := range tasks {
		if taskLinkedToGoal(task, target) {
			children = append(children, task)
		}
	}

	result := buildCountsResult(
		goal.Name,
		goal.FilePath,
		string(goal.Content),
		closureKindGoal,
		children,
	)
	if len(skipped) != 0 {
		result.Skipped = skipped
	}
	return result, nil
}

// NewTopicCountsOperation creates a CountsOperation for topic pages.
func NewTopicCountsOperation(
	topicStorage storage.TopicStorage,
	taskStorage storage.TaskStorage,
) CountsOperation {
	return &topicCountsOperation{topicStorage: topicStorage, taskStorage: taskStorage}
}

type topicCountsOperation struct {
	topicStorage storage.TopicStorage
	taskStorage  storage.TaskStorage
}

// Execute derives the child and section counts for the named topic.
func (o *topicCountsOperation) Execute(
	ctx context.Context,
	vaultPath, name string,
) (CountsResult, error) {
	topic, err := o.topicStorage.FindTopicByName(ctx, vaultPath, name)
	if err != nil {
		return CountsResult{}, errors.Wrap(ctx, err, "find topic")
	}
	tasks, skipped, err := o.taskStorage.ListTasksTolerant(ctx, vaultPath)
	if err != nil {
		return CountsResult{}, errors.Wrap(ctx, err, "list tasks")
	}

	target := normaliseGoalLink(name)
	children := make([]*domain.Task, 0, len(tasks))
	for _, task := range tasks {
		if taskLinkedToTopic(task, target) {
			children = append(children, task)
		}
	}

	result := buildCountsResult(
		topic.Name,
		topic.FilePath,
		string(topic.Content),
		closureKindTopic,
		children,
	)
	if len(skipped) != 0 {
		result.Skipped = skipped
	}
	return result, nil
}

// taskLinkedToTopic reports whether any of a task's goal/topic relations names
// the topic. The vault stores these values as wikilinks, so each value is
// normalised before comparison.
func taskLinkedToTopic(task *domain.Task, topicName string) bool {
	for _, value := range task.Goals() {
		if normaliseGoalLink(value) == topicName {
			return true
		}
	}
	for _, value := range task.GetStringSlice("topics") {
		if normaliseGoalLink(value) == topicName {
			return true
		}
	}
	return normaliseGoalLink(task.GetString("topic")) == topicName
}

// buildCountsResult assembles the derived figures and the Status Summary
// mismatches for one page.
func buildCountsResult(
	name, filePath, content string,
	kind closureKind,
	children []*domain.Task,
) CountsResult {
	result := CountsResult{Name: name, FilePath: filePath, Skipped: []string{}}
	result.ChildTotal, result.ChildCompleted, result.ChildAborted, result.ChildOpen =
		childStatusCounts(children)

	body := countsPageBody(content)
	result.SCTicked, result.SCTotal = sectionCounts(body, "# Success Criteria")
	result.DoDTicked, result.DoDTotal = closureSectionCounts(body, kind)
	result.Mismatches = statusSummaryMismatches(
		body,
		result.SCTicked,
		result.SCTotal,
		result.DoDTicked,
		result.DoDTotal,
		result.ChildTotal,
		result.ChildCompleted,
		result.ChildAborted,
		result.ChildOpen,
	)
	return result
}

// childStatusCounts buckets child tasks by status. completed and aborted are
// their own buckets; every other status — including an empty one — is open.
func childStatusCounts(children []*domain.Task) (total, completed, aborted, open int) {
	for _, task := range children {
		total++
		switch string(task.Status()) {
		case string(domain.TaskStatusCompleted):
			completed++
		case string(domain.TaskStatusAborted):
			aborted++
		default:
			open++
		}
	}
	return total, completed, aborted, open
}

// countsPageBody returns the markdown body after the frontmatter block.
func countsPageBody(content string) string {
	doc := normaliseDocument(content)
	body, ok := frontmatterBody(doc)
	if !ok {
		return doc
	}
	return body
}

// sectionCounts returns the ticked count and total checkbox count of a
// level-1 section. A missing section yields 0, 0.
func sectionCounts(body, heading string) (ticked, total int) {
	lines, found := findSection(body, heading)
	if !found {
		return 0, 0
	}
	open, total := sectionCheckboxItems(lines)
	return total - len(open), total
}

// closureSectionCounts counts the closure section a page carries: Definition
// of Done on a goal, Completion Gate on a topic. When the kind's own heading is
// absent it falls back to the other, and leaves both figures at 0 when neither
// exists.
func closureSectionCounts(body string, kind closureKind) (ticked, total int) {
	primary, secondary := "# Definition of Done", "# Completion Gate"
	if kind == closureKindTopic {
		primary, secondary = secondary, primary
	}
	if ticked, total := sectionCounts(body, primary); total > 0 {
		return ticked, total
	}
	return sectionCounts(body, secondary)
}

var (
	// countsRatioRegex matches a "<n>/<m>" ratio. Capture 1 is the numerator and
	// capture 2 the denominator.
	countsRatioRegex = regexp.MustCompile(`(\d+)\s*/\s*(\d+)`)

	// countsSegmentSplitRegex splits a Status Summary line at the separators the
	// vault uses between figures: middle dot, comma, semicolon or a period.
	countsSegmentSplitRegex = regexp.MustCompile(`[·,;.]`)

	// countsSCLabelRegex matches the Success Criteria label in either form.
	countsSCLabelRegex = regexp.MustCompile(`(?i)\b(sc|success criteria)\b`)

	// countsDoDLabelRegex matches the closure label in either form.
	countsDoDLabelRegex = regexp.MustCompile(`(?i)\b(dod|definition of done)\b`)

	// countsChildPopulationRegex matches a phrase that names the child task
	// population. A line carrying none of these is never scanned for a child
	// figure, because the figure on it belongs to a different population.
	countsChildPopulationRegex = regexp.MustCompile(`(?i)\b(task rows|member tasks|member rows)\b`)

	// countsChildTotalRegex matches a child total, either as "<n> task rows"
	// (and the member variants) or as "<n>/<m> task rows" where the denominator
	// is the total.
	countsChildTotalRegex = regexp.MustCompile(
		`(?i)(?:(\d+)\s*/\s*(\d+)|(\d+))\s+(?:task rows|member tasks|member rows)\b`,
	)

	// countsChildCompletedRegex matches "<n> completed".
	countsChildCompletedRegex = regexp.MustCompile(`(\d+)\s+completed\b`)

	// countsChildAbortedRegex matches "<n> aborted".
	countsChildAbortedRegex = regexp.MustCompile(`(\d+)\s+aborted\b`)

	// countsChildOpenRegex matches "<n> open".
	countsChildOpenRegex = regexp.MustCompile(`(\d+)\s+open\b`)

	// countsOfPrefixRegex matches a number that follows "of", as in
	// "9 of 10 completed" — a fraction with a different denominator.
	countsOfPrefixRegex = regexp.MustCompile(`(?i)\bof\s*$`)

	// countsBoxesOpenRegex matches "<n>/<m> boxes, <n> open", a checkbox tally
	// that is not the child population.
	countsBoxesOpenRegex = regexp.MustCompile(`(?i)\d+\s*/\s*\d+\s+boxes\s*,\s*\d+\s+open`)

	// countsDoneOpenRegex matches "<n> done / <n> open", a done/open pair.
	countsDoneOpenRegex = regexp.MustCompile(`(?i)\d+\s+done\s*/\s*\d+\s+open`)

	// countsHistoricalRegex matches a marker that an earlier reading is being
	// recorded. Status Summaries are append-only logs, so such a line is never
	// compared.
	countsHistoricalRegex = regexp.MustCompile(
		`(?i)\b(historical|superseded|provenance|snapshot)\b|` +
			`\bas of\s+\S*\d|\brefreshed\s+\S*\d`,
	)

	// countsNextWordRegex extracts the word that follows a figure.
	countsNextWordRegex = regexp.MustCompile(`^\s*([A-Za-z]+)`)
)

// childFields names the child-task figures compared in a Status Summary.
var childFields = map[string]bool{
	"child_total":     true,
	"child_completed": true,
	"child_aborted":   true,
	"child_open":      true,
}

// statusSummaryMismatches parses the figures written in the Status Summary
// section and returns one entry per figure that disagrees with disk. A figure
// the parser does not recognize is never reported.
func statusSummaryMismatches(
	body string,
	scTicked, scTotal, dodTicked, dodTotal int,
	childTotal, childCompleted, childAborted, childOpen int,
) []CountMismatch {
	lines, found := findSection(body, "# Status Summary")
	if !found {
		return nil
	}
	var mismatches []CountMismatch
	seenChild := map[string]bool{}
	for _, line := range lines {
		for _, mismatch := range lineMismatches(
			line,
			scTicked,
			scTotal,
			dodTicked,
			dodTotal,
			childTotal,
			childCompleted,
			childAborted,
			childOpen,
		) {
			if childFields[mismatch.Field] {
				if seenChild[mismatch.Field] {
					continue
				}
				seenChild[mismatch.Field] = true
			}
			mismatches = append(mismatches, mismatch)
		}
	}
	return mismatches
}

// lineMismatches compares every recognized figure on one line against disk.
func lineMismatches(
	line string,
	scTicked, scTotal, dodTicked, dodTotal int,
	childTotal, childCompleted, childAborted, childOpen int,
) []CountMismatch {
	mismatches := ratioMismatches(line, scTicked, scTotal, dodTicked, dodTotal)
	return append(
		mismatches,
		childLineMismatches(line, childTotal, childCompleted, childAborted, childOpen)...,
	)
}

// ratioMismatches compares the SC and DoD ratios written on one line.
func ratioMismatches(
	line string,
	scTicked, scTotal, dodTicked, dodTotal int,
) []CountMismatch {
	var mismatches []CountMismatch
	for _, segment := range countsSegmentSplitRegex.Split(line, -1) {
		matches := countsRatioRegex.FindStringSubmatch(segment)
		if matches == nil {
			continue
		}
		field := segmentLabel(segment)
		if field == "" {
			continue
		}
		written := matches[1] + "/" + matches[2]
		derived := fmt.Sprintf("%d/%d", scTicked, scTotal)
		if field == "DoD" {
			derived = fmt.Sprintf("%d/%d", dodTicked, dodTotal)
		}
		if written == derived {
			continue
		}
		mismatches = append(mismatches, CountMismatch{
			Line:    strings.TrimSpace(line),
			Written: written,
			Derived: derived,
			Field:   field,
		})
	}
	return mismatches
}

// childLineMismatches compares the child-task figures written on one line
// against disk. It only scans a line that names the child population, never
// compares a figure from a different population, and skips a historical line.
func childLineMismatches(
	line string,
	childTotal, childCompleted, childAborted, childOpen int,
) []CountMismatch {
	text := strings.NewReplacer("`", "", "*", "").Replace(line)
	if !countsChildPopulationRegex.MatchString(text) {
		return nil
	}
	if countsHistoricalRegex.MatchString(text) {
		return nil
	}
	trimmed := strings.TrimSpace(line)
	var mismatches []CountMismatch
	if value, ok := childTotalValue(text); ok {
		mismatches = appendChildMismatch(mismatches, trimmed, "child_total", value, childTotal)
	}
	if value, ok := childCompletedValue(text); ok {
		mismatches = appendChildMismatch(
			mismatches,
			trimmed,
			"child_completed",
			value,
			childCompleted,
		)
	}
	if value, ok := childAbortedValue(text); ok {
		mismatches = appendChildMismatch(mismatches, trimmed, "child_aborted", value, childAborted)
	}
	if value, ok := childOpenValue(text); ok {
		mismatches = appendChildMismatch(mismatches, trimmed, "child_open", value, childOpen)
	}
	return mismatches
}

// appendChildMismatch records a child figure disagreement, if there is one.
func appendChildMismatch(
	mismatches []CountMismatch,
	line, field string,
	written, derived int,
) []CountMismatch {
	if written == derived {
		return mismatches
	}
	return append(mismatches, CountMismatch{
		Line:    line,
		Written: strconv.Itoa(written),
		Derived: strconv.Itoa(derived),
		Field:   field,
	})
}

// childTotalValue returns the child total written on a line.
func childTotalValue(text string) (int, bool) {
	matches := countsChildTotalRegex.FindStringSubmatch(text)
	if matches == nil {
		return 0, false
	}
	raw := matches[2]
	if raw == "" {
		raw = matches[3]
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return value, true
}

// childCompletedValue returns the completed figure written on a line, skipping
// the shapes that count a different population.
func childCompletedValue(text string) (int, bool) {
	return firstChildFigure(
		text,
		countsChildCompletedRegex,
		func(before, after string) bool {
			if countsOfPrefixRegex.MatchString(before) {
				return true
			}
			if strings.HasPrefix(strings.TrimLeft(after, " "), "/aborted") {
				return true
			}
			return nextWord(after) == "goals"
		},
	)
}

// childAbortedValue returns the aborted figure written on a line, skipping the
// shapes that count a different population.
func childAbortedValue(text string) (int, bool) {
	return firstChildFigure(
		text,
		countsChildAbortedRegex,
		func(_, after string) bool {
			switch nextWord(after) {
			case "as", "rows", "row", "task", "vehicle", "vehicles":
				return true
			}
			return false
		},
	)
}

// childOpenValue returns the open figure written on a line, skipping the shapes
// that count a different population.
func childOpenValue(text string) (int, bool) {
	if countsBoxesOpenRegex.MatchString(text) || countsDoneOpenRegex.MatchString(text) {
		return 0, false
	}
	return firstChildFigure(
		text,
		countsChildOpenRegex,
		func(_, after string) bool {
			switch nextWord(after) {
			case "box", "boxes", "linked", "rows", "row":
				return true
			}
			return false
		},
	)
}

// firstChildFigure returns the first figure of a line whose surrounding text is
// not excluded.
func firstChildFigure(
	text string,
	pattern *regexp.Regexp,
	excluded func(before, after string) bool,
) (int, bool) {
	for _, location := range pattern.FindAllStringSubmatchIndex(text, -1) {
		before := text[:location[0]]
		after := text[location[1]:]
		if excluded(before, after) {
			continue
		}
		value, err := strconv.Atoi(text[location[2]:location[3]])
		if err != nil {
			continue
		}
		return value, true
	}
	return 0, false
}

// nextWord returns the lower-cased word that follows a figure, or "" when the
// next character is not a letter.
func nextWord(after string) string {
	matches := countsNextWordRegex.FindStringSubmatch(after)
	if matches == nil {
		return ""
	}
	return strings.ToLower(matches[1])
}

// segmentLabel returns "SC", "DoD" or "" for a Status Summary segment. Bold
// markers are ignored. DoD is checked first so a segment naming both labels
// resolves deterministically.
func segmentLabel(segment string) string {
	text := strings.ReplaceAll(segment, "*", "")
	if countsDoDLabelRegex.MatchString(text) {
		return "DoD"
	}
	if countsSCLabelRegex.MatchString(text) {
		return "SC"
	}
	return ""
}
