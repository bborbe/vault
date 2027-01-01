// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"strconv"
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
// After a rejected push it re-fetches the branch and re-evaluates only the
// batch against the refetched snapshot. The eligibility caches resolved before
// the first push — the fallback finish times, the fallback window check and
// the open-referrer protection — are carried into the refetched snapshot and
// updated from the commits between the two heads only, so a retry re-validates
// the batch in seconds instead of re-walking the whole history.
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
		snapshot, err = o.archiveRefetchSnapshot(ctx, cloneDir, branch, options, snapshot, now)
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
// eligibility caches resolved earlier in the run — the fallback finish times,
// the fallback window check and the open-referrer protection — are carried
// into the new snapshot and updated from the commits between the two heads
// only, so the re-check after a rejected push is a fast delta instead of a
// full re-walk.
func (o *archiveCleanupOperation) archiveRefetchSnapshot(
	ctx context.Context,
	cloneDir string,
	branch string,
	options ArchiveCleanupOptions,
	previous *archiveSnapshot,
	now time.Time,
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
		if err := o.archiveCarryEligibilityCaches(
			ctx, cloneDir, snapshot, previous, options, now,
		); err != nil {
			return nil, err
		}
	}
	return snapshot, nil
}

// archiveCarryEligibilityCaches copies the previous snapshot's eligibility
// caches into the refetched snapshot and applies the commits between the two
// heads to them: a fallback page touched by a commit inside the after_days
// window is marked touched, and a referrer the commits changed or added is
// re-read so a newly open referrer protects its pages. A branch whose new head
// does not descend from the previous head cannot be checked by a range, so the
// carried caches are dropped and the re-check recomputes them from the new
// head.
func (o *archiveCleanupOperation) archiveCarryEligibilityCaches(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	previous *archiveSnapshot,
	options ArchiveCleanupOptions,
	now time.Time,
) error {
	if previous.fallbackTouched != nil {
		snapshot.fallbackTouched = make(map[string]bool, len(previous.fallbackTouched))
		for pagePath, touched := range previous.fallbackTouched {
			snapshot.fallbackTouched[pagePath] = touched
		}
	}
	if previous.protectedNames != nil {
		snapshot.protectedNames = make(map[string]string, len(previous.protectedNames))
		for name, reason := range previous.protectedNames {
			snapshot.protectedNames[name] = reason
		}
	}
	if previous.head == snapshot.head {
		return nil
	}
	descends, err := o.archiveHeadDescends(ctx, cloneDir, previous.head, snapshot.head)
	if err != nil {
		return err
	}
	if !descends {
		snapshot.protectedNames = nil
		snapshot.fallbackTouched = make(map[string]bool)
		return nil
	}
	rangeTouched, err := o.archiveRangeTouchedPaths(ctx, cloneDir, previous.head, snapshot.head)
	if err != nil {
		return err
	}
	if len(rangeTouched) == 0 {
		return nil
	}
	windowStart := now.Add(-time.Duration(options.AfterDays) * 24 * time.Hour)
	for pagePath, touchedAt := range rangeTouched {
		if _, checked := snapshot.fallbackTouched[pagePath]; !checked {
			continue
		}
		if !touchedAt.Before(windowStart) {
			snapshot.fallbackTouched[pagePath] = true
		}
	}
	if snapshot.protectedNames != nil {
		return o.archiveExtendProtectedNames(ctx, cloneDir, snapshot, options, rangeTouched)
	}
	return nil
}

// archiveHeadDescends reports whether toHead is a descendant of fromHead, so
// the commits between the two heads are exactly the range fromHead..toHead.
func (o *archiveCleanupOperation) archiveHeadDescends(
	ctx context.Context,
	cloneDir string,
	fromHead string,
	toHead string,
) (bool, error) {
	if fromHead == "" || toHead == "" || fromHead == toHead {
		return fromHead == toHead, nil
	}
	if _, _, err := o.git.Run(
		ctx, cloneDir, nil, nil, "merge-base", "--is-ancestor", fromHead, toHead,
	); err != nil {
		if ctx.Err() != nil {
			return false, errors.Wrap(ctx, ctx.Err(), "check head ancestry")
		}
		return false, nil
	}
	return true, nil
}

// archiveRangeTouchedPaths returns every path touched by a commit between the
// two heads, with the newest commit time that touched it. The walk is limited
// to the range, which on a vault whose sync commits every few seconds is a
// handful of commits. -m shows a merge commit's diff against each parent and
// --full-history keeps every commit, so a path changed and reverted inside the
// range is still listed.
func (o *archiveCleanupOperation) archiveRangeTouchedPaths(
	ctx context.Context,
	cloneDir string,
	fromHead string,
	toHead string,
) (map[string]time.Time, error) {
	args := []string{
		"log",
		"--full-history",
		"-m",
		"--format=commit:%ct",
		"--name-only",
		"--no-renames",
		"-z",
		fromHead + ".." + toHead,
	}
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, args...)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git log --full-history %s..%s: %s",
			fromHead,
			toHead,
			strings.TrimSpace(string(stderr)),
		)
	}
	return parseArchiveRangeTouched(ctx, stdout)
}

// parseArchiveRangeTouched parses the NUL-delimited output of
// `git log --format=commit:%ct --name-only -z` into the newest commit time per
// touched path.
func parseArchiveRangeTouched(
	ctx context.Context,
	output []byte,
) (map[string]time.Time, error) {
	touched := make(map[string]time.Time)
	var commitTime time.Time
	hasTime := false
	for i, raw := range strings.Split(string(output), "\x00") {
		if err := archiveParseCtxError(ctx, i); err != nil {
			return nil, err
		}
		token := strings.TrimLeft(raw, "\r\n")
		if token == "" {
			continue
		}
		if strings.HasPrefix(token, "commit:") {
			seconds, parseErr := strconv.ParseInt(
				strings.TrimPrefix(token, "commit:"), 10, 64,
			)
			if parseErr != nil {
				return nil, errors.Wrapf(ctx, parseErr, "parse commit timestamp %q", token)
			}
			commitTime = time.Unix(seconds, 0).UTC()
			hasTime = true
			continue
		}
		if !hasTime {
			continue
		}
		if existing, ok := touched[token]; !ok || commitTime.After(existing) {
			touched[token] = commitTime
		}
	}
	return touched, nil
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
