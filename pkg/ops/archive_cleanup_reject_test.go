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
	"strings"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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

// archiveInstallRejectFirstPushHook rejects only the first push to the remote
// and accepts every later push, so a retry after a rejection can land.
func archiveInstallRejectFirstPushHook(ctx context.Context, tempDir, remoteDir string) {
	marker := filepath.Join(tempDir, "reject-once-marker")
	hook := "#!/bin/sh\n" +
		"if [ ! -f '" + marker + "' ]; then\n" +
		"  touch '" + marker + "'\n" +
		"  echo 'reject first push' >&2\n" +
		"  exit 1\n" +
		"fi\n" +
		"exit 0\n"
	hookPath := filepath.Join(remoteDir, "hooks", "pre-receive")
	Expect(os.WriteFile(hookPath, []byte(hook), 0755)).To(Succeed())
}

// archiveGitLogCalls returns the recorded git log invocations in call order.
// archiveGitLogCalls returns the raw history walk calls; the window check uses
// `log --full-history --name-only` and is not a walk.
func archiveGitLogCalls(calls []archiveGitCall) [][]string {
	logs := make([][]string, 0)
	for _, call := range calls {
		if len(call.args) == 0 || call.args[0] != "log" {
			continue
		}
		isRaw := false
		for _, arg := range call.args {
			if arg == "--raw" {
				isRaw = true
				break
			}
		}
		if isRaw {
			logs = append(logs, call.args)
		}
	}
	return logs
}

// archiveGitLogPaths returns the pathspec of one git log call: the arguments
// after the "--" separator.
func archiveGitLogPaths(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			return args[i+1:]
		}
	}
	return nil
}

// archiveCallsAfterFirstPush returns the recorded git calls made after the
// first push call, so a retry's steps can be asserted on their own.
func archiveCallsAfterFirstPush(calls []archiveGitCall) []archiveGitCall {
	for i, call := range calls {
		if len(call.args) > 0 && call.args[0] == "push" {
			return calls[i+1:]
		}
	}
	return nil
}

// archiveGitLogRangeCalls returns the git log calls whose arguments name a
// commit range (`from..to`), the delta walk a retry makes over the new commits.
func archiveGitLogRangeCalls(calls []archiveGitCall) [][]string {
	logs := make([][]string, 0)
	for _, call := range calls {
		if len(call.args) == 0 || call.args[0] != "log" {
			continue
		}
		for _, arg := range call.args {
			if strings.Contains(arg, "..") && !strings.HasPrefix(arg, "--") {
				logs = append(logs, call.args)
				break
			}
		}
	}
	return logs
}

// archiveGitLogWindowCalls returns the git log calls that filter by a time
// window (`--since`), the fallback touched check.
func archiveGitLogWindowCalls(calls []archiveGitCall) [][]string {
	logs := make([][]string, 0)
	for _, call := range calls {
		if len(call.args) == 0 || call.args[0] != "log" {
			continue
		}
		for _, arg := range call.args {
			if strings.HasPrefix(arg, "--since=") {
				logs = append(logs, call.args)
				break
			}
		}
	}
	return logs
}

// archiveGitLogFirstParentCalls returns the git log calls that list the
// first-parent history, the grid resolver's commit listing.
func archiveGitLogFirstParentCalls(calls []archiveGitCall) [][]string {
	logs := make([][]string, 0)
	for _, call := range calls {
		if len(call.args) == 0 || call.args[0] != "log" {
			continue
		}
		for _, arg := range call.args {
			if arg == "--first-parent" {
				logs = append(logs, call.args)
				break
			}
		}
	}
	return logs
}

