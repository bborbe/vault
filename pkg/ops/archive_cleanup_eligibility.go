// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

// archiveEligiblePage is one task page that satisfies every eligibility rule.
type archiveEligiblePage struct {
	Name    string
	Path    string
	Mode    string
	BlobSHA string
	Finish  time.Time
}

// archiveHistoryEntry is one changed path in a fetched-history commit.
type archiveHistoryEntry struct {
	commitTime time.Time
	oldSHA     string
	newSHA     string
}

// archiveCandidateItem is a task page blob resolved from the snapshot.
type archiveCandidateItem struct {
	path  string
	name  string
	entry archiveTreeEntry
}

// archivePendingPage is a page that passed the non-goal rules and is awaiting
// goal-status resolution.
type archivePendingPage struct {
	item      archiveCandidateItem
	meta      archivePageMeta
	goalPaths []string
}

// archiveFinishedPage is a page with a resolved finish instant.
type archiveFinishedPage struct {
	item   archiveCandidateItem
	finish time.Time
}

// evaluateEligible evaluates the eligibility rules against the fetched
// snapshot. candidatePaths limits the evaluation to those live paths; nil means
// every top-level task page in the snapshot. The second return lists pages that
// are eligible by the move rules but stay live because an open task, goal or
// topic names them in blocked_by or goals, with the reason for each.
func (o *archiveCleanupOperation) evaluateEligible(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	candidatePaths []string,
	options ArchiveCleanupOptions,
	now time.Time,
) ([]archiveEligiblePage, []ArchiveSkipped, []ArchiveSkipped, error) {
	items, pageSHAs := collectArchiveCandidateItems(snapshot, candidatePaths)
	if len(items) == 0 {
		return nil, nil, nil, nil
	}
	metas, err := o.readArchivePageMeta(ctx, cloneDir, pageSHAs)
	if err != nil {
		return nil, nil, nil, err
	}
	pending, goalPaths, goalSHAs, ambiguousSkipped := filterArchivePendingPages(
		snapshot, items, metas, now,
	)
	if len(pending) == 0 {
		return nil, nil, ambiguousSkipped, nil
	}
	// Computed once per snapshot (a new fetch builds a new snapshot, so names
	// added between attempts are always seen), before the history pass.
	protected, err := o.archiveProtectedNamesForSnapshot(ctx, cloneDir, snapshot, options)
	if err != nil {
		return nil, nil, nil, err
	}
	goalTerminal, err := o.evaluateArchiveGoalStatuses(
		ctx, cloneDir, snapshot, goalPaths, goalSHAs,
	)
	if err != nil {
		return nil, nil, nil, err
	}
	finished, fallbackPages := splitArchiveFinishedPages(pending, goalTerminal)
	var keptSkipped []ArchiveSkipped
	if len(fallbackPages) > 0 {
		var fallbackKept []ArchiveSkipped
		finished, fallbackKept, err = o.resolveFallbackPages(
			ctx, cloneDir, snapshot, options, now, fallbackPages, protected, finished,
		)
		if err != nil {
			return nil, nil, nil, err
		}
		keptSkipped = append(keptSkipped, fallbackKept...)
	}
	eligible := selectArchiveEligiblePages(finished, options.AfterDays, now)
	keptEligible := make([]archiveEligiblePage, 0, len(eligible))
	for _, page := range eligible {
		if reason, ok := protected[page.Name]; ok {
			keptSkipped = append(keptSkipped, ArchiveSkipped{
				Name:   page.Name,
				Reason: reason,
			})
			continue
		}
		keptEligible = append(keptEligible, page)
	}
	return keptEligible, keptSkipped, ambiguousSkipped, nil
}

// resolveFallbackPages resolves the finish time of the fallback pages for this
// run: protected pages are reported as kept, the remaining candidates are cut
// to options.FallbackMaxPagesPerRun with the time-based rotation, and the
// selected batch is resolved with the exact history walk within the lookup
// budget. Pages not reached or not resolved are counted in the log and wait
// for a later run.
func (o *archiveCleanupOperation) resolveFallbackPages(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	options ArchiveCleanupOptions,
	now time.Time,
	fallbackPages []archivePendingPage,
	protected map[string]string,
	finished []archiveFinishedPage,
) ([]archiveFinishedPage, []ArchiveSkipped, error) {
	keptSkipped := make([]ArchiveSkipped, 0)
	candidates := make([]string, 0, len(fallbackPages))
	for _, pp := range fallbackPages {
		if reason, ok := protected[pp.item.name]; ok {
			keptSkipped = append(keptSkipped, ArchiveSkipped{
				Name:   pp.item.name,
				Reason: reason,
			})
			continue
		}
		candidates = append(candidates, pp.item.path)
	}
	batch, deferred := selectArchiveFallbackBatch(
		candidates, options.FallbackMaxPagesPerRun, now,
	)
	if deferred > 0 {
		slog.Info("archive fallback deferred to a later run", "count", deferred)
	}
	if len(batch) == 0 {
		return finished, keptSkipped, nil
	}
	finishes, deferredByBudget, err := o.resolveFallbackFinishTimes(
		ctx, cloneDir, snapshot, options.TasksDir, batch, now,
		archiveFallbackLookupBudget,
	)
	if err != nil {
		return nil, nil, err
	}
	if deferredByBudget > 0 {
		slog.Info("archive fallback deferred to a later run", "count", deferredByBudget)
	}
	touched, touchedErr := o.readArchiveFallbackTouched(
		ctx, cloneDir, snapshot, batch,
		now.Add(-time.Duration(options.AfterDays)*24*time.Hour),
	)
	if touchedErr != nil {
		return nil, nil, touchedErr
	}
	batchSet := make(map[string]struct{}, len(batch))
	for _, pagePath := range batch {
		batchSet[pagePath] = struct{}{}
	}
	unresolved := 0
	touchedCount := 0
	for _, pp := range fallbackPages {
		if _, inBatch := batchSet[pp.item.path]; !inBatch {
			continue
		}
		if _, isTouched := touched[pp.item.path]; isTouched {
			touchedCount++
			continue
		}
		finish, ok := finishes[pp.item.path]
		if !ok {
			unresolved++
			continue
		}
		finished = append(finished, archiveFinishedPage{item: pp.item, finish: finish})
	}
	if touchedCount > 0 {
		slog.Info("archive fallback touched in window", "count", touchedCount)
	}
	if unresolved > 0 {
		slog.Info("archive fallback finish unresolved", "count", unresolved)
	}
	return finished, keptSkipped, nil
}

