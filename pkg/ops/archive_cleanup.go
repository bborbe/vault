// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bytes"
	"context"
	stderrors "errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
)

//counterfeiter:generate -o ../../mocks/archive-git-runner.go --fake-name ArchiveGitRunner . ArchiveGitRunner

// ArchiveGitRunner runs git with a literal argv (never through a shell).
// dir is the working directory; env is appended to os.Environ(); stdin is
// passed to the command. stdout and stderr are returned separately even on
// error. The command must use exec.CommandContext so ctx cancellation kills it.
type ArchiveGitRunner interface {
	Run(
		ctx context.Context,
		dir string,
		env []string,
		stdin []byte,
		args ...string,
	) (stdout []byte, stderr []byte, err error)
}

// NewExecArchiveGitRunner returns the real git runner using currentDateTime
// for the per-call duration log line.
func NewExecArchiveGitRunner(currentDateTime libtime.CurrentDateTimeGetter) ArchiveGitRunner {
	return &execArchiveGitRunner{currentDateTime: currentDateTime}
}

type execArchiveGitRunner struct {
	currentDateTime libtime.CurrentDateTimeGetter
}

// archiveStrippedGitEnvKeys are ambient GIT_* variables that would override
// cmd.Dir or the object database; they are removed before a git call so a run
// can never operate on the wrong repository.
var archiveStrippedGitEnvKeys = map[string]struct{}{
	"GIT_DIR":                          {},
	"GIT_WORK_TREE":                    {},
	"GIT_INDEX_FILE":                   {},
	"GIT_COMMON_DIR":                   {},
	"GIT_OBJECT_DIRECTORY":             {},
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": {},
}

// archiveCleanGitEnv returns environ without the ambient GIT_* override keys.
func archiveCleanGitEnv(environ []string) []string {
	cleaned := make([]string, 0, len(environ))
	for _, entry := range environ {
		key, _, found := strings.Cut(entry, "=")
		if found {
			if _, strip := archiveStrippedGitEnvKeys[strings.ToUpper(key)]; strip {
				continue
			}
		}
		cleaned = append(cleaned, entry)
	}
	return cleaned
}

