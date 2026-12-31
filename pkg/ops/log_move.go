// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

// LogMoveSkipped reports one page the move skipped and why.
type LogMoveSkipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// LogMoveItem reports one entry the move moved, or would move on a dry run.
type LogMoveItem struct {
	Page  string `json:"page"`
	Entry string `json:"entry"`
}

// LogMoveResult is the structured outcome of one move run.
type LogMoveResult struct {
	DryRun  bool             `json:"dry_run"`
	Moved   []LogMoveItem    `json:"moved,omitempty"`
	Skipped []LogMoveSkipped `json:"skipped,omitempty"`
}

//counterfeiter:generate -o ../../mocks/log-move-operation.go --fake-name LogMoveOperation . LogMoveOperation

// LogMoveOperation moves dated entries out of a page's # Progress section
// into the page's log file.
type LogMoveOperation interface {
	Execute(
		ctx context.Context,
		vault *config.Vault,
		dryRun bool,
		pages ...string,
	) (LogMoveResult, error)
}

// LogPageStore reads and writes raw page files. Production uses os.ReadFile
// and os.WriteFile; tests inject a fake to force a concurrent page change
// and a page-write failure.
type LogPageStore interface {
	ReadPageBytes(ctx context.Context, path string) ([]byte, error)
	WritePageBytes(ctx context.Context, path string, content []byte) error
}

// NewLogMoveOperation returns the production move operation.
func NewLogMoveOperation() LogMoveOperation {
	return NewLogMoveOperationWithPageStore(osLogPageStore{})
}

// NewLogMoveOperationWithPageStore returns a move operation using store for
// page reads and writes.
func NewLogMoveOperationWithPageStore(store LogPageStore) LogMoveOperation {
	return &logMoveOperation{store: store}
}

type logMoveOperation struct {
	store LogPageStore
}

// Execute moves dated entries from the # Progress section of pages of the page
// types whose flag is on into the page's log file. With no page names only
// open pages move: a page whose status is completed or aborted is skipped and
// reported with reason "closed". When pages are given, only those page names
// are moved, whatever their status; a requested name that matches no page in
// an enabled folder is an error and nothing is moved. The log file is written
// before the page; a page that changed since it was read or cannot be parsed is
// skipped and reported.
func (o *logMoveOperation) Execute(
	ctx context.Context,
	vault *config.Vault,
	dryRun bool,
	pages ...string,
) (LogMoveResult, error) {
	result := LogMoveResult{DryRun: dryRun}
	pageTypes := enabledLogPageTypes(vault)
	if len(pageTypes) == 0 {
		return result, nil
	}
	pageList, err := collectLogMovePages(ctx, vault.Path, pageTypes)
	if err != nil {
		return LogMoveResult{}, err
	}
	selected := map[string]bool{}
	for _, page := range pages {
		selected[page] = true
	}
	if len(selected) > 0 {
		known := map[string]bool{}
		for _, page := range pageList {
			known[page.name] = true
		}
		for _, page := range pages {
			if !known[page] {
				return LogMoveResult{}, errors.Errorf(
					ctx, "page %q not found in an enabled log move folder", page,
				)
			}
		}
	}
	for _, page := range pageList {
		if len(selected) > 0 && !selected[page.name] {
			continue
		}
		skipClosed := len(selected) == 0
		if err := o.movePage(
			ctx, vault, page.pageType, page.name, dryRun, skipClosed, &result,
		); err != nil {
			return LogMoveResult{}, err
		}
	}
	return result, nil
}

// logMovePage is one page found in an enabled folder.
type logMovePage struct {
	pageType PageType
	name     string
}

// collectLogMovePages returns every page of the enabled page types in
// topics, goals, tasks order.
func collectLogMovePages(
	ctx context.Context,
	vaultPath string,
	pageTypes []logMovePageType,
) ([]logMovePage, error) {
	pages := make([]logMovePage, 0)
	for _, pageType := range pageTypes {
		pageNames, err := listLogMovePages(ctx, vaultPath, pageType.dir)
		if err != nil {
			return nil, err
		}
		for _, pageName := range pageNames {
			pages = append(pages, logMovePage{pageType: pageType.pageType, name: pageName})
		}
	}
	return pages, nil
}

// logMovePageType pairs a page type with the folder it is read from.
type logMovePageType struct {
	pageType PageType
	dir      string
}

// enabledLogPageTypes returns the enabled page types in topics, goals, tasks
// order.
func enabledLogPageTypes(vault *config.Vault) []logMovePageType {
	pageTypes := make([]logMovePageType, 0, 3)
	if vault.GetLogMoveTopics() {
		pageTypes = append(pageTypes, logMovePageType{
			pageType: PageTypeTopic,
			dir:      vault.GetTopicsDir(),
		})
	}
	if vault.GetLogMoveGoals() {
		pageTypes = append(pageTypes, logMovePageType{
			pageType: PageTypeGoal,
			dir:      vault.GetGoalsDir(),
		})
	}
	if vault.GetLogMoveTasks() {
		pageTypes = append(pageTypes, logMovePageType{
			pageType: PageTypeTask,
			dir:      vault.GetTasksDir(),
		})
	}
	return pageTypes
}