// readArchiveFallbackTouched returns the batch pages that any commit in the
// last after_days touched, read with one `git log --full-history --since`
// over the batch's literal pathspecs. --full-history keeps a commit on a
// merged side branch even when the merge returned the page to the same blob,
// so a reopen and finish inside the window is always seen.
//
// The result is cached on the snapshot per page path, and a page the cache
// already holds is not walked again: after a rejected push the re-check of an
// unchanged batch therefore never repeats the --full-history walk, which on
// the 42k-page vault takes ~25 minutes.
func (o *archiveCleanupOperation) readArchiveFallbackTouched(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	batch []string,
	windowStart time.Time,
) (map[string]struct{}, error) {
	touched := make(map[string]struct{})
	if len(batch) == 0 {
		return touched, nil
	}
	uncached := make([]string, 0, len(batch))
	for _, pagePath := range batch {
		wasTouched, checked := snapshot.fallbackTouched[pagePath]
		if checked {
			if wasTouched {
				touched[pagePath] = struct{}{}
			}
			continue
		}
		uncached = append(uncached, pagePath)
	}
	if len(uncached) == 0 {
		return touched, nil
	}
	args := make([]string, 0, 10+len(uncached))
	args = append(args,
		"log",
		"--full-history",
		"--since="+windowStart.UTC().Format(time.RFC3339),
		"--format=",
		"--name-only",
		"--no-renames",
		"-z",
		snapshot.head,
		"--",
	)
	for _, pagePath := range uncached {
		args = append(args, ":(literal)"+pagePath)
	}
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, args...)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git log --full-history --since %s: %s",
			snapshot.head,
			strings.TrimSpace(string(stderr)),
		)
	}
	batchSet := make(map[string]struct{}, len(uncached))
	for _, pagePath := range uncached {
		batchSet[pagePath] = struct{}{}
	}
	for _, token := range strings.Split(string(stdout), "\x00") {
		entryPath := strings.TrimLeft(token, "\r\n")
		if _, ok := batchSet[entryPath]; ok {
			touched[entryPath] = struct{}{}
		}
	}
	for _, pagePath := range uncached {
		_, wasTouched := touched[pagePath]
		snapshot.fallbackTouched[pagePath] = wasTouched
	}
	return touched, nil
}

// archiveFallbackLookupBudget is the longest a run spends starting new history
// walk chunks for fallback pages. Chunks not started when the budget is used
// up are deferred to a later run.
const archiveFallbackLookupBudget = 25 * time.Minute

// selectArchiveFallbackBatch returns at most limit paths of candidates, sorted
// by path, starting at an offset chosen from the run time so a page that stays
// live (too young or unresolvable) does not hold the same slots every run. The
// rotation keeps no state: consecutive hourly runs move the window forward by
// limit, so every page gets its turn.
func selectArchiveFallbackBatch(
	candidates []string,
	limit int,
	now time.Time,
) ([]string, int) {
	if len(candidates) == 0 {
		return nil, 0
	}
	sorted := append([]string(nil), candidates...)
	sort.Strings(sorted)
	if limit < 1 || len(sorted) <= limit {
		return sorted, 0
	}
	hour := now.UTC().Unix() / 3600
	offset := int((hour * int64(limit)) % int64(len(sorted)))
	if offset < 0 {
		offset += len(sorted)
	}
	batch := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		batch = append(batch, sorted[(offset+i)%len(sorted)])
	}
	return batch, len(sorted) - len(batch)
}

