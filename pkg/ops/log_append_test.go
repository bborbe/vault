// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/ops"
)

func logWriteFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0600)
}

func logReadFile(path string) string {
	data, err := os.ReadFile(path)
	ExpectWithOffset(1, err).To(BeNil())
	return string(data)
}

var _ = Describe("Log path", func() {
	It("returns the log path for a topic, a goal and a task", func() {
		vaultPath := GinkgoT().TempDir()
		topicPath, err := ops.LogPath(
			context.Background(), vaultPath, ops.PageTypeTopic, "My Topic",
		)
		Expect(err).To(BeNil())
		Expect(topicPath).To(Equal(filepath.Join(vaultPath, "logs", "topics", "My Topic Log.md")))

		goalPath, err := ops.LogPath(
			context.Background(), vaultPath, ops.PageTypeGoal, "My Goal",
		)
		Expect(err).To(BeNil())
		Expect(goalPath).To(Equal(filepath.Join(vaultPath, "logs", "goals", "My Goal Log.md")))

		taskPath, err := ops.LogPath(
			context.Background(), vaultPath, ops.PageTypeTask, "My Task",
		)
		Expect(err).To(BeNil())
		Expect(taskPath).To(Equal(filepath.Join(vaultPath, "logs", "tasks", "My Task Log.md")))
	})

	It("refuses a page name containing a slash or dot-dot", func() {
		vaultPath := GinkgoT().TempDir()
		for _, pageName := range []string{"../escaped", "sub/page", ".."} {
			logPath, err := ops.LogPath(
				context.Background(), vaultPath, ops.PageTypeTask, pageName,
			)
			Expect(err).To(HaveOccurred())
			Expect(logPath).To(BeEmpty())
		}
		escapedPath := filepath.Join(vaultPath, "logs", "escaped Log.md")
		_, statErr := os.Stat(escapedPath)
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})
})

