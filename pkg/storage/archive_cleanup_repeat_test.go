// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"

	"github.com/bborbe/vault/pkg/ops"
)

func archiveMovebackGit(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(
		append(os.Environ(), archiveMovebackIsolationEnv()...),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git %v: %s", args, string(out))
	return strings.TrimSpace(string(out))
}

func archiveMovebackIsolationEnv() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=0",
		"HOME=" + os.TempDir(),
	}
}

var _ = Describe("Archive cleanup repeat idempotency", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
		for _, kv := range archiveMovebackIsolationEnv() {
			key, value, _ := strings.Cut(kv, "=")
			prev, had := os.LookupEnv(key)
			Expect(os.Setenv(key, value)).To(Succeed())
			DeferCleanup(func() {
				if had {
					_ = os.Setenv(key, prev)
				} else {
					_ = os.Unsetenv(key)
				}
			})
		}
	})

	It("Archive cleanup twice leaves the page archived after the second run", func() {
		tempDir := GinkgoT().TempDir()
		remoteDir := filepath.Join(tempDir, "remote.git")
		checkoutDir := filepath.Join(tempDir, "checkout")
		cacheRoot := filepath.Join(tempDir, "cache")

		Expect(os.MkdirAll(remoteDir, 0o750)).To(Succeed())
		archiveMovebackGit(ctx, remoteDir, "init", "--bare", "-b", "main")

		Expect(os.MkdirAll(checkoutDir, 0o750)).To(Succeed())
		archiveMovebackGit(ctx, checkoutDir, "init", "-b", "main")
		Expect(os.WriteFile(
			filepath.Join(checkoutDir, "README.md"),
			[]byte("hi\n"),
			0o600,
		)).To(Succeed())
		archiveMovebackGit(ctx, checkoutDir, "add", "README.md")
		archiveMovebackGit(ctx, checkoutDir, "commit", "-m", "initial")
		archiveMovebackGit(ctx, checkoutDir, "remote", "add", "origin", remoteDir)
		archiveMovebackGit(ctx, checkoutDir, "push", "-u", "origin", "main")

		pagePath := filepath.Join(checkoutDir, "Tasks", "Archived Page.md")
		Expect(os.MkdirAll(filepath.Dir(pagePath), 0o750)).To(Succeed())
		Expect(os.WriteFile(
			pagePath,
			[]byte("---\nstatus: completed\ncompleted_date: 2026-12-15\n---\n# Archived Page\n"),
			0o600,
		)).To(Succeed())
		archiveMovebackGit(ctx, checkoutDir, "add", "-A")
		archiveMovebackGit(ctx, checkoutDir, "commit", "-m", "seed")
		archiveMovebackGit(ctx, checkoutDir, "push", "origin", "main")

		clock := libtime.NewCurrentDateTime()
		clock.SetNow(libtimetest.ParseDateTime("2026-12-23T12:00:00Z"))
		options := ops.ArchiveCleanupOptions{
			VaultPath:         checkoutDir,
			VaultName:         "test",
			TasksDir:          "Tasks",
			GoalsDir:          "Goals",
			Enabled:           true,
			AfterDays:         7,
			MaxPagesPerCommit: 200,
			MaxPagesPerRun:    1000,
			MaxAttempts:       5,
			CacheRoot:         cacheRoot,
		}
		op := ops.NewArchiveCleanupOperation(clock, ops.NewExecArchiveGitRunner())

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

		paths := strings.Split(
			archiveMovebackGit(ctx, remoteDir, "ls-tree", "-r", "--name-only", "HEAD"),
			"\n",
		)
		Expect(paths).To(ContainElement("Tasks/archive/2026/12/15/Archived Page.md"))
		Expect(paths).NotTo(ContainElement("Tasks/Archived Page.md"))
	})
})
