// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

// archiveLogContains reports whether any captured slog line contains every
// part, so assertions do not depend on the exact field order or text escaping.
func archiveLogContains(buf *bytes.Buffer, parts ...string) bool {
	for _, line := range strings.Split(buf.String(), "\n") {
		matched := true
		for _, part := range parts {
			if !strings.Contains(line, part) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// archiveSteppingClock advances by step on every Now call, so a test can spend
// the lookup budget deterministically without waiting.
type archiveSteppingClock struct {
	now  libtime.DateTime
	step time.Duration
}

func (c *archiveSteppingClock) Now() libtime.DateTime {
	now := c.now
	c.now = c.now.Add(libtime.Duration(c.step))
	return now
}

func (c *archiveSteppingClock) SetNow(now libtime.DateTime) {
	c.now = now
}

var _ = Describe("Archive short history walk", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive moves fallback pages to the folders the full walk chose", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("older", "status: in_progress\n")
		f.writePage("newer", "status: in_progress\n")
		f.commit(ctx, "2026-11-01T10:00:00Z", "started")
		olderContent := f.writePage("older", "status: completed\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "completed older")
		newerContent := f.writePage("newer", "status: completed\n")
		f.commit(ctx, "2026-12-10T10:00:00Z", "completed newer")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(2))
		Expect(result.Moves).To(Equal([]ops.ArchiveMove{
			{
				Name:       "newer",
				From:       "newer.md",
				To:         "archive/2026/12/10/newer.md",
				FinishDate: "2026-12-10",
			},
			{
				Name:       "older",
				From:       "older.md",
				To:         "archive/2026/12/05/older.md",
				FinishDate: "2026-12-05",
			},
		}))
		expectArchiveMoved(ctx, f, "older", olderContent, "2026/12/05")
		expectArchiveMoved(ctx, f, "newer", newerContent, "2026/12/10")
	})

	It("Archive keeps a fallback page touched inside the window live", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("bulk", "status: in_progress\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "started")
		f.writePage("bulk", "status: completed\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "completed")
		content := f.writePage("bulk", "status: completed\nnote: bulk edit\n")
		f.commit(ctx, "2026-12-21T10:00:00Z", "bulk edit")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(0))
		expectArchiveNotMoved(ctx, f, "bulk", content)
	})

	It(
		"Archive keeps a page reopened and finished back to the same blob on a merged branch inside the window",
		func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("branch-revert", "status: completed\n")
			f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
			f.checkoutNewBranch(ctx, "reopen")
			f.writePage("branch-revert", "status: in_progress\n")
			f.commit(ctx, "2026-12-20T10:00:00Z", "reopened")
			f.writeRawPage("branch-revert", string(content))
			f.commit(ctx, "2026-12-21T10:00:00Z", "completed again")
			f.checkout(ctx, "main")
			f.mergeBranch(ctx, "2026-12-22T10:00:00Z", "reopen")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "branch-revert", content)
		},
	)

	It("Archive keeps every fallback page live when no commit predates the window", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("young", "status: completed\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "completed")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(0))
		expectArchiveNotMoved(ctx, f, "young", content)
	})

	It("Archive keeps a fallback page whose status was set again inside the window", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("reopened", "status: completed\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
		f.writePage("reopened", "status: in_progress\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "reopened")
		f.writeRawPage("reopened", string(content))
		f.commit(ctx, "2026-12-21T10:00:00Z", "completed again")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(0))
		expectArchiveNotMoved(ctx, f, "reopened", content)
	})

	It("Archive moves a completed_date page touched inside the window", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("dated", "status: completed\ncompleted_date: 2026-12-05\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "completed")
		content := f.writePage(
			"dated",
			"status: completed\ncompleted_date: 2026-12-05\nnote: bulk edit\n",
		)
		f.commit(ctx, "2026-12-21T10:00:00Z", "bulk edit")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		expectArchiveMoved(ctx, f, "dated", content, "2026/12/05")
	})

	It("Archive finds a reopen and finish hidden inside one merge", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("merged", "status: in_progress\n")
		f.commit(ctx, "2026-11-30T10:00:00Z", "started")
		f.writePage("merged", "status: completed\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
		f.checkoutNewBranch(ctx, "reopen")
		f.writePage("merged", "status: in_progress\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "reopened")
		content := f.writePage("merged", "status: completed\nnote: again\n")
		f.commit(ctx, "2026-12-06T10:00:00Z", "completed again")
		f.checkout(ctx, "main")
		f.mergeBranch(ctx, "2026-12-07T10:00:00Z", "reopen")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		expectArchiveMoved(ctx, f, "merged", content, "2026/12/06")
	})

	It("Archive keeps a page whose revert returns to an identical blob inside the window", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("reverted", "status: completed\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
		f.writePage("reverted", "status: in_progress\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "reopened")
		f.writeRawPage("reverted", string(content))
		f.commit(ctx, "2026-12-21T10:00:00Z", "reverted to completed")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(0))
		expectArchiveNotMoved(ctx, f, "reverted", content)
	})

	It("Archive moves a page whose revert returns to an identical blob before the window", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("reverted-old", "status: completed\n")
		f.commit(ctx, "2026-11-30T10:00:00Z", "completed")
		f.writePage("reverted-old", "status: in_progress\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "reopened")
		f.writeRawPage("reverted-old", string(content))
		f.commit(ctx, "2026-12-06T10:00:00Z", "reverted to completed")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		expectArchiveMoved(ctx, f, "reverted-old", content, "2026/12/06")
	})

	It("Archive resolves a page whose change arrives through an octopus merge", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("octopus", "status: in_progress\n")
		f.commit(ctx, "2026-11-30T10:00:00Z", "started")
		f.writePage("octopus", "status: completed\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
		f.checkoutNewBranch(ctx, "first")
		f.writePage("octopus", "status: completed\nnote: first\n")
		f.commit(ctx, "2026-12-05T10:00:00Z", "first change")
		f.checkout(ctx, "main")
		f.checkoutNewBranch(ctx, "second")
		f.writePage("other", "status: in_progress\n")
		f.commit(ctx, "2026-12-05T11:00:00Z", "second change")
		f.checkout(ctx, "main")
		f.mergeBranches(ctx, "2026-12-06T10:00:00Z", "first", "second")
		f.push(ctx)
		content, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/octopus.md")
		Expect(ok).To(BeTrue())

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		expectArchiveMoved(ctx, f, "octopus", content, "2026/12/01")
	})

	It("Archive fallback grid resolver keeps a reopen and finish inside the window live", func() {
		logBuf := &bytes.Buffer{}
		prevLogger := slog.Default()
		slog.SetDefault(
			slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		)
		DeferCleanup(func() { slog.SetDefault(prevLogger) })

		f := newArchiveRulesFixture(ctx)
		content := f.writePage("grid-reopen", "status: completed\n")
		f.commit(ctx, "2026-12-01T10:00:00Z", "completed")
		f.checkoutNewBranch(ctx, "reopen")
		f.writePage("grid-reopen", "status: in_progress\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "reopened")
		f.writeRawPage("grid-reopen", string(content))
		f.commit(ctx, "2026-12-21T10:00:00Z", "completed again")
		f.checkout(ctx, "main")
		f.mergeBranch(ctx, "2026-12-22T10:00:00Z", "reopen")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(0))
		expectArchiveNotMoved(ctx, f, "grid-reopen", content)
		Expect(archiveLogContains(logBuf, "archive fallback lookup", "lookup=grid")).To(BeTrue())
	})

	It("Archive fallback grid resolver logs lookup=grid and dated count", func() {
		logBuf := &bytes.Buffer{}
		prevLogger := slog.Default()
		slog.SetDefault(
			slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		)
		DeferCleanup(func() { slog.SetDefault(prevLogger) })

		f := newArchiveRulesFixture(ctx)
		f.writePage("dated-one", "status: in_progress\n")
		f.writePage("dated-two", "status: in_progress\n")
		f.commit(ctx, "2026-12-10T10:00:00Z", "started")
		oneContent := f.writePage("dated-one", "status: completed\n")
		twoContent := f.writePage("dated-two", "status: completed\n")
		f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(2))
		Expect(
			archiveLogContains(logBuf, "archive fallback lookup", "lookup=grid", "dated=2"),
		).To(BeTrue())
		expectArchiveMoved(ctx, f, "dated-one", oneContent, "2026/12/15")
		expectArchiveMoved(ctx, f, "dated-two", twoContent, "2026/12/15")
	})

	It("Archive fallback grid resolver defers the rest when the budget runs out", func() {
		logBuf := &bytes.Buffer{}
		prevLogger := slog.Default()
		slog.SetDefault(
			slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})),
		)
		DeferCleanup(func() { slog.SetDefault(prevLogger) })

		f := newArchiveRulesFixture(ctx)
		parentHead := archiveRunGit(ctx, f.checkoutDir, "rev-parse", "HEAD")
		const total = 129
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		archiveFastImport(
			ctx, f.checkoutDir, archiveGridBudgetImportStream(parentHead, total, base),
		)
		f.push(ctx)

		clock := &archiveSteppingClock{
			now:  libtime.NewDateTime(2026, 12, 23, 12, 0, 0, 0, time.UTC),
			step: 5 * time.Minute,
		}
		operation := ops.NewArchiveCleanupOperation(clock, f.runner)
		result, err := operation.Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		Expect(
			archiveLogContains(
				logBuf, "archive fallback deferred to a later run", "count=1",
			),
		).To(BeTrue())
		paths := archiveRemotePaths(ctx, f.remoteDir)
		Expect(paths).To(ContainElement("25 Tasks/page-old.md"))
		Expect(paths).To(ContainElement("25 Tasks/archive/2026/12/01/page-new.md"))
		Expect(paths).NotTo(ContainElement("25 Tasks/archive/2026/12/01/page-old.md"))
	})
})