// listLogMovePages returns the page names of the regular *.md files directly in
// pagesDir, in filename order. A missing folder yields no pages and no error.
func listLogMovePages(ctx context.Context, vaultPath, pagesDir string) ([]string, error) {
	folder := filepath.Join(vaultPath, pagesDir)
	entries, err := os.ReadDir(folder)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, errors.Wrapf(ctx, err, "read page folder %s", folder)
	}
	pageNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		pageNames = append(pageNames, strings.TrimSuffix(entry.Name(), ".md"))
	}
	return pageNames, nil
}

// movePage moves the dated entries of one page's # Progress section into its
// log file, appending skip items to result. When skipClosed is true, a page
// whose status is completed or aborted is skipped with reason "closed".
func (o *logMoveOperation) movePage(
	ctx context.Context,
	vault *config.Vault,
	pageType PageType,
	pageName string,
	dryRun bool,
	skipClosed bool,
	result *LogMoveResult,
) error {
	pagePath, err := pageFilePath(ctx, vault, pageType, pageName)
	if err != nil {
		return err
	}
	content, err := o.store.ReadPageBytes(ctx, pagePath)
	if err != nil {
		appendLogMoveSkip(result, pageName, "read: "+err.Error())
		return nil
	}
	fields, err := storage.ParseFrontmatterMap(ctx, content)
	if err != nil {
		appendLogMoveSkip(result, pageName, "parse: "+err.Error())
		return nil
	}
	if skipClosed && pageStatusClosed(stringField(fields, "status")) {
		appendLogMoveSkip(result, pageName, "closed")
		return nil
	}
	entries, newContent, err := extractProgressEntries(ctx, content, pageName)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	logPath, err := LogPath(ctx, vault.Path, pageType, pageName)
	if err != nil {
		appendLogMoveSkip(result, pageName, "path: "+err.Error())
		return nil
	}
	if dryRun {
		appendLogMoveItems(result, pageName, entries)
		return nil
	}
	current, err := o.store.ReadPageBytes(ctx, pagePath)
	if err != nil {
		appendLogMoveSkip(result, pageName, "read: "+err.Error())
		return nil
	}
	if !bytes.Equal(current, content) {
		appendLogMoveSkip(result, pageName, "changed")
		return nil
	}
	if err := appendLogFile(ctx, logPath, logMovePayload(entries)); err != nil {
		return errors.Wrapf(ctx, err, "write log file %s", logPath)
	}
	if err := o.store.WritePageBytes(ctx, pagePath, newContent); err != nil {
		return errors.Wrapf(ctx, err, "write page %s", pagePath)
	}
	appendLogMoveItems(result, pageName, entries)
	return nil
}

// extractProgressEntries returns the dated entries to move from content: every
// dated entry in the # Progress section and every top-level dated bullet in
// the sections after it. It also returns the page bytes with those entries
// removed and the log link added. When there is no dated entry it returns no
// entries and the content unchanged.
func extractProgressEntries(
	ctx context.Context,
	content []byte,
	pageName string,
) ([]string, []byte, error) {
	body, ok := frontmatterBody(string(content))
	if !ok {
		return nil, nil, errors.Errorf(ctx, "page %s has no frontmatter block", pageName)
	}
	bodyStart := len(content) - len(body)
	bodyLines := strings.Split(body, "\n")
	startLine, endLine, found := progressSectionBounds(bodyLines)
	if !found {
		return nil, content, nil
	}
	ranges := findMoveEntries(bodyLines, startLine, endLine)
	if len(ranges) == 0 {
		return nil, content, nil
	}
	entries := extractEntryTexts(bodyLines, ranges, true)
	withoutEntries := removeLineRanges(content, bodyStart, bodyLines, 0, ranges)
	updated, err := addLogLink(ctx, withoutEntries, pageName)
	if err != nil {
		return nil, nil, errors.Wrapf(ctx, err, "add log link to page %s", pageName)
	}
	return entries, updated, nil
}

// isBlankLine reports whether line is empty or whitespace only.
func isBlankLine(line string) bool {
	return strings.TrimSpace(line) == ""
}