// archiveProtectedNamesForSnapshot caches the protected names on the snapshot.
// The cache is per snapshot: after a new fetch a new snapshot is built, so a
// page named by an open referrer in the meantime is protected again.
func (o *archiveCleanupOperation) archiveProtectedNamesForSnapshot(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	options ArchiveCleanupOptions,
) (map[string]string, error) {
	if snapshot.protectedNames != nil {
		return snapshot.protectedNames, nil
	}
	protected, err := o.archiveProtectedNames(ctx, cloneDir, snapshot, options)
	if err != nil {
		return nil, err
	}
	snapshot.protectedNames = protected
	return protected, nil
}

// archiveProtectedNames computes the live task page names that an open task,
// goal or topic names in its blocked_by or goals frontmatter. Operator-approved
// rule (2026-12-24, card b137b7244bd18a5bd390f7de736d7c19): a finished page
// stays in place as long as an open task, goal or topic names it as a blocker
// or parent goal. A referrer is open unless its status is completed or aborted;
// an unreadable referrer is skipped. Links are normalised like goal links
// (brackets, alias, heading, path prefix, .md). The map value is the reason
// reported for the kept page.
func (o *archiveCleanupOperation) archiveProtectedNames(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	options ArchiveCleanupOptions,
) (map[string]string, error) {
	goalsPrefix := snapshot.goalPrefix
	topicsPrefix := archiveDirPrefix(options.TopicsDir)
	referrers := archiveReferrerEntries(snapshot, goalsPrefix, topicsPrefix)
	if len(referrers) == 0 {
		return map[string]string{}, nil
	}
	protected := make(map[string]string)
	if err := o.archiveCollectReferrerBlobs(ctx, cloneDir, snapshot, options, referrers, protected); err != nil {
		return nil, err
	}
	return protected, nil
}

// archiveCollectReferrerBlobs reads the referrer blobs in bounded chunks and
// adds the links of every open referrer to protected, keeping the first reason
// recorded for a name.
func (o *archiveCleanupOperation) archiveCollectReferrerBlobs(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	options ArchiveCleanupOptions,
	referrers []archiveReferrer,
	protected map[string]string,
) error {
	if len(referrers) == 0 {
		return nil
	}
	goalsPrefix := snapshot.goalPrefix
	topicsPrefix := archiveDirPrefix(options.TopicsDir)
	sort.Slice(referrers, func(i, j int) bool { return referrers[i].path < referrers[j].path })
	shas := archiveReferrerSHAs(referrers)
	refsBySHA := make(map[string][]archiveReferrer, len(shas))
	for _, ref := range referrers {
		refsBySHA[ref.sha] = append(refsBySHA[ref.sha], ref)
	}
	for start := 0; start < len(shas); start += archiveBlobBatchSize {
		end := start + archiveBlobBatchSize
		if end > len(shas) {
			end = len(shas)
		}
		blobs, err := o.readBlobs(ctx, cloneDir, shas[start:end])
		if err != nil {
			return err
		}
		for _, sha := range shas[start:end] {
			content, ok := blobs[sha]
			if !ok {
				continue
			}
			for _, ref := range refsBySHA[sha] {
				archiveCollectReferrerLinks(
					ctx, snapshot.tasksPrefix, goalsPrefix, topicsPrefix, ref, content, protected,
				)
			}
		}
	}
	return nil
}

// archiveExtendProtectedNames adds the links of every referrer the new commits
// touched to the snapshot's carried protected-name map, so a page named by an
// open referrer that appeared or changed after the previous head is protected
// again without re-reading every referrer of the snapshot.
func (o *archiveCleanupOperation) archiveExtendProtectedNames(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	options ArchiveCleanupOptions,
	changedPaths map[string]time.Time,
) error {
	goalsPrefix := snapshot.goalPrefix
	topicsPrefix := archiveDirPrefix(options.TopicsDir)
	referrers := make([]archiveReferrer, 0, len(changedPaths))
	for entryPath := range changedPaths {
		entry, ok := snapshot.entries[entryPath]
		if !ok || entry.Type != "blob" || !strings.HasSuffix(entryPath, ".md") {
			continue
		}
		if !archiveIsReferrerPath(snapshot.tasksPrefix, goalsPrefix, topicsPrefix, entryPath) {
			continue
		}
		referrers = append(referrers, archiveReferrer{path: entryPath, sha: entry.SHA})
	}
	return o.archiveCollectReferrerBlobs(
		ctx, cloneDir, snapshot, options, referrers, snapshot.protectedNames,
	)
}

// archiveReferrer is one live page that may name a finished task page.
type archiveReferrer struct {
	path string
	sha  string
}

// archiveReferrerEntries returns the referrer pages of the snapshot: live
// top-level tasks, the goals under goals_dir and the topics under topics_dir.
func archiveReferrerEntries(
	snapshot *archiveSnapshot,
	goalsPrefix, topicsPrefix string,
) []archiveReferrer {
	referrers := make([]archiveReferrer, 0)
	for entryPath, entry := range snapshot.entries {
		if entry.Type != "blob" || !strings.HasSuffix(entryPath, ".md") {
			continue
		}
		if archiveIsReferrerPath(snapshot.tasksPrefix, goalsPrefix, topicsPrefix, entryPath) {
			referrers = append(referrers, archiveReferrer{path: entryPath, sha: entry.SHA})
		}
	}
	return referrers
}

