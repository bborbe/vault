// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func archiveCountArchivePaths(ctx context.Context, f *archiveRulesFixture) int {
	count := 0
	for _, entryPath := range archiveRemotePaths(ctx, f.remoteDir) {
		if strings.HasPrefix(entryPath, "25 Tasks/archive/") {
			count++
		}
	}
	return count
}

func archiveCountLivePages(ctx context.Context, f *archiveRulesFixture) int {
	count := 0
	for _, entryPath := range archiveRemotePaths(ctx, f.remoteDir) {
		if strings.HasPrefix(entryPath, "25 Tasks/") &&
			!strings.HasPrefix(entryPath, "25 Tasks/archive/") {
			count++
		}
	}
	return count
}

func archiveSeedEligiblePages(
	ctx context.Context,
	f *archiveRulesFixture,
	count int,
	content string,
) {
	for i := 0; i < count; i++ {
		f.writeRawPage(fmt.Sprintf("page-%04d", i), content)
	}
	f.commit(ctx, "2026-12-20T10:00:00Z", "seed eligible")
	f.push(ctx)
}

func archiveCountRenames(ctx context.Context, remoteDir, commit string) int {
	nameStatus := archiveRunGitEnv(
		ctx, remoteDir, nil, "show", "--name-status", "--format=", commit,
	)
	renames := 0
	for _, line := range strings.Split(strings.TrimSpace(nameStatus), "\n") {
		if strings.HasPrefix(line, "R") {
			renames++
		}
	}
	return renames
}

var _ = Describe("Archive cleanup batch caps", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive enforces the per-run page cap", func() {
		f := newArchiveRulesFixture(ctx)
		content := archivePageContent("bulk", "status: completed\ncompleted_date: 2026-12-15\n")
		archiveSeedEligiblePages(ctx, f, 30, content)
		beforeCount := archiveRemoteCommitCount(ctx, f.remoteDir)

		options := f.options()
		options.MaxPagesPerRun = 10
		result, err := f.operation().Execute(ctx, options)
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(10))
		Expect(result.Pushes).To(Equal(1))
		Expect(archiveCountArchivePaths(ctx, f)).To(Equal(10))
		Expect(archiveCountLivePages(ctx, f)).To(Equal(20))
		Expect(archiveRemoteCommitCount(ctx, f.remoteDir)).To(Equal(beforeCount + 1))
	})

	It("Archive enforces the per-commit page cap", func() {
		f := newArchiveRulesFixture(ctx)
		content := archivePageContent("bulk", "status: completed\ncompleted_date: 2026-12-15\n")
		archiveSeedEligiblePages(ctx, f, 1000, content)
		oldHead := archiveRemoteHead(ctx, f.remoteDir)
		beforeCount := archiveRemoteCommitCount(ctx, f.remoteDir)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1000))
		Expect(result.Pushes).To(BeNumerically("<=", 5))
		Expect(result.Pushes).To(BeNumerically(">=", 5))

		newHead := archiveRemoteHead(ctx, f.remoteDir)
		Expect(archiveRemoteCommitCount(ctx, f.remoteDir)).To(
			Equal(beforeCount + result.Pushes),
		)
		commitOutput := archiveRunGitEnv(
			ctx, f.remoteDir, nil, "rev-list", oldHead+".."+newHead,
		)
		commits := strings.Split(strings.TrimSpace(commitOutput), "\n")
		Expect(len(commits)).To(BeNumerically(">=", 5))
		for _, commit := range commits {
			renames := archiveCountRenames(ctx, f.remoteDir, commit)
			GinkgoWriter.Printf("Archive commit %s renames=%d\n", commit, renames)
			Expect(renames).To(Equal(200))
		}
	})
})
