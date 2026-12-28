// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bytes"
	"context"
	"crypto/rand"
	stderrors "errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/bborbe/errors"
)

// archiveBuildMoves validates every source and destination path and returns
// the structured moves for the eligible pages.
func (o *archiveCleanupOperation) archiveBuildMoves(
	ctx context.Context,
	tasksDir string,
	pages []archiveEligiblePage,
) ([]ArchiveMove, error) {
	moves := make([]ArchiveMove, 0, len(pages))
	for _, page := range pages {
		finishUTC := page.Finish.UTC()
		move := ArchiveMove{
			Name:       page.Name,
			From:       page.Name + ".md",
			To:         "archive/" + finishUTC.Format("2006/01/02") + "/" + page.Name + ".md",
			FinishDate: finishUTC.Format("2006-01-02"),
		}
		if err := validateArchiveMovePaths(ctx, tasksDir, page.Name, move); err != nil {
			return nil, err
		}
		moves = append(moves, move)
	}
	return moves, nil
}

// validateArchiveMovePaths rejects any move path that escapes tasks_dir or
// changes the base filename.
func validateArchiveMovePaths(
	ctx context.Context,
	tasksDir string,
	name string,
	move ArchiveMove,
) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\\t\n\r") {
		return errors.Errorf(ctx, "invalid archive page name %q", name)
	}
	expectedFrom := name + ".md"
	if move.From != expectedFrom {
		return errors.Errorf(
			ctx,
			"invalid archive source path %q for page %q",
			move.From,
			name,
		)
	}
	parts := strings.Split(move.To, "/")
	if len(parts) != 5 || parts[0] != "archive" || parts[4] != expectedFrom {
		return errors.Errorf(ctx, "invalid archive destination path %q", move.To)
	}
	datePart := parts[1] + "/" + parts[2] + "/" + parts[3]
	if len(parts[1]) != 4 || len(parts[2]) != 2 || len(parts[3]) != 2 {
		return errors.Errorf(ctx, "invalid archive date in path %q", move.To)
	}
	if _, err := time.Parse("2006/01/02", datePart); err != nil {
		return errors.Errorf(ctx, "invalid archive date in path %q", move.To)
	}
	livePath := archiveDirPrefix(tasksDir) + move.From
	if !isTopLevelTaskPath(archiveDirPrefix(tasksDir), livePath) {
		return errors.Errorf(ctx, "archive source path %q escapes tasks_dir", livePath)
	}
	return nil
}

// archiveCollision is one page dropped from a batch because moving it would
// overwrite or duplicate a page already in the archive.
type archiveCollision struct {
	name   string
	reason string
}

// archiveDropArchiveCollisions removes pages whose archive destination would
// collide with a page already under <tasks_dir>/archive/ in the fetched head:
// either the exact destination path exists, or any archived page already
// carries the same filename. A move therefore never overwrites an archived page
// and never leaves two archive copies with one filename; the dropped pages are
// reported as skipped.
func archiveDropArchiveCollisions(
	snapshot *archiveSnapshot,
	tasksDir string,
	pages []archiveEligiblePage,
) ([]archiveEligiblePage, []archiveCollision) {
	prefix := archiveDirPrefix(tasksDir)
	archiveBase := prefix + "archive/"
	existingByBase := make(map[string]string)
	for entryPath, entry := range snapshot.entries {
		if entry.Type != "blob" || !strings.HasPrefix(entryPath, archiveBase) {
			continue
		}
		base := path.Base(entryPath)
		// Keep the lexicographically smallest path per base so the reported
		// collision reason is stable across runs (snapshot.entries is a map).
		if existing, seen := existingByBase[base]; !seen || entryPath < existing {
			existingByBase[base] = entryPath
		}
	}
	kept := make([]archiveEligiblePage, 0, len(pages))
	collided := make([]archiveCollision, 0)
	for _, page := range pages {
		dest := archiveBase + page.Finish.UTC().Format("2006/01/02") + "/" + page.Name + ".md"
		if _, exists := snapshot.entries[dest]; exists {
			collided = append(collided, archiveCollision{
				name:   page.Name,
				reason: "archive destination already exists: " + dest,
			})
			continue
		}
		if existing, exists := existingByBase[page.Name+".md"]; exists {
			collided = append(collided, archiveCollision{
				name:   page.Name,
				reason: "archive page with the same name already exists: " + existing,
			})
			continue
		}
		kept = append(kept, page)
	}
	return kept, collided
}