// archiveIsReferrerPath reports whether entryPath is a page the open-referrer
// scan reads: a live top-level task, a goal under goals_dir or a topic under
// topics_dir.
func archiveIsReferrerPath(tasksPrefix, goalsPrefix, topicsPrefix, entryPath string) bool {
	return isTopLevelTaskPath(tasksPrefix, entryPath) ||
		(goalsPrefix != "" && strings.HasPrefix(entryPath, goalsPrefix)) ||
		(topicsPrefix != "" && strings.HasPrefix(entryPath, topicsPrefix))
}

// archiveReferrerSHAs returns the unique blob SHAs of the referrer pages.
func archiveReferrerSHAs(referrers []archiveReferrer) []string {
	shas := make([]string, 0, len(referrers))
	seen := make(map[string]struct{}, len(referrers))
	for _, ref := range referrers {
		if _, ok := seen[ref.sha]; ok {
			continue
		}
		seen[ref.sha] = struct{}{}
		shas = append(shas, ref.sha)
	}
	return shas
}

// archiveCollectReferrerLinks adds the blocked_by and goals targets of one open
// referrer to protected, keeping the first reason recorded for a name.
func archiveCollectReferrerLinks(
	ctx context.Context,
	tasksPrefix, goalsPrefix, topicsPrefix string,
	ref archiveReferrer,
	content []byte,
	protected map[string]string,
) {
	data, parseErr := storage.ParseFrontmatterMap(ctx, content)
	if parseErr != nil {
		return
	}
	fm := domain.NewFrontmatterMap(data)
	if archiveStatusTerminal(fm.GetString("status")) {
		return
	}
	kind, name := archiveReferrerLabel(tasksPrefix, goalsPrefix, topicsPrefix, ref.path)
	// Protection is keyed by normalised name, so a duplicate page name can only
	// keep more pages live, never archive one wrongly. Topics are read as
	// referrer pages here and never resolved to a single path.
	for _, field := range []string{"blocked_by", "goals"} {
		for _, raw := range archiveFrontmatterList(data, field) {
			target := archiveNormalizeGoalLink(raw)
			if target == "" {
				continue
			}
			if _, exists := protected[target]; exists {
				continue
			}
			protected[target] = fmt.Sprintf("named by open %s %q (%s)", kind, name, field)
		}
	}
}

// archiveFrontmatterList reads a frontmatter field as a YAML list or a single
// value. For protection the wider reading is always right: a scalar such as
// `goals: [[X]]` (which the parser stores as a quoted scalar) still names X,
// and reading it only keeps more pages live. Comma-splitting is not done.
func archiveFrontmatterList(data map[string]any, field string) []string {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	switch value := raw.(type) {
	case string:
		if strings.TrimSpace(value) == "" {
			return nil
		}
		parts := strings.Split(value, ",")
		result := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		return result
	case []string:
		return value
	case []any:
		result := make([]string, 0, len(value))
		for _, item := range value {
			if itemValue, ok := item.(string); ok {
				result = append(result, itemValue)
			}
		}
		return result
	default:
		return nil
	}
}

// archiveReferrerLabel names the kind and title of a referrer page for the
// kept reason.
func archiveReferrerLabel(
	tasksPrefix, goalsPrefix, topicsPrefix, entryPath string,
) (string, string) {
	if name := archivePageName(tasksPrefix, entryPath); name != "" {
		return "task", name
	}
	base := strings.TrimSuffix(path.Base(entryPath), ".md")
	if goalsPrefix != "" && strings.HasPrefix(entryPath, goalsPrefix) {
		return "goal", base
	}
	if topicsPrefix != "" && strings.HasPrefix(entryPath, topicsPrefix) {
		return "topic", base
	}
	return "page", base
}

// collectArchiveCandidateItems filters candidatePaths to live top-level task
// blobs and returns the unique blob SHAs to read.
func collectArchiveCandidateItems(
	snapshot *archiveSnapshot,
	candidatePaths []string,
) ([]archiveCandidateItem, []string) {
	paths := candidatePaths
	if paths == nil {
		paths = snapshot.taskPaths
	}
	items := make([]archiveCandidateItem, 0, len(paths))
	shas := make([]string, 0, len(paths))
	seenPath := make(map[string]struct{}, len(paths))
	seenSHA := make(map[string]struct{}, len(paths))
	for _, entryPath := range paths {
		if _, duplicate := seenPath[entryPath]; duplicate {
			continue
		}
		seenPath[entryPath] = struct{}{}
		entry, ok := snapshot.entries[entryPath]
		if !ok || entry.Type != "blob" {
			continue
		}
		name := archivePageName(snapshot.tasksPrefix, entryPath)
		if name == "" || name == "." || name == ".." {
			continue
		}
		items = append(items, archiveCandidateItem{path: entryPath, name: name, entry: entry})
		if _, seen := seenSHA[entry.SHA]; !seen {
			seenSHA[entry.SHA] = struct{}{}
			shas = append(shas, entry.SHA)
		}
	}
	if len(items) == 0 {
		return nil, nil
	}
	return items, shas
}

