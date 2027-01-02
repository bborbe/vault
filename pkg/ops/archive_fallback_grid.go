// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bborbe/errors"
)

// archiveGridIntervalSize is the number of first-parent commits in one grid
// interval. The number of intervals (and therefore the number of git history
// calls) depends only on the length of the first-parent history, never on the
// number of pages in the batch.
const archiveGridIntervalSize = 128

// archiveGridEmptyTreeSHA is git's empty tree object, used as the older
// boundary of the interval that contains the root commit.
const archiveGridEmptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// archiveGridCommit is one first-parent commit: its SHA and UTC commit time.
type archiveGridCommit struct {
	sha        string
	commitTime time.Time
}

// archiveGridInterval is one consecutive run of first-parent commits. The
// interval covers commits newer than olderBoundary up to and including
// newerCommit.
type archiveGridInterval struct {
	newerCommit   string
	olderBoundary string
	root          bool
}

// archiveGridState holds the per-batch working set of the grid resolver: only
// the pages still pending, their collected history entries and the cached blob
// statuses of the SHAs seen so far. Page content is never retained.
type archiveGridState struct {
	pending  map[string]struct{}
	entries  map[string][]archiveHistoryEntry
	status   map[string]string
	result   map[string]time.Time
	snapshot *archiveSnapshot
}

// record stores a resolved finish time in the result and the snapshot cache and
// removes the page from the pending set.
func (s *archiveGridState) record(pagePath string, finish time.Time) {
	s.result[pagePath] = finish
	s.snapshot.fallbackFinishes[pagePath] = archiveFinishCacheEntry{
		blobSHA: s.snapshot.entries[pagePath].SHA,
		finish:  finish,
	}
	delete(s.pending, pagePath)
}

// resolveFallbackFinishTimesGrid resolves the finish times of a batch of
// fallback pages from the first-parent history. It reads the first-parent
// commit grid in one git call, runs one tree diff per interval and a range log
// only for the intervals that changed a page in the batch. A cached finish
// time whose blob SHA is unchanged is reused without any git call. Intervals
// are processed newest to oldest and a page is resolved as soon as its entries
// contain a status-setting transition; no new interval is started once budget
// has passed since lookupStarted. It returns the resolved finish times and the
// number of pending pages deferred by the budget.
func (o *archiveCleanupOperation) resolveFallbackFinishTimesGrid(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	tasksDir string,
	fallbackPaths []string,
	lookupStarted time.Time,
	budget time.Duration,
) (map[string]time.Time, int, error) {
	result := make(map[string]time.Time, len(fallbackPaths))
	if len(fallbackPaths) == 0 {
		return result, 0, nil
	}
	if snapshot.fallbackFinishes == nil {
		snapshot.fallbackFinishes = make(map[string]archiveFinishCacheEntry)
	}
	pending := make(map[string]struct{}, len(fallbackPaths))
	for _, pagePath := range fallbackPaths {
		blobSHA := snapshot.entries[pagePath].SHA
		if cached, ok := snapshot.fallbackFinishes[pagePath]; ok &&
			cached.blobSHA == blobSHA {
			result[pagePath] = cached.finish
			continue
		}
		pending[pagePath] = struct{}{}
	}
	if len(pending) == 0 {
		return result, 0, nil
	}
	commits, err := o.readArchiveFirstParentCommits(ctx, cloneDir, snapshot.head)
	if err != nil {
		return nil, 0, err
	}
	state := &archiveGridState{
		pending:  pending,
		entries:  make(map[string][]archiveHistoryEntry, len(pending)),
		status:   make(map[string]string),
		result:   result,
		snapshot: snapshot,
	}
	stopped := false
	for _, interval := range archiveGridIntervals(commits) {
		if budget > 0 && o.currentDateTime.Now().Time().Sub(lookupStarted) >= budget {
			stopped = true
			break
		}
		if err := o.resolveArchiveGridInterval(
			ctx, cloneDir, tasksDir, interval, state,
		); err != nil {
			return nil, 0, err
		}
		if len(state.pending) == 0 {
			break
		}
	}
	if stopped {
		return result, len(state.pending), nil
	}
	archiveGridFinishPending(state)
	return result, 0, nil
}

// archiveGridFinishPending dates every pending page that has history entries
// with its newest touching commit once the history is exhausted without a
// budget stop. A pending page with no entries stays unresolved.
func archiveGridFinishPending(state *archiveGridState) {
	for pagePath := range state.pending {
		entries := state.entries[pagePath]
		if len(entries) == 0 {
			continue
		}
		state.record(pagePath, entries[0].commitTime)
	}
}

