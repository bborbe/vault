// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"

	"github.com/bborbe/vault/pkg/ops"
)

type archiveCheckoutFixture struct {
	tempDir     string
	remoteDir   string
	checkoutDir string
	cacheRoot   string
	clock       libtime.CurrentDateTime
	runner      *recordingArchiveGitRunner
}

func newArchiveCheckoutFixture(ctx context.Context) *archiveCheckoutFixture {
	tempDir, err := os.MkdirTemp("", "vault-cli-archive-checkout-test-*")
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

	clock := libtime.NewCurrentDateTime()
	clock.SetNow(libtimetest.ParseDateTime(archiveRulesNow))
	return &archiveCheckoutFixture{
		tempDir:     tempDir,
		remoteDir:   remoteDir,
		checkoutDir: checkoutDir,
		cacheRoot:   cacheRoot,
		clock:       clock,
		runner:      &recordingArchiveGitRunner{inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime())},
	}
}

// seedDirtyCheckout creates an eligible remote page plus a dirty local
// checkout with uncommitted edits and one unpushed local commit.
func (f *archiveCheckoutFixture) seedDirtyCheckout(ctx context.Context) {
	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Tasks", "done.md"),
		archivePageContent("done", "status: completed\ncompleted_date: 2026-12-15\n"),
	)
	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Tasks", "other.md"),
		archivePageContent("other", "status: next\n"),
	)
	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Goals", "Goal A.md"),
		"---\nstatus: completed\n---\n# Goal A\n",
	)
	archiveRunGit(ctx, f.checkoutDir, "add", "-A")
	archiveRunGitEnv(ctx, f.checkoutDir, []string{
		"GIT_AUTHOR_DATE=2026-12-20T10:00:00Z",
		"GIT_COMMITTER_DATE=2026-12-20T10:00:00Z",
	}, "commit", "-m", "seed remote")
	archiveRunGit(ctx, f.checkoutDir, "push", "origin", "main")

	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Tasks", "local.md"),
		archivePageContent("local", "status: next\n"),
	)
	archiveRunGit(ctx, f.checkoutDir, "add", "Tasks/local.md")
	archiveRunGitEnv(ctx, f.checkoutDir, []string{
		"GIT_AUTHOR_DATE=2026-12-22T10:00:00Z",
		"GIT_COMMITTER_DATE=2026-12-22T10:00:00Z",
	}, "commit", "-m", "local unpushed")

	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Tasks", "other.md"),
		archivePageContent("other", "status: next\nedited: true\n"),
	)
	archiveWriteFile(
		filepath.Join(f.checkoutDir, "Goals", "Goal A.md"),
		"---\nstatus: completed\nnote: local edit\n---\n# Goal A\n",
	)
}

func (f *archiveCheckoutFixture) options() ops.ArchiveCleanupOptions {
	return ops.ArchiveCleanupOptions{
		VaultPath:         f.checkoutDir,
		VaultName:         "test",
		TasksDir:          "Tasks",
		GoalsDir:          "Goals",
		Enabled:           true,
		AfterDays:         7,
		MaxPagesPerCommit: 200,
		MaxPagesPerRun:    1000,
		MaxAttempts:       5,
		CacheRoot:         f.cacheRoot,
	}
}

func (f *archiveCheckoutFixture) operation() ops.ArchiveCleanupOperation {
	return ops.NewArchiveCleanupOperation(f.clock, f.runner)
}

func archiveFileBytes(path string) []byte {
	data, err := os.ReadFile(path)
	Expect(err).To(BeNil())
	return data
}

func archiveExpectCheckoutUntouched(
	ctx context.Context,
	f *archiveCheckoutFixture,
	beforeStatus string,
	beforeLog string,
	beforeFiles map[string][]byte,
) {
	Expect(archiveRunGit(ctx, f.checkoutDir, "status", "--porcelain")).
		To(Equal(beforeStatus))
	Expect(archiveRunGit(ctx, f.checkoutDir, "log", "--oneline")).To(Equal(beforeLog))
	for path, expected := range beforeFiles {
		Expect(archiveFileBytes(path)).To(Equal(expected), "file %s changed", path)
	}
	_, statErr := os.Stat(filepath.Join(f.checkoutDir, "Tasks", "archive"))
	Expect(os.IsNotExist(statErr)).To(BeTrue(), "checkout must not see archive before pull")

	for _, call := range f.runner.calls {
		for _, arg := range call.args {
			Expect(arg).NotTo(Equal("reset"))
			Expect(arg).NotTo(Equal("checkout"))
			Expect(arg).NotTo(Equal("clean"))
		}
		if call.dir == f.checkoutDir {
			Expect(archiveIsReadOnlyCall(call.args)).To(BeTrue(), "args: %v", call.args)
		}
	}
}