// archiveBlobBatchSize bounds how many page blobs one `git cat-file --batch`
// call reads and how many parsed frontmatter maps are alive at once: the
// eligibility walk over 42k pages then never holds every page's content and
// parsed frontmatter in memory together.
const archiveBlobBatchSize = 512

// archivePageMeta is the small slice of one page's frontmatter the eligibility
// rules read. The parsed frontmatter map is dropped right after extraction.
type archivePageMeta struct {
	ok             bool
	status         string
	lockID         string
	lockValidUntil *time.Time
	recurring      string
	goalNames      []string
	completedDate  *time.Time
}

// readArchivePageMeta reads the candidate page blobs in bounded chunks and
// keeps only the frontmatter fields the eligibility rules use.
func (o *archiveCleanupOperation) readArchivePageMeta(
	ctx context.Context,
	cloneDir string,
	shas []string,
) (map[string]archivePageMeta, error) {
	metas := make(map[string]archivePageMeta, len(shas))
	for start := 0; start < len(shas); start += archiveBlobBatchSize {
		end := start + archiveBlobBatchSize
		if end > len(shas) {
			end = len(shas)
		}
		chunk := shas[start:end]
		blobs, err := o.readBlobs(ctx, cloneDir, chunk)
		if err != nil {
			return nil, err
		}
		for _, sha := range chunk {
			content, present := blobs[sha]
			metas[sha] = archiveParsePageMeta(ctx, content, present)
		}
	}
	return metas, nil
}

// archiveParsePageMeta parses one page blob and extracts only the fields the
// eligibility rules read; the parsed frontmatter map is dropped immediately.
func archiveParsePageMeta(ctx context.Context, content []byte, present bool) archivePageMeta {
	if !present {
		return archivePageMeta{}
	}
	data, err := storage.ParseFrontmatterMap(ctx, content)
	if err != nil {
		return archivePageMeta{}
	}
	fm := domain.NewFrontmatterMap(data)
	return archivePageMeta{
		ok:             true,
		status:         fm.GetString("status"),
		lockID:         fm.GetString("lock_id"),
		lockValidUntil: fm.GetTime("lock_valid_until"),
		recurring:      fm.GetString("recurring"),
		goalNames:      archiveGoalNames(fm),
		completedDate:  fm.GetTime("completed_date"),
	}
}

// filterArchivePendingPages applies the status, lock, recurring and goal-link
// resolution rules. It returns the surviving pages, the unique goal paths and
// the unique goal blob SHAs to read.
func filterArchivePendingPages(
	snapshot *archiveSnapshot,
	items []archiveCandidateItem,
	metas map[string]archivePageMeta,
	now time.Time,
) ([]archivePendingPage, map[string]struct{}, []string, []ArchiveSkipped) {
	pending := make([]archivePendingPage, 0, len(items))
	ambiguousSkipped := make([]ArchiveSkipped, 0)
	goalPathSet := make(map[string]struct{})
	goalSHAs := make([]string, 0)
	seenGoalSHA := make(map[string]struct{})
	for _, item := range items {
		page, ambiguous, ok := archivePendingCandidate(snapshot, metas, item, now)
		if ambiguous != nil {
			ambiguousSkipped = append(ambiguousSkipped, *ambiguous)
		}
		if !ok {
			continue
		}
		goalSHAs = appendUniqueGoalSHAs(
			snapshot, goalPathSet, seenGoalSHA, goalSHAs, page.goalPaths,
		)
		pending = append(pending, page)
	}
	return pending, goalPathSet, goalSHAs, ambiguousSkipped
}

// archivePendingCandidate applies the non-goal rules and resolves the goal
// links of one candidate. ok is false when the page stays live.
func archivePendingCandidate(
	snapshot *archiveSnapshot,
	metas map[string]archivePageMeta,
	item archiveCandidateItem,
	now time.Time,
) (archivePendingPage, *ArchiveSkipped, bool) {
	meta := metas[item.entry.SHA]
	if !meta.ok ||
		!archiveStatusTerminal(meta.status) ||
		archiveHasLiveLock(meta, now) ||
		meta.recurring != "" {
		return archivePendingPage{}, nil, false
	}
	goalPaths, ambiguous, ok := archiveGoalLinksForItem(snapshot, meta.goalNames, item)
	if !ok {
		return archivePendingPage{}, ambiguous, false
	}
	return archivePendingPage{item: item, meta: meta, goalPaths: goalPaths}, nil, true
}

// appendUniqueGoalSHAs records the unique goal paths and blob SHAs to read.
func appendUniqueGoalSHAs(
	snapshot *archiveSnapshot,
	goalPathSet map[string]struct{},
	seenGoalSHA map[string]struct{},
	goalSHAs []string,
	goalPaths []string,
) []string {
	for _, goalPath := range goalPaths {
		if _, seen := goalPathSet[goalPath]; seen {
			continue
		}
		goalPathSet[goalPath] = struct{}{}
		goalSHA := snapshot.entries[goalPath].SHA
		if _, seen := seenGoalSHA[goalSHA]; seen {
			continue
		}
		seenGoalSHA[goalSHA] = struct{}{}
		goalSHAs = append(goalSHAs, goalSHA)
	}
	return goalSHAs
}

