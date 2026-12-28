// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bborbe/errors"
)

// archivePrepareCache resolves the vault's remote URL and branch and prepares
// the per-vault cache clone. Only read-only commands run in the vault path.
func (o *archiveCleanupOperation) archivePrepareCache(
	ctx context.Context,
	options ArchiveCleanupOptions,
) (string, string, error) {
	remoteURL, err := o.gitConfigGet(ctx, options.VaultPath, "remote.origin.url")
	if err != nil {
		return "", "", errors.Wrapf(ctx, err, "read remote url")
	}
	branch, err := o.gitRevParseBranch(ctx, options.VaultPath)
	if err != nil {
		return "", "", errors.Wrapf(ctx, err, "read branch")
	}
	cloneDir, err := o.resolveCacheCloneDir(ctx, options)
	if err != nil {
		return "", "", err
	}
	if err := o.ensureCacheClone(ctx, cloneDir, remoteURL); err != nil {
		return "", "", err
	}
	return branch, cloneDir, nil
}

// archiveProcessBatches processes the selected pages in consecutive batches.
func (o *archiveCleanupOperation) archiveProcessBatches(
	ctx context.Context,
	result *ArchiveCleanupResult,
	options ArchiveCleanupOptions,
	cloneDir string,
	branch string,
	snapshot *archiveSnapshot,
	selected []archiveEligiblePage,
	now time.Time,
) error {
	batches := archiveChunkBatches(selected, options.MaxPagesPerCommit)
	needFullRecheck := false
	for _, batch := range batches {
		nextSnapshot, nextFullRecheck, err := o.archiveProcessBatch(
			ctx, result, options, cloneDir, branch, snapshot, batch, now, needFullRecheck,
		)
		if err != nil {
			return err
		}
		snapshot = nextSnapshot
		needFullRecheck = nextFullRecheck
	}
	return nil
}

// archiveProcessBatch builds and pushes one batch, retrying rejected pushes.
// After a rejected push it re-fetches the branch and re-evaluates the batch
// against the refetched snapshot, reusing the fallback finish times resolved
// before the first push for every page whose blob did not change.
func (o *archiveCleanupOperation) archiveProcessBatch(
	ctx context.Context,
	result *ArchiveCleanupResult,
	options ArchiveCleanupOptions,
	cloneDir string,
	branch string,
	snapshot *archiveSnapshot,
	batch []archiveEligiblePage,
	now time.Time,
	needFullRecheck bool,
) (*archiveSnapshot, bool, error) {
	remaining := batch
	attemptsUsed := 0
	for {
		rechecked, kept, skipped, err := o.archiveRecheckPages(
			ctx, cloneDir, snapshot, remaining, options, now, needFullRecheck,
		)
		if err != nil {
			return snapshot, needFullRecheck, err
		}
		result.Kept = appendArchiveKept(result.Kept, kept)
		result.Skipped = appendArchiveKept(result.Skipped, skipped)
		remaining = rechecked
		if len(remaining) == 0 {
			return snapshot, needFullRecheck, nil
		}
		var collided []archiveCollision
		remaining, collided = archiveDropArchiveCollisions(snapshot, options.TasksDir, remaining)
		for _, c := range collided {
			result.Skipped = append(result.Skipped, ArchiveSkipped{
				Name:   c.name,
				Reason: c.reason,
			})
		}
		if len(remaining) == 0 {
			return snapshot, needFullRecheck, nil
		}
		commitSHA, moves, err := o.archivePrepareCommit(
			ctx, cloneDir, snapshot.head, options.TasksDir, remaining,
		)
		if err != nil {
			return snapshot, needFullRecheck, err
		}
		attemptsUsed++
		result.Attempts++
		_, stderr, pushErr := o.git.Run(
			ctx, cloneDir, nil, nil, "push", "origin", commitSHA+":refs/heads/"+branch,
		)
		if pushErr == nil {
			o.archiveRecordPushSuccess(result, snapshot, remaining, moves, commitSHA)
			return snapshot, needFullRecheck, nil
		}
		done, failureErr := o.archiveHandlePushFailure(
			ctx, result, options, remaining, attemptsUsed, pushErr, stderr,
		)
		if failureErr != nil || done {
			return snapshot, needFullRecheck, failureErr
		}
		snapshot, err = o.archiveRefetchSnapshot(ctx, cloneDir, branch, options, snapshot)
		if err != nil {
			return snapshot, needFullRecheck, err
		}
		needFullRecheck = true
	}
}

