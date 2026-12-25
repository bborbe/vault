// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/ops"
)

// archiveFailingPushRunner fails the push command with a real exit 128 and
// sanitized stderr, modelling an authentication failure as the exec runner
// returns it.
type archiveFailingPushRunner struct {
	inner ops.ArchiveGitRunner
}

func (r *archiveFailingPushRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	if len(args) > 0 && args[0] == "push" {
		cmd := exec.CommandContext(
			ctx, "sh", "-c",
			"echo 'fatal: Authentication failed for https://example.com/repo.git' >&2; exit 128",
		)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.Bytes(), stderr.Bytes(), err
	}
	return r.inner.Run(ctx, dir, env, stdin, args...)
}

func archiveInstallRejectingHook(f *archiveRulesFixture) {
	hookPath := filepath.Join(f.remoteDir, "hooks", "pre-receive")
	hook := "#!/bin/sh\necho 'reject all pushes' >&2\nexit 1\n"
	Expect(os.WriteFile(hookPath, []byte(hook), 0755)).To(Succeed())
}

var _ = Describe("Archive cleanup rejecting remote", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive returns an error for a non-rejection push failure", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		runner := &archiveFailingPushRunner{inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime())}
		operation := ops.NewArchiveCleanupOperation(f.clock, runner)
		_, err := operation.Execute(ctx, f.options())
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("Authentication failed"))
		Expect(err.Error()).To(ContainSubstring("https://example.com/repo.git"))

		paths := archiveRemotePaths(ctx, f.remoteDir)
		Expect(paths).To(ContainElement("25 Tasks/done.md"))
		blob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/done.md")
		Expect(ok).To(BeTrue())
		Expect(blob).To(Equal(content))
	})

	It("Archive stops after the configured five-attempt limit and skips the page", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)
		archiveInstallRejectingHook(f)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Attempts).To(Equal(5))
		Expect(result.Moved).To(Equal(0))
		Expect(result.Pushes).To(Equal(0))
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal("done"))
		Expect(result.Skipped[0].Reason).To(Equal("push rejected after 5 attempts"))

		paths := archiveRemotePaths(ctx, f.remoteDir)
		Expect(paths).To(ContainElement("25 Tasks/done.md"))
		for _, entryPath := range paths {
			Expect(entryPath).NotTo(HavePrefix("25 Tasks/archive/"))
		}
	})

	It("Archive stops after a configured two-attempt limit and skips the page", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)
		archiveInstallRejectingHook(f)

		options := f.options()
		options.MaxAttempts = 2
		result, err := f.operation().Execute(ctx, options)
		Expect(err).To(BeNil())
		Expect(result.Attempts).To(Equal(2))
		Expect(result.Moved).To(Equal(0))
		Expect(result.Pushes).To(Equal(0))
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal("done"))
		Expect(result.Skipped[0].Reason).To(Equal("push rejected after 2 attempts"))

		paths := archiveRemotePaths(ctx, f.remoteDir)
		Expect(paths).To(ContainElement("25 Tasks/done.md"))
		for _, entryPath := range paths {
			Expect(entryPath).NotTo(HavePrefix("25 Tasks/archive/"))
		}
	})

})

var _ = Describe("Archive cleanup clean remote", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive run with no failed pushes returns no error", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		Expect(result.Skipped).To(BeEmpty())
		Expect(result.Attempts).To(Equal(1))
	})

	It("Archive ignores pages nested below the tasks directory", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		// A page already under a nested subdirectory is never a candidate.
		archiveWriteFile(
			filepath.Join(f.checkoutDir, "25 Tasks", "nested", "inner.md"),
			archivePageContent("inner", "status: completed\ncompleted_date: 2026-12-15\n"),
		)
		f.commit(ctx, "2026-12-20T10:00:00Z", "nested")
		f.push(ctx)

		result, err := f.operation().Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(result.Moved).To(Equal(1))
		Expect(result.Moves).To(HaveLen(1))
		Expect(result.Moves[0].Name).To(Equal("done"))
		paths := archiveRemotePaths(ctx, f.remoteDir)
		Expect(paths).To(ContainElement("25 Tasks/nested/inner.md"))
		Expect(paths).NotTo(ContainElement("25 Tasks/archive/2026/12/15/inner.md"))
	})
})
