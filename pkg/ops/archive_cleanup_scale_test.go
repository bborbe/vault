// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

func archiveFastImport(ctx context.Context, dir string, stream string) {
	cmd := exec.CommandContext(ctx, "git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Env = append(archiveCleanGitEnv(os.Environ()), archiveGitIsolationEnv()...)
	cmd.Stdin = strings.NewReader(stream)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git fast-import: %s", string(out))
}

// archiveBuildScaleStream renders a fast-import stream adding 40,000 task pages
// on top of parentHead: the first eligibleCount point at the terminal blob and
// the rest at the non-terminal blob.
func archiveBuildScaleStream(
	parentHead string,
	totalPages int,
	eligibleCount int,
	commitEpoch int64,
) string {
	openContent := archivePageContent("bulk", "status: next\n")
	doneContent := archivePageContent("bulk", "status: completed\n")
	message := "archive scale seed"
	var builder strings.Builder
	fmt.Fprintf(&builder, "blob\nmark :1\ndata %d\n%s\n", len(openContent), openContent)
	fmt.Fprintf(&builder, "blob\nmark :2\ndata %d\n%s\n", len(doneContent), doneContent)
	builder.WriteString("commit refs/heads/main\nmark :100\n")
	fmt.Fprintf(&builder, "author Test <test@example.com> %d +0000\n", commitEpoch)
	fmt.Fprintf(&builder, "committer Test <test@example.com> %d +0000\n", commitEpoch)
	fmt.Fprintf(&builder, "data %d\n%s\n", len(message), message)
	builder.WriteString("from " + parentHead + "\n")
	for i := 0; i < totalPages; i++ {
		mark := ":1"
		if i < eligibleCount {
			mark = ":2"
		}
		fmt.Fprintf(&builder, "M 100644 %s Tasks/page-%05d.md\n", mark, i)
	}
	return builder.String()
}

var _ = Describe("Archive cleanup scale fixture", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive moves 1000 of 40000 pages in one run within limits", func() {
		tempDir, err := os.MkdirTemp("", "vault-cli-archive-scale-test-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(tempDir) })

		remoteDir := filepath.Join(tempDir, "remote.git")
		checkoutDir := filepath.Join(tempDir, "checkout")
		cacheRoot := filepath.Join(tempDir, "cache")

		Expect(os.MkdirAll(remoteDir, 0750)).To(Succeed())
		archiveRunGit(ctx, remoteDir, "init", "--bare", "-b", "main")
		Expect(os.MkdirAll(checkoutDir, 0750)).To(Succeed())
		archiveRunGit(ctx, checkoutDir, "init", "-b", "main")
		Expect(os.WriteFile(filepath.Join(checkoutDir, "README.md"), []byte("hi\n"), 0600)).
			To(Succeed())
		archiveRunGit(ctx, checkoutDir, "add", "README.md")
		archiveRunGit(ctx, checkoutDir, "commit", "-m", "initial")
		archiveRunGit(ctx, checkoutDir, "remote", "add", "origin", remoteDir)
		archiveRunGit(ctx, checkoutDir, "push", "-u", "origin", "main")

		parentHead := archiveRunGit(ctx, remoteDir, "rev-parse", "refs/heads/main")
		commitEpoch := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC).Unix()
		stream := archiveBuildScaleStream(parentHead, 40000, 1000, commitEpoch)
		archiveFastImport(ctx, remoteDir, stream)
		seedHead := archiveRunGit(ctx, remoteDir, "rev-parse", "refs/heads/main")
		Expect(seedHead).NotTo(Equal(parentHead))

		clock := libtime.NewCurrentDateTime()
		clock.SetNow(libtimetest.ParseDateTime(archiveRulesNow))
		runner := &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		op := ops.NewArchiveCleanupOperation(clock, runner)
		options := ops.ArchiveCleanupOptions{
			VaultPath:              checkoutDir,
			VaultName:              "test",
			TasksDir:               "Tasks",
			GoalsDir:               "Goals",
			Enabled:                true,
			AfterDays:              7,
			MaxPagesPerCommit:      200,
			MaxPagesPerRun:         1000,
			FallbackMaxPagesPerRun: 1000,
			MaxAttempts:            5,
			CacheRoot:              cacheRoot,
		}

		started := time.Now()
		result, runErr := op.Execute(ctx, options)
		elapsed := time.Since(started)
		Expect(runErr).To(BeNil())
		Expect(result.Moved).To(Equal(1000))
		Expect(result.Pushes).To(Equal(5))
		Expect(result.ElapsedSeconds).To(Equal(0.0))

		newHead := archiveRunGit(ctx, remoteDir, "rev-parse", "refs/heads/main")
		commitOutput := archiveRunGit(ctx, remoteDir, "rev-list", seedHead+".."+newHead)
		commits := strings.Split(strings.TrimSpace(commitOutput), "\n")
		Expect(len(commits)).To(Equal(5))
		for _, commit := range commits {
			renames := archiveCountRenames(ctx, remoteDir, commit)
			GinkgoWriter.Printf("Archive scale commit %s renames=%d\n", commit, renames)
			Expect(renames).To(BeNumerically("<=", 200))
		}

		paths := archiveRemotePaths(ctx, remoteDir)
		archived := 0
		live := 0
		for _, entryPath := range paths {
			switch {
			case strings.HasPrefix(entryPath, "Tasks/archive/2026/12/15/"):
				archived++
			case strings.HasPrefix(entryPath, "Tasks/"):
				live++
			}
		}
		Expect(archived).To(Equal(1000))
		Expect(live).To(Equal(39000))

		firstParentCommits, convErr := strconv.Atoi(archiveRunGit(
			ctx, remoteDir, "rev-list", "--first-parent", "--count", seedHead,
		))
		Expect(convErr).To(BeNil())
		const gridIntervalSize = 128
		maxRangeCalls := (firstParentCommits + gridIntervalSize - 1) / gridIntervalSize
		logCalls := archiveGitLogCalls(runner.calls)
		Expect(len(logCalls)).To(BeNumerically("<=", maxRangeCalls))
		for _, call := range logCalls {
			for _, pathspec := range archiveGitLogPaths(call) {
				Expect(strings.HasPrefix(pathspec, ":(literal)")).To(BeTrue(), pathspec)
			}
		}

		// The 40k-page eligibility walk reads page blobs in bounded cat-file
		// batches so it never holds every page's content and parsed frontmatter
		// in memory at once.
		batchSizes := make([]int, 0)
		for _, call := range runner.calls {
			if len(call.args) < 2 || call.args[0] != "cat-file" || call.args[1] != "--batch" {
				continue
			}
			batchSizes = append(batchSizes, bytes.Count(call.stdin, []byte("\n")))
		}
		Expect(batchSizes).NotTo(BeEmpty())
		for _, size := range batchSizes {
			Expect(size).To(BeNumerically("<=", 512))
		}

		line := fmt.Sprintf(
			"moved=%d pushes=%d attempts=%d",
			result.Moved,
			result.Pushes,
			result.Attempts,
		)
		GinkgoWriter.Printf("Archive scale summary: %s (wall=%s)\n", line, elapsed)
		Expect(line).To(MatchRegexp(`^moved=1000 pushes=5 attempts=5$`))
	})
})