// archiveGoalLinksForItem resolves one page's goal links. ok is false when the
// page must stay live; ambiguous is set when the reason is an ambiguous link.
func archiveGoalLinksForItem(
	snapshot *archiveSnapshot,
	goalNames []string,
	item archiveCandidateItem,
) ([]string, *ArchiveSkipped, bool) {
	goalPaths, resolution, ambiguousName := resolveArchiveGoalLinks(snapshot, goalNames)
	switch resolution {
	case archiveGoalFound:
		return goalPaths, nil, true
	case archiveGoalAmbiguous:
		return nil, &ArchiveSkipped{
			Name: item.name,
			Reason: fmt.Sprintf(
				"ambiguous goal link %q matches more than one goal page",
				ambiguousName,
			),
		}, false
	default:
		return nil, nil, false
	}
}

// resolveArchiveGoalLinks resolves every declared goal link. A link that
// resolves to no goal page makes the page ineligible; a link that matches more
// than one goal page is reported ambiguous with the name, so the page stays
// live and is counted with its own reason.
func resolveArchiveGoalLinks(
	snapshot *archiveSnapshot,
	names []string,
) ([]string, archiveGoalResolution, string) {
	paths := make([]string, 0, len(names))
	for _, name := range names {
		goalPath, resolution := snapshot.resolveGoalPath(name)
		switch resolution {
		case archiveGoalFound:
			paths = append(paths, goalPath)
		case archiveGoalAmbiguous:
			return nil, archiveGoalAmbiguous, name
		default:
			return nil, archiveGoalMissing, name
		}
	}
	return paths, archiveGoalFound, ""
}

// evaluateArchiveGoalStatuses reads the needed goal blobs in one batch and
// reports whether each goal page is finished. A missing or unparseable goal is
// not finished.
func (o *archiveCleanupOperation) evaluateArchiveGoalStatuses(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	goalPaths map[string]struct{},
	goalSHAs []string,
) (map[string]bool, error) {
	terminal := make(map[string]bool, len(goalPaths))
	if len(goalPaths) == 0 {
		return terminal, nil
	}
	blobs, err := o.readBlobs(ctx, cloneDir, goalSHAs)
	if err != nil {
		return nil, err
	}
	for goalPath := range goalPaths {
		content, ok := blobs[snapshot.entries[goalPath].SHA]
		if !ok {
			terminal[goalPath] = false
			continue
		}
		data, parseErr := storage.ParseFrontmatterMap(ctx, content)
		if parseErr != nil {
			terminal[goalPath] = false
			continue
		}
		fm := domain.NewFrontmatterMap(data)
		terminal[goalPath] = archiveStatusTerminal(fm.GetString("status"))
	}
	return terminal, nil
}

// splitArchiveFinishedPages keeps pages whose declared goals are all finished,
// separates those with a parseable completed_date, and returns the pages that
// need the history fallback.
func splitArchiveFinishedPages(
	pending []archivePendingPage,
	goalTerminal map[string]bool,
) ([]archiveFinishedPage, []archivePendingPage) {
	finished := make([]archiveFinishedPage, 0, len(pending))
	fallbackPages := make([]archivePendingPage, 0)
	for _, pp := range pending {
		if !archiveGoalsFinished(pp.goalPaths, goalTerminal) {
			continue
		}
		if completed := pp.meta.completedDate; completed != nil {
			finished = append(finished, archiveFinishedPage{item: pp.item, finish: *completed})
			continue
		}
		fallbackPages = append(fallbackPages, pp)
	}
	return finished, fallbackPages
}

// archiveGoalsFinished reports whether every resolved goal page is terminal.
func archiveGoalsFinished(goalPaths []string, goalTerminal map[string]bool) bool {
	for _, goalPath := range goalPaths {
		if !goalTerminal[goalPath] {
			return false
		}
	}
	return true
}

// selectArchiveEligiblePages applies the strict age rule and sorts by filename.
func selectArchiveEligiblePages(
	finished []archiveFinishedPage,
	afterDays int,
	now time.Time,
) []archiveEligiblePage {
	after := time.Duration(afterDays) * 24 * time.Hour
	eligible := make([]archiveEligiblePage, 0, len(finished))
	for _, page := range finished {
		if now.Sub(page.finish) <= after {
			continue
		}
		eligible = append(eligible, archiveEligiblePage{
			Name:    page.item.name,
			Path:    page.item.path,
			Mode:    page.item.entry.Mode,
			BlobSHA: page.item.entry.SHA,
			Finish:  page.finish,
		})
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].Name != eligible[j].Name {
			return eligible[i].Name < eligible[j].Name
		}
		return eligible[i].Path < eligible[j].Path
	})
	return eligible
}

// archiveFinishCacheEntry is one fallback finish time resolved during a run,
// bound to the blob SHA it was resolved for.
type archiveFinishCacheEntry struct {
	blobSHA string
	finish  time.Time
}

