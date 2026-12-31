// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

type archiveSequenceClock struct {
	times []libtime.DateTime
	index int
}

func (c *archiveSequenceClock) Now() libtime.DateTime {
	if c.index >= len(c.times) {
		return c.times[len(c.times)-1]
	}
	now := c.times[c.index]
	c.index++
	return now
}

func (c *archiveSequenceClock) SetNow(t libtime.DateTime) {
	c.times = []libtime.DateTime{t}
	c.index = 0
}

type archiveGitCall struct {
	dir   string
	args  []string
	env   []string
	stdin []byte
}

type recordingArchiveGitRunner struct {
	inner ops.ArchiveGitRunner
	calls []archiveGitCall
}

func (r *recordingArchiveGitRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	copied := append([]string(nil), args...)
	copiedEnv := append([]string(nil), env...)
	copiedStdin := append([]byte(nil), stdin...)
	r.calls = append(r.calls, archiveGitCall{
		dir:   dir,
		args:  copied,
		env:   copiedEnv,
		stdin: copiedStdin,
	})
	isolated := append(append([]string(nil), env...), archiveGitIsolationEnv()...)
	return r.inner.Run(ctx, dir, isolated, stdin, args...)
}

var (
	archiveTestHomeOnce sync.Once
	archiveTestHomeDir  string
)

// archiveTestHome returns one temporary HOME for the whole test binary so git
// never reads the developer's ~/.gitconfig or global hooks.
func archiveTestHome() string {
	archiveTestHomeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "vault-archive-test-home-*")
		if err != nil {
			panic(err)
		}
		archiveTestHomeDir = dir
	})
	return archiveTestHomeDir
}

// archiveCleanGitEnv strips ambient GIT_* override variables, mirroring the
// production runner so tests behave the same when GIT_DIR is set.
func archiveCleanGitEnv(environ []string) []string {
	cleaned := make([]string, 0, len(environ))
	for _, entry := range environ {
		key, _, found := strings.Cut(entry, "=")
		if found {
			switch strings.ToUpper(key) {
			case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
				"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
				continue
			}
		}
		cleaned = append(cleaned, entry)
	}
	return cleaned
}

// archiveGitIsolationEnv pins git configuration to empty system/global files
// and a temporary HOME, so host settings (hooks, signing, rename detection)
// cannot change test results.
func archiveGitIsolationEnv() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=0",
		"HOME=" + archiveTestHome(),
	}
}

