// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"path/filepath"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("Archive cleanup repeat idempotency", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive cleanup twice leaves the page archived after the second run", func() {
		fixture := newArchiveFixture(ctx)
		pagePath := filepath.Join(fixture.checkoutDir, "Tasks", "Archived Page.md")
		archiveWriteFile(
			pagePath,
			"---\nstatus: completed\ncompleted_date: 2026-12-15\n---\n# Archived Page\n",
		)
		archiveRunGit(ctx, fixture.checkoutDir, "add", "-A")
		archiveRunGitEnv(ctx, fixture.checkoutDir, []string{
			"GIT_AUTHOR_DATE=2026-12-20T10:00:00Z",
			"GIT_COMMITTER_DATE=2026-12-20T10:00:00Z",
		}, "commit", "-m", "seed")
		archiveRunGit(ctx, fixture.checkoutDir, "push", "origin", "main")

		clock := libtime.NewCurrentDateTime()
		clock.SetNow(libtimetest.ParseDateTime(archiveRulesNow))
		runner := &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		op := ops.NewArchiveCleanupOperation(clock, runner)
		options := archiveOptions(fixture)

		first, err := op.Execute(ctx, options)
		Expect(err).To(Succeed())
		Expect(first.Moved).To(Equal(1))
		Expect(first.Pushes).To(Equal(1))
		Expect(first.Attempts).To(Equal(1))

		second, err := op.Execute(ctx, options)
		Expect(err).To(Succeed())
		Expect(second.Moved).To(Equal(0))
		Expect(second.Pushes).To(Equal(0))
		Expect(second.Attempts).To(Equal(0))
		Expect(second.Skipped).To(BeEmpty())

		paths := archiveRemotePaths(ctx, fixture.remoteDir)
		Expect(paths).To(ContainElement("Tasks/archive/2026/12/15/Archived Page.md"))
		Expect(paths).NotTo(ContainElement("Tasks/Archived Page.md"))
	})
})
