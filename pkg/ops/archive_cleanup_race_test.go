// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

// archiveTriggerPushRunner invokes a callback just before the first push call.
type archiveTriggerPushRunner struct {
	inner     ops.ArchiveGitRunner
	trigger   func()
	triggered bool
}

func (r *archiveTriggerPushRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	if !r.triggered && len(args) > 0 && args[0] == "push" {
		r.triggered = true
		r.trigger()
	}
	return r.inner.Run(ctx, dir, env, stdin, args...)
}

func archiveAssertNoForcePush(calls []archiveGitCall) {
	for _, call := range calls {
		if len(call.args) == 0 || call.args[0] != "push" {
			continue
		}
		for _, arg := range call.args {
			Expect(arg).NotTo(Equal("-f"))
			Expect(strings.HasPrefix(arg, "--force")).To(BeFalse(), "force flag %q", arg)
			Expect(strings.HasPrefix(arg, "+")).To(BeFalse(), "force refspec %q", arg)
		}
	}
}

var _ = Describe("Archive cleanup two runner race", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive second runner drops pages the first runner moved", func() {
		tempDir, err := os.MkdirTemp("", "vault-cli-archive-race-test-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(tempDir) })

		remoteDir := filepath.Join(tempDir, "remote.git")
		checkoutDir := filepath.Join(tempDir, "checkout")
		cacheRoot1 := filepath.Join(tempDir, "cache1")
		cacheRoot2 := filepath.Join(tempDir, "cache2")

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

		original := map[string][]byte{}
		for _, name := range []string{"alpha", "beta", "gamma", "delta"} {
			content := []byte(archivePageContent(
				name,
				"status: completed\ncompleted_date: 2026-12-15\n",
			))
			original[name] = content
			archiveWriteFile(
				filepath.Join(checkoutDir, "Tasks", name+".md"),
				string(content),
			)
		}
		archiveRunGit(ctx, checkoutDir, "add", "-A")
		archiveRunGitEnv(ctx, checkoutDir, []string{
			"GIT_AUTHOR_DATE=2026-12-20T10:00:00Z",
			"GIT_COMMITTER_DATE=2026-12-20T10:00:00Z",
		}, "commit", "-m", "seed")
		archiveRunGit(ctx, checkoutDir, "push", "origin", "main")

		oldHead := archiveRemoteHead(ctx, remoteDir)
		oldCount := archiveRemoteCommitCount(ctx, remoteDir)

		clock := libtime.NewCurrentDateTime()
		clock.SetNow(libtimetest.ParseDateTime(archiveRulesNow))

		runner1 := &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		runner1Op := ops.NewArchiveCleanupOperation(clock, runner1)
		options1 := ops.ArchiveCleanupOptions{
			VaultPath:              checkoutDir,
			VaultName:              "test",
			TasksDir:               "Tasks",
			GoalsDir:               "Goals",
			Enabled:                true,
			AfterDays:              7,
			MaxPagesPerCommit:      200,
			MaxPagesPerRun:         4,
			FallbackMaxPagesPerRun: 1000,
			MaxAttempts:            5,
			CacheRoot:              cacheRoot1,
		}

		var runner1Result ops.ArchiveCleanupResult
		var runner1Err error
		runner2Rec := &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		runner2Trigger := &archiveTriggerPushRunner{
			inner: runner2Rec,
			trigger: func() {
				runner1Result, runner1Err = runner1Op.Execute(ctx, options1)
			},
		}
		runner2Op := ops.NewArchiveCleanupOperation(clock, runner2Trigger)
		options2 := options1
		options2.CacheRoot = cacheRoot2
		options2.MaxPagesPerRun = 3

		runner2Result, runner2Err := runner2Op.Execute(ctx, options2)

		Expect(runner1Err).To(BeNil())
		Expect(runner1Result.Moved).To(Equal(4))
		Expect(runner1Result.Pushes).To(Equal(1))
		Expect(runner1Result.Attempts).To(Equal(1))

		Expect(runner2Err).To(BeNil())
		Expect(runner2Result.Moved).To(Equal(0))
		Expect(runner2Result.Pushes).To(Equal(0))
		Expect(runner2Result.Attempts).To(Equal(1))
		Expect(runner2Result.Skipped).To(HaveLen(3))
		for _, skipped := range runner2Result.Skipped {
			Expect(skipped.Reason).To(ContainSubstring("no longer eligible"))
		}

		archiveAssertNoForcePush(runner1.calls)
		archiveAssertNoForcePush(runner2Rec.calls)

		newHead := archiveRemoteHead(ctx, remoteDir)
		Expect(newHead).NotTo(Equal(oldHead))
		Expect(archiveRemoteCommitCount(ctx, remoteDir)).To(Equal(oldCount + 1))
		archiveRunGit(ctx, remoteDir, "merge-base", "--is-ancestor", oldHead, newHead)
		Expect(archiveRunGit(ctx, remoteDir, "rev-list", "--merges", "HEAD")).To(BeEmpty())

		nameStatus := archiveRunGit(
			ctx, remoteDir, "show", "--name-status", "--format=", newHead,
		)
		lines := strings.Split(strings.TrimSpace(nameStatus), "\n")
		Expect(lines).To(HaveLen(4))
		seen := map[string]bool{}
		for _, line := range lines {
			parts := strings.Split(line, "\t")
			Expect(parts).To(HaveLen(3), "line: %q", line)
			Expect(parts[0]).To(HavePrefix("R"))
			Expect(parts[1]).To(HavePrefix("Tasks/"))
			Expect(parts[2]).To(HavePrefix("Tasks/archive/2026/12/15/"))
			Expect(filepath.Base(parts[1])).To(Equal(filepath.Base(parts[2])))
			seen[filepath.Base(parts[1])] = true
		}
		Expect(seen).To(Equal(map[string]bool{
			"alpha.md": true, "beta.md": true, "gamma.md": true, "delta.md": true,
		}))

		paths := archiveRemotePaths(ctx, remoteDir)
		for name, content := range original {
			Expect(paths).NotTo(ContainElement("Tasks/" + name + ".md"))
			archivePath := "Tasks/archive/2026/12/15/" + name + ".md"
			Expect(paths).To(ContainElement(archivePath))
			blob, ok := archiveRemoteBlob(ctx, remoteDir, archivePath)
			Expect(ok).To(BeTrue())
			Expect(blob).To(Equal(content))
		}

		checkoutPaths := archiveRunGit(ctx, checkoutDir, "ls-tree", "-r", "--name-only", "HEAD")
		Expect(checkoutPaths).NotTo(ContainSubstring("Tasks/archive/"))

		archiveRunGit(ctx, checkoutDir, "pull", "--ff-only", "origin", "main")
		for name, content := range original {
			_, liveErr := os.Stat(filepath.Join(checkoutDir, "Tasks", name+".md"))
			Expect(os.IsNotExist(liveErr)).To(BeTrue())
			archived := filepath.Join(
				checkoutDir, "Tasks", "archive", "2026", "12", "15", name+".md",
			)
			Expect(archiveFileBytes(archived)).To(Equal(content))
		}
	})
})