// archiveRemoteHeadParent returns the parent commit of the remote HEAD.
func archiveRemoteHeadParent(ctx context.Context, remoteDir string) string {
	out := archiveRunGitEnv(ctx, remoteDir, nil, "rev-list", "--parents", "-n", "1", "HEAD")
	fields := strings.Fields(out)
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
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

		runner := &archiveFailingPushRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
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

var _ = Describe("Archive cleanup rejected push recheck", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It(
		"Archive rejected push retry reuses the fallback finish time without a second history walk",
		func() {
			f := newArchiveRulesFixture(ctx)
			f.writePage("fallback", "status: in_progress\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "started")
			content := f.writePage("fallback", "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
			f.push(ctx)
			archiveInstallRejectFirstPushHook(ctx, f.tempDir, f.remoteDir)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			Expect(result.Pushes).To(Equal(1))
			Expect(result.Attempts).To(Equal(2))
			logCalls := archiveGitLogCalls(f.runner.calls)
			Expect(logCalls).To(HaveLen(1))
			Expect(archiveGitLogPaths(logCalls[0])).To(Equal([]string{
				":(literal)25 Tasks/fallback.md",
			}))
			retryCalls := archiveCallsAfterFirstPush(f.runner.calls)
			Expect(archiveGitLogCalls(retryCalls)).To(BeEmpty())
			Expect(archiveGitLogFirstParentCalls(retryCalls)).To(BeEmpty())
			expectArchiveMoved(ctx, f, "fallback", content, "2026/12/15")
		},
	)

	It("Archive rejected push retry walks the history only for the changed fallback page", func() {
		f := newArchiveRulesFixture(ctx)
		f.writePage("changed", "status: in_progress\n")
		f.writePage("stable", "status: in_progress\n")
		f.commit(ctx, "2026-12-10T10:00:00Z", "started")
		changedContent := f.writePage("changed", "status: completed\n")
		stableContent := f.writePage("stable", "status: completed\n")
		f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
		f.push(ctx)

		triggered := false
		trigger := &archiveTriggerPushRunner{
			inner: f.runner,
			trigger: func() {
				if triggered {
					return
				}
				triggered = true
				changedContent = f.writePage("changed", "status: completed\nnote: edited\n")
				f.commit(ctx, "2026-12-16T11:00:00Z", "edit changed")
				f.push(ctx)
			},
		}
		operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

		result, err := operation.Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(triggered).To(BeTrue())
		Expect(result.Moved).To(Equal(2))
		Expect(result.Pushes).To(Equal(1))
		Expect(result.Attempts).To(Equal(2))

		logCalls := archiveGitLogCalls(f.runner.calls)
		Expect(logCalls).To(HaveLen(2))
		Expect(archiveGitLogPaths(logCalls[0])).To(Equal([]string{
			":(literal)25 Tasks/changed.md", ":(literal)25 Tasks/stable.md",
		}))
		Expect(archiveGitLogPaths(logCalls[1])).To(Equal([]string{
			":(literal)25 Tasks/changed.md",
		}))
		retryLogCalls := archiveGitLogCalls(archiveCallsAfterFirstPush(f.runner.calls))
		Expect(retryLogCalls).To(HaveLen(1))
		Expect(archiveGitLogPaths(retryLogCalls[0])).To(Equal([]string{
			":(literal)25 Tasks/changed.md",
		}))
		expectArchiveMoved(ctx, f, "changed", changedContent, "2026/12/15")
		expectArchiveMoved(ctx, f, "stable", stableContent, "2026/12/15")
	})

	It("Archive rejected push retry keeps a page live when its goal is reopened", func() {
		f := newArchiveRulesFixture(ctx)
		f.writeGoal("Goal A", "completed")
		content := f.writePage(
			"done",
			"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
		)
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		triggered := false
		trigger := &archiveTriggerPushRunner{
			inner: f.runner,
			trigger: func() {
				if triggered {
					return
				}
				triggered = true
				f.writeGoal("Goal A", "in_progress")
				f.commit(ctx, "2026-12-23T11:00:00Z", "reopen goal")
				f.push(ctx)
			},
		}
		operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

		result, err := operation.Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(triggered).To(BeTrue())
		Expect(result.Moved).To(Equal(0))
		Expect(result.Pushes).To(Equal(0))
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal("done"))
		Expect(result.Skipped[0].Reason).To(ContainSubstring("no longer eligible"))
		expectArchiveNotMoved(ctx, f, "done", content)
	})

	It("Archive rejected push retry skips a page whose goal becomes ambiguous", func() {
		f := newArchiveRulesFixture(ctx)
		archiveWriteFile(
			filepath.Join(f.checkoutDir, "24 Goals", "2026", "Q1", "Goal A.md"),
			"---\nstatus: completed\n---\n# Goal A\n",
		)
		content := f.writePage(
			"done",
			"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
		)
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		triggered := false
		trigger := &archiveTriggerPushRunner{
			inner: f.runner,
			trigger: func() {
				if triggered {
					return
				}
				triggered = true
				archiveWriteFile(
					filepath.Join(f.checkoutDir, "24 Goals", "2026", "Q2", "Goal A.md"),
					"---\nstatus: completed\n---\n# Goal A\n",
				)
				f.commit(ctx, "2026-12-23T11:00:00Z", "duplicate goal name")
				f.push(ctx)
			},
		}
		operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

		result, err := operation.Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(triggered).To(BeTrue())
		Expect(result.Moved).To(Equal(0))
		Expect(result.Pushes).To(Equal(0))
		Expect(result.Skipped).To(HaveLen(1))
		Expect(result.Skipped[0].Name).To(Equal("done"))
		Expect(result.Skipped[0].Reason).To(ContainSubstring("ambiguous goal link"))
		expectArchiveNotMoved(ctx, f, "done", content)
	})

	It(
		"Archive resolves the finish time of a fallback page whose name has glob characters",
		func() {
			f := newArchiveRulesFixture(ctx)
			name := "draft [WIP]"
			f.writePage(name, "status: in_progress\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "started")
			content := f.writePage(name, "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			logCalls := archiveGitLogCalls(f.runner.calls)
			Expect(logCalls).To(HaveLen(1))
			Expect(archiveGitLogPaths(logCalls[0])).To(Equal([]string{
				":(literal)25 Tasks/" + name + ".md",
			}))
			for _, call := range logCalls {
				pathspecs := archiveGitLogPaths(call)
				Expect(pathspecs).To(ContainElement(":(literal)25 Tasks/" + name + ".md"))
				for _, pathspec := range pathspecs {
					Expect(strings.HasPrefix(pathspec, ":(literal)")).To(BeTrue(), pathspec)
				}
			}
			expectArchiveMoved(ctx, f, name, content, "2026/12/15")
		},
	)

	It(
		"Archive rejected push retry re-evaluates a later batch without a second history walk",
		func() {
			f := newArchiveRulesFixture(ctx)
			f.writePage("alpha", "status: in_progress\n")
			f.writePage("beta", "status: in_progress\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "started")
			alphaContent := f.writePage("alpha", "status: completed\n")
			betaContent := f.writePage("beta", "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
			f.push(ctx)
			archiveInstallRejectFirstPushHook(ctx, f.tempDir, f.remoteDir)

			options := f.options()
			options.MaxPagesPerCommit = 1
			result, err := f.operation().Execute(ctx, options)
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(2))
			Expect(result.Pushes).To(Equal(2))
			Expect(result.Attempts).To(Equal(3))
			Expect(archiveGitLogCalls(f.runner.calls)).To(HaveLen(1))
			Expect(
				archiveGitLogCalls(archiveCallsAfterFirstPush(f.runner.calls)),
			).To(BeEmpty())
			expectArchiveMoved(ctx, f, "alpha", alphaContent, "2026/12/15")
			expectArchiveMoved(ctx, f, "beta", betaContent, "2026/12/15")
		},
	)

	It(
		"Archive rejected push retry re-fetches the new head and re-applies the batch without a history walk",
		func() {
			f := newArchiveRulesFixture(ctx)
			f.writePage("fallback", "status: in_progress\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "started")
			content := f.writePage("fallback", "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
			f.writePage("open", "status: in_progress\n")
			f.commit(ctx, "2026-12-20T10:00:00Z", "open referrer")
			f.push(ctx)
			oldHead := archiveRemoteHead(ctx, f.remoteDir)
			openSHA := archiveRunGit(ctx, f.checkoutDir, "rev-parse", "HEAD:25 Tasks/open.md")

			var concurrentHead string
			triggered := false
			trigger := &archiveTriggerPushRunner{
				inner: f.runner,
				trigger: func() {
					if triggered {
						return
					}
					triggered = true
					f.writePage("concurrent", "status: in_progress\n")
					concurrentHead = f.commit(ctx, "2026-12-23T11:30:00Z", "concurrent commit")
					f.push(ctx)
				},
			}
			operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

			result, err := operation.Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(triggered).To(BeTrue())
			Expect(result.Attempts).To(Equal(2))
			Expect(result.Moved).To(Equal(1))
			Expect(result.Pushes).To(Equal(1))

			// The retry rebuilt the commit on the head the concurrent commit created.
			Expect(archiveRemoteHeadParent(ctx, f.remoteDir)).To(Equal(concurrentHead))
			expectArchiveMoved(ctx, f, "fallback", content, "2026/12/15")

			retryCalls := archiveCallsAfterFirstPush(f.runner.calls)
			Expect(retryCalls).NotTo(BeEmpty())
			// No full history walk and no touched walk on the retry: only the
			// range walk over the commits between the two heads.
			Expect(archiveGitLogCalls(retryCalls)).To(BeEmpty())
			Expect(archiveGitLogFirstParentCalls(retryCalls)).To(BeEmpty())
			Expect(archiveGitLogWindowCalls(retryCalls)).To(BeEmpty())
			rangeCalls := archiveGitLogRangeCalls(retryCalls)
			Expect(rangeCalls).To(HaveLen(1))
			Expect(rangeCalls[0]).To(ContainElement(oldHead + ".." + concurrentHead))
			// The protected names were carried, not re-read: the unchanged
			// referrer blob is never requested on the retry.
			for _, call := range retryCalls {
				if len(call.args) == 0 || call.args[0] != "cat-file" {
					continue
				}
				Expect(string(call.stdin)).NotTo(ContainSubstring(openSHA))
			}
		},
	)

	It("Archive rejected push retry keeps a page live when an open referrer names it", func() {
		f := newArchiveRulesFixture(ctx)
		content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
		f.writePage("ref", "status: in_progress\n")
		f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
		f.push(ctx)

		triggered := false
		trigger := &archiveTriggerPushRunner{
			inner: f.runner,
			trigger: func() {
				if triggered {
					return
				}
				triggered = true
				f.writePage("ref", "status: in_progress\nblocked_by:\n  - \"[[done]]\"\n")
				f.commit(ctx, "2026-12-23T11:30:00Z", "referrer names done")
				f.push(ctx)
			},
		}
		operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

		result, err := operation.Execute(ctx, f.options())
		Expect(err).To(BeNil())
		Expect(triggered).To(BeTrue())
		Expect(result.Moved).To(Equal(0))
		Expect(result.Pushes).To(Equal(0))
		Expect(result.Kept).To(HaveLen(1))
		Expect(result.Kept[0].Name).To(Equal("done"))
		Expect(
			result.Kept[0].Reason,
		).To(ContainSubstring("named by open task \"ref\" (blocked_by)"))
		Expect(result.Skipped).To(BeEmpty())
		expectArchiveNotMoved(ctx, f, "done", content)
	})

	It(
		"Archive rejected push retry drops a fallback page touched inside the window by a commit in the range",
		func() {
			f := newArchiveRulesFixture(ctx)
			f.writePage("fallback", "status: in_progress\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "started")
			content := f.writePage("fallback", "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "completed")
			f.push(ctx)

			triggered := false
			trigger := &archiveTriggerPushRunner{
				inner: f.runner,
				trigger: func() {
					if triggered {
						return
					}
					triggered = true
					// One commit inside the window edits the page and a second
					// reverts it to the same blob, so only the window check can
					// see the touch.
					f.writePage("fallback", "status: completed\nnote: touched\n")
					f.commit(ctx, "2026-12-23T11:20:00Z", "touch fallback")
					f.writeRawPage("fallback", string(content))
					f.commit(ctx, "2026-12-23T11:30:00Z", "revert fallback")
					f.push(ctx)
				},
			}
			operation := ops.NewArchiveCleanupOperation(f.clock, trigger)

			result, err := operation.Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(triggered).To(BeTrue())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Pushes).To(Equal(0))
			Expect(result.Skipped).To(HaveLen(1))
			Expect(result.Skipped[0].Name).To(Equal("fallback"))
			Expect(result.Skipped[0].Reason).To(ContainSubstring("no longer eligible"))
			expectArchiveNotMoved(ctx, f, "fallback", content)
		},
	)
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