// resolveArchiveGridInterval processes one grid interval: it finds the pending
// batch paths that changed in the interval, reads their range log and resolves
// every page whose collected entries now contain a status-setting transition.
func (o *archiveCleanupOperation) resolveArchiveGridInterval(
	ctx context.Context,
	cloneDir string,
	tasksDir string,
	interval archiveGridInterval,
	state *archiveGridState,
) error {
	changed, err := o.archiveGridChangedPaths(ctx, cloneDir, tasksDir, interval, state.pending)
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		return nil
	}
	entriesByPath, err := o.archiveGridRangeHistory(ctx, cloneDir, interval, changed)
	if err != nil {
		return err
	}
	shas := collectArchiveGridSHAs(entriesByPath)
	if err := o.ensureArchiveGridStatuses(ctx, cloneDir, shas, state.status); err != nil {
		return err
	}
	for _, pagePath := range changed {
		entries := entriesByPath[pagePath]
		if len(entries) == 0 {
			continue
		}
		state.entries[pagePath] = append(state.entries[pagePath], entries...)
		finish, ok := archiveFinishTransition(
			state.entries[pagePath],
			func(sha string) string { return state.status[sha] },
		)
		if !ok {
			continue
		}
		state.record(pagePath, finish)
		delete(state.entries, pagePath)
	}
	return nil
}

// readArchiveFirstParentCommits reads the first-parent history of head in one
// git call, newest first.
func (o *archiveCleanupOperation) readArchiveFirstParentCommits(
	ctx context.Context,
	cloneDir string,
	head string,
) ([]archiveGridCommit, error) {
	stdout, stderr, err := o.git.Run(
		ctx, cloneDir, nil, nil,
		"log", "--first-parent", "--format=%H %ct", head,
	)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git log --first-parent %s: %s",
			head,
			strings.TrimSpace(string(stderr)),
		)
	}
	return parseArchiveFirstParentLog(ctx, stdout)
}

// parseArchiveFirstParentLog parses `git log --first-parent --format=%H %ct`
// output into newest-first commits with UTC commit times.
func parseArchiveFirstParentLog(
	ctx context.Context,
	output []byte,
) ([]archiveGridCommit, error) {
	commits := make([]archiveGridCommit, 0)
	for _, rawLine := range strings.Split(string(output), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, errors.Errorf(ctx, "malformed first-parent line: %q", line)
		}
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, errors.Wrapf(
				ctx, err, "parse first-parent timestamp %q", fields[1],
			)
		}
		commits = append(commits, archiveGridCommit{
			sha:        fields[0],
			commitTime: time.Unix(seconds, 0).UTC(),
		})
	}
	return commits, nil
}

// archiveGridIntervals splits the newest-first first-parent commit list into
// consecutive intervals of archiveGridIntervalSize commits. The older boundary
// of an interval is the first-parent commit immediately after it; the interval
// that reaches the root commit uses git's empty tree as its older boundary.
func archiveGridIntervals(commits []archiveGridCommit) []archiveGridInterval {
	if len(commits) == 0 {
		return nil
	}
	intervals := make(
		[]archiveGridInterval,
		0,
		(len(commits)+archiveGridIntervalSize-1)/archiveGridIntervalSize,
	)
	for start := 0; start < len(commits); start += archiveGridIntervalSize {
		end := start + archiveGridIntervalSize
		if end > len(commits) {
			end = len(commits)
		}
		interval := archiveGridInterval{newerCommit: commits[start].sha}
		if end < len(commits) {
			interval.olderBoundary = commits[end].sha
		} else {
			interval.olderBoundary = archiveGridEmptyTreeSHA
			interval.root = true
		}
		intervals = append(intervals, interval)
	}
	return intervals
}

// archiveGridTasksDir returns the slash-separated literal tasks directory used
// as the tree-diff pathspec, trimming a trailing slash and falling back to "."
// when empty.
func archiveGridTasksDir(tasksDir string) string {
	dir := strings.TrimSuffix(filepath.ToSlash(tasksDir), "/")
	if dir == "" {
		dir = "."
	}
	return dir
}

