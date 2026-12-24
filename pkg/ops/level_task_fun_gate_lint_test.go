// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("LintOperation level task fun gate detector", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-fun-gate-lint-test-*")
		Expect(err).NotTo(HaveOccurred())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	// writeFixture writes content to <vaultPath>/Tasks/<name>.md and returns the path.
	writeFixture := func(name string, content string) string {
		dirPath := filepath.Join(vaultPath, "Tasks")
		Expect(os.MkdirAll(dirPath, 0755)).To(Succeed())
		path := filepath.Join(dirPath, name+".md")
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}

	// taskPage builds a task page carrying only base keys plus the marker and body
	// under test, so the only issues a run can report are the ones under test.
	taskPage := func(status string, marker string, body string) string {
		return "---\n" +
			"status: " + status + "\n" +
			"page_type: task\n" +
			"priority: 1\n" +
			"task_identifier: 33333333-3333-4333-8333-333333333333\n" +
			marker +
			"---\n" + body
	}

	funGateIssues := func(issues []ops.LintIssue) []ops.LintIssue {
		var found []ops.LintIssue
		for _, issue := range issues {
			if issue.IssueType == ops.IssueTypeLevelTaskMissingFunGate {
				found = append(found, issue)
			}
		}
		return found
	}

	quotedBooleanIssues := func(issues []ops.LintIssue) []ops.LintIssue {
		var found []ops.LintIssue
		for _, issue := range issues {
			if issue.IssueType == ops.IssueTypeQuotedBoolean {
				found = append(found, issue)
			}
		}
		return found
	}

	runFile := func(content string) []ops.LintIssue {
		path := writeFixture("Alpha", content)
		issues, err := lintOp.ExecuteFile(ctx, ops.PageTypeTask, path, "Alpha", "test")
		Expect(err).NotTo(HaveOccurred())
		return issues
	}

	const doDWithoutGate = "# Definition of Done\n\n- [ ] Tests pass\n"
	const doDWithGate = "# Definition of Done\n\n" +
		"- [ ] DoD5 — Measured-fun gate (P0–P4), per level: targets pre-registered\n"

	It("accepts a marked task whose Definition of Done carries the gate line", func() {
		issues := runFile(taskPage("in_progress", "level_shipping: true\n", doDWithGate))
		Expect(funGateIssues(issues)).To(BeEmpty())
	})

	It("reports a marked task whose Definition of Done lacks the gate line", func() {
		issues := runFile(taskPage("in_progress", "level_shipping: true\n", doDWithoutGate))
		found := funGateIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Description).To(ContainSubstring("DoD5"))
		Expect(found[0].Description).To(ContainSubstring("green checks alone"))
		Expect(found[0].Fixable).To(BeFalse())
	})

	It("does not report an unmarked task — negative control", func() {
		issues := runFile(taskPage("in_progress", "", doDWithoutGate))
		Expect(funGateIssues(issues)).To(BeEmpty())
	})

	It("does not report a completed marked task — negative control", func() {
		issues := runFile(taskPage("completed", "level_shipping: true\n", doDWithoutGate))
		Expect(funGateIssues(issues)).To(BeEmpty())
	})

	It("does not report an aborted marked task", func() {
		issues := runFile(taskPage("aborted", "level_shipping: true\n", doDWithoutGate))
		Expect(funGateIssues(issues)).To(BeEmpty())
	})

	It("reports a marked task with no Definition of Done section", func() {
		issues := runFile(
			taskPage("in_progress", "level_shipping: true\n", "# Summary\n\nSome text.\n"),
		)
		found := funGateIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Description).To(ContainSubstring("no # Definition of Done section"))
		Expect(found[0].Fixable).To(BeFalse())
	})

	It("reports the fun-gate issue and QUOTED_BOOLEAN for a quoted marker", func() {
		issues := runFile(taskPage("in_progress", "level_shipping: \"true\"\n", doDWithoutGate))
		Expect(funGateIssues(issues)).To(HaveLen(1))
		Expect(quotedBooleanIssues(issues)).To(HaveLen(1))
	})

	It("repairs the quoted marker under --fix and keeps the fun-gate issue", func() {
		path := writeFixture(
			"Alpha",
			taskPage("in_progress", "level_shipping: \"true\"\n", doDWithoutGate),
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, "Tasks", "Goals", true)
		Expect(err).NotTo(HaveOccurred())

		found := funGateIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Fixed).To(BeFalse())

		quoted := quotedBooleanIssues(issues)
		Expect(quoted).To(HaveLen(1))
		Expect(quoted[0].Fixed).To(BeTrue())

		content, err := os.ReadFile(path) //#nosec G304 -- user-controlled test vault path
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(ContainSubstring("level_shipping: true"))
		Expect(string(content)).NotTo(ContainSubstring(`level_shipping: "true"`))
	})

	It("does not report a marker set to false", func() {
		issues := runFile(taskPage("in_progress", "level_shipping: false\n", doDWithoutGate))
		Expect(funGateIssues(issues)).To(BeEmpty())
	})

	It("reports a gate line that exists only inside a fenced code block", func() {
		body := "# Definition of Done\n\n```\n" +
			"- [ ] DoD5 — Measured-fun gate (P0–P4), per level: targets pre-registered\n" +
			"```\n"
		issues := runFile(taskPage("in_progress", "level_shipping: true\n", body))
		Expect(funGateIssues(issues)).To(HaveLen(1))
	})

	It("does not fire on a goal page — the rule is task-scoped", func() {
		path := writeFixture(
			"Alpha",
			taskPage("in_progress", "level_shipping: true\n", doDWithoutGate),
		)

		issues, err := lintOp.ExecuteFile(ctx, ops.PageTypeGoal, path, "Alpha", "test")
		Expect(err).NotTo(HaveOccurred())
		Expect(funGateIssues(issues)).To(BeEmpty())
	})
})