func archiveExpectCheckoutPulled(
	ctx context.Context,
	f *archiveCheckoutFixture,
	originalDone []byte,
) {
	archiveRunGit(ctx, f.checkoutDir, "pull", "--no-edit", "--no-rebase", "origin", "main")
	_, liveErr := os.Stat(filepath.Join(f.checkoutDir, "Tasks", "done.md"))
	Expect(os.IsNotExist(liveErr)).To(BeTrue())
	archivedPath := filepath.Join(
		f.checkoutDir, "Tasks", "archive", "2026", "12", "15", "done.md",
	)
	Expect(archiveFileBytes(archivedPath)).To(Equal(originalDone))
}

func archiveInstallRejectFirstPushHook(
	ctx context.Context,
	f *archiveCheckoutFixture,
) {
	marker := filepath.Join(f.tempDir, "reject-once-marker")
	hook := "#!/bin/sh\n" +
		"if [ ! -f '" + marker + "' ]; then\n" +
		"  touch '" + marker + "'\n" +
		"  echo 'reject first push' >&2\n" +
		"  exit 1\n" +
		"fi\n" +
		"exit 0\n"
	hookPath := filepath.Join(f.remoteDir, "hooks", "pre-receive")
	Expect(os.WriteFile(hookPath, []byte(hook), 0755)).To(Succeed())
}

var _ = Describe("Archive cleanup checkout safety", func() {
	var (
		ctx context.Context
	)

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive cleanup leaves a dirty checkout untouched and only a pull shows moves", func() {
		f := newArchiveCheckoutFixture(ctx)
		f.seedDirtyCheckout(ctx)

		beforeStatus, beforeLog, beforeFiles, originalDone := archiveCaptureCheckoutState(ctx, f)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		Expect(result.Pushes).To(Equal(1))
		Expect(result.Attempts).To(Equal(1))

		archiveExpectCheckoutUntouched(ctx, f, beforeStatus, beforeLog, beforeFiles)
		archiveExpectCheckoutPulled(ctx, f, originalDone)
	})

	It("Archive cleanup leaves a dirty checkout untouched when the first push is rejected", func() {
		f := newArchiveCheckoutFixture(ctx)
		f.seedDirtyCheckout(ctx)
		archiveInstallRejectFirstPushHook(ctx, f)

		beforeStatus, beforeLog, beforeFiles, originalDone := archiveCaptureCheckoutState(ctx, f)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		Expect(result.Pushes).To(Equal(1))
		Expect(result.Attempts).To(Equal(2))
		Expect(result.Skipped).To(BeEmpty())

		archiveExpectCheckoutUntouched(ctx, f, beforeStatus, beforeLog, beforeFiles)
		archiveExpectCheckoutPulled(ctx, f, originalDone)
	})
})

// archiveCaptureCheckoutState captures the checkout's status, log and seeded
// file bytes, and the original done page, so both untouched-checkout tests
// compare against the same snapshot.
func archiveCaptureCheckoutState(
	ctx context.Context,
	f *archiveCheckoutFixture,
) (string, string, map[string][]byte, []byte) {
	beforeStatus := archiveRunGit(ctx, f.checkoutDir, "status", "--porcelain")
	beforeLog := archiveRunGit(ctx, f.checkoutDir, "log", "--oneline")
	beforeFiles := map[string][]byte{
		filepath.Join(f.checkoutDir, "Tasks", "other.md"):  archiveFileBytes(filepath.Join(f.checkoutDir, "Tasks", "other.md")),
		filepath.Join(f.checkoutDir, "Tasks", "local.md"):  archiveFileBytes(filepath.Join(f.checkoutDir, "Tasks", "local.md")),
		filepath.Join(f.checkoutDir, "Tasks", "done.md"):   archiveFileBytes(filepath.Join(f.checkoutDir, "Tasks", "done.md")),
		filepath.Join(f.checkoutDir, "Goals", "Goal A.md"): archiveFileBytes(filepath.Join(f.checkoutDir, "Goals", "Goal A.md")),
	}
	return beforeStatus, beforeLog, beforeFiles, beforeFiles[filepath.Join(f.checkoutDir, "Tasks", "done.md")]
}
