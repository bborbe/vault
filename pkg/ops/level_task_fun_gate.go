// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/pkg/domain"
)

// funGateDoD5Prefix is the label the measured-fun gate checkbox must start with.
// It is a named constant so the detector and its tests cannot drift.
const funGateDoD5Prefix = "DoD5"

// funGatePhrase is the phrase the measured-fun gate checkbox must contain. Both
// the prefix and the phrase are required: the label alone could be a renamed box,
// the phrase alone could be prose.
const funGatePhrase = "Measured-fun gate"

// levelShippingMarker reports whether a frontmatter value marks a level-shipping
// page. It accepts a bare YAML boolean true and the quoted string "true" so a page
// the QUOTED_BOOLEAN fixer has not reached yet is still checked. Any other value —
// absent, false, a number — is not level shipping.
func levelShippingMarker(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}

// funGateLinePresent reports whether any checkbox line in a Definition of Done
// section is the measured-fun gate line: a checkbox whose text starts with DoD5
// and contains the measured-fun phrase.
func funGateLinePresent(lines []string) bool {
	for _, line := range lines {
		matches := closureCheckboxRegex.FindStringSubmatch(line)
		if matches == nil {
			continue
		}
		text := strings.TrimSpace(matches[2])
		if strings.HasPrefix(text, funGateDoD5Prefix) && strings.Contains(text, funGatePhrase) {
			return true
		}
	}
	return false
}

// levelFunGateRule names one page type's measured-fun gate rule: which page type
// it applies to, the issue it reports, and the wording of its finding.
type levelFunGateRule struct {
	pageType  string
	issueType IssueType
	subject   string
	closeVerb string
}

var levelTaskFunGateRule = levelFunGateRule{
	pageType:  string(PageTypeTask),
	issueType: IssueTypeLevelTaskMissingFunGate,
	subject:   "level_shipping task",
	closeVerb: "ship",
}

var levelGoalFunGateRule = levelFunGateRule{
	pageType:  string(PageTypeGoal),
	issueType: IssueTypeLevelGoalMissingFunGate,
	subject:   "level_shipping goal",
	closeVerb: "close",
}

// levelFunGateRuleFor returns the rule that applies to the page type.
func levelFunGateRuleFor(pageType string) (levelFunGateRule, bool) {
	switch pageType {
	case string(PageTypeTask):
		return levelTaskFunGateRule, true
	case string(PageTypeGoal):
		return levelGoalFunGateRule, true
	default:
		return levelFunGateRule{}, false
	}
}

// levelFunGateIssues reports a level-shipping page whose # Definition of Done
// lacks the DoD5 measured-fun gate line. Task and goal share one rule body; the
// page type selects the rule and its wording.
//
// The population is a marker (`level_shipping: true`) and not `category: gaming`:
// the personal vault carries many gaming pages that never ship a playable level
// (racing, sudoku, art, tooling, meta-goals), so a category-keyed rule would flag
// work the gate does not apply to. The marker is opt-in and shared by both page
// types — the same key names the measured-fun population on either page. Terminal
// rows (completed, aborted) are out of the population because a finished level is
// history and reporting it is noise; the rule fires while the page is still open,
// before it closes on the rating rubric plus green CI alone. The rule is a static
// scan, so it fires on any lint run rather than only at close time.
//
// The finding is not auto-fixable: the gate line names per-section fun targets a
// writer must pre-register, so an automatic insert would fabricate the evidence
// the line exists to require.
//
// The check fails open on unparseable frontmatter — other rules report the parse
// error — and on an unterminated fence, which is unmeasurable elsewhere too.
func (l *lintOperation) levelFunGateIssues(
	pageType string,
	filePath string,
	frontmatterYAML string,
	content string,
) []LintIssue {
	rule, ok := levelFunGateRuleFor(pageType)
	if !ok {
		return nil
	}

	var raw map[string]any
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &raw); err != nil {
		return nil
	}
	if !levelShippingMarker(raw["level_shipping"]) {
		return nil
	}

	status, statusOK := domain.NormalizeTaskStatus(stringField(raw, "status"))
	if statusOK && (status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted) {
		return nil
	}

	doc := normaliseDocument(content)
	body, ok := frontmatterBody(doc)
	if !ok {
		return nil
	}
	body, fenceOK := stripFencedBlocks(body)
	if !fenceOK {
		return nil
	}

	lines, found := findSection(body, "# Definition of Done")
	if !found {
		return []LintIssue{{
			FilePath:  filePath,
			IssueType: rule.issueType,
			Description: rule.subject + " has no # Definition of Done section, " +
				"so it cannot carry the DoD5 measured-fun gate line",
			Fixable: false,
			Fixed:   false,
		}}
	}

	if funGateLinePresent(lines) {
		return nil
	}

	return []LintIssue{{
		FilePath:  filePath,
		IssueType: rule.issueType,
		Description: rule.subject + " has no DoD5 measured-fun gate line in " +
			"# Definition of Done — a level must not " + rule.closeVerb + " on green checks alone; " +
			"add the gate line before closing the page",
		Fixable: false,
		Fixed:   false,
	}}
}
