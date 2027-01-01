// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/bborbe/errors"
)

// archiveTreeEntry is one blob entry read from `git ls-tree`.
type archiveTreeEntry struct {
	Mode string
	Type string
	SHA  string
	Path string
}

// archiveSnapshot is the fetched head tree read without a working-tree checkout.
type archiveSnapshot struct {
	head              string
	entries           map[string]archiveTreeEntry
	tasksPrefix       string
	goalPrefix        string
	taskPaths         []string
	goalByPath        map[string]archiveTreeEntry
	goalByBase        map[string]archiveTreeEntry
	goalBaseAmbiguous map[string]bool
	// protectedNames caches archiveProtectedNames for this snapshot only; a new
	// fetch builds a new snapshot and recomputes it.
	protectedNames map[string]string
	// fallbackFinishes caches the fallback finish times resolved during this
	// run, keyed by page path and bound to the blob SHA they were resolved for.
	// archiveRefetchSnapshot carries the map into the new snapshot, so a
	// re-check after a rejected push reuses a page's finish time while its blob
	// is unchanged; a fresh readSnapshot starts empty, so nothing carries over
	// between runs.
	fallbackFinishes map[string]archiveFinishCacheEntry
	// fallbackTouched caches the fallback window check per page path for this
	// run: present with true when a commit in the last after_days touched the
	// page, present with false when the page was checked and no commit in the
	// window touched it. archiveRefetchSnapshot carries the map into the new
	// snapshot and marks every page a new commit inside the window touched, so
	// a re-check after a rejected push never repeats the --full-history walk
	// for a page whose history did not change; a fresh readSnapshot starts
	// empty, so nothing carries over between runs.
	fallbackTouched map[string]bool
}

// readSnapshot reads the fetched head tree once and indexes task pages and goals.
func (o *archiveCleanupOperation) readSnapshot(
	ctx context.Context,
	cloneDir string,
	head string,
	tasksDir string,
	goalsDir string,
) (*archiveSnapshot, error) {
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, nil, "ls-tree", "-r", "-z", head)
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git ls-tree -r -z %s: %s",
			head,
			strings.TrimSpace(string(stderr)),
		)
	}
	entries, err := parseArchiveTree(ctx, stdout)
	if err != nil {
		return nil, err
	}
	snapshot := &archiveSnapshot{
		head:              head,
		entries:           entries,
		tasksPrefix:       archiveDirPrefix(tasksDir),
		goalPrefix:        archiveDirPrefix(goalsDir),
		goalByPath:        make(map[string]archiveTreeEntry),
		goalByBase:        make(map[string]archiveTreeEntry),
		goalBaseAmbiguous: make(map[string]bool),
		fallbackFinishes:  make(map[string]archiveFinishCacheEntry),
		fallbackTouched:   make(map[string]bool),
	}
	snapshot.indexTasks()
	snapshot.indexGoals()
	return snapshot, nil
}

// indexTasks collects the top-level task page paths in sorted order.
func (s *archiveSnapshot) indexTasks() {
	for entryPath, entry := range s.entries {
		if entry.Type != "blob" {
			continue
		}
		if !isTopLevelTaskPath(s.tasksPrefix, entryPath) {
			continue
		}
		s.taskPaths = append(s.taskPaths, entryPath)
	}
	sort.Strings(s.taskPaths)
}

// indexGoals indexes every blob under the goals directory by path and base name.
func (s *archiveSnapshot) indexGoals() {
	goalPaths := make([]string, 0)
	for entryPath, entry := range s.entries {
		if entry.Type != "blob" {
			continue
		}
		if s.goalPrefix != "" && !strings.HasPrefix(entryPath, s.goalPrefix) {
			continue
		}
		if s.goalPrefix == "" && strings.Contains(entryPath, "/") {
			continue
		}
		goalPaths = append(goalPaths, entryPath)
	}
	sort.Strings(goalPaths)
	for _, goalPath := range goalPaths {
		entry := s.entries[goalPath]
		s.goalByPath[goalPath] = entry
		base := path.Base(goalPath)
		if s.goalBaseAmbiguous[base] {
			continue
		}
		if _, exists := s.goalByBase[base]; exists {
			delete(s.goalByBase, base)
			s.goalBaseAmbiguous[base] = true
			continue
		}
		s.goalByBase[base] = entry
	}
}

// archiveGoalResolution is the outcome of resolving a goal name against the
// snapshot.
type archiveGoalResolution int

const (
	// archiveGoalMissing means no goal page carries the name.
	archiveGoalMissing archiveGoalResolution = iota
	// archiveGoalFound means exactly one goal page carries the name.
	archiveGoalFound
	// archiveGoalAmbiguous means more than one goal page carries the name.
	archiveGoalAmbiguous
)

// resolveGoalPath resolves a normalised goal name to a goal page path in the
// snapshot. It first checks the exact `<goalsDir>/<name>.md` path, then any
// path under `<goalsDir>/` whose base filename is `<name>.md`. The exact path
// wins; two goal pages sharing a base name are ambiguous on the base-name
// fallback and resolve to nothing, so a task is never archived against the
// wrong goal.
func (s *archiveSnapshot) resolveGoalPath(name string) (string, archiveGoalResolution) {
	if name == "" {
		return "", archiveGoalMissing
	}
	exact := s.goalPrefix + name + ".md"
	if entry, ok := s.goalByPath[exact]; ok {
		return entry.Path, archiveGoalFound
	}
	base := name + ".md"
	if s.goalBaseAmbiguous[base] {
		return "", archiveGoalAmbiguous
	}
	if entry, ok := s.goalByBase[base]; ok {
		return entry.Path, archiveGoalFound
	}
	return "", archiveGoalMissing
}