// archiveRecheckPages re-checks a batch either fully or against unchanged blobs.
func (o *archiveCleanupOperation) archiveRecheckPages(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	remaining []archiveEligiblePage,
	options ArchiveCleanupOptions,
	now time.Time,
	needFullRecheck bool,
) ([]archiveEligiblePage, []ArchiveSkipped, []ArchiveSkipped, error) {
	if needFullRecheck {
		eligible, kept, skipped, err := o.evaluateEligible(
			ctx, cloneDir, snapshot, archivePagePaths(remaining), options, now,
		)
		if err != nil {
			return nil, nil, nil, err
		}
		skipped = append(skipped, archiveUnaccountedSkipped(remaining, eligible, kept, skipped)...)
		return eligible, kept, skipped, nil
	}
	return o.archiveRecheckBatch(ctx, cloneDir, snapshot, remaining, options, now)
}

// appendArchiveKept appends kept entries without repeating a name already
// recorded, so a re-check after a rejected push does not duplicate them.
func appendArchiveKept(existing, added []ArchiveSkipped) []ArchiveSkipped {
	if len(added) == 0 {
		return existing
	}
	seen := make(map[string]struct{}, len(existing))
	for _, entry := range existing {
		seen[entry.Name] = struct{}{}
	}
	for _, entry := range added {
		if _, ok := seen[entry.Name]; ok {
			continue
		}
		seen[entry.Name] = struct{}{}
		existing = append(existing, entry)
	}
	return existing
}

// archivePrepareCommit validates paths and builds the batch commit.
func (o *archiveCleanupOperation) archivePrepareCommit(
	ctx context.Context,
	cloneDir string,
	head string,
	tasksDir string,
	remaining []archiveEligiblePage,
) (string, []ArchiveMove, error) {
	moves, err := o.archiveBuildMoves(ctx, tasksDir, remaining)
	if err != nil {
		return "", nil, err
	}
	commitSHA, err := o.archiveBuildCommit(ctx, cloneDir, head, tasksDir, remaining, moves)
	if err != nil {
		return "", nil, err
	}
	return commitSHA, moves, nil
}

// archiveRecordPushSuccess records a successful push in the result and snapshot.
func (o *archiveCleanupOperation) archiveRecordPushSuccess(
	result *ArchiveCleanupResult,
	snapshot *archiveSnapshot,
	remaining []archiveEligiblePage,
	moves []ArchiveMove,
	commitSHA string,
) {
	result.Pushes++
	result.Moves = append(result.Moves, moves...)
	result.Moved += len(remaining)
	snapshot.applyMoves(snapshot.tasksPrefix, remaining, moves)
	snapshot.head = commitSHA
}

// archiveRefetchSnapshot fetches the branch again and reads its new tree. The
// fallback finish times resolved earlier in the run are carried into the new
// snapshot, so the re-check after a rejected push reuses them for every page
// whose blob did not change.
func (o *archiveCleanupOperation) archiveRefetchSnapshot(
	ctx context.Context,
	cloneDir string,
	branch string,
	options ArchiveCleanupOptions,
	previous *archiveSnapshot,
) (*archiveSnapshot, error) {
	newHead, err := o.fetchBranch(ctx, cloneDir, branch)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "re-fetch origin %s", branch)
	}
	snapshot, err := o.readSnapshot(ctx, cloneDir, newHead, options.TasksDir, options.GoalsDir)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		snapshot.fallbackFinishes = previous.fallbackFinishes
	}
	return snapshot, nil
}

// archiveHandlePushFailure decides whether a rejected push ends the batch
// (exhausted attempts or a fatal error) and otherwise waits before retrying.
func (o *archiveCleanupOperation) archiveHandlePushFailure(
	ctx context.Context,
	result *ArchiveCleanupResult,
	options ArchiveCleanupOptions,
	remaining []archiveEligiblePage,
	attemptsUsed int,
	pushErr error,
	stderr []byte,
) (bool, error) {
	if ctx.Err() != nil {
		return true, errors.Wrap(ctx, ctx.Err(), "push archive commit")
	}
	if !archiveIsPushRejection(pushErr, stderr) {
		return true, errors.Wrapf(
			ctx, pushErr, "git push: %s", strings.TrimSpace(string(stderr)),
		)
	}
	if attemptsUsed >= options.MaxAttempts {
		reason := fmt.Sprintf("push rejected after %d attempts", attemptsUsed)
		for _, page := range remaining {
			result.Skipped = append(result.Skipped, ArchiveSkipped{
				Name:   page.Name,
				Reason: reason,
			})
		}
		return true, nil
	}
	if err := archiveWaitRetry(ctx, attemptsUsed); err != nil {
		return true, err
	}
	return false, nil
}
