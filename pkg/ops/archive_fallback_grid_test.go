// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	archiveGridTerminalPage = "---\nstatus: completed\n---\nbody\n"
	archiveGridOpenPage     = "---\nstatus: in_progress\n---\nbody\n"
)

type archiveGridRepo struct {
	dir  string
	home string
}

func newArchiveGridRepo(ctx context.Context) *archiveGridRepo {
	tempDir, err := os.MkdirTemp("", "vault-archive-grid-test-*")
	Expect(err).To(BeNil())
	DeferCleanup(func() { _ = os.RemoveAll(tempDir) })
	home := filepath.Join(tempDir, "home")
	Expect(os.MkdirAll(home, 0o750)).To(Succeed())
	dir := filepath.Join(tempDir, "repo")
	Expect(os.MkdirAll(dir, 0o750)).To(Succeed())
	repo := &archiveGridRepo{dir: dir, home: home}
	repo.git(ctx, "", "init", "-b", "main")
	return repo
}

func archiveGridCleanEnv(environ []string) []string {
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

func archiveGridIsolationEnv(home string) []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=0",
		"HOME=" + home,
	}
}

func archiveGridGitEnv(home string, extra ...string) []string {
	env := append(archiveGridCleanEnv(os.Environ()), archiveGridIsolationEnv(home)...)
	env = append(
		env,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	return append(env, extra...)
}

func (r *archiveGridRepo) git(ctx context.Context, date string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.dir
	extra := make([]string, 0, 2)
	if date != "" {
		extra = append(extra, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	}
	cmd.Env = archiveGridGitEnv(r.home, extra...)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git %v: %s", args, string(out))
	return strings.TrimSpace(string(out))
}

func (r *archiveGridRepo) fastImport(ctx context.Context, stream string) {
	cmd := exec.CommandContext(ctx, "git", "fast-import", "--quiet")
	cmd.Dir = r.dir
	cmd.Env = archiveGridGitEnv(r.home)
	cmd.Stdin = strings.NewReader(stream)
	out, err := cmd.CombinedOutput()
	Expect(err).To(BeNil(), "git fast-import: %s", string(out))
}

func (r *archiveGridRepo) writeFile(relPath, content string) {
	full := filepath.Join(r.dir, filepath.FromSlash(relPath))
	Expect(os.MkdirAll(filepath.Dir(full), 0o750)).To(Succeed())
	Expect(os.WriteFile(full, []byte(content), 0o600)).To(Succeed())
}

func (r *archiveGridRepo) writePage(relPath, frontmatter string) {
	r.writeFile(relPath, "---\n"+frontmatter+"---\nbody\n")
}

func (r *archiveGridRepo) commit(ctx context.Context, date, message string) string {
	r.git(ctx, date, "add", "-A")
	r.git(ctx, date, "commit", "--allow-empty", "-m", message)
	return r.git(ctx, "", "rev-parse", "HEAD")
}

func archiveGridStamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func archiveGridClock(t time.Time) libtime.CurrentDateTime {
	clock := libtime.NewCurrentDateTime()
	clock.SetNow(libtime.NewDateTime(
		t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC,
	))
	return clock
}

type archiveGridCountingRunner struct {
	inner     ArchiveGitRunner
	isolation []string
	calls     [][]string
}

func (r *archiveGridCountingRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	isolated := append(append([]string(nil), env...), r.isolation...)
	return r.inner.Run(ctx, dir, isolated, stdin, args...)
}

func archiveGridNewRunner(repo *archiveGridRepo) *archiveGridCountingRunner {
	return &archiveGridCountingRunner{
		inner:     NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		isolation: archiveGridIsolationEnv(repo.home),
	}
}

func archiveGridNewOperation(
	clock libtime.CurrentDateTime,
	runner ArchiveGitRunner,
) *archiveCleanupOperation {
	op, ok := NewArchiveCleanupOperation(clock, runner).(*archiveCleanupOperation)
	Expect(ok).To(BeTrue())
	return op
}

func archiveGridSnapshot(
	ctx context.Context,
	op *archiveCleanupOperation,
	repo *archiveGridRepo,
) *archiveSnapshot {
	head := repo.git(ctx, "", "rev-parse", "HEAD")
	snapshot, err := op.readSnapshot(ctx, repo.dir, head, "Tasks", "Goals")
	Expect(err).To(BeNil())
	return snapshot
}

func archiveGridLogCalls(calls [][]string) [][]string {
	logs := make([][]string, 0)
	for _, call := range calls {
		if len(call) > 0 && call[0] == "log" {
			logs = append(logs, call)
		}
	}
	return logs
}

func archiveGridContains(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func archiveGridFirstParentCount(ctx context.Context, repo *archiveGridRepo) int {
	out := repo.git(ctx, "", "rev-list", "--first-parent", "--count", "HEAD")
	count, err := strconv.Atoi(strings.TrimSpace(out))
	Expect(err).To(BeNil())
	return count
}

var _ = Describe("Archive fallback grid resolver", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("Archive fallback grid resolver dates the batch", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/started-then-done.md", "status: in_progress\n")
		repo.commit(ctx, archiveGridStamp(base), "started")
		repo.writePage("Tasks/added-terminal.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base.Add(time.Hour)), "added terminal")
		repo.writePage("Tasks/started-then-done.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base.Add(2*time.Hour)), "completed")
		repo.writeFile("Tasks/reopen-revert.md", archiveGridOpenPage)
		repo.commit(ctx, archiveGridStamp(base.Add(3*time.Hour)), "started reopen")
		repo.writeFile("Tasks/reopen-revert.md", archiveGridTerminalPage)
		repo.commit(ctx, archiveGridStamp(base.Add(4*time.Hour)), "completed reopen")
		repo.writeFile("Tasks/reopen-revert.md", archiveGridOpenPage)
		repo.commit(ctx, archiveGridStamp(base.Add(5*time.Hour)), "reopened")
		repo.writeFile("Tasks/reopen-revert.md", archiveGridTerminalPage)
		repo.commit(ctx, archiveGridStamp(base.Add(6*time.Hour)), "completed again")

		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)
		snapshot.fallbackFinishes = nil
		paths := []string{
			"Tasks/started-then-done.md",
			"Tasks/added-terminal.md",
			"Tasks/reopen-revert.md",
		}
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks", paths, base, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(0))
		Expect(result["Tasks/started-then-done.md"]).To(Equal(base.Add(2 * time.Hour)))
		Expect(result["Tasks/added-terminal.md"]).To(Equal(base.Add(time.Hour)))
		Expect(result["Tasks/reopen-revert.md"]).To(Equal(base.Add(6 * time.Hour)))
		Expect(snapshot.fallbackFinishes).NotTo(BeNil())
		Expect(snapshot.fallbackFinishes).To(HaveKey("Tasks/started-then-done.md"))

		ordinary := []string{"Tasks/started-then-done.md", "Tasks/added-terminal.md"}
		pathSet := map[string]struct{}{
			ordinary[0]: {},
			ordinary[1]: {},
		}
		history, err := op.readArchiveHistory(ctx, repo.dir, snapshot.head, "Tasks", pathSet)
		Expect(err).To(BeNil())
		shas := collectArchiveHistorySHAs(history, ordinary)
		blobs, err := op.readBlobs(ctx, repo.dir, shas)
		Expect(err).To(BeNil())
		for _, pagePath := range ordinary {
			exact, ok := archiveFinishFromHistory(ctx, history[pagePath], blobs)
			Expect(ok).To(BeTrue())
			Expect(result[pagePath]).To(Equal(exact))
		}
		Expect(result["Tasks/reopen-revert.md"]).To(BeElementOf(
			base.Add(4*time.Hour),
			base.Add(6*time.Hour),
		))
	})

	It("Archive fallback grid resolver keeps the status-setting commit date after an edit", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/edited.md", "status: in_progress\n")
		repo.commit(ctx, archiveGridStamp(base), "started")
		repo.writePage("Tasks/edited.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base.Add(time.Hour)), "completed")
		repo.writePage("Tasks/edited.md", "status: completed\nnote: edited\n")
		repo.commit(ctx, archiveGridStamp(base.Add(2*time.Hour)), "edited")

		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/edited.md"}, base, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(0))
		Expect(result["Tasks/edited.md"]).To(Equal(base.Add(time.Hour)))
		Expect(result["Tasks/edited.md"]).NotTo(Equal(base.Add(2 * time.Hour)))
	})

	It("Archive fallback grid resolver issues a bounded git log count", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		paths := make([]string, 0, 60)
		for i := 0; i < 60; i++ {
			pagePath := fmt.Sprintf("Tasks/page-%02d.md", i)
			paths = append(paths, pagePath)
			repo.writePage(pagePath, "status: completed\n")
		}
		repo.commit(ctx, archiveGridStamp(base), "add 60 pages")
		repo.writeFile("README.md", "hi\n")
		repo.commit(ctx, archiveGridStamp(base.Add(time.Hour)), "readme")
		repo.commit(ctx, archiveGridStamp(base.Add(2*time.Hour)), "empty")

		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)
		firstParentCommits := archiveGridFirstParentCount(ctx, repo)

		runner.calls = nil
		result5, deferred5, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks", paths[:5], base, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred5).To(Equal(0))
		Expect(result5).To(HaveLen(5))
		logCount5 := len(archiveGridLogCalls(runner.calls))

		snapshot.fallbackFinishes = make(map[string]archiveFinishCacheEntry)
		runner.calls = nil
		result60, deferred60, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks", paths, base, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred60).To(Equal(0))
		Expect(result60).To(HaveLen(60))
		calls60 := runner.calls
		logCount60 := len(archiveGridLogCalls(calls60))

		Expect(logCount5).To(Equal(logCount60))
		maxLogCount := (firstParentCommits+archiveGridIntervalSize-1)/archiveGridIntervalSize + 1
		Expect(logCount60).To(BeNumerically("<=", maxLogCount))
		Expect(logCount60).To(BeNumerically("<", 60/archiveHistoryPathspecLimit))
		archiveGridExpectLiteralRangePathspecs(calls60)
	})

	It("Archive fallback grid resolver reuses cached finishes with no git call", func() {
		cached := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		snapshot := &archiveSnapshot{
			head: "deadbeef",
			entries: map[string]archiveTreeEntry{
				"Tasks/cached.md": {
					Mode: "100644", Type: "blob", SHA: "blobsha", Path: "Tasks/cached.md",
				},
			},
			fallbackFinishes: map[string]archiveFinishCacheEntry{
				"Tasks/cached.md": {blobSHA: "blobsha", finish: cached},
			},
		}
		runner := &archiveGridCountingRunner{
			inner: NewExecArchiveGitRunner(libtime.NewCurrentDateTime()),
		}
		op := archiveGridNewOperation(libtime.NewCurrentDateTime(), runner)
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, "", snapshot, "Tasks",
			[]string{"Tasks/cached.md"}, time.Time{}, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(0))
		Expect(result["Tasks/cached.md"]).To(Equal(cached))
		Expect(runner.calls).To(BeEmpty())
	})

	It("Archive fallback grid resolver ignores a cached finish for a changed blob", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/changed.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base), "completed")

		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)
		snapshot.fallbackFinishes["Tasks/changed.md"] = archiveFinishCacheEntry{
			blobSHA: "stale-sha",
			finish:  base.Add(-24 * time.Hour),
		}
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks/",
			[]string{"Tasks/changed.md"}, base, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(0))
		Expect(result["Tasks/changed.md"]).To(Equal(base))
		Expect(snapshot.fallbackFinishes["Tasks/changed.md"].blobSHA).
			To(Equal(snapshot.entries["Tasks/changed.md"].SHA))
	})

	It("Archive fallback grid resolver defers the rest when the budget runs out", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		total := archiveGridIntervalSize + 2
		repo.fastImport(ctx, archiveGridBudgetStream(base, total))

		start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
		clock := &archiveStepClock{
			now:  libtime.NewDateTime(2026, 12, 30, 12, 0, 0, 0, time.UTC),
			step: time.Hour,
		}
		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(clock, runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/new.md", "Tasks/old.md"}, start, archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(1))
		Expect(result).To(HaveLen(1))
		Expect(result["Tasks/new.md"]).To(Equal(base.Add(time.Duration(total-1) * time.Minute)))
		Expect(result).NotTo(HaveKey("Tasks/old.md"))
	})

	It("Archive fallback grid resolver leaves a page with no history unresolved", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writeFile("README.md", "hi\n")
		head := repo.commit(ctx, archiveGridStamp(base), "initial")

		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := &archiveSnapshot{
			head: head,
			entries: map[string]archiveTreeEntry{
				"Tasks/ghost.md": {
					Mode: "100644", Type: "blob", SHA: "ghostsha", Path: "Tasks/ghost.md",
				},
			},
			fallbackFinishes: make(map[string]archiveFinishCacheEntry),
		}
		result, deferred, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/ghost.md"}, base, 0,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(0))
		Expect(result).NotTo(HaveKey("Tasks/ghost.md"))
	})

	It("Archive fallback grid resolver wraps a failing first-parent log", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/page.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base), "completed")
		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)

		failing := &archiveGridFailRunner{
			inner: runner,
			fail: func(args []string) bool {
				return archiveGridContains(args, "--first-parent")
			},
		}
		op = archiveGridNewOperation(archiveGridClock(base), failing)
		_, _, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/page.md"}, base, archiveFallbackLookupBudget,
		)
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("git log --first-parent"))
		Expect(err.Error()).To(ContainSubstring("fatal: simulated git failure"))
	})

	It("Archive fallback grid resolver wraps a failing tree diff", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/page.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base), "completed")
		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)

		failing := &archiveGridFailRunner{
			inner: runner,
			fail: func(args []string) bool {
				return len(args) > 0 && args[0] == "diff"
			},
		}
		op = archiveGridNewOperation(archiveGridClock(base), failing)
		_, _, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/page.md"}, base, archiveFallbackLookupBudget,
		)
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("git diff --name-only"))
		Expect(err.Error()).To(ContainSubstring("fatal: simulated git failure"))
	})

	It("Archive fallback grid resolver wraps a failing range log", func() {
		repo := newArchiveGridRepo(ctx)
		base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		repo.writePage("Tasks/page.md", "status: completed\n")
		repo.commit(ctx, archiveGridStamp(base), "completed")
		runner := archiveGridNewRunner(repo)
		op := archiveGridNewOperation(archiveGridClock(base), runner)
		snapshot := archiveGridSnapshot(ctx, op, repo)

		failing := &archiveGridFailRunner{
			inner: runner,
			fail: func(args []string) bool {
				return archiveGridContains(args, "--raw")
			},
		}
		op = archiveGridNewOperation(archiveGridClock(base), failing)
		_, _, err := op.resolveFallbackFinishTimesGrid(
			ctx, repo.dir, snapshot, "Tasks",
			[]string{"Tasks/page.md"}, base, archiveFallbackLookupBudget,
		)
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("git log --raw"))
		Expect(err.Error()).To(ContainSubstring("fatal: simulated git failure"))
	})

	It("Archive fallback grid resolver rejects malformed first-parent output", func() {
		runner := &archiveGridFakeRunner{
			stdout: []byte("not-a-valid-line\n"),
		}
		op := archiveGridNewOperation(libtime.NewCurrentDateTime(), runner)
		snapshot := &archiveSnapshot{
			head: "head",
			entries: map[string]archiveTreeEntry{
				"Tasks/page.md": {
					Mode: "100644", Type: "blob", SHA: "sha", Path: "Tasks/page.md",
				},
			},
			fallbackFinishes: make(map[string]archiveFinishCacheEntry),
		}
		_, _, err := op.resolveFallbackFinishTimesGrid(
			context.Background(), "", snapshot, "Tasks",
			[]string{"Tasks/page.md"}, time.Time{}, archiveFallbackLookupBudget,
		)
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("malformed first-parent line"))
	})
})