// Run executes git with the literal argv in args. It never invokes a shell.
// The command inherits os.Environ() so git can use the machine's credentials
// and remote settings (PATH, SSH_AUTH_SOCK, credential helpers, URL insteadOf
// rewrites, proxy config) — the cleanup must reach the real vault remote. It
// overrides core.hooksPath and commit.gpgsign off so machine-local hooks and
// signing cannot alter or block a cleanup run.
func (r *execArchiveGitRunner) Run(
	ctx context.Context,
	dir string,
	env []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	gitArgs := append(
		[]string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"},
		args...,
	)
	cmd := exec.CommandContext(
		ctx,
		"git",
		gitArgs...) //#nosec G204,G702 -- literal argv, never a shell
	cmd.Dir = dir
	cmd.Env = append(archiveCleanGitEnv(os.Environ()), env...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	started := r.currentDateTime.Now().Time()
	err := cmd.Run()
	finished := r.currentDateTime.Now().Time()
	cleanedStderr := []byte(archiveSanitizeText(stderr.String()))
	cleanedErr := archiveSanitizeError(err)
	operation := ""
	if len(args) > 0 {
		operation = args[0]
	}
	slog.Info(
		"archive git call",
		"operation", operation,
		"duration", finished.Sub(started),
		"error", archiveErrorText(cleanedErr),
	)
	return stdout.Bytes(), cleanedStderr, cleanedErr
}

// archiveSanitizeError returns err with URL user info removed when its text
// carries any; an error without credentials keeps its original type.
func archiveSanitizeError(err error) error {
	if err == nil {
		return nil
	}
	cleaned := archiveSanitizeText(err.Error())
	if cleaned == err.Error() {
		return err
	}
	return stderrors.New(cleaned)
}

// archiveErrorText renders err for the git-call log line ("" when nil).
func archiveErrorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ArchiveCleanupOptions configures one archive cleanup run.
type ArchiveCleanupOptions struct {
	VaultPath         string
	VaultName         string
	TasksDir          string
	GoalsDir          string
	TopicsDir         string
	Enabled           bool
	AfterDays         int
	DryRun            bool
	MaxPagesPerCommit int
	MaxPagesPerRun    int
	// FallbackMaxPagesPerRun caps how many pages without completed_date one
	// run resolves from the git history (the slow walk). The rest wait for a
	// later run and are counted in the log.
	FallbackMaxPagesPerRun int
	MaxAttempts            int
	// CacheRoot is the base archive cache directory; the cache clone lives at
	// <CacheRoot>/<VaultName>. Empty means the default base:
	// $XDG_CACHE_HOME/vault-cli/archive when XDG_CACHE_HOME is non-empty,
	// otherwise $HOME/.cache/vault-cli/archive.
	CacheRoot string
}

// ArchiveMove is one page move. From and To are relative to tasks_dir.
type ArchiveMove struct {
	Name       string `json:"name"`
	From       string `json:"from"`
	To         string `json:"to"`
	FinishDate string `json:"finish_date"`
}

// ArchiveSkipped reports a page the run could not place.
type ArchiveSkipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ArchiveCleanupResult is the structured outcome of one run.
type ArchiveCleanupResult struct {
	Enabled        bool             `json:"enabled"`
	DryRun         bool             `json:"dry_run"`
	Moved          int              `json:"moved"`
	Pushes         int              `json:"pushes"`
	Attempts       int              `json:"attempts"`
	ElapsedSeconds float64          `json:"elapsed_seconds"`
	Moves          []ArchiveMove    `json:"moves,omitempty"`
	Skipped        []ArchiveSkipped `json:"skipped,omitempty"`
	// Kept lists eligible pages that stay live because an open task, goal or
	// topic names them in blocked_by or goals. It is informational and does not
	// make the run exit 1.
	Kept []ArchiveSkipped `json:"kept,omitempty"`
}

//counterfeiter:generate -o ../../mocks/archive-cleanup-operation.go --fake-name ArchiveCleanupOperation . ArchiveCleanupOperation

// ArchiveCleanupOperation moves eligible finished task pages into dated archive folders.
type ArchiveCleanupOperation interface {
	Execute(ctx context.Context, options ArchiveCleanupOptions) (ArchiveCleanupResult, error)
}

// NewArchiveCleanupOperation creates the operation. currentDateTime supplies
// "now" for eligibility; git runs through the injected runner.
func NewArchiveCleanupOperation(
	currentDateTime libtime.CurrentDateTime,
	git ArchiveGitRunner,
) ArchiveCleanupOperation {
	return &archiveCleanupOperation{
		currentDateTime: currentDateTime,
		git:             git,
	}
}

type archiveCleanupOperation struct {
	currentDateTime libtime.CurrentDateTime
	git             ArchiveGitRunner
}

// Execute runs one archive cleanup. A disabled vault does nothing and touches
// no repository. An enabled vault fetches the remote branch into its own cache
// clone and never mutates the operator's vault checkout.
func (o *archiveCleanupOperation) Execute(
	ctx context.Context,
	options ArchiveCleanupOptions,
) (ArchiveCleanupResult, error) {
	if !options.Enabled {
		return ArchiveCleanupResult{Enabled: false}, nil
	}

	if err := validateArchiveCleanupOptions(ctx, options); err != nil {
		return ArchiveCleanupResult{}, err
	}

	now := o.currentDateTime.Now().Time()
	started := now
	phaseStarted := now
	logArchivePhase := func(phase string) {
		phaseNow := o.currentDateTime.Now().Time()
		slog.Info("archive phase", "phase", phase, "duration", phaseNow.Sub(phaseStarted))
		phaseStarted = phaseNow
	}

	branch, cloneDir, err := o.archivePrepareCache(ctx, options)
	if err != nil {
		return ArchiveCleanupResult{}, err
	}
	logArchivePhase("prepare")
	head, err := o.fetchBranch(ctx, cloneDir, branch)
	if err != nil {
		return ArchiveCleanupResult{}, errors.Wrapf(ctx, err, "fetch origin %s", branch)
	}
	logArchivePhase("fetch")
	snapshot, err := o.readSnapshot(ctx, cloneDir, head, options.TasksDir, options.GoalsDir)
	if err != nil {
		return ArchiveCleanupResult{}, err
	}
	logArchivePhase("snapshot")
	eligible, kept, skipped, err := o.evaluateEligible(
		ctx, cloneDir, snapshot, nil, options, now,
	)
	if err != nil {
		return ArchiveCleanupResult{}, err
	}
	logArchivePhase("evaluate")
	if len(eligible) > options.MaxPagesPerRun {
		eligible = eligible[:options.MaxPagesPerRun]
	}

	result := ArchiveCleanupResult{
		Enabled: true,
		DryRun:  options.DryRun,
		Kept:    kept,
		Skipped: skipped,
	}
	if options.DryRun {
		moves, buildErr := o.archiveBuildMoves(ctx, options.TasksDir, eligible)
		if buildErr != nil {
			return ArchiveCleanupResult{}, buildErr
		}
		result.Moves = moves
		result.ElapsedSeconds = o.elapsedSeconds(started)
		return result, nil
	}
	if err := o.archiveProcessBatches(
		ctx, &result, options, cloneDir, branch, snapshot, eligible, now,
	); err != nil {
		return ArchiveCleanupResult{}, err
	}
	result.ElapsedSeconds = o.elapsedSeconds(started)
	return result, nil
}

// elapsedSeconds measures the run duration on the injected clock, so the
// result is deterministic in tests and never mixes wall time with clock time.
func (o *archiveCleanupOperation) elapsedSeconds(started time.Time) float64 {
	return o.currentDateTime.Now().Time().Sub(started).Seconds()
}

// validateArchiveCleanupOptions rejects invalid option values before any git
// command runs.
func validateArchiveCleanupOptions(
	ctx context.Context,
	options ArchiveCleanupOptions,
) error {
	if options.AfterDays < 1 {
		return errors.Errorf(ctx, "archive.after_days must be at least 1")
	}
	if options.MaxPagesPerCommit < 1 {
		return errors.Errorf(ctx, "--max-pages-per-commit must be at least 1")
	}
	if options.MaxPagesPerRun < 1 {
		return errors.Errorf(ctx, "--max-pages-per-run must be at least 1")
	}
	if options.FallbackMaxPagesPerRun < 1 {
		return errors.Errorf(ctx, "--max-fallback-pages-per-run must be at least 1")
	}
	if options.MaxAttempts < 1 {
		return errors.Errorf(ctx, "--max-attempts must be at least 1")
	}
	if options.VaultName == "" || options.VaultName == "." || options.VaultName == ".." ||
		strings.ContainsAny(options.VaultName, `/\`) {
		return errors.Errorf(ctx, "vault name must be a plain name, got %q", options.VaultName)
	}
	if strings.TrimSpace(options.TasksDir) == "" {
		return errors.Errorf(ctx, "tasks_dir must not be empty")
	}
	if strings.TrimSpace(options.VaultPath) == "" || !filepath.IsAbs(options.VaultPath) {
		return errors.Errorf(
			ctx,
			"vault path must be an absolute path, got %q",
			options.VaultPath,
		)
	}
	return nil
}

// gitConfigGet reads a git config value from dir. The only mutating-safe use
// against the vault checkout: read-only `config --get`.
func (o *archiveCleanupOperation) gitConfigGet(
	ctx context.Context,
	dir string,
	key string,
) (string, error) {
	stdout, stderr, err := o.git.Run(ctx, dir, nil, nil, "config", "--get", key)
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git config --get %s: %s",
			key,
			strings.TrimSpace(string(stderr)),
		)
	}
	return strings.TrimSpace(string(stdout)), nil
}

// gitRevParseBranch reads the checkout's current branch name. A detached HEAD
// is an error.
func (o *archiveCleanupOperation) gitRevParseBranch(
	ctx context.Context,
	dir string,
) (string, error) {
	stdout, stderr, err := o.git.Run(ctx, dir, nil, nil, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git rev-parse --abbrev-ref HEAD: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	branch := strings.TrimSpace(string(stdout))
	if branch == "" || branch == "HEAD" {
		return "", errors.Errorf(ctx, "vault checkout is on a detached HEAD")
	}
	return branch, nil
}

// resolveCacheCloneDir returns the per-vault cache clone directory.
func (o *archiveCleanupOperation) resolveCacheCloneDir(
	ctx context.Context,
	options ArchiveCleanupOptions,
) (string, error) {
	base, err := o.resolveCacheBase(ctx, options.CacheRoot)
	if err != nil {
		return "", err
	}
	cloneDir, err := filepath.Abs(filepath.Join(base, options.VaultName))
	if err != nil {
		return "", errors.Wrap(ctx, err, "resolve cache clone directory")
	}
	return cloneDir, nil
}

// resolveCacheBase returns cacheRoot when non-empty, otherwise the default
// archive cache base under XDG_CACHE_HOME or the user's home directory.
func (o *archiveCleanupOperation) resolveCacheBase(
	ctx context.Context,
	cacheRoot string,
) (string, error) {
	if cacheRoot != "" {
		return cacheRoot, nil
	}
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "vault-cli", "archive"), nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", errors.Wrap(ctx, err, "get home directory")
	}
	return filepath.Join(homeDir, ".cache", "vault-cli", "archive"), nil
}

// ensureCacheClone creates the bare cache clone when absent and points its
// origin at remoteURL.
func (o *archiveCleanupOperation) ensureCacheClone(
	ctx context.Context,
	cloneDir string,
	remoteURL string,
) error {
	if err := os.MkdirAll(cloneDir, 0700); err != nil {
		return errors.Wrapf(ctx, err, "create cache dir %s", cloneDir)
	}
	if _, err := os.Stat(filepath.Join(cloneDir, "HEAD")); os.IsNotExist(err) {
		if _, stderr, runErr := o.git.Run(ctx, cloneDir, nil, nil, "init", "--bare"); runErr != nil {
			return errors.Wrapf(
				ctx,
				runErr,
				"git init --bare: %s",
				strings.TrimSpace(string(stderr)),
			)
		}
		if _, stderr, runErr := o.git.Run(
			ctx, cloneDir, nil, nil, "remote", "add", "origin", remoteURL,
		); runErr != nil {
			return errors.Wrapf(
				ctx,
				runErr,
				"git remote add origin: %s",
				strings.TrimSpace(string(stderr)),
			)
		}
		return nil
	}
	if _, _, err := o.git.Run(ctx, cloneDir, nil, nil, "remote", "get-url", "origin"); err != nil {
		if _, stderr, addErr := o.git.Run(
			ctx, cloneDir, nil, nil, "remote", "add", "origin", remoteURL,
		); addErr != nil {
			return errors.Wrapf(
				ctx,
				addErr,
				"git remote add origin: %s",
				strings.TrimSpace(string(stderr)),
			)
		}
		return nil
	}
	if _, stderr, setErr := o.git.Run(
		ctx, cloneDir, nil, nil, "remote", "set-url", "origin", remoteURL,
	); setErr != nil {
		return errors.Wrapf(
			ctx,
			setErr,
			"git remote set-url origin: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	return nil
}

// fetchBranch fetches branch from origin into the cache clone and returns the
// fetched head commit SHA.
func (o *archiveCleanupOperation) fetchBranch(
	ctx context.Context,
	cloneDir string,
	branch string,
) (string, error) {
	if _, stderr, err := o.git.Run(
		ctx, cloneDir, nil, nil, "fetch", "origin", branch,
	); err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git fetch origin %s: %s",
			branch,
			strings.TrimSpace(string(stderr)),
		)
	}
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git rev-parse FETCH_HEAD: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	return strings.TrimSpace(string(stdout)), nil
}