// archiveGridBudgetImportStream renders a linear fast-import stream of total
// commits on top of parentHead: page-old is added terminal in the oldest commit
// and page-new is added terminal in the newest commit.
func archiveGridBudgetImportStream(
	parentHead string,
	total int,
	base time.Time,
) string {
	content := archivePageContent("bulk", "status: completed\n")
	var builder strings.Builder
	fmt.Fprintf(&builder, "blob\nmark :1\ndata %d\n%s\n", len(content), content)
	for i := 0; i < total; i++ {
		mark := i + 10
		epoch := base.Add(time.Duration(i) * time.Minute).Unix()
		message := fmt.Sprintf("commit %d", i+1)
		builder.WriteString("commit refs/heads/main\n")
		fmt.Fprintf(&builder, "mark :%d\n", mark)
		fmt.Fprintf(&builder, "author Test <test@example.com> %d +0000\n", epoch)
		fmt.Fprintf(&builder, "committer Test <test@example.com> %d +0000\n", epoch)
		fmt.Fprintf(&builder, "data %d\n%s\n", len(message), message)
		if i == 0 {
			builder.WriteString("from " + parentHead + "\n")
		} else {
			fmt.Fprintf(&builder, "from :%d\n", mark-1)
		}
		if i == 0 {
			builder.WriteString("M 100644 :1 25 Tasks/page-old.md\n")
		}
		if i == total-1 {
			builder.WriteString("M 100644 :1 25 Tasks/page-new.md\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func (f *archiveRulesFixture) checkoutNewBranch(ctx context.Context, name string) {
	archiveRunGit(ctx, f.checkoutDir, "checkout", "-b", name)
}

func (f *archiveRulesFixture) checkout(ctx context.Context, name string) {
	archiveRunGit(ctx, f.checkoutDir, "checkout", name)
}

func (f *archiveRulesFixture) mergeBranch(ctx context.Context, date, branch string) string {
	return f.mergeBranches(ctx, date, branch)
}

func (f *archiveRulesFixture) mergeBranches(
	ctx context.Context,
	date string,
	branches ...string,
) string {
	args := make([]string, 0, 4+len(branches))
	args = append(args, "merge", "--no-ff", "-m", "merge "+strings.Join(branches, " "))
	args = append(args, branches...)
	archiveRunGitEnv(ctx, f.checkoutDir, []string{
		"GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_DATE=" + date,
	}, args...)
	return archiveRunGit(ctx, f.checkoutDir, "rev-parse", "HEAD")
}