// applyMoves updates the in-memory snapshot tree after a successful push so
// later batches re-check against the head this runner just created. taskPaths
// and the goal indexes are not refreshed: callers after a move pass explicit
// candidate paths (nil is used only for the initial pass before any move), and
// a move only changes task paths under tasks_dir.
func (s *archiveSnapshot) applyMoves(
	tasksPrefix string,
	pages []archiveEligiblePage,
	moves []ArchiveMove,
) {
	for i := range pages {
		delete(s.entries, pages[i].Path)
		archivePath := tasksPrefix + moves[i].To
		s.entries[archivePath] = archiveTreeEntry{
			Mode: pages[i].Mode,
			Type: "blob",
			SHA:  pages[i].BlobSHA,
			Path: archivePath,
		}
	}
}

// parseArchiveTree parses the NUL-delimited output of `git ls-tree -r -z`.
func parseArchiveTree(ctx context.Context, output []byte) (map[string]archiveTreeEntry, error) {
	entries := make(map[string]archiveTreeEntry)
	for _, raw := range bytes.Split(output, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		tab := bytes.IndexByte(raw, '\t')
		if tab < 0 {
			return nil, errors.Errorf(ctx, "malformed ls-tree entry: %q", string(raw))
		}
		meta := strings.Fields(string(raw[:tab]))
		if len(meta) != 3 {
			return nil, errors.Errorf(ctx, "malformed ls-tree metadata: %q", string(raw[:tab]))
		}
		entryPath := string(raw[tab+1:])
		entries[entryPath] = archiveTreeEntry{
			Mode: meta[0],
			Type: meta[1],
			SHA:  meta[2],
			Path: entryPath,
		}
	}
	return entries, nil
}

// readBlobs reads every requested object in one `git cat-file --batch` process.
func (o *archiveCleanupOperation) readBlobs(
	ctx context.Context,
	cloneDir string,
	shas []string,
) (map[string][]byte, error) {
	if len(shas) == 0 {
		return map[string][]byte{}, nil
	}
	var stdin bytes.Buffer
	for _, sha := range shas {
		stdin.WriteString(sha)
		stdin.WriteByte('\n')
	}
	stdout, stderr, err := o.git.Run(ctx, cloneDir, nil, stdin.Bytes(), "cat-file", "--batch")
	if err != nil {
		return nil, errors.Wrapf(
			ctx,
			err,
			"git cat-file --batch: %s",
			strings.TrimSpace(string(stderr)),
		)
	}
	return parseArchiveCatFileBatch(ctx, stdout, shas)
}

// parseArchiveCatFileBatch parses `git cat-file --batch` output for the
// requested object names, preserving request order.
func parseArchiveCatFileBatch(
	ctx context.Context,
	output []byte,
	requested []string,
) (map[string][]byte, error) {
	reader := bufio.NewReader(bytes.NewReader(output))
	result := make(map[string][]byte, len(requested))
	for _, sha := range requested {
		header, err := reader.ReadString('\n')
		if err != nil {
			return nil, errors.Wrapf(ctx, err, "read cat-file header for %s", sha)
		}
		header = strings.TrimSuffix(header, "\n")
		fields := strings.Fields(header)
		if len(fields) == 2 && fields[1] == "missing" {
			continue
		}
		if len(fields) != 3 {
			return nil, errors.Errorf(ctx, "malformed cat-file header: %q", header)
		}
		size, parseErr := strconv.Atoi(fields[2])
		if parseErr != nil {
			return nil, errors.Wrapf(ctx, parseErr, "parse cat-file size %q", fields[2])
		}
		if size < 0 {
			return nil, errors.Errorf(ctx, "malformed cat-file header: negative size %q", header)
		}
		content := make([]byte, size)
		if _, readErr := io.ReadFull(reader, content); readErr != nil {
			return nil, errors.Wrapf(ctx, readErr, "read cat-file content for %s", sha)
		}
		terminator, readErr := reader.ReadByte()
		if readErr != nil {
			return nil, errors.Wrapf(ctx, readErr, "read cat-file terminator for %s", sha)
		}
		if terminator != '\n' {
			return nil, errors.Errorf(
				ctx,
				"malformed cat-file terminator for %s: %q",
				sha,
				terminator,
			)
		}
		result[sha] = content
	}
	return result, nil
}

// archiveDirPrefix returns the slash-separated repository prefix for dir.
func archiveDirPrefix(dir string) string {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(dir), "./"), "/")
	if trimmed == "" || trimmed == "." {
		return ""
	}
	return trimmed + "/"
}

// archivePageName returns the page stem when entryPath is exactly one segment
// below the tasks directory and ends in .md.
func archivePageName(tasksPrefix, entryPath string) string {
	if !strings.HasPrefix(entryPath, tasksPrefix) {
		return ""
	}
	rest := entryPath[len(tasksPrefix):]
	if rest == "" || strings.Contains(rest, "/") || !strings.HasSuffix(rest, ".md") {
		return ""
	}
	return strings.TrimSuffix(rest, ".md")
}

// isTopLevelTaskPath reports whether entryPath is a valid top-level task page
// path directly under the tasks directory.
func isTopLevelTaskPath(tasksPrefix, entryPath string) bool {
	name := archivePageName(tasksPrefix, entryPath)
	return name != "" && name != "." && name != ".."
}