// resolveFallbackFinishTimes resolves the exact finish time of the fallback
// pages by walking the fetched history in chunks of at most
// archiveHistoryPathspecLimit literal pathspecs and reading every needed blob
// in one batch per chunk. A finish time resolved earlier in the same run is
// reused while the page's blob SHA is unchanged, so a re-check after a rejected
// push walks the history only for pages that changed. No new chunk is started
// once budget has passed since lookupStarted; the pages of the chunks not
// started are counted as deferred and the caller resolves them in a later run.
func (o *archiveCleanupOperation) resolveFallbackFinishTimes(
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
	unresolved := make([]string, 0, len(fallbackPaths))
	for _, pagePath := range fallbackPaths {
		blobSHA := snapshot.entries[pagePath].SHA
		if cached, ok := snapshot.fallbackFinishes[pagePath]; ok &&
			cached.blobSHA == blobSHA {
			result[pagePath] = cached.finish
			continue
		}
		unresolved = append(unresolved, pagePath)
	}
	if len(unresolved) == 0 {
		return result, 0, nil
	}
	deferred := 0
	for start := 0; start < len(unresolved); start += archiveHistoryPathspecLimit {
		if budget > 0 && o.currentDateTime.Now().Time().Sub(lookupStarted) >= budget {
			deferred = len(unresolved) - start
			break
		}
		end := start + archiveHistoryPathspecLimit
		if end > len(unresolved) {
			end = len(unresolved)
		}
		chunk := unresolved[start:end]
		if chunkErr := o.resolveFallbackChunk(
			ctx, cloneDir, snapshot, tasksDir, chunk, result,
		); chunkErr != nil {
			return nil, 0, chunkErr
		}
	}
	return result, deferred, nil
}

// resolveFallbackChunk walks the fetched history for one chunk of at most
// archiveHistoryPathspecLimit literal pathspecs and stores each resolved
// finish time in result and in the snapshot cache.
func (o *archiveCleanupOperation) resolveFallbackChunk(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	tasksDir string,
	chunk []string,
	result map[string]time.Time,
) error {
	pathSet := make(map[string]struct{}, len(chunk))
	for _, p := range chunk {
		pathSet[p] = struct{}{}
	}
	history, err := o.readArchiveHistory(ctx, cloneDir, snapshot.head, tasksDir, pathSet)
	if err != nil {
		return err
	}
	shas := collectArchiveHistorySHAs(history, chunk)
	var blobs map[string][]byte
	if len(shas) > 0 {
		blobs, err = o.readBlobs(ctx, cloneDir, shas)
		if err != nil {
			return err
		}
	}
	for _, pagePath := range chunk {
		if finish, ok := archiveFinishFromHistory(ctx, history[pagePath], blobs); ok {
			result[pagePath] = finish
			snapshot.fallbackFinishes[pagePath] = archiveFinishCacheEntry{
				blobSHA: snapshot.entries[pagePath].SHA,
				finish:  finish,
			}
		}
	}
	return nil
}

// archiveHistoryPathspecLimit is the largest number of paths the history walk
// is given as individual pathspecs. Up to it the walk reads only those paths;
// above it the walk reads the tasks directory instead, because a per-path
// pathspec list of thousands makes git log slower than the directory walk
// (measured on the 40k-page vault: 37k paths ran past 15 minutes, the
// directory walk takes 2-3 minutes).
const archiveHistoryPathspecLimit = 20

// archiveHistoryPathspec returns the git pathspec for one history walk: one
// literal pathspec per requested path when there are at most
// archiveHistoryPathspecLimit of them, so a page name with glob metacharacters
// such as "[" is matched as written and never as a pattern; otherwise the
// literal tasks directory.
func archiveHistoryPathspec(tasksDir string, pathSet map[string]struct{}) []string {
	if len(pathSet) <= archiveHistoryPathspecLimit {
		paths := make([]string, 0, len(pathSet))
		for pagePath := range pathSet {
			paths = append(paths, ":(literal)"+pagePath)
		}
		sort.Strings(paths)
		return paths
	}
	dir := strings.TrimSuffix(filepath.ToSlash(tasksDir), "/")
	if dir == "" {
		dir = "."
	}
	return []string{":(literal)" + dir}
}

// readArchiveHistory runs the single history walk over the fetched head and
// groups the raw changes for the requested paths, newest first. A small set of
// paths is passed as literal pathspecs, so the walk reads history only for the
// pages the caller is resolving; a large set falls back to the literal tasks
// directory pathspec.
func (o *archiveCleanupOperation) readArchiveHistory(
	ctx context.Context,
	cloneDir string,
	head string,
	tasksDir string,
	pathSet map[string]struct{},
) (map[string][]archiveHistoryEntry, error) {
	args := make([]string, 0, 8)
	args = append(args, "log", "--format=commit:%ct", "--raw", "--no-renames", "-z", head, "--")
	args = append(args, archiveHistoryPathspec(tasksDir, pathSet)...)
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, args...)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git log --raw %s: %s",
			head,
			strings.TrimSpace(string(stderr)),
		)
	}
	return parseArchiveHistory(ctx, stdout, pathSet)
}