var _ = Describe("Log entry format", func() {
	DescribeTable(
		"ParseLogEntries returns a dated entry unchanged",
		func(entry string) {
			entries := ops.ParseLogEntries(entry)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0]).To(Equal(entry))
		},
		Entry("colon separator", "- 2026-01-01: colon separator"),
		Entry("em dash separator", "- 2026-01-01 — em dash separator"),
		Entry("time", "- 2026-01-01 09:15 — with time"),
		Entry("time range", "- 2026-01-01 09:15–10:45 — with range"),
		Entry("zulu time", "- 2026-01-01T09:15:30Z — with zulu time"),
		Entry("offset time", "- 2026-01-01T09:15+01:00 — with offset time"),
		Entry("heading", "## 2026-01-01 09:15 — heading entry"),
		Entry("attribution with time", "- 2026-01-01 14:16 (manager 6da09b05): with attribution"),
		Entry("attribution without time", "- 2026-01-01 (manager 6da09b05): attribution only"),
		Entry(
			"attribution and em dash",
			"- 2026-01-01 13:20 local (goal manager `49b471f1`) — local",
		),
		Entry(
			"attribution with inner parens",
			"- 2026-01-01T14:16Z (goal manager, **SC7(a) ticked**). period separator",
		),
		Entry("zulu time without seconds", "- 2026-01-01T09:15Z — zulu without seconds"),
		Entry(
			"offset time with attribution",
			"- 2026-01-01T09:15+01:00 (goal manager) — offset with attribution",
		),
		Entry("zone word", "- 2026-01-01 09:15 UTC (worker) — zone word"),
		Entry("fuzzy minute", "- 2026-01-01 22:0x — fuzzy minute"),
		Entry("approximate time", "- 2026-01-01 ~23:00: approximate time"),
		Entry("date range", "- 2026-01-01/02 — date range"),
		Entry("bold after date", "- 2026-01-01 **bold text directly after the date**"),
		Entry("bold after time", "- 2026-01-01 14:59 **bold text after a time**"),
	)

	It("does not treat a bare-space dated planning bullet as a log entry", func() {
		Expect(ops.ParseLogEntries("- 2026-06-15 Renew domain")).To(BeEmpty())
		Expect(ops.ParseLogEntries("## 2026-06-15 Sprint notes")).To(BeEmpty())
	})

	DescribeTable(
		"FormatLogEntry renders a dated bullet",
		func(date, text, expected string) {
			Expect(ops.FormatLogEntry(date, text)).To(Equal(expected))
		},
		Entry(
			"single line",
			"2026-12-29",
			"hello",
			"- 2026-12-29 — hello",
		),
		Entry(
			"multi line",
			"2026-12-29",
			"first\nsecond\nthird",
			"- 2026-12-29 — first\n  second\n  third",
		),
		Entry(
			"empty continuation line",
			"2026-12-29",
			"first\n\nthird",
			"- 2026-12-29 — first\n\n  third",
		),
	)

	It("keeps indented continuation lines of a dated bullet in one entry", func() {
		content := "- 2026-01-01 — first\n  continued\n  more\n- 2026-01-02 — second"
		entries := ops.ParseLogEntries(content)
		Expect(entries).To(HaveLen(2))
		Expect(entries[0]).To(Equal("- 2026-01-01 — first\n  continued\n  more"))
		Expect(entries[1]).To(Equal("- 2026-01-02 — second"))
	})

	It("runs a dated heading entry to the next heading", func() {
		content := "## 2026-01-01 09:00 — heading\nbody line\n### subheading\n" +
			"more body\n## 2026-01-02 09:00 — next\nother"
		entries := ops.ParseLogEntries(content)
		Expect(entries).To(HaveLen(2))
		Expect(entries[0]).To(
			Equal("## 2026-01-01 09:00 — heading\nbody line\n### subheading\nmore body"),
		)
		Expect(entries[1]).To(Equal("## 2026-01-02 09:00 — next\nother"))
	})

	It("does not return a non-dated item and ends a preceding bullet entry", func() {
		content := "- 2026-01-01 — dated\n- not dated\ncontinued\n# Heading\nnot an entry"
		entries := ops.ParseLogEntries(content)
		Expect(entries).To(HaveLen(1))
		Expect(entries[0]).To(Equal("- 2026-01-01 — dated"))

		none := ops.ParseLogEntries("## not dated\n- also not dated")
		Expect(none).NotTo(BeNil())
		Expect(none).To(BeEmpty())
	})
})