type archiveGridFailRunner struct {
	inner *archiveGridCountingRunner
	fail  func(args []string) bool
}

func (r *archiveGridFailRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	if r.fail(args) {
		return nil, []byte("fatal: simulated git failure"), stderrors.New("exit status 128")
	}
	return r.inner.Run(ctx, dir, env, stdin, args...)
}

type archiveGridFakeRunner struct {
	stdout []byte
	stderr []byte
	err    error
}

func (r *archiveGridFakeRunner) Run(
	_ context.Context,
	_ string,
	_ []string,
	_ []byte,
	_ ...string,
) ([]byte, []byte, error) {
	return r.stdout, r.stderr, r.err
}

func archiveGridExpectLiteralRangePathspecs(calls [][]string) {
	rangeCalls := 0
	for _, call := range archiveGridLogCalls(calls) {
		if !archiveGridContains(call, "--raw") {
			continue
		}
		rangeCalls++
		separator := -1
		for i, arg := range call {
			if arg == "--" {
				separator = i
				break
			}
		}
		Expect(separator).To(BeNumerically(">=", 0), "call: %v", call)
		Expect(len(call)).To(BeNumerically(">", separator+1), "call: %v", call)
		for _, pathspec := range call[separator+1:] {
			Expect(strings.HasPrefix(pathspec, ":(literal)")).To(
				BeTrue(), "pathspec %q in %v", pathspec, call,
			)
		}
	}
	Expect(rangeCalls).To(BeNumerically(">=", 1))
}