// isIndentedLine reports whether line starts with a space or a tab.
func isIndentedLine(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// findMoveEntries returns the body-line ranges of the dated entries to move:
// every dated line inside the # Progress section (any bullet or level-2 heading
// starting with an ISO date — findProgressDatedEntries), plus every stray dated
// bullet in the sections after it. In the sections after # Progress an entry
// is the dated bullet line plus the lines that follow it while they are blank
// or indented; it ends at the first non-blank line at column 0, whatever that
// line is (a link, a label, a paragraph or a heading — all stay on the page).
// Blank lines at the end belong to the page, not to the entry. Sections before
// # Progress are not read, and the stray-bullet rule there stays strict.
func findMoveEntries(bodyLines []string, startLine, endLine int) []datedEntryRange {
	sectionRanges := findProgressDatedEntries(bodyLines[startLine+1 : endLine])
	ranges := make([]datedEntryRange, 0, len(sectionRanges))
	for _, r := range sectionRanges {
		ranges = append(ranges, datedEntryRange{
			Start: r.Start + startLine + 1,
			End:   r.End + startLine + 1,
		})
	}
	rest := bodyLines[endLine:]
	for i := 0; i < len(rest); {
		if datedEntryKindOf(rest[i]) != datedEntryBullet {
			i++
			continue
		}
		end := i + 1
		for end < len(rest) && (isBlankLine(rest[end]) || isIndentedLine(rest[end])) {
			end++
		}
		for end > i+1 && isBlankLine(rest[end-1]) {
			end--
		}
		ranges = append(ranges, datedEntryRange{Start: endLine + i, End: endLine + end})
		i = end
	}
	return ranges
}

// progressSectionBounds returns the heading line and exclusive end line of the
// first level-1 heading whose text is exactly "Progress". The section runs to
// the next level-1 heading or the end of the file.
func progressSectionBounds(lines []string) (int, int, bool) {
	start := -1
	for i, line := range lines {
		level := headingLevel(line)
		if start < 0 {
			if level == 1 && headingText(line) == "Progress" {
				start = i
			}
			continue
		}
		if level == 1 {
			return start, i, true
		}
	}
	if start < 0 {
		return 0, 0, false
	}
	return start, len(lines), true
}

// extractEntryTexts returns the text of each entry range unchanged. A trailing
// empty line produced by a final newline is not part of the last entry.
func extractEntryTexts(
	sectionLines []string,
	ranges []datedEntryRange,
	runsToBodyEnd bool,
) []string {
	entries := make([]string, 0, len(ranges))
	for _, r := range ranges {
		end := r.End
		if runsToBodyEnd && end == len(sectionLines) &&
			len(sectionLines) > 0 && sectionLines[len(sectionLines)-1] == "" {
			end--
		}
		entries = append(entries, strings.Join(sectionLines[r.Start:end], "\n"))
	}
	return entries
}

// removeLineRanges returns content without the bytes of each entry range,
// including its line endings. Every byte outside the removed ranges is kept.
func removeLineRanges(
	content []byte,
	bodyStart int,
	bodyLines []string,
	sectionContentStart int,
	ranges []datedEntryRange,
) []byte {
	lineStarts := make([]int, len(bodyLines))
	offset := bodyStart
	for i, line := range bodyLines {
		lineStarts[i] = offset
		offset += len(line) + 1
	}
	result := make([]byte, 0, len(content))
	cursor := 0
	for _, r := range ranges {
		startLine := sectionContentStart + r.Start
		endLine := sectionContentStart + r.End
		startByte := lineStarts[startLine]
		endByte := len(content)
		if endLine < len(lineStarts) {
			endByte = lineStarts[endLine]
		}
		if startByte > cursor {
			result = append(result, content[cursor:startByte]...)
		}
		cursor = endByte
	}
	result = append(result, content[cursor:]...)
	return result
}

// pageStatusClosed reports whether a page status is terminal: completed or
// aborted, honouring the legacy `done` alias through NormalizeTaskStatus.
func pageStatusClosed(raw string) bool {
	status, ok := domain.NormalizeTaskStatus(strings.ToLower(strings.TrimSpace(raw)))
	if !ok {
		return false
	}
	return status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted
}

// logMovePayload renders entries unchanged, each followed by a newline.
func logMovePayload(entries []string) []byte {
	size := 0
	for _, entry := range entries {
		size += len(entry) + 1
	}
	payload := make([]byte, 0, size)
	for _, entry := range entries {
		payload = append(payload, entry...)
		payload = append(payload, '\n')
	}
	return payload
}

// appendLogMoveItems appends one moved item per entry to result.
func appendLogMoveItems(result *LogMoveResult, pageName string, entries []string) {
	for _, entry := range entries {
		result.Moved = append(result.Moved, LogMoveItem{Page: pageName, Entry: entry})
	}
}

// appendLogMoveSkip appends one skipped item to result.
func appendLogMoveSkip(result *LogMoveResult, pageName, reason string) {
	result.Skipped = append(result.Skipped, LogMoveSkipped{Name: pageName, Reason: reason})
}

// osLogPageStore is the production LogPageStore backed by os file calls.
type osLogPageStore struct{}

// ReadPageBytes reads the raw bytes of path.
func (s osLogPageStore) ReadPageBytes(ctx context.Context, path string) ([]byte, error) {
	content, err := os.ReadFile(path) //#nosec G304 -- vault path plus validated page name
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read page %s", path)
	}
	return content, nil
}

// WritePageBytes writes content to path.
func (s osLogPageStore) WritePageBytes(ctx context.Context, path string, content []byte) error {
	if err := os.WriteFile(path, content, 0600); err != nil { //#nosec G703 -- vault path plus validated page name
		return errors.Wrapf(ctx, err, "write page %s", path)
	}
	return nil
}
