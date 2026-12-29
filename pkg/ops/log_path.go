// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/bborbe/errors"
)

// PageType identifies the kind of planning page a log belongs to.
type PageType string

const (
	// PageTypeTopic is a topic page.
	PageTypeTopic PageType = "topic"
	// PageTypeGoal is a goal page.
	PageTypeGoal PageType = "goal"
	// PageTypeTask is a task page.
	PageTypeTask PageType = "task"
)

// logFolderForPageType returns the fixed log folder name for a page type and
// whether the page type is known. These folder names are fixed per type and are
// deliberately independent of the configured topics_dir/goals_dir/tasks_dir.
func logFolderForPageType(pageType PageType) (string, bool) {
	switch pageType {
	case PageTypeTopic:
		return "topics", true
	case PageTypeGoal:
		return "goals", true
	case PageTypeTask:
		return "tasks", true
	default:
		return "", false
	}
}

// LogPath returns the fixed log file path for a page:
// <vaultPath>/logs/<topics|goals|tasks>/<pageName> Log.md.
// An unknown page type or a page name that could escape the log folder is
// refused with an error; no file or directory is created.
func LogPath(
	ctx context.Context,
	vaultPath string,
	pageType PageType,
	pageName string,
) (string, error) {
	folder, ok := logFolderForPageType(pageType)
	if !ok {
		return "", errors.Errorf(ctx, "unknown page type %q", pageType)
	}
	if pageName == "" || pageName == "." || pageName == ".." ||
		strings.ContainsAny(pageName, `/\`) || strings.Contains(pageName, "..") {
		return "", errors.Errorf(ctx, "invalid page name %q", pageName)
	}
	return filepath.Join(vaultPath, "logs", folder, pageName+" Log.md"), nil
}