var _ = Describe("Log append", func() {
	var (
		ctx             context.Context
		currentDateTime libtime.CurrentDateTime
		appender        ops.LogAppender
		vaultPath       string
		vault           *config.Vault
	)

	BeforeEach(func() {
		ctx = context.Background()
		currentDateTime = libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-12-29T10:00:00Z"))
		appender = ops.NewLogAppender(currentDateTime)
		vaultPath = GinkgoT().TempDir()
		vault = &config.Vault{Path: vaultPath}
	})

	It("writes the entry and the page link", func() {
		pageName := "My Task"
		pagePath := filepath.Join(vaultPath, vault.GetTasksDir(), pageName+".md")
		logPath := filepath.Join(vaultPath, "logs", "tasks", pageName+" Log.md")
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n\n" +
			"# Progress\n\n- 2026-01-01 — old\n"
		expectedPage := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n" +
			"Log: [[My Task Log]]\n\n# Progress\n\n- 2026-01-01 — old\n"
		Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

		Expect(appender.Append(ctx, vault, ops.PageTypeTask, pageName, "first line\nsecond line")).
			To(Succeed())

		expectedLog := "---\npage_type: log\n---\n\n" +
			"- 2026-12-29 — first line\n  second line\n"
		Expect(logReadFile(logPath)).To(Equal(expectedLog))
		Expect(logReadFile(pagePath)).To(Equal(expectedPage))

		Expect(appender.Append(ctx, vault, ops.PageTypeTask, pageName, "third")).To(Succeed())
		secondLog := logReadFile(logPath)
		Expect(secondLog).To(HavePrefix(expectedLog))
		Expect(secondLog).To(ContainSubstring("- 2026-12-29 — third\n"))
		Expect(logReadFile(pagePath)).To(Equal(expectedPage))
		Expect(strings.Count(logReadFile(pagePath), "Log: [[My Task Log]]")).To(Equal(1))
	})

	It("adds the link line after the frontmatter when the page has no Tags line", func() {
		pageName := "No Tags"
		pagePath := filepath.Join(vaultPath, vault.GetTasksDir(), pageName+".md")
		pageContent := "---\nstatus: next\npage_type: task\n---\n\n# Progress\n"
		expectedPage := "---\nstatus: next\npage_type: task\n---\n" +
			"Log: [[No Tags Log]]\n\n# Progress\n"
		Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

		Expect(appender.Append(ctx, vault, ops.PageTypeTask, pageName, "entry")).To(Succeed())
		Expect(logReadFile(pagePath)).To(Equal(expectedPage))
	})

	It("does not add a second link line when the page already has one", func() {
		pageName := "Already Linked"
		pagePath := filepath.Join(vaultPath, vault.GetTasksDir(), pageName+".md")
		pageContent := "---\nstatus: next\npage_type: task\n---\nTags: [[Task]]\n" +
			"Log: [[Already Linked Log]]\n\n# Progress\n"
		Expect(logWriteFile(pagePath, pageContent)).To(Succeed())

		Expect(appender.Append(ctx, vault, ops.PageTypeTask, pageName, "entry")).To(Succeed())
		Expect(logReadFile(pagePath)).To(Equal(pageContent))
	})

	It("creates the log directory when missing", func() {
		pageName := "Fresh Page"
		pagePath := filepath.Join(vaultPath, vault.GetTasksDir(), pageName+".md")
		logPath := filepath.Join(vaultPath, "logs", "tasks", pageName+" Log.md")
		Expect(logWriteFile(pagePath, "---\nstatus: next\n---\nTags: [[Task]]\n")).To(Succeed())
		_, statErr := os.Stat(filepath.Dir(logPath))
		Expect(os.IsNotExist(statErr)).To(BeTrue())

		Expect(appender.Append(ctx, vault, ops.PageTypeTask, pageName, "entry")).To(Succeed())
		Expect(logReadFile(logPath)).To(
			Equal("---\npage_type: log\n---\n\n- 2026-12-29 — entry\n"),
		)
	})

	It("two simultaneous appends both land", func() {
		pageName := "Concurrent Task"
		pagePath := filepath.Join(vaultPath, vault.GetTasksDir(), pageName+".md")
		logPath := filepath.Join(vaultPath, "logs", "tasks", pageName+" Log.md")
		Expect(logWriteFile(pagePath, "---\nstatus: next\n---\nTags: [[Task]]\n")).To(Succeed())

		var wg sync.WaitGroup
		var err1, err2 error
		wg.Add(2)
		go func() {
			defer wg.Done()
			err1 = appender.Append(ctx, vault, ops.PageTypeTask, pageName, "alpha")
		}()
		go func() {
			defer wg.Done()
			err2 = appender.Append(ctx, vault, ops.PageTypeTask, pageName, "beta")
		}()
		wg.Wait()
		Expect(err1).NotTo(HaveOccurred())
		Expect(err2).NotTo(HaveOccurred())

		logContent := logReadFile(logPath)
		entryLines := 0
		for _, line := range strings.Split(logContent, "\n") {
			if strings.HasPrefix(line, "- ") {
				entryLines++
			}
		}
		Expect(entryLines).To(Equal(2))
		Expect(logContent).To(ContainSubstring("alpha"))
		Expect(logContent).To(ContainSubstring("beta"))
	})

	It("returns an error naming the page when the page cannot be written", func() {
		pageName := "Missing Page"
		logPath := filepath.Join(vaultPath, "logs", "tasks", pageName+" Log.md")

		err := appender.Append(ctx, vault, ops.PageTypeTask, pageName, "orphan")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(pageName))
		Expect(logReadFile(logPath)).To(
			Equal("---\npage_type: log\n---\n\n- 2026-12-29 — orphan\n"),
		)
	})
})