// archiveGridChangedPaths runs one tree diff for the interval over the literal
// tasks directory and returns the sorted pending batch paths that changed.
func (o *archiveCleanupOperation) archiveGridChangedPaths(
	ctx context.Context,
	cloneDir string,
	tasksDir string,
	interval archiveGridInterval,
	pending map[string]struct{},
) ([]string, error) {
	stdout, stderr, err := o.git.Run(
		ctx,
		cloneDir,
		nil,
		nil,
		"diff",
		"--name-only",
		"-z",
		"--no-renames",
		interval.olderBoundary,
		interval.newerCommit,
		"--",
		":(literal)"+archiveGridTasksDir(tasksDir),
	)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git diff --name-only %s %s: %s",
			interval.olderBoundary,
			interval.newerCommit,
			strings.TrimSpace(string(stderr)),
		)
	}
	changed := make([]string, 0)
	seen := make(map[string]struct{})
	for _, token := range strings.Split(string(stdout), "\x00") {
		if _, ok := pending[token]; !ok {
			continue
		}
		if _, duplicate := seen[token]; duplicate {
			continue
		}
		seen[token] = struct{}{}
		changed = append(changed, token)
	}
	sort.Strings(changed)
	return changed, nil
}

// archiveGridRangeHistory runs one range log for the interval over the changed
// batch paths as literal pathspecs and parses it into newest-first history
// entries per path.
func (o *archiveCleanupOperation) archiveGridRangeHistory(
	ctx context.Context,
	cloneDir string,
	interval archiveGridInterval,
	changed []string,
) (map[string][]archiveHistoryEntry, error) {
	rangeSpec := interval.olderBoundary + ".." + interval.newerCommit
	if interval.root {
		rangeSpec = interval.newerCommit
	}
	args := make([]string, 0, 7+len(changed))
	args = append(
		args,
		"log",
		"--format=commit:%ct",
		"--raw",
		"--no-renames",
		"-z",
		rangeSpec,
		"--",
	)
	for _, pagePath := range changed {
		args = append(args, ":(literal)"+pagePath)
	}
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, args...)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git log --raw %s: %s",
			rangeSpec,
			strings.TrimSpace(string(stderr)),
		)
	}
	changedSet := make(map[string]struct{}, len(changed))
	for _, pagePath := range changed {
		changedSet[pagePath] = struct{}{}
	}
	return parseArchiveHistory(ctx, stdout, changedSet)
}

// collectArchiveGridSHAs returns the sorted unique non-zero old and new blob
// SHAs referenced by the interval's history entries.
func collectArchiveGridSHAs(
	entriesByPath map[string][]archiveHistoryEntry,
) []string {
	shas := make([]string, 0)
	seen := make(map[string]struct{})
	for _, entries := range entriesByPath {
		for _, entry := range entries {
			for _, sha := range []string{entry.oldSHA, entry.newSHA} {
				if archiveIsZeroSHA(sha) {
					continue
				}
				if _, ok := seen[sha]; ok {
					continue
				}
				seen[sha] = struct{}{}
				shas = append(shas, sha)
			}
		}
	}
	sort.Strings(shas)
	return shas
}

// ensureArchiveGridStatuses reads the blobs for the given SHAs in chunks of at
// most archiveBlobBatchSize, caching only each blob's parsed status and
// dropping the content right after extraction.
func (o *archiveCleanupOperation) ensureArchiveGridStatuses(
	ctx context.Context,
	cloneDir string,
	shas []string,
	statuses map[string]string,
) error {
	missing := make([]string, 0, len(shas))
	for _, sha := range shas {
		if _, ok := statuses[sha]; ok {
			continue
		}
		missing = append(missing, sha)
	}
	for start := 0; start < len(missing); start += archiveBlobBatchSize {
		end := start + archiveBlobBatchSize
		if end > len(missing) {
			end = len(missing)
		}
		chunk := missing[start:end]
		blobs, err := o.readBlobs(ctx, cloneDir, chunk)
		if err != nil {
			return err
		}
		for _, sha := range chunk {
			content, ok := blobs[sha]
			if !ok {
				statuses[sha] = ""
				continue
			}
			statuses[sha] = archiveBlobStatus(ctx, content)
		}
	}
	return nil
}

// archiveFinishTransition reports the commit date of the newest status-setting
// transition in entries (newest first) and whether one was found: a new blob
// that is terminal whose old blob is absent or non-terminal.
func archiveFinishTransition(
	entries []archiveHistoryEntry,
	statusOf func(string) string,
) (time.Time, bool) {
	for _, entry := range entries {
		if archiveIsZeroSHA(entry.newSHA) {
			continue
		}
		if !archiveStatusTerminal(statusOf(entry.newSHA)) {
			continue
		}
		if archiveIsZeroSHA(entry.oldSHA) || !archiveStatusTerminal(statusOf(entry.oldSHA)) {
			return entry.commitTime, true
		}
	}
	return time.Time{}, false
}