func archiveRunGit(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(
		append(archiveCleanGitEnv(os.Environ()), archiveGitIsolationEnv()...),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git %v: %s", args, string(out))
	return strings.TrimSpace(string(out))
}

type archiveFixture struct {
	remoteDir   string
	checkoutDir string
	cacheRoot   string
}

func newArchiveFixture(ctx context.Context) archiveFixture {
	tempDir, err := os.MkdirTemp("", "vault-cli-archive-ops-test-*")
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

	return archiveFixture{
		remoteDir:   remoteDir,
		checkoutDir: checkoutDir,
		cacheRoot:   cacheRoot,
	}
}

func archiveOptions(fixture archiveFixture) ops.ArchiveCleanupOptions {
	return ops.ArchiveCleanupOptions{
		VaultPath:              fixture.checkoutDir,
		VaultName:              "test",
		TasksDir:               "Tasks",
		GoalsDir:               "Goals",
		Enabled:                true,
		AfterDays:              7,
		MaxPagesPerCommit:      200,
		MaxPagesPerRun:         1000,
		FallbackMaxPagesPerRun: 1000,
		MaxAttempts:            5,
		CacheRoot:              fixture.cacheRoot,
	}
}

var _ = Describe("Archive cleanup operation", func() {
	var (
		ctx     context.Context
		fixture archiveFixture
		runner  *recordingArchiveGitRunner
		op      ops.ArchiveCleanupOperation
	)

	BeforeEach(func() {
		ctx = context.Background()
		fixture = newArchiveFixture(ctx)
		runner = &recordingArchiveGitRunner{
			inner: ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		op = ops.NewArchiveCleanupOperation(libtime.NewCurrentDateTime(), runner)
	})

	Context("Archive disabled options", func() {
		It("Archive disabled run touches nothing", func() {
			options := archiveOptions(fixture)
			options.Enabled = false

			result, err := op.Execute(ctx, options)
			Expect(err).To(BeNil())
			Expect(result.Enabled).To(BeFalse())
			Expect(runner.calls).To(BeEmpty())
		})
	})

	Context("Archive enabled dry run", func() {
		It(
			"Archive enabled dry run fetches into cache clone and leaves checkout untouched",
			func() {
				beforeStatus := archiveRunGit(ctx, fixture.checkoutDir, "status", "--porcelain")
				beforeLog := archiveRunGit(ctx, fixture.checkoutDir, "log", "--oneline")
				beforeRemoteLog := archiveRunGit(ctx, fixture.remoteDir, "log", "--oneline")

				options := archiveOptions(fixture)
				options.DryRun = true

				result, err := op.Execute(ctx, options)
				Expect(err).To(BeNil())
				Expect(result.Enabled).To(BeTrue())
				Expect(result.DryRun).To(BeTrue())
				Expect(result.Moved).To(Equal(0))
				Expect(result.Pushes).To(Equal(0))
				Expect(result.Attempts).To(Equal(0))

				cloneDir := filepath.Join(fixture.cacheRoot, "test")
				info, statErr := os.Stat(cloneDir)
				Expect(statErr).To(BeNil())
				Expect(info.IsDir()).To(BeTrue())

				for _, call := range runner.calls {
					if call.dir == fixture.checkoutDir {
						Expect(archiveIsReadOnlyCall(call.args)).To(BeTrue(), "args: %v", call.args)
					}
					for _, arg := range call.args {
						Expect(arg).NotTo(Equal("reset"))
						Expect(arg).NotTo(Equal("checkout"))
						Expect(arg).NotTo(Equal("clean"))
					}
				}

				Expect(archiveRunGit(ctx, fixture.checkoutDir, "status", "--porcelain")).
					To(Equal(beforeStatus))
				Expect(archiveRunGit(ctx, fixture.checkoutDir, "log", "--oneline")).
					To(Equal(beforeLog))
				Expect(archiveRunGit(ctx, fixture.remoteDir, "log", "--oneline")).
					To(Equal(beforeRemoteLog))
			},
		)
	})

	Context("Archive inherited git environment", func() {
		It("Archive ignores an inherited GIT_DIR", func() {
			prev, had := os.LookupEnv("GIT_DIR")
			Expect(
				os.Setenv("GIT_DIR", filepath.Join(fixture.checkoutDir, "does-not-exist")),
			).To(Succeed())
			DeferCleanup(func() {
				if had {
					_ = os.Setenv("GIT_DIR", prev)
				} else {
					_ = os.Unsetenv("GIT_DIR")
				}
			})
			options := archiveOptions(fixture)
			options.DryRun = true

			result, err := op.Execute(ctx, options)
			Expect(err).To(BeNil())
			Expect(result.Enabled).To(BeTrue())
		})
	})

	Context("Archive elapsed on injected clock", func() {
		It("Archive elapsed is the delta between the two clock reads", func() {
			clock := &archiveSequenceClock{times: []libtime.DateTime{
				libtimetest.ParseDateTime("2026-12-23T12:00:00Z"),
				libtimetest.ParseDateTime("2026-12-23T12:00:03.5Z"),
			}}
			op = ops.NewArchiveCleanupOperation(clock, runner)
			options := archiveOptions(fixture)
			options.DryRun = true

			result, err := op.Execute(ctx, options)
			Expect(err).To(BeNil())
			Expect(result.ElapsedSeconds).To(Equal(3.5))
			Expect(clock.index).To(Equal(2))
		})
	})

	Context("Archive option validation", func() {
		It("Archive rejects after_days zero", func() {
			options := archiveOptions(fixture)
			options.AfterDays = 0
			_, err := op.Execute(ctx, options)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("after_days"))
			Expect(runner.calls).To(BeEmpty())
		})

		It("Archive rejects max pages per commit zero", func() {
			options := archiveOptions(fixture)
			options.MaxPagesPerCommit = 0
			_, err := op.Execute(ctx, options)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("max-pages-per-commit"))
			Expect(runner.calls).To(BeEmpty())
		})

		It("Archive rejects max pages per run zero", func() {
			options := archiveOptions(fixture)
			options.MaxPagesPerRun = 0
			_, err := op.Execute(ctx, options)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("max-pages-per-run"))
			Expect(runner.calls).To(BeEmpty())
		})

		DescribeTable("Archive rejects an invalid vault name",
			func(vaultName string) {
				options := archiveOptions(fixture)
				options.VaultName = vaultName
				_, err := op.Execute(ctx, options)
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("vault name"))
				Expect(runner.calls).To(BeEmpty())
			},
			Entry("empty", ""),
			Entry("dot", "."),
			Entry("dotdot", ".."),
			Entry("slash", "a/b"),
			Entry("backslash", `a\b`),
		)

		DescribeTable("Archive rejects an invalid vault path",
			func(vaultPath string) {
				options := archiveOptions(fixture)
				options.VaultPath = vaultPath
				_, err := op.Execute(ctx, options)
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("vault path"))
				Expect(runner.calls).To(BeEmpty())
			},
			Entry("empty", ""),
			Entry("blank", "   "),
			Entry("relative", "relative/vault"),
			Entry("dot relative", "./vault"),
		)

		It("Archive rejects an empty tasks dir", func() {
			options := archiveOptions(fixture)
			options.TasksDir = "  "
			_, err := op.Execute(ctx, options)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("tasks_dir"))
			Expect(runner.calls).To(BeEmpty())
		})

		It("Archive rejects max attempts zero", func() {
			options := archiveOptions(fixture)
			options.MaxAttempts = 0
			_, err := op.Execute(ctx, options)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("max-attempts"))
			Expect(runner.calls).To(BeEmpty())
		})
	})
})

// archiveIsReadOnlyCall reports whether args is one of the two read-only
// subcommands permitted against the vault checkout.
func archiveIsReadOnlyCall(args []string) bool {
	if len(args) >= 2 && args[0] == "config" && args[1] == "--get" {
		return true
	}
	return len(args) == 3 &&
		args[0] == "rev-parse" &&
		args[1] == "--abbrev-ref" &&
		args[2] == "HEAD"
}