// archiveBuildCommit builds one commit with git plumbing against a temporary
// index and returns its commit SHA. No working-tree checkout is created.
func (o *archiveCleanupOperation) archiveBuildCommit(
	ctx context.Context,
	cloneDir string,
	head string,
	tasksDir string,
	pages []archiveEligiblePage,
	moves []ArchiveMove,
) (string, error) {
	if len(pages) != len(moves) {
		return "", errors.Errorf(ctx, "archive commit page/move count mismatch")
	}
	indexPath, err := createArchiveTempIndex(ctx, cloneDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(indexPath) }()

	env := []string{"GIT_INDEX_FILE=" + indexPath}
	if err := o.archiveReadTree(ctx, cloneDir, env, head); err != nil {
		return "", err
	}
	indexInfo := buildArchiveIndexInfo(tasksDir, pages, moves)
	if _, stderr, runErr := o.git.Run(
		ctx, cloneDir, env, indexInfo, "update-index", "--index-info",
	); runErr != nil {
		return "", errors.Wrapf(
			ctx,
			runErr,
			"git update-index --index-info: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	treeSHA, err := o.archiveWriteTree(ctx, cloneDir, env)
	if err != nil {
		return "", err
	}
	return o.archiveCommitTree(ctx, cloneDir, head, treeSHA, len(pages))
}

// createArchiveTempIndex creates and removes a temp file name so git treats the
// path as a fresh index.
func createArchiveTempIndex(ctx context.Context, cloneDir string) (string, error) {
	file, err := os.CreateTemp(cloneDir, "archive-index-*")
	if err != nil {
		return "", errors.Wrap(ctx, err, "create temp archive index")
	}
	indexPath := file.Name()
	if closeErr := file.Close(); closeErr != nil {
		_ = os.Remove(indexPath)
		return "", errors.Wrap(ctx, closeErr, "close temp archive index")
	}
	if removeErr := os.Remove(indexPath); removeErr != nil {
		return "", errors.Wrap(ctx, removeErr, "prepare temp archive index")
	}
	return indexPath, nil
}

// archiveReadTree loads head into the temporary index.
func (o *archiveCleanupOperation) archiveReadTree(
	ctx context.Context,
	cloneDir string,
	env []string,
	head string,
) error {
	if _, stderr, runErr := o.git.Run(ctx, cloneDir, env, nil, "read-tree", head); runErr != nil {
		return errors.Wrapf(
			ctx,
			runErr,
			"git read-tree %s: %s",
			head,
			strings.TrimSpace(string(stderr)),
		)
	}
	return nil
}

// buildArchiveIndexInfo renders the single --index-info payload for a batch.
func buildArchiveIndexInfo(
	tasksDir string,
	pages []archiveEligiblePage,
	moves []ArchiveMove,
) []byte {
	prefix := archiveDirPrefix(tasksDir)
	var buffer bytes.Buffer
	for i := range pages {
		buffer.WriteString("0 0000000000000000000000000000000000000000\t")
		buffer.WriteString(prefix + moves[i].From)
		buffer.WriteByte('\n')
		buffer.WriteString(pages[i].Mode)
		buffer.WriteByte(' ')
		buffer.WriteString(pages[i].BlobSHA)
		buffer.WriteByte('\t')
		buffer.WriteString(prefix + moves[i].To)
		buffer.WriteByte('\n')
	}
	return buffer.Bytes()
}

// archiveWriteTree writes the temporary index as a tree object.
func (o *archiveCleanupOperation) archiveWriteTree(
	ctx context.Context,
	cloneDir string,
	env []string,
) (string, error) {
	stdout, stderr, err := o.git.Run(ctx, cloneDir, env, nil, "write-tree")
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git write-tree: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	treeSHA := strings.TrimSpace(string(stdout))
	if treeSHA == "" {
		return "", errors.Errorf(ctx, "git write-tree returned an empty tree")
	}
	return treeSHA, nil
}

// archiveCommitTree creates the commit object with the archive identity.
func (o *archiveCleanupOperation) archiveCommitTree(
	ctx context.Context,
	cloneDir string,
	head string,
	treeSHA string,
	pageCount int,
) (string, error) {
	env := []string{
		"GIT_AUTHOR_NAME=vault-cli",
		"GIT_AUTHOR_EMAIL=vault-cli@localhost",
		"GIT_COMMITTER_NAME=vault-cli",
		"GIT_COMMITTER_EMAIL=vault-cli@localhost",
	}
	message := fmt.Sprintf("archive: move %d page(s)", pageCount)
	stdout, stderr, err := o.git.Run(
		ctx, cloneDir, env, nil, "commit-tree", treeSHA, "-p", head, "-m", message,
	)
	if err != nil {
		return "", errors.Wrapf(
			ctx,
			err,
			"git commit-tree: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	commitSHA := strings.TrimSpace(string(stdout))
	if commitSHA == "" {
		return "", errors.Errorf(ctx, "git commit-tree returned an empty commit")
	}
	return commitSHA, nil
}

// archiveRecheckBatch re-checks a batch against the current snapshot. Pages
// that disappeared or changed are dropped or re-evaluated; a page whose blob
// did not change keeps its eligibility, unless an open referrer in the current
// snapshot names it.
func (o *archiveCleanupOperation) archiveRecheckBatch(
	ctx context.Context,
	cloneDir string,
	snapshot *archiveSnapshot,
	batch []archiveEligiblePage,
	options ArchiveCleanupOptions,
	now time.Time,
) ([]archiveEligiblePage, []ArchiveSkipped, []ArchiveSkipped, error) {
	kept := make([]archiveEligiblePage, 0, len(batch))
	changedPaths := make([]string, 0)
	changedPages := make([]archiveEligiblePage, 0)
	var skipped []ArchiveSkipped
	for _, page := range batch {
		entry, ok := snapshot.entries[page.Path]
		if !ok || entry.Type != "blob" ||
			!isTopLevelTaskPath(snapshot.tasksPrefix, page.Path) {
			skipped = append(skipped, ArchiveSkipped{
				Name:   page.Name,
				Reason: "page no longer eligible: not present at its live path",
			})
			continue
		}
		if entry.SHA == page.BlobSHA && entry.Mode == page.Mode {
			kept = append(kept, page)
			continue
		}
		changedPaths = append(changedPaths, page.Path)
		changedPages = append(changedPages, page)
	}
	var protected []ArchiveSkipped
	if len(changedPaths) > 0 {
		reevaluated, reevaluatedProtected, reevaluatedSkipped, err := o.evaluateEligible(
			ctx, cloneDir, snapshot, changedPaths, options, now,
		)
		if err != nil {
			return nil, nil, nil, err
		}
		kept = append(kept, reevaluated...)
		protected = append(protected, reevaluatedProtected...)
		skipped = append(skipped, reevaluatedSkipped...)
		skipped = append(skipped, archiveUnaccountedSkipped(
			changedPages, reevaluated, reevaluatedProtected, reevaluatedSkipped,
		)...)
	}
	if len(kept) > 0 {
		protectedNames, err := o.archiveProtectedNamesForSnapshot(
			ctx, cloneDir, snapshot, options,
		)
		if err != nil {
			return nil, nil, nil, err
		}
		var newlyProtected []ArchiveSkipped
		kept, newlyProtected = archiveSplitProtected(kept, protectedNames)
		protected = append(protected, newlyProtected...)
	}
	sort.Slice(kept, func(i, j int) bool {
		if kept[i].Name != kept[j].Name {
			return kept[i].Name < kept[j].Name
		}
		return kept[i].Path < kept[j].Path
	})
	return kept, protected, skipped, nil
}

// archiveUnaccountedSkipped names pages that were selected for the batch but
// did not come back eligible, protected or already skipped after a re-check,
// so no page ever disappears from the run report without a reason.
func archiveUnaccountedSkipped(
	pages []archiveEligiblePage,
	eligible []archiveEligiblePage,
	kept []ArchiveSkipped,
	skipped []ArchiveSkipped,
) []ArchiveSkipped {
	accounted := make(map[string]struct{}, len(eligible)+len(kept)+len(skipped))
	for _, page := range eligible {
		accounted[page.Name] = struct{}{}
	}
	for _, entry := range kept {
		accounted[entry.Name] = struct{}{}
	}
	for _, entry := range skipped {
		accounted[entry.Name] = struct{}{}
	}
	missing := make([]ArchiveSkipped, 0)
	for _, page := range pages {
		if _, ok := accounted[page.Name]; ok {
			continue
		}
		missing = append(missing, ArchiveSkipped{
			Name:   page.Name,
			Reason: "page no longer eligible after re-check",
		})
	}
	return missing
}

// archiveIsPushRejection reports whether a failed push is a real rejection
// (non-fast-forward, fetch first, remote rejected) rather than another git
// failure such as authentication or network errors. Only rejections are
// retried; every other failure is returned as an error.
func archiveIsPushRejection(err error, stderr []byte) bool {
	var exitErr *exec.ExitError
	if !stderrors.As(err, &exitErr) {
		return false
	}
	text := strings.ToLower(string(stderr))
	return strings.Contains(text, "rejected") ||
		strings.Contains(text, "non-fast-forward") ||
		strings.Contains(text, "fetch first")
}

var archiveURLUserInfoPattern = regexp.MustCompile(`://[^ \t\r\n]*@`)

// archiveSanitizeText removes URL user info so credentials never appear in
// logs or returned errors: everything between "://" and the last "@" before
// the next whitespace is dropped, including user info with "/" or "@" in it.
func archiveSanitizeText(raw string) string {
	return archiveURLUserInfoPattern.ReplaceAllString(raw, "://")
}

// archiveWaitRetry waits a growing random delay, honouring context cancellation.
func archiveWaitRetry(ctx context.Context, attempt int) error {
	base := 100 * time.Millisecond
	for i := 1; i < attempt; i++ {
		base *= 2
	}
	jitter := archiveRetryJitter(base)
	timer := time.NewTimer(base + jitter)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return errors.Wrap(ctx, ctx.Err(), "wait before archive push retry")
	case <-timer.C:
		return nil
	}
}

// archiveRetryJitter returns a cryptographically random duration in [0, base).
// It falls back to zero when the random source fails.
func archiveRetryJitter(base time.Duration) time.Duration {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(base)))
	if err != nil {
		return 0
	}
	return time.Duration(n.Int64())
}

// archiveChunkBatches splits pages into consecutive batches of at most size.
func archiveChunkBatches(
	pages []archiveEligiblePage,
	size int,
) [][]archiveEligiblePage {
	batches := make([][]archiveEligiblePage, 0, (len(pages)+size-1)/size)
	for start := 0; start < len(pages); start += size {
		end := start + size
		if end > len(pages) {
			end = len(pages)
		}
		batches = append(batches, pages[start:end])
	}
	return batches
}
