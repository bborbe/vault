// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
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

const archiveRulesNow = "2026-12-23T12:00:00Z"

type archiveRulesFixture struct {
	tempDir     string
	remoteDir   string
	checkoutDir string
	cacheRoot   string
	clock       libtime.CurrentDateTime
	runner      *recordingArchiveGitRunner
}

func newArchiveRulesFixture(ctx context.Context) *archiveRulesFixture {
	tempDir, err := os.MkdirTemp("", "vault-cli-archive-rules-test-*")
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
	return &archiveRulesFixture{
		tempDir:     tempDir,
		remoteDir:   remoteDir,
		checkoutDir: checkoutDir,
		cacheRoot:   cacheRoot,
		clock:       clock,
		runner: &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		},
	}
}

func archiveRunGitEnv(ctx context.Context, dir string, env []string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(
		append(archiveCleanGitEnv(os.Environ()), archiveGitIsolationEnv()...),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git %v: %s", args, string(out))
	return strings.TrimSpace(string(out))
}

func archiveWriteFile(path, content string) {
	Expect(os.MkdirAll(filepath.Dir(path), 0750)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
}

func archivePageContent(name, frontmatter string) string {
	return "---\n" + frontmatter + "---\n# " + name + "\n\nbody of " + name + "\n"
}

func (f *archiveRulesFixture) writePage(name, frontmatter string) []byte {
	content := []byte(archivePageContent(name, frontmatter))
	archiveWriteFile(filepath.Join(f.checkoutDir, "25 Tasks", name+".md"), string(content))
	return content
}

func (f *archiveRulesFixture) writeRawPage(name, content string) {
	archiveWriteFile(filepath.Join(f.checkoutDir, "25 Tasks", name+".md"), content)
}

func (f *archiveRulesFixture) writeGoal(name, status string) {
	content := "---\nstatus: " + status + "\n---\n# " + name + "\n"
	archiveWriteFile(filepath.Join(f.checkoutDir, "24 Goals", name+".md"), content)
}

func (f *archiveRulesFixture) commit(ctx context.Context, date, message string) string {
	archiveRunGit(ctx, f.checkoutDir, "add", "-A")
	archiveRunGitEnv(ctx, f.checkoutDir, []string{
		"GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_DATE=" + date,
	}, "commit", "-m", message, "--allow-empty")
	return archiveRunGit(ctx, f.checkoutDir, "rev-parse", "HEAD")
}

func (f *archiveRulesFixture) push(ctx context.Context) {
	archiveRunGit(ctx, f.checkoutDir, "push", "origin", "main")
}

func (f *archiveRulesFixture) options() ops.ArchiveCleanupOptions {
	return ops.ArchiveCleanupOptions{
		VaultPath:              f.checkoutDir,
		VaultName:              "test",
		TasksDir:               "25 Tasks",
		GoalsDir:               "24 Goals",
		TopicsDir:              "23 Topics",
		Enabled:                true,
		AfterDays:              7,
		MaxPagesPerCommit:      200,
		MaxPagesPerRun:         1000,
		FallbackMaxPagesPerRun: 1000,
		MaxAttempts:            5,
		CacheRoot:              f.cacheRoot,
	}
}

func (f *archiveRulesFixture) operation() ops.ArchiveCleanupOperation {
	return ops.NewArchiveCleanupOperation(f.clock, f.runner)
}

func archiveRemotePaths(ctx context.Context, remoteDir string) []string {
	// -z keeps non-ASCII paths unquoted, matching what the cleanup writes.
	out := archiveRunGitEnv(ctx, remoteDir, nil, "ls-tree", "-r", "--name-only", "-z", "HEAD")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\x00")
}

func archiveRemoteBlob(ctx context.Context, remoteDir, relPath string) ([]byte, bool) {
	cmd := exec.CommandContext(ctx, "git", "cat-file", "blob", "HEAD:"+relPath)
	cmd.Dir = remoteDir
	cmd.Env = append(archiveCleanGitEnv(os.Environ()), archiveGitIsolationEnv()...)
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

func archiveRemoteHead(ctx context.Context, remoteDir string) string {
	return archiveRunGitEnv(ctx, remoteDir, nil, "rev-parse", "HEAD")
}

func archiveRemoteCommitCount(ctx context.Context, remoteDir string) int {
	out := archiveRunGitEnv(ctx, remoteDir, nil, "rev-list", "--count", "HEAD")
	count, err := strconv.Atoi(out)
	Expect(err).To(BeNil())
	return count
}

func expectArchiveMoved(
	ctx context.Context,
	f *archiveRulesFixture,
	name string,
	content []byte,
	archiveDate string,
) {
	paths := archiveRemotePaths(ctx, f.remoteDir)
	Expect(paths).NotTo(ContainElement("25 Tasks/" + name + ".md"))
	archivePath := "25 Tasks/archive/" + archiveDate + "/" + name + ".md"
	Expect(paths).To(ContainElement(archivePath))
	blob, ok := archiveRemoteBlob(ctx, f.remoteDir, archivePath)
	Expect(ok).To(BeTrue())
	Expect(blob).To(Equal(content))
}

func expectArchiveNotMoved(
	ctx context.Context,
	f *archiveRulesFixture,
	name string,
	content []byte,
) {
	paths := archiveRemotePaths(ctx, f.remoteDir)
	Expect(paths).To(ContainElement("25 Tasks/" + name + ".md"))
	for _, entryPath := range paths {
		if strings.HasPrefix(entryPath, "25 Tasks/archive/") {
			Expect(filepath.Base(entryPath)).NotTo(Equal(name + ".md"))
		}
	}
	blob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/"+name+".md")
	Expect(ok).To(BeTrue())
	Expect(blob).To(Equal(content))
}

var _ = Describe("Archive cleanup eligibility rules", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	Context("Archive terminal status and age", func() {
		It("Archive moves completed page 8 days ago with completed goal", func() {
			f := newArchiveRulesFixture(ctx)
			f.writeGoal("Goal A", "completed")
			content := f.writePage(
				"done",
				"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			Expect(result.Pushes).To(Equal(1))
			Expect(result.Attempts).To(Equal(1))
			Expect(result.Moves).To(Equal([]ops.ArchiveMove{{
				Name:       "done",
				From:       "done.md",
				To:         "archive/2026/12/15/done.md",
				FinishDate: "2026-12-15",
			}}))
			expectArchiveMoved(ctx, f, "done", content, "2026/12/15")
		})

		It("Archive leaves page completed 6 days ago", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"recent",
				"status: completed\ncompleted_date: 2026-12-17\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "recent", content)
		})

		It("Archive leaves page completed exactly 7 days ago", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"exact",
				"status: completed\ncompleted_date: \"2026-12-16T12:00:00Z\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "exact", content)
		})

		It("Archive moves aborted page 8 days ago with aborted goal", func() {
			f := newArchiveRulesFixture(ctx)
			f.writeGoal("Goal A", "aborted")
			content := f.writePage(
				"cancelled",
				"status: aborted\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, "cancelled", content, "2026/12/15")
		})

		It("Archive leaves in progress page 30 days old", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"working",
				"status: in_progress\ncompleted_date: 2026-11-23\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "working", content)
		})

		It("Archive leaves hold page 30 days old", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"paused",
				"status: hold\ncompleted_date: 2026-11-23\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "paused", content)
		})
	})

	Context("Archive goal rules", func() {
		It("Archive leaves page whose goal is in progress", func() {
			f := newArchiveRulesFixture(ctx)
			f.writeGoal("Goal A", "in_progress")
			content := f.writePage(
				"waiting-goal",
				"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "waiting-goal", content)
		})

		It("Archive leaves page whose goal file is missing", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"missing-goal",
				"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[No Such Goal]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "missing-goal", content)
		})

		It("Archive moves page with no goals", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"no-goals",
				"status: completed\ncompleted_date: 2026-12-15\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, "no-goals", content, "2026/12/15")
		})
	})

	Context("Archive lock and recurring rules", func() {
		It("Archive leaves page with a live future lock", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"locked-future",
				"status: completed\ncompleted_date: 2026-12-15\nlock_id: abc\nlock_valid_until: 2026-12-23T13:00:00Z\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "locked-future", content)
		})

		It("Archive leaves page with an unparseable lock expiry", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"locked-bad",
				"status: completed\ncompleted_date: 2026-12-15\nlock_id: abc\nlock_valid_until: not-a-time\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "locked-bad", content)
		})

		It("Archive moves page whose lock expired two hours ago", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"locked-past",
				"status: completed\ncompleted_date: 2026-12-15\nlock_id: abc\nlock_valid_until: 2026-12-23T10:00:00Z\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, "locked-past", content, "2026/12/15")
		})

		It("Archive keeps a page live when two goal pages share its goal name", func() {
			f := newArchiveRulesFixture(ctx)
			archiveWriteFile(
				filepath.Join(f.checkoutDir, "24 Goals", "2026", "Q1", "Shared.md"),
				"---\nstatus: completed\n---\n# Shared\n",
			)
			archiveWriteFile(
				filepath.Join(f.checkoutDir, "24 Goals", "2026", "Q2", "Shared.md"),
				"---\nstatus: next\n---\n# Shared\n",
			)
			content := f.writePage(
				"ambiguous-goal",
				"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Shared]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Skipped).To(HaveLen(1))
			Expect(result.Skipped[0].Name).To(Equal("ambiguous-goal"))
			Expect(result.Skipped[0].Reason).To(ContainSubstring("ambiguous goal link"))
			expectArchiveNotMoved(ctx, f, "ambiguous-goal", content)
		})

		It("Archive leaves recurring page 30 days old", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage(
				"recurring",
				"status: completed\ncompleted_date: 2026-11-23\nrecurring: daily\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			expectArchiveNotMoved(ctx, f, "recurring", content)
		})
	})

	Context("Archive destination collision", func() {
		It(
			"Archive skips live page when the archive already holds a page of the same name",
			func() {
				f := newArchiveRulesFixture(ctx)
				archivedContent := "---\nstatus: completed\ncompleted_date: 2026-12-01\n---\n# done\n\nold archived body\n"
				archiveWriteFile(
					filepath.Join(
						f.checkoutDir,
						"25 Tasks",
						"archive",
						"2026",
						"12",
						"15",
						"done.md",
					),
					archivedContent,
				)
				liveContent := f.writePage(
					"done",
					"status: completed\ncompleted_date: 2026-12-15\n",
				)
				f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
				f.push(ctx)
				beforeHead := archiveRemoteHead(ctx, f.remoteDir)

				result, err := f.operation().Execute(ctx, f.options())
				Expect(err).To(BeNil())
				Expect(result.Moved).To(Equal(0))
				Expect(result.Pushes).To(Equal(0))
				Expect(result.Skipped).To(HaveLen(1))
				Expect(result.Skipped[0].Name).To(Equal("done"))
				Expect(result.Skipped[0].Reason).To(ContainSubstring("already exists"))

				Expect(archiveRemoteHead(ctx, f.remoteDir)).To(Equal(beforeHead))
				paths := archiveRemotePaths(ctx, f.remoteDir)
				Expect(paths).To(ContainElement("25 Tasks/done.md"))
				liveBlob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/done.md")
				Expect(ok).To(BeTrue())
				Expect(liveBlob).To(Equal(liveContent))
				archivedBlob, ok := archiveRemoteBlob(
					ctx,
					f.remoteDir,
					"25 Tasks/archive/2026/12/15/done.md",
				)
				Expect(ok).To(BeTrue())
				Expect(string(archivedBlob)).To(Equal(archivedContent))
			},
		)

		It("Archive skips live page when another archive folder holds the same name", func() {
			f := newArchiveRulesFixture(ctx)
			archivedContent := "---\nstatus: completed\ncompleted_date: 2026-11-01\n---\n# done\n\nolder archived body\n"
			archiveWriteFile(
				filepath.Join(f.checkoutDir, "25 Tasks", "archive", "2026", "11", "01", "done.md"),
				archivedContent,
			)
			liveContent := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)
			beforeHead := archiveRemoteHead(ctx, f.remoteDir)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Pushes).To(Equal(0))
			Expect(result.Skipped).To(HaveLen(1))
			Expect(result.Skipped[0].Name).To(Equal("done"))
			Expect(result.Skipped[0].Reason).To(ContainSubstring("same name"))

			Expect(archiveRemoteHead(ctx, f.remoteDir)).To(Equal(beforeHead))
			paths := archiveRemotePaths(ctx, f.remoteDir)
			Expect(paths).To(ContainElement("25 Tasks/done.md"))
			Expect(paths).NotTo(ContainElement("25 Tasks/archive/2026/12/15/done.md"))
			liveBlob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/done.md")
			Expect(ok).To(BeTrue())
			Expect(liveBlob).To(Equal(liveContent))
			archivedBlob, ok := archiveRemoteBlob(
				ctx,
				f.remoteDir,
				"25 Tasks/archive/2026/11/01/done.md",
			)
			Expect(ok).To(BeTrue())
			Expect(string(archivedBlob)).To(Equal(archivedContent))
		})
	})

	Context("Archive open-page references", func() {
		It("Archive keeps a page named as blocker by an open task", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			f.writePage("open-blocked", "status: next\nblocked_by:\n  - \"[[done]]\"\n")
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Name).To(Equal("done"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("blocked_by"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("open task"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("open-blocked"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		It("Archive keeps a page named as parent goal by an open task", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			f.writePage("open-goal-task", "status: in_progress\ngoals:\n  - \"[[done]]\"\n")
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Reason).To(ContainSubstring("goals"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("open task"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		It("Archive moves a page named only by a finished task", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			f.writePage(
				"finished-referrer",
				"status: completed\ncompleted_date: 2026-12-20\nblocked_by:\n  - \"[[done]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			Expect(result.Kept).To(BeEmpty())
			expectArchiveMoved(ctx, f, "done", content, "2026/12/15")
		})

		It("Archive keeps a page named with a path or alias in the link", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			f.writePage(
				"open-path-alias",
				"status: next\nblocked_by:\n  - \"[[25 Tasks/done|Done]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Name).To(Equal("done"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		It("Archive keeps a page named by an open goal in another folder", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			archiveWriteFile(
				filepath.Join(f.checkoutDir, "24 Goals", "Goal Ref.md"),
				"---\nstatus: in_progress\nblocked_by:\n  - \"[[done]]\"\n---\n# Goal Ref\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Reason).To(ContainSubstring("open goal"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("Goal Ref"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		It("Archive keeps a page named by an open topic in another folder", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
			archiveWriteFile(
				filepath.Join(f.checkoutDir, "23 Topics", "Topic Ref.md"),
				"---\nstatus: in_progress\ngoals:\n  - \"[[done]]\"\n---\n# Topic Ref\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Reason).To(ContainSubstring("open topic"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("Topic Ref"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		It("Archive recomputes protected names after a rejected push refetch", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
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
						filepath.Join(f.checkoutDir, "25 Tasks", "late-open.md"),
						"---\nstatus: next\nblocked_by:\n  - \"[[done]]\"\n---\n# late-open\n",
					)
					archiveRunGit(ctx, f.checkoutDir, "add", "-A")
					archiveRunGitEnv(ctx, f.checkoutDir, []string{
						"GIT_AUTHOR_DATE=2026-12-23T11:00:00Z",
						"GIT_COMMITTER_DATE=2026-12-23T11:00:00Z",
					}, "commit", "-m", "late open referrer")
					archiveRunGit(ctx, f.checkoutDir, "push", "origin", "main")
				},
			}
			operation := ops.NewArchiveCleanupOperation(f.clock, trigger)
			result, err := operation.Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(triggered).To(BeTrue())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Kept).To(HaveLen(1))
			Expect(result.Kept[0].Name).To(Equal("done"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("blocked_by"))
			Expect(result.Kept[0].Reason).To(ContainSubstring("late-open"))
			expectArchiveNotMoved(ctx, f, "done", content)
		})

		DescribeTable("Archive keeps a page named by an open referrer in list or scalar form",
			func(kind, field, form string) {
				f := newArchiveRulesFixture(ctx)
				content := f.writePage("done", "status: completed\ncompleted_date: 2026-12-15\n")
				var fieldBlock string
				if form == "list" {
					fieldBlock = field + ":\n  - \"[[done]]\"\n"
				} else {
					fieldBlock = field + ": \"[[done]]\"\n"
				}
				switch kind {
				case "task":
					f.writePage("open-ref", "status: next\n"+fieldBlock)
				case "goal":
					archiveWriteFile(
						filepath.Join(f.checkoutDir, "24 Goals", "Ref.md"),
						"---\nstatus: in_progress\n"+fieldBlock+"---\n# Ref\n",
					)
				case "topic":
					archiveWriteFile(
						filepath.Join(f.checkoutDir, "23 Topics", "Ref.md"),
						"---\nstatus: in_progress\n"+fieldBlock+"---\n# Ref\n",
					)
				}
				f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
				f.push(ctx)

				result, err := f.operation().Execute(ctx, f.options())
				Expect(err).To(BeNil())
				Expect(result.Moved).To(Equal(0))
				Expect(result.Kept).To(HaveLen(1))
				Expect(result.Kept[0].Name).To(Equal("done"))
				Expect(result.Kept[0].Reason).To(ContainSubstring(field))
				Expect(result.Kept[0].Reason).To(ContainSubstring("open " + kind))
				expectArchiveNotMoved(ctx, f, "done", content)
			},
			Entry("task blocked_by list", "task", "blocked_by", "list"),
			Entry("task blocked_by scalar", "task", "blocked_by", "scalar"),
			Entry("task goals list", "task", "goals", "list"),
			Entry("task goals scalar", "task", "goals", "scalar"),
			Entry("goal blocked_by list", "goal", "blocked_by", "list"),
			Entry("goal blocked_by scalar", "goal", "blocked_by", "scalar"),
			Entry("goal goals list", "goal", "goals", "list"),
			Entry("goal goals scalar", "goal", "goals", "scalar"),
			Entry("topic blocked_by list", "topic", "blocked_by", "list"),
			Entry("topic blocked_by scalar", "topic", "blocked_by", "scalar"),
			Entry("topic goals list", "topic", "goals", "list"),
			Entry("topic goals scalar", "topic", "goals", "scalar"),
		)
	})

	Context("Archive history fallback", func() {
		It("Archive uses the status-setting commit date when a later edit exists", func() {
			f := newArchiveRulesFixture(ctx)
			f.writePage("fallback", "status: in_progress\n")
			f.commit(ctx, "2026-12-01T10:00:00Z", "started")
			f.writePage("fallback", "status: completed\n")
			f.commit(ctx, "2026-12-05T10:00:00Z", "completed")
			finalContent := f.writePage(
				"fallback",
				"status: completed\nnote: edited\n",
			)
			f.commit(ctx, "2026-12-10T10:00:00Z", "edited")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, "fallback", finalContent, "2026/12/05")
		})

		It("Archive uses the status-setting commit date for a non-ASCII filename", func() {
			f := newArchiveRulesFixture(ctx)
			name := "Prüfe äöü \"quoted\" 🚀"
			f.writePage(name, "status: in_progress\n")
			f.commit(ctx, "2026-12-01T10:00:00Z", "started")
			f.writePage(name, "status: completed\n")
			f.commit(ctx, "2026-12-05T10:00:00Z", "completed")
			finalContent := f.writePage(name, "status: completed\nnote: edited\n")
			f.commit(ctx, "2026-12-10T10:00:00Z", "edited")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, name, finalContent, "2026/12/05")
		})

		It("Archive uses the newest commit date when added already terminal", func() {
			f := newArchiveRulesFixture(ctx)
			content := f.writePage("added-terminal", "status: completed\n")
			f.commit(ctx, "2026-12-15T10:00:00Z", "added")
			f.push(ctx)

			result, err := f.operation().Execute(ctx, f.options())
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(1))
			expectArchiveMoved(ctx, f, "added-terminal", content, "2026/12/15")
		})

		It(
			"Archive leaves a page live when a lock is taken after the snapshot and before the push",
			func() {
				f := newArchiveRulesFixture(ctx)
				name := "locked-late"
				content := archivePageContent(
					name,
					"status: completed\ncompleted_date: 2026-12-15\n",
				)
				f.writeRawPage(name, content)
				f.commit(ctx, "2026-12-20T10:00:00Z", "finished")
				f.push(ctx)

				triggered := false
				trigger := &archiveTriggerPushRunner{
					inner: f.runner,
					trigger: func() {
						if triggered {
							return
						}
						triggered = true
						locked := archivePageContent(
							name,
							"status: completed\ncompleted_date: 2026-12-15\n"+
								"lock_id: abc\nlock_valid_until: 2026-12-23T13:00:00Z\n",
						)
						archiveWriteFile(
							filepath.Join(f.checkoutDir, "25 Tasks", name+".md"),
							locked,
						)
						archiveRunGit(ctx, f.checkoutDir, "add", "-A")
						archiveRunGitEnv(ctx, f.checkoutDir, []string{
							"GIT_AUTHOR_DATE=2026-12-23T11:00:00Z",
							"GIT_COMMITTER_DATE=2026-12-23T11:00:00Z",
						}, "commit", "-m", "lock taken")
						archiveRunGit(ctx, f.checkoutDir, "push", "origin", "main")
					},
				}
				operation := ops.NewArchiveCleanupOperation(f.clock, trigger)
				result, err := operation.Execute(ctx, f.options())
				Expect(err).To(BeNil())
				Expect(triggered).To(BeTrue())
				Expect(result.Moved).To(Equal(0))
				Expect(result.Pushes).To(Equal(0))
				Expect(result.Skipped).To(HaveLen(1))
				Expect(result.Skipped[0].Name).To(Equal(name))
				Expect(result.Skipped[0].Reason).To(ContainSubstring("no longer eligible"))

				paths := archiveRemotePaths(ctx, f.remoteDir)
				Expect(paths).To(ContainElement("25 Tasks/" + name + ".md"))
				blob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/"+name+".md")
				Expect(ok).To(BeTrue())
				Expect(string(blob)).To(ContainSubstring("lock_id: abc"))
			},
		)

		It("Archive moves 1000 fallback pages with the grid resolver", func() {
			f := newArchiveRulesFixture(ctx)
			const pageCount = 1000
			openContent := archivePageContent("bulk", "status: in_progress\n")
			doneContent := archivePageContent("bulk", "status: completed\n")
			for i := 0; i < pageCount; i++ {
				f.writeRawPage(fmt.Sprintf("bulk-%04d", i), openContent)
			}
			f.commit(ctx, "2026-12-01T10:00:00Z", "open bulk")
			for i := 0; i < pageCount; i++ {
				f.writeRawPage(fmt.Sprintf("bulk-%04d", i), doneContent)
			}
			f.commit(ctx, "2026-12-15T10:00:00Z", "complete bulk")
			f.push(ctx)

			started := time.Now()
			result, err := f.operation().Execute(ctx, f.options())
			elapsed := time.Since(started)
			GinkgoWriter.Printf("Archive 1000 fallback pages elapsed=%s\n", elapsed)
			Expect(err).To(BeNil())
			Expect(result.Moved).To(Equal(pageCount))
			Expect(result.Pushes).To(BeNumerically("<=", 5))
			for _, move := range result.Moves {
				Expect(move.FinishDate).To(Equal("2026-12-15"))
			}

			firstParentCommits, convErr := strconv.Atoi(archiveRunGit(
				ctx, f.checkoutDir, "rev-list", "--first-parent", "--count", "HEAD",
			))
			Expect(convErr).To(BeNil())
			const gridIntervalSize = 128
			maxRangeCalls := (firstParentCommits + gridIntervalSize - 1) / gridIntervalSize
			logCalls := archiveGitLogCalls(f.runner.calls)
			Expect(len(logCalls)).To(BeNumerically("<=", maxRangeCalls))
			Expect(len(logCalls)).To(BeNumerically(">=", 1))
			for _, call := range logCalls {
				for _, pathspec := range archiveGitLogPaths(call) {
					Expect(strings.HasPrefix(pathspec, ":(literal)")).To(BeTrue(), pathspec)
				}
			}

			paths := archiveRemotePaths(ctx, f.remoteDir)
			archived := 0
			for _, entryPath := range paths {
				if strings.HasPrefix(entryPath, "25 Tasks/archive/2026/12/15/") {
					archived++
				}
			}
			Expect(archived).To(Equal(pageCount))
		})
	})

	Context("Archive dry run plan", func() {
		It("Archive dry run plans the move and writes nothing", func() {
			f := newArchiveRulesFixture(ctx)
			f.writeGoal("Goal A", "completed")
			content := f.writePage(
				"done",
				"status: completed\ncompleted_date: 2026-12-15\ngoals:\n  - \"[[Goal A]]\"\n",
			)
			f.commit(ctx, "2026-12-20T10:00:00Z", "seed")
			f.push(ctx)
			beforeHead := archiveRemoteHead(ctx, f.remoteDir)

			options := f.options()
			options.DryRun = true
			result, err := f.operation().Execute(ctx, options)
			Expect(err).To(BeNil())
			Expect(result.DryRun).To(BeTrue())
			Expect(result.Moved).To(Equal(0))
			Expect(result.Pushes).To(Equal(0))
			Expect(result.Attempts).To(Equal(0))
			Expect(result.Moves).To(Equal([]ops.ArchiveMove{{
				Name:       "done",
				From:       "done.md",
				To:         "archive/2026/12/15/done.md",
				FinishDate: "2026-12-15",
			}}))

			Expect(archiveRemoteHead(ctx, f.remoteDir)).To(Equal(beforeHead))
			paths := archiveRemotePaths(ctx, f.remoteDir)
			Expect(paths).To(ContainElement("25 Tasks/done.md"))
			Expect(paths).NotTo(ContainElement("25 Tasks/archive/2026/12/15/done.md"))
			blob, ok := archiveRemoteBlob(ctx, f.remoteDir, "25 Tasks/done.md")
			Expect(ok).To(BeTrue())
			Expect(blob).To(Equal(content))

			for _, call := range f.runner.calls {
				for _, arg := range call.args {
					Expect(arg).NotTo(BeElementOf(
						"update-index", "write-tree", "commit-tree", "push",
					))
				}
			}
		})
	})
})
