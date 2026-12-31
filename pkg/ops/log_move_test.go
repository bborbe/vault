// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/ops"
)

// fakeLogPageStore lets a test force a read error, a changed page between the
// two reads, or a page write failure.
type fakeLogPageStore struct {
	readCounts    map[string]int
	readResponses map[string][][]byte
	readErrors    map[string]error
	writeErrors   map[string]error
}

func newFakeLogPageStore() *fakeLogPageStore {
	return &fakeLogPageStore{
		readCounts:    map[string]int{},
		readResponses: map[string][][]byte{},
		readErrors:    map[string]error{},
		writeErrors:   map[string]error{},
	}
}

func (f *fakeLogPageStore) ReadPageBytes(_ context.Context, path string) ([]byte, error) {
	if err, ok := f.readErrors[path]; ok {
		return nil, err
	}
	f.readCounts[path]++
	if responses, ok := f.readResponses[path]; ok && len(responses) > 0 {
		index := f.readCounts[path] - 1
		if index >= len(responses) {
			index = len(responses) - 1
		}
		return responses[index], nil
	}
	return os.ReadFile(path)
}

func (f *fakeLogPageStore) WritePageBytes(_ context.Context, path string, content []byte) error {
	if err, ok := f.writeErrors[path]; ok {
		return err
	}
	return os.WriteFile(path, content, 0600)
}

func tasksMoveVault(vaultPath string) *config.Vault {
	return &config.Vault{
		Path: vaultPath,
		Log:  &config.LogConfig{Move: &config.LogMoveConfig{Tasks: true}},
	}
}

func taskPagePath(vault *config.Vault, pageName string) string {
	return filepath.Join(vault.Path, vault.GetTasksDir(), pageName+".md")
}

func taskLogPath(vaultPath, pageName string) string {
	return filepath.Join(vaultPath, "logs", "tasks", pageName+" Log.md")
}

