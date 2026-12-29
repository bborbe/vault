// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/config"
)

// logFrontmatter is written at the start of a newly created log file.
const logFrontmatter = "---\npage_type: log\n---\n\n"

//counterfeiter:generate -o ../../mocks/log-appender.go --fake-name LogAppender . LogAppender

// LogAppender appends one dated entry to a page's log file and adds the
// page's log link when missing.
type LogAppender interface {
	Append(
		ctx context.Context,
		vault *config.Vault,
		pageType PageType,
		pageName string,
		text string,
	) error
}

// NewLogAppender returns the production appender. currentDateTimeGetter
// supplies the entry's local date.
func NewLogAppender(currentDateTimeGetter libtime.CurrentDateTimeGetter) LogAppender {
	return &logAppender{currentDateTimeGetter: currentDateTimeGetter}
}

type logAppender struct {
	currentDateTimeGetter libtime.CurrentDateTimeGetter
}

// logPageLinkMutex serializes the page read-modify-write in Append so two
// concurrent appends to the same page cannot read a half-written page.
var logPageLinkMutex sync.Mutex

// Append writes one dated entry to the page's log file, then adds the page's
// log link when it is missing. A page read or write failure returns an error
// naming the page; the log entry already written stays in the log file.
func (a *logAppender) Append(
	ctx context.Context,
	vault *config.Vault,
	pageType PageType,
	pageName string,
	text string,
) error {
	logPath, err := LogPath(ctx, vault.Path, pageType, pageName)
	if err != nil {
		return err
	}
	entry := FormatLogEntry(
		a.currentDateTimeGetter.Now().Format("2006-01-02"),
		text,
	) + "\n"
	if err := appendLogFile(ctx, logPath, []byte(entry)); err != nil {
		return err
	}

	pagePath, err := pageFilePath(ctx, vault, pageType, pageName)
	if err != nil {
		return err
	}
	logPageLinkMutex.Lock()
	defer logPageLinkMutex.Unlock()
	content, err := os.ReadFile(pagePath)
	if err != nil {
		return errors.Wrapf(ctx, err, "read page %s", pagePath)
	}
	updated, err := addLogLink(ctx, content, pageName)
	if err != nil {
		return errors.Wrapf(ctx, err, "add log link to page %s", pagePath)
	}
	if err := os.WriteFile(pagePath, updated, 0600); err != nil { //#nosec G703 -- vault path plus validated page name
		return errors.Wrapf(ctx, err, "write page %s", pagePath)
	}
	return nil
}

// pageFilePath returns the path of the page file for a page type.
func pageFilePath(
	ctx context.Context,
	vault *config.Vault,
	pageType PageType,
	pageName string,
) (string, error) {
	var pagesDir string
	switch pageType {
	case PageTypeTopic:
		pagesDir = vault.GetTopicsDir()
	case PageTypeGoal:
		pagesDir = vault.GetGoalsDir()
	case PageTypeTask:
		pagesDir = vault.GetTasksDir()
	default:
		return "", errors.Errorf(ctx, "unknown page type %q", pageType)
	}
	return filepath.Join(vault.Path, pagesDir, pageName+".md"), nil
}

// appendLogFile appends data to logPath under an exclusive blocking flock.
// A missing log directory is created; a new or empty file starts with the log
// frontmatter; a file not ending in a newline gets a leading newline so the new
// content starts on its own line. The payload is written in one call and
// earlier bytes are never truncated or rewritten.
func appendLogFile(ctx context.Context, logPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(logPath), 0750); err != nil {
		return errors.Wrapf(ctx, err, "create log directory for %s", logPath)
	}
	f, err := os.OpenFile(logPath, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return errors.Wrapf(ctx, err, "open log file %s", logPath)
	}
	defer func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return errors.Wrapf(ctx, err, "lock log file %s", logPath)
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Wrapf(ctx, err, "stat log file %s", logPath)
	}
	prefix := make([]byte, 0)
	if info.Size() == 0 {
		prefix = append(prefix, logFrontmatter...)
	} else {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			return errors.Wrapf(ctx, err, "read end of log file %s", logPath)
		}
		if last[0] != '\n' {
			prefix = append(prefix, '\n')
		}
	}
	payload := make([]byte, 0, len(prefix)+len(data))
	payload = append(payload, prefix...)
	payload = append(payload, data...)
	if _, err := f.Write(payload); err != nil {
		return errors.Wrapf(ctx, err, "write log file %s", logPath)
	}
	return nil
}

// addLogLink inserts `Log: [[<pageName> Log]]` directly below the page's first
// `Tags:` line, or directly after the frontmatter closing `---` line when the
// page has no `Tags:` line. When the link line is already present the content
// is returned unchanged. Every other byte is preserved.
func addLogLink(ctx context.Context, content []byte, pageName string) ([]byte, error) {
	linkLine := "Log: [[" + pageName + " Log]]"
	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		if strings.TrimRight(line, " \r") == linkLine {
			return content, nil
		}
	}
	insertAt := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "Tags:") {
			insertAt = i + 1
			break
		}
	}
	if insertAt < 0 {
		closing := frontmatterClosingLineIndex(lines)
		if closing < 0 {
			return nil, errors.Errorf(ctx, "page %s has no frontmatter closing line", pageName)
		}
		insertAt = closing + 1
	}
	newLine := linkLine
	if insertAt > 0 && insertAt <= len(lines) && strings.HasSuffix(lines[insertAt-1], "\r") {
		newLine += "\r"
	}
	result := make([]string, 0, len(lines)+1)
	result = append(result, lines[:insertAt]...)
	result = append(result, newLine)
	result = append(result, lines[insertAt:]...)
	return []byte(strings.Join(result, "\n")), nil
}

// frontmatterClosingLineIndex returns the index of the first `---` line after
// the opening `---` line, or -1 when the content has no frontmatter block.
func frontmatterClosingLineIndex(lines []string) int {
	if len(lines) == 0 || strings.TrimSuffix(lines[0], "\r") != "---" {
		return -1
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSuffix(lines[i], "\r") == "---" {
			return i
		}
	}
	return -1
}