func archiveGridBudgetStream(base time.Time, total int) string {
	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"blob\nmark :1\ndata %d\n%s\n",
		len(archiveGridTerminalPage),
		archiveGridTerminalPage,
	)
	fmt.Fprintf(
		&builder,
		"blob\nmark :2\ndata %d\n%s\n",
		len(archiveGridTerminalPage),
		archiveGridTerminalPage,
	)
	for i := 0; i < total; i++ {
		mark := i + 10
		epoch := base.Add(time.Duration(i) * time.Minute).Unix()
		message := fmt.Sprintf("commit %d", i+1)
		builder.WriteString("commit refs/heads/main\n")
		fmt.Fprintf(&builder, "mark :%d\n", mark)
		fmt.Fprintf(&builder, "author Test <test@example.com> %d +0000\n", epoch)
		fmt.Fprintf(&builder, "committer Test <test@example.com> %d +0000\n", epoch)
		fmt.Fprintf(&builder, "data %d\n%s\n", len(message), message)
		if i > 0 {
			fmt.Fprintf(&builder, "from :%d\n", mark-1)
		}
		if i == 0 {
			builder.WriteString("M 100644 :1 Tasks/old.md\n")
		}
		if i == total-1 {
			builder.WriteString("M 100644 :2 Tasks/new.md\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}