var _ = Describe("Log move", func() {
	var (
		ctx       context.Context
		vaultPath string
		vault     *config.Vault
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = GinkgoT().TempDir()
		vault = tasksMoveVault(vaultPath)
	})

	It("moves a stray dated entry and leaves a status edit alone", func() {
		pageOneContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — first entry\n"
		expectedPageOne := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n" +
			"Log: [[Task One Log]]\n\n# Progress\n\n"
		pageTwoContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Status Summary\n\nCurrent: edited.\n\n# Progress\n\n- not dated yet\n"
		Expect(logWriteFile(taskPagePath(vault, "Task One"), pageOneContent)).To(Succeed())
		Expect(logWriteFile(taskPagePath(vault, "Task Two"), pageTwoContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.DryRun).To(BeFalse())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0]).To(Equal(ops.LogMoveItem{
			Page:  "Task One",
			Entry: "- 2026-01-01 — first entry",
		}))
		Expect(result.Skipped).To(BeEmpty())

		Expect(logReadFile(taskPagePath(vault, "Task One"))).To(Equal(expectedPageOne))
		Expect(logReadFile(taskLogPath(vaultPath, "Task One"))).To(Equal(
			"---\npage_type: log\n---\n\n- 2026-01-01 — first entry\n",
		))
		Expect(logReadFile(taskPagePath(vault, "Task Two"))).To(Equal(pageTwoContent))
		_, statErr := os.Stat(taskLogPath(vaultPath, "Task Two"))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("moves every dated form unchanged and adds the link", func() {
		entries := []string{
			"- 2026-01-01: colon text",
			"- 2026-01-02 — em dash text",
			"- 2026-01-03 09:15 — time text",
			"- 2026-01-04 09:15–10:45 — range text",
			"- 2026-01-05T09:15:30Z — zulu text",
			"- 2026-01-06T09:15+01:00 — offset text",
			// Every dated line inside # Progress is an entry, without the
			// separator rules the strict parser applies outside the section.
			"- 2026-01-08 09:15+01:00 — space time with offset",
			"- 2026-01-09T09:15+01:00 (parked, nothing ticked)",
			"- 2026-01-10, comma text",
			"- 2026-01-11 14:1x, fuzzy minute text",
			"- 2026-01-12 bare space text",
			"## 2026-01-07 09:15 — heading text",
			"## 2026-01-13",
			"## 2026-01-14 13:10",
			"## 2026-01-15 CEST — zone heading",
		}
		pageName := "Forms"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n" + strings.Join(entries, "\n") + "\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(len(entries)))

		logContent := logReadFile(taskLogPath(vaultPath, pageName))
		lastIndex := -1
		for _, entry := range entries {
			index := strings.Index(logContent, entry)
			Expect(index).To(BeNumerically(">", lastIndex))
			lastIndex = index
		}

		updatedPage := logReadFile(taskPagePath(vault, pageName))
		for _, line := range strings.Split(updatedPage, "\n") {
			Expect(line).NotTo(HavePrefix("- 2026-"))
			Expect(line).NotTo(HavePrefix("## 2026-"))
		}
		Expect(updatedPage).To(ContainSubstring("Log: [[Forms Log]]\n"))
	})

	It(
		"writes the log file before the page so a page write failure leaves the entry in the log",
		func() {
			pageName := "Write Fail"
			pagePath := taskPagePath(vault, pageName)
			logPath := taskLogPath(vaultPath, pageName)
			pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-01 — keep me\n"
			Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

			store := newFakeLogPageStore()
			store.writeErrors[pagePath] = errors.New("disk full")
			op := ops.NewLogMoveOperationWithPageStore(store)

			result, err := op.Execute(ctx, vault, false)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(pageName))
			Expect(result.Moved).To(BeEmpty())
			Expect(logReadFile(logPath)).To(Equal(
				"---\npage_type: log\n---\n\n- 2026-01-01 — keep me\n",
			))
			Expect(logReadFile(pagePath)).To(Equal(pageContent))
		},
	)

	It("skips a page whose bytes changed between the read and the write", func() {
		pageName := "Changed Page"
		pagePath := taskPagePath(vault, pageName)
		logPath := taskLogPath(vaultPath, pageName)
		original := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry\n"
		modified := original + "extra\n"
		Expect(logWriteFile(pagePath, original)).To(Succeed())

		store := newFakeLogPageStore()
		store.readResponses[pagePath] = [][]byte{[]byte(original), []byte(modified)}
		op := ops.NewLogMoveOperationWithPageStore(store)

		result, err := op.Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal(pageName))
		Expect(result.Skipped[0].Reason).To(Equal("changed"))
		Expect(logReadFile(pagePath)).To(Equal(original))
		_, statErr := os.Stat(logPath)
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("skips a page that cannot be parsed and reports the reason", func() {
		pageName := "Bad Parse"
		pagePath := taskPagePath(vault, pageName)
		pageContent := "---\nstatus: [unterminated\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry\n"
		Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal(pageName))
		Expect(result.Skipped[0].Reason).To(HavePrefix("parse:"))
		_, statErr := os.Stat(taskLogPath(vaultPath, pageName))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("reports one skip item per skipped page", func() {
		changedName := "A Changed"
		changedPath := taskPagePath(vault, changedName)
		original := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry\n"
		Expect(logWriteFile(changedPath, original)).To(Succeed())

		badName := "B Unparseable"
		badContent := "---\nstatus: [unterminated\n---\nTags: [[Task]]\n"
		Expect(logWriteFile(taskPagePath(vault, badName), badContent)).To(Succeed())

		store := newFakeLogPageStore()
		store.readResponses[changedPath] = [][]byte{
			[]byte(original),
			[]byte(original + "changed\n"),
		}
		op := ops.NewLogMoveOperationWithPageStore(store)

		result, err := op.Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Skipped).To(HaveLen(2))
		reasons := map[string]string{}
		for _, skip := range result.Skipped {
			Expect(skip.Name).NotTo(BeEmpty())
			Expect(skip.Reason).NotTo(BeEmpty())
			reasons[skip.Name] = skip.Reason
		}
		Expect(reasons[changedName]).To(Equal("changed"))
		Expect(reasons[badName]).To(HavePrefix("parse:"))
	})

	It("moves only the page types whose flag is on", func() {
		topicPage := filepath.Join(vaultPath, "23 Topics", "My Topic.md")
		goalPage := filepath.Join(vaultPath, "Goals", "My Goal.md")
		taskPage := filepath.Join(vaultPath, "Tasks", "My Task.md")
		pageContent := func(pageType, tag string) string {
			return "---\nstatus: next\npage_type: " + pageType + "\n---\nTags: [[" + tag +
				"]]\n\n# Progress\n\n- 2026-01-01 — entry\n"
		}
		Expect(logWriteFile(topicPage, pageContent("topic", "Topic"))).To(Succeed())
		Expect(logWriteFile(goalPage, pageContent("goal", "Goal"))).To(Succeed())
		Expect(logWriteFile(taskPage, pageContent("task", "Task"))).To(Succeed())

		topicLog := filepath.Join(vaultPath, "logs", "topics", "My Topic Log.md")
		goalLog := filepath.Join(vaultPath, "logs", "goals", "My Goal Log.md")
		taskLog := filepath.Join(vaultPath, "logs", "tasks", "My Task Log.md")

		// No log block: nothing is touched.
		result, err := ops.NewLogMoveOperation().Execute(
			ctx, &config.Vault{Path: vaultPath}, false,
		)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(BeEmpty())
		for _, path := range []string{topicLog, goalLog, taskLog} {
			_, statErr := os.Stat(path)
			Expect(os.IsNotExist(statErr)).To(BeTrue())
		}
		Expect(logReadFile(topicPage)).To(Equal(pageContent("topic", "Topic")))

		// topics only.
		result, err = ops.NewLogMoveOperation().Execute(ctx, &config.Vault{
			Path: vaultPath,
			Log:  &config.LogConfig{Move: &config.LogMoveConfig{Topics: true}},
		}, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Page).To(Equal("My Topic"))
		Expect(logReadFile(topicLog)).To(ContainSubstring("- 2026-01-01 — entry"))
		for _, path := range []string{goalLog, taskLog} {
			_, statErr := os.Stat(path)
			Expect(os.IsNotExist(statErr)).To(BeTrue())
		}
		Expect(logReadFile(goalPage)).To(Equal(pageContent("goal", "Goal")))

		// goals only.
		result, err = ops.NewLogMoveOperation().Execute(ctx, &config.Vault{
			Path: vaultPath,
			Log:  &config.LogConfig{Move: &config.LogMoveConfig{Goals: true}},
		}, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Page).To(Equal("My Goal"))
		Expect(logReadFile(goalLog)).To(ContainSubstring("- 2026-01-01 — entry"))
		_, statErr := os.Stat(taskLog)
		Expect(os.IsNotExist(statErr)).To(BeTrue())
		Expect(logReadFile(taskPage)).To(Equal(pageContent("task", "Task")))

		// tasks only.
		result, err = ops.NewLogMoveOperation().Execute(ctx, &config.Vault{
			Path: vaultPath,
			Log:  &config.LogConfig{Move: &config.LogMoveConfig{Tasks: true}},
		}, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Page).To(Equal("My Task"))
		Expect(logReadFile(taskLog)).To(ContainSubstring("- 2026-01-01 — entry"))
	})

	It("writes nothing on a dry run and reports every entry", func() {
		pageName := "Dry Run"
		pagePath := taskPagePath(vault, pageName)
		logPath := taskLogPath(vaultPath, pageName)
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — first\n- 2026-01-02 — second\n"
		Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, true)
		Expect(err).To(BeNil())
		Expect(result.DryRun).To(BeTrue())
		Expect(result.Moved).To(Equal([]ops.LogMoveItem{
			{Page: pageName, Entry: "- 2026-01-01 — first"},
			{Page: pageName, Entry: "- 2026-01-02 — second"},
		}))
		Expect(logReadFile(pagePath)).To(Equal(pageContent))
		_, statErr := os.Stat(logPath)
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("creates the log file with the log frontmatter when missing", func() {
		pageName := "Fresh Log"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		_, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(logReadFile(taskLogPath(vaultPath, pageName))).To(Equal(
			"---\npage_type: log\n---\n\n- 2026-01-01 — entry\n",
		))
	})

	It("adds the link line after the frontmatter when the page has no Tags line", func() {
		pageName := "No Tags"
		pageContent := "---\nstatus: next\npage_type: task\n---\n\n# Progress\n\n" +
			"- 2026-01-01 — entry\n"
		expectedPage := "---\nstatus: next\npage_type: task\n---\n" +
			"Log: [[No Tags Log]]\n\n# Progress\n\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		_, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(logReadFile(taskPagePath(vault, pageName))).To(Equal(expectedPage))
	})

	It("leaves the page byte-identical when # Progress holds no dated entry", func() {
		pageName := "No Dated"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- not dated yet\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(logReadFile(taskPagePath(vault, pageName))).To(Equal(pageContent))
		_, statErr := os.Stat(taskLogPath(vaultPath, pageName))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("moves a bare-space dated bullet inside # Progress", func() {
		pageName := "Bare Space"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-06-15 Renew domain\n- 2026-06-15 Sprint notes\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		logContent := logReadFile(taskLogPath(vaultPath, pageName))
		Expect(logContent).To(ContainSubstring("- 2026-06-15 Renew domain"))
		Expect(logContent).To(ContainSubstring("- 2026-06-15 Sprint notes"))
	})

	It(
		"leaves an ordinary dated planning bullet with a bare space outside # Progress on the page",
		func() {
			pageName := "Bare Space Plan"
			pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Tasks\n\n- 2026-06-15 Renew domain\n\n" +
				"# Progress\n\n- 2026-06-15 — an entry\n"
			Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

			result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
			Expect(err).To(BeNil())
			Expect(result.Moved).To(HaveLen(1))
			updatedPage := logReadFile(taskPagePath(vault, pageName))
			Expect(updatedPage).To(ContainSubstring("- 2026-06-15 Renew domain"))
			Expect(updatedPage).NotTo(ContainSubstring("- 2026-06-15 — an entry"))
			Expect(
				logReadFile(taskLogPath(vaultPath, pageName)),
			).To(ContainSubstring("- 2026-06-15 — an entry"))
		},
	)

	It("leaves the page byte-identical when there is no # Progress section", func() {
		pageName := "No Progress"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Status Summary\n\nNothing to move.\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(BeEmpty())
		Expect(logReadFile(taskPagePath(vault, pageName))).To(Equal(pageContent))
		_, statErr := os.Stat(taskLogPath(vaultPath, pageName))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("skips a page whose bytes cannot be read", func() {
		pageName := "Unreadable"
		pagePath := taskPagePath(vault, pageName)
		Expect(logWriteFile(pagePath, "---\nstatus: next\n---\n")).To(Succeed())

		store := newFakeLogPageStore()
		store.readErrors[pagePath] = errors.New("io failure")
		op := ops.NewLogMoveOperationWithPageStore(store)

		result, err := op.Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal(pageName))
		Expect(result.Skipped[0].Reason).To(HavePrefix("read:"))
	})

	It("skips a page whose log path is refused", func() {
		pageName := "Bad..Name"
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal(pageName))
		Expect(result.Skipped[0].Reason).To(HavePrefix("path:"))
		Expect(logReadFile(taskPagePath(vault, pageName))).To(Equal(pageContent))
	})

	It("ignores non-markdown files, directories and a missing folder", func() {
		Expect(os.MkdirAll(
			filepath.Join(vault.Path, vault.GetTasksDir(), "archive"), 0750,
		)).To(Succeed())
		Expect(logWriteFile(
			filepath.Join(vault.Path, vault.GetTasksDir(), "notes.txt"), "plain text",
		)).To(Succeed())
		Expect(logWriteFile(
			filepath.Join(vault.Path, vault.GetTasksDir(), "archive", "Archived.md"),
			"---\nstatus: completed\n---\nTags: [[Task]]\n\n# Progress\n\n"+
				"- 2026-01-01 — archived\n",
		)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(BeEmpty())

		missingVault := &config.Vault{
			Path: GinkgoT().TempDir(),
			Log:  &config.LogConfig{Move: &config.LogMoveConfig{Tasks: true}},
		}
		result, err = ops.NewLogMoveOperation().Execute(ctx, missingVault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(result.Skipped).To(BeEmpty())
	})

	It(
		"moves only the named pages when a page filter is given and leaves the rest byte-identical",
		func() {
			pageOneContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-01 — first entry\n"
			pageTwoContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-02 — second entry\n"
			Expect(logWriteFile(taskPagePath(vault, "Task One"), pageOneContent)).To(Succeed())
			Expect(logWriteFile(taskPagePath(vault, "Task Two"), pageTwoContent)).To(Succeed())

			result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false, "Task Two")
			Expect(err).To(BeNil())
			Expect(result.Moved).To(HaveLen(1))
			Expect(result.Moved[0].Page).To(Equal("Task Two"))
			Expect(logReadFile(taskPagePath(vault, "Task One"))).To(Equal(pageOneContent))
			Expect(logReadFile(taskPagePath(vault, "Task Two"))).ToNot(Equal(pageTwoContent))
		},
	)

	It("returns an error for an unknown page name and moves nothing", func() {
		pageOneContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — first entry\n"
		pageTwoContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-02 — second entry\n"
		Expect(logWriteFile(taskPagePath(vault, "Task One"), pageOneContent)).To(Succeed())
		Expect(logWriteFile(taskPagePath(vault, "Task Two"), pageTwoContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false, "Task One", "Missing")
		Expect(err).ToNot(BeNil())
		Expect(err.Error()).To(ContainSubstring("Missing"))
		Expect(result.Moved).To(BeEmpty())
		Expect(logReadFile(taskPagePath(vault, "Task One"))).To(Equal(pageOneContent))
		Expect(logReadFile(taskPagePath(vault, "Task Two"))).To(Equal(pageTwoContent))
		_, statErr := os.Stat(taskLogPath(vaultPath, "Task One"))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It(
		"moves only open pages when no page filter is given and reports closed pages as skipped",
		func() {
			openContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-01 — open entry\n"
			completedContent := "---\nstatus: completed\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-02 — completed entry\n"
			abortedContent := "---\nstatus: aborted\npage_type: task\n---\nTags: [[Task]]\n\n" +
				"# Progress\n\n- 2026-01-03 — aborted entry\n"
			Expect(logWriteFile(taskPagePath(vault, "Open"), openContent)).To(Succeed())
			Expect(logWriteFile(taskPagePath(vault, "Completed"), completedContent)).To(Succeed())
			Expect(logWriteFile(taskPagePath(vault, "Aborted"), abortedContent)).To(Succeed())

			result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
			Expect(err).To(BeNil())
			Expect(result.Moved).To(HaveLen(1))
			Expect(result.Moved[0].Page).To(Equal("Open"))
			Expect(result.Skipped).To(ConsistOf(
				ops.LogMoveSkipped{Name: "Completed", Reason: "closed"},
				ops.LogMoveSkipped{Name: "Aborted", Reason: "closed"},
			))
			Expect(logReadFile(taskPagePath(vault, "Completed"))).To(Equal(completedContent))
			Expect(logReadFile(taskPagePath(vault, "Aborted"))).To(Equal(abortedContent))
		},
	)

	It("treats the legacy done status as closed", func() {
		doneContent := "---\nstatus: done\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-04 — done entry\n"
		Expect(logWriteFile(taskPagePath(vault, "Done"), doneContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(BeEmpty())
		Expect(
			result.Skipped,
		).To(ContainElement(ops.LogMoveSkipped{Name: "Done", Reason: "closed"}))
		Expect(logReadFile(taskPagePath(vault, "Done"))).To(Equal(doneContent))
	})

	It("moves a closed page named explicitly by page filter", func() {
		completedContent := "---\nstatus: completed\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-02 — completed entry\n"
		Expect(logWriteFile(taskPagePath(vault, "Completed"), completedContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false, "Completed")
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Page).To(Equal("Completed"))
		Expect(result.Skipped).To(BeEmpty())
	})

	It("moves a dated bullet under # Related and leaves the links there", func() {
		pageName := "Related Stray"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n### 2026-10-04 — Created\n\nCreated by the plan.\n\n" +
			"# Related\n\n**Themes**: [[Theme]]\n- [[Some Link]]\n" +
			"- 2026-12-11 19:20 (topic manager) — stray entry under Related\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Entry).To(Equal(
			"- 2026-12-11 19:20 (topic manager) — stray entry under Related",
		))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("**Themes**: [[Theme]]\n- [[Some Link]]\n"))
		Expect(page).NotTo(ContainSubstring("stray entry under Related"))
		Expect(page).To(ContainSubstring("Log: [[Related Stray Log]]\n"))
		Expect(logReadFile(taskLogPath(vaultPath, pageName))).To(Equal(
			"---\npage_type: log\n---\n\n" +
				"- 2026-12-11 19:20 (topic manager) — stray entry under Related\n",
		))
	})

	It("ends a stray entry in a later section at a bold label line", func() {
		pageName := "Bold Label"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry in Progress\n\n" +
			"# Related\n\n- 2026-12-11 19:20 (topic manager) — stray entry\n" +
			"**Theme:** [[X]]\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		Expect(result.Moved[1].Entry).To(Equal("- 2026-12-11 19:20 (topic manager) — stray entry"))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("**Theme:** [[X]]\n"))
		Expect(page).NotTo(ContainSubstring("stray entry"))
	})

	It("ends a stray entry in a later section at a normal bullet", func() {
		pageName := "Normal Bullet"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry in Progress\n\n" +
			"# Related\n\n- 2026-12-11 19:20 (topic manager) — stray entry\n" +
			"- [[Link]]\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		Expect(result.Moved[1].Entry).To(Equal("- 2026-12-11 19:20 (topic manager) — stray entry"))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("- [[Link]]\n"))
		Expect(page).NotTo(ContainSubstring("stray entry"))
	})

	It("moves a stray entry's indented sub-bullets with the entry", func() {
		pageName := "Indented Sub"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry in Progress\n\n" +
			"# Related\n\n" +
			"- 2026-12-13T22:20Z (goal manager) — stray entry\n" +
			"  - **a sub-bullet** stays in the entry\n" +
			"  - ⚠️ another sub-bullet\n" +
			"- Goal: [[Some Goal]]\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		Expect(result.Moved[1].Entry).To(Equal(
			"- 2026-12-13T22:20Z (goal manager) — stray entry\n" +
				"  - **a sub-bullet** stays in the entry\n" +
				"  - ⚠️ another sub-bullet",
		))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("- Goal: [[Some Goal]]\n"))
		Expect(page).NotTo(ContainSubstring("stray entry"))
	})

	It("ends a stray entry at a plain paragraph or a heading and keeps both", func() {
		pageName := "Prose After"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry in Progress\n\n" +
			"# Related\n\n- 2026-12-11 19:20 (topic manager) — stray entry\n\n" +
			"A plain paragraph stays on the page.\n\n# Next Section\n\nMore prose.\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		Expect(result.Moved[1].Entry).To(Equal("- 2026-12-11 19:20 (topic manager) — stray entry"))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("A plain paragraph stays on the page."))
		Expect(page).To(ContainSubstring("# Next Section"))
		Expect(page).To(ContainSubstring("More prose."))
		Expect(page).NotTo(ContainSubstring("stray entry"))
	})

	It("keeps a blank line then an indented line inside a stray entry", func() {
		pageName := "Blank Then Indented"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — entry in Progress\n\n" +
			"# Related\n\n- 2026-12-11 19:20 (topic manager) — stray entry\n\n" +
			"  - an indented line after a blank line\n" +
			"**Theme:** [[X]]\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(2))
		Expect(result.Moved[1].Entry).To(Equal(
			"- 2026-12-11 19:20 (topic manager) — stray entry\n\n" +
				"  - an indented line after a blank line",
		))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("**Theme:** [[X]]\n"))
	})

	It("leaves a dated bullet before # Progress alone", func() {
		pageName := "Before Progress"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Impact\n\n- 2026-12-01 — a dated note before Progress\n\n" +
			"# Progress\n\n- 2026-12-02 — an entry in Progress\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(result.Moved[0].Entry).To(Equal("- 2026-12-02 — an entry in Progress"))
		page := logReadFile(taskPagePath(vault, pageName))
		Expect(page).To(ContainSubstring("- 2026-12-01 — a dated note before Progress"))
		Expect(page).NotTo(ContainSubstring("- 2026-12-02 — an entry in Progress"))
	})

	It("moves a dated bullet with bold text directly after the date", func() {
		pageName := "Bold Entry"
		pageContent := "---\nstatus: in_progress\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-11-29 **Channel deferred by the operator.**\n"
		Expect(logWriteFile(taskPagePath(vault, pageName), pageContent)).To(Succeed())

		result, err := ops.NewLogMoveOperation().Execute(ctx, vault, false)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(HaveLen(1))
		Expect(
			result.Moved[0].Entry,
		).To(Equal("- 2026-11-29 **Channel deferred by the operator.**"))
		Expect(logReadFile(taskLogPath(vaultPath, pageName))).To(Equal(
			"---\npage_type: log\n---\n\n- 2026-11-29 **Channel deferred by the operator.**\n",
		))
	})
})
