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
	Execute(ctx context.Context, vault *config.Vault, dryRun bool, pages ...string) (LogMoveResult, error)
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

// Execute moves dated entries from the # Progress section of every page of the
// page types whose flag is on into the page's log file. When pages are given,
// only those page names are moved; a requested name that matches no page in an
// enabled folder is reported as skipped with reason "not found". The log file
// is written before the page; a page that changed since it was read or cannot
// be parsed is skipped and reported.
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
	selected := map[string]bool{}
	for _, page := range pages {
		selected[page] = true
	}
	matched := map[string]bool{}
	for _, pageType := range pageTypes {
		pageNames, err := listLogMovePages(ctx, vault.Path, pageType.dir)
		if err != nil {
			return LogMoveResult{}, err
		}
		for _, pageName := range pageNames {
			if len(selected) > 0 && !selected[pageName] {
				continue
			}
			matched[pageName] = true
			if err := o.movePage(ctx, vault, pageType.pageType, pageName, dryRun, &result); err != nil {
				return LogMoveResult{}, err
			}
		}
	}
	if len(selected) > 0 {
		for _, page := range pages {
			if matched[page] {
				continue
			}
			matched[page] = true
			appendLogMoveSkip(&result, page, "not found")
		}
	}
	return result, nil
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
// log file, appending skip items to result.
func (o *logMoveOperation) movePage(
	ctx context.Context,
	vault *config.Vault,
	pageType PageType,
	pageName string,
	dryRun bool,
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
	if _, err := storage.ParseFrontmatterMap(ctx, content); err != nil {
		appendLogMoveSkip(result, pageName, "parse: "+err.Error())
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

// extractProgressEntries returns the dated entries of content's # Progress
// section and the page bytes with those entries removed and the log link
// added. When the section holds no dated entry it returns no entries and the
// content unchanged.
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
	sectionLines := bodyLines[startLine+1 : endLine]
	ranges := findDatedEntries(sectionLines)
	if len(ranges) == 0 {
		return nil, content, nil
	}
	entries := extractEntryTexts(sectionLines, ranges, endLine == len(bodyLines))
	withoutEntries := removeLineRanges(content, bodyStart, bodyLines, startLine+1, ranges)
	updated, err := addLogLink(ctx, withoutEntries, pageName)
	if err != nil {
		return nil, nil, errors.Wrapf(ctx, err, "add log link to page %s", pageName)
	}
	return entries, updated, nil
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
