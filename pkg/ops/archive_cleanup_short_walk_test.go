// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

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
})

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
