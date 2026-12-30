// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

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

	It("Archive leaves a fallback page live when it was touched inside the window", func() {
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
})