// parseArchiveHistory parses `git log --format=commit:%ct --raw --no-renames -z`
// output and keeps only entries for paths in pathSet. With -z every record is
// NUL-terminated and paths are emitted verbatim (never quoted by core.quotePath),
// so a non-ASCII filename matches the pathSet built from `ls-tree -z` exactly.
func parseArchiveHistory(
	ctx context.Context,
	output []byte,
	pathSet map[string]struct{},
) (map[string][]archiveHistoryEntry, error) {
	history := make(map[string][]archiveHistoryEntry, len(pathSet))
	var commitTime time.Time
	hasTime := false
	tokens := strings.Split(string(output), "\x00")
	for i := 0; i < len(tokens); i++ {
		if err := archiveParseCtxError(ctx, i); err != nil {
			return nil, err
		}
		token := strings.TrimLeft(tokens[i], "\r\n")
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
		if !hasTime || !strings.HasPrefix(token, ":") {
			continue
		}
		oldSHA, newSHA, ok := parseArchiveRawMeta(token)
		if !ok || i+1 >= len(tokens) {
			continue
		}
		i++
		entryPath := tokens[i]
		if _, wanted := pathSet[entryPath]; !wanted {
			continue
		}
		history[entryPath] = append(history[entryPath], archiveHistoryEntry{
			commitTime: commitTime,
			oldSHA:     oldSHA,
			newSHA:     newSHA,
		})
	}
	return history, nil
}

// archiveParseCtxError checks ctx cancellation every 1024 tokens so a large
// history parse stays cancellable.
func archiveParseCtxError(ctx context.Context, tokenIndex int) error {
	if tokenIndex%1024 != 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return errors.Wrap(ctx, ctx.Err(), "parse archive history")
	default:
		return nil
	}
}

// parseArchiveRawMeta parses the `:oldmode newmode oldsha newsha status` token
// of one -z raw diff record (the path is the following NUL-terminated token).
func parseArchiveRawMeta(token string) (string, string, bool) {
	meta := strings.Fields(token)
	if len(meta) < 5 {
		return "", "", false
	}
	return meta[2], meta[3], true
}

// collectArchiveHistorySHAs returns the unique non-zero old and new blob SHAs
// referenced by the fallback pages' history entries.
func collectArchiveHistorySHAs(
	history map[string][]archiveHistoryEntry,
	fallbackPaths []string,
) []string {
	shas := make([]string, 0)
	seen := make(map[string]struct{})
	for _, pagePath := range fallbackPaths {
		for _, entry := range history[pagePath] {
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
	return shas
}

// archiveFinishFromHistory returns the commit date of the status-setting commit
// (new blob terminal, parent blob absent or non-terminal), else the newest
// commit touching the page.
func archiveFinishFromHistory(
	ctx context.Context,
	entries []archiveHistoryEntry,
	blobs map[string][]byte,
) (time.Time, bool) {
	if len(entries) == 0 {
		return time.Time{}, false
	}
	statusOf := func(sha string) string {
		if archiveIsZeroSHA(sha) {
			return ""
		}
		content, ok := blobs[sha]
		if !ok {
			return ""
		}
		return archiveBlobStatus(ctx, content)
	}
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
	return entries[0].commitTime, true
}

// archiveIsZeroSHA reports whether sha is the all-zero absent object name.
func archiveIsZeroSHA(sha string) bool {
	return sha == "" || strings.Trim(sha, "0") == ""
}

// archiveStatusTerminal reports whether raw status is completed or aborted.
func archiveStatusTerminal(raw string) bool {
	status, ok := domain.NormalizeTaskStatus(strings.ToLower(strings.TrimSpace(raw)))
	if !ok {
		return false
	}
	return status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted
}

// archiveHasLiveLock reports whether the page carries a live lock.
func archiveHasLiveLock(meta archivePageMeta, now time.Time) bool {
	if meta.lockID == "" {
		return false
	}
	if meta.lockValidUntil == nil {
		return true
	}
	return !meta.lockValidUntil.Add(2 * time.Minute).Before(now)
}

// archiveGoalNames returns the normalised goal names declared in the page's
// goals frontmatter.
func archiveGoalNames(fm domain.FrontmatterMap) []string {
	raw := fm.GetStringSlice("goals")
	names := make([]string, 0, len(raw))
	for _, link := range raw {
		name := archiveNormalizeGoalLink(link)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return names
}

// archiveNormalizeGoalLink strips wikilink brackets, quotes, aliases, headings,
// path prefixes and a trailing .md from a goal link.
func archiveNormalizeGoalLink(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`)
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "[[")
	s = strings.TrimSuffix(s, "]]")
	if i := strings.Index(s, "|"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	s = strings.TrimSuffix(s, ".md")
	return strings.TrimSpace(s)
}

// archiveBlobStatus parses a page blob's frontmatter with the shared parser
// and returns its status value, or "" when the page is unreadable.
func archiveBlobStatus(ctx context.Context, content []byte) string {
	data, err := storage.ParseFrontmatterMap(ctx, content)
	if err != nil {
		return ""
	}
	return domain.NewFrontmatterMap(data).GetString("status")
}
