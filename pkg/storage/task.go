// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/bborbe/errors"
	"github.com/google/uuid"

	"github.com/bborbe/vault/pkg/domain"
)

type taskStorage struct {
	*baseStorage
}

// ReadTask reads a task from a markdown file.
func (t *taskStorage) ReadTask(
	ctx context.Context,
	vaultPath string,
	taskID domain.TaskID,
) (*domain.Task, error) {
	filePath := filepath.Join(vaultPath, t.config.TasksDir, taskID.String()+".md")
	if _, err := os.Stat(filePath); err == nil {
		return t.readTaskFromPath(ctx, filePath, taskID.String(), vaultPath)
	}
	tasksDir := filepath.Join(vaultPath, t.config.TasksDir)
	matchedPath, matchedName, err := t.findFileByName(ctx, tasksDir, taskID.String())
	if err != nil {
		if task, ok, idErr := t.findTaskByIdentifier(ctx, vaultPath, taskID.String(), err); ok {
			return task, idErr
		}
		return nil, errors.Wrap(ctx, err, fmt.Sprintf("find task %s", taskID))
	}
	return t.readTaskFromPath(ctx, matchedPath, matchedName, vaultPath)
}

// findTaskByIdentifier is the fallback for a name that matched no filename:
// it returns the task whose frontmatter task_identifier equals the name
// exactly, so a task can be addressed by its task_identifier as well as by
// its page name. It runs only when the filename lookup reported ErrNotFound,
// so a filename match always takes precedence. ok is false when the fallback
// did not apply or found nothing — including a vault with no tasks directory —
// leaving the caller to return its original not-found error.
func (t *taskStorage) findTaskByIdentifier(
	ctx context.Context,
	vaultPath string,
	identifier string,
	lookupErr error,
) (*domain.Task, bool, error) {
	if identifier == "" || !errors.Is(lookupErr, ErrNotFound) {
		return nil, false, nil
	}
	tasksDir := filepath.Join(vaultPath, t.config.TasksDir)
	if _, err := os.Stat(tasksDir); os.IsNotExist(err) {
		return nil, false, nil
	}
	// Only a file whose raw bytes contain the identifier can carry it as its
	// task_identifier, so every other file is skipped without a frontmatter
	// parse — a lookup miss stays a cheap directory scan.
	needle := []byte(identifier)
	var found *domain.Task
	err := filepath.WalkDir(tasksDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(ctx, err, "walk tasks dir")
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		content, readErr := os.ReadFile(
			path,
		) //#nosec G122 G304 -- path comes from walking the vault's own tasks dir, same as walkTaskFiles
		if readErr != nil || !bytes.Contains(content, needle) {
			return nil
		}
		task, parseErr := t.readTaskFromPath(
			ctx,
			path,
			strings.TrimSuffix(d.Name(), ".md"),
			vaultPath,
		)
		if parseErr != nil || task.TaskIdentifier() != identifier {
			return nil
		}
		found = task
		return filepath.SkipAll
	})
	if err != nil {
		return nil, true, errors.Wrap(ctx, err, "find task by task_identifier")
	}
	if found == nil {
		return nil, false, nil
	}
	return found, true, nil
}

// WriteTask writes a task to a markdown file.
func (t *taskStorage) WriteTask(ctx context.Context, task *domain.Task) error {
	if task.TaskIdentifier() == "" {
		task.SetTaskIdentifier(uuid.New().String())
	}

	if isSymlink(task.FilePath) {
		return errors.Errorf(ctx, "refusing to write through symlink: %s", task.FilePath)
	}
	content, err := t.serializeMapAsFrontmatter(ctx, task.RawMap(), string(task.Content))
	if err != nil {
		return errors.Wrap(ctx, err, "serialize frontmatter")
	}

	if err := os.WriteFile(task.FilePath, []byte(content), 0600); err != nil { //#nosec G306 -- task files require 0600
		return errors.Wrapf(ctx, err, "write file %s", task.FilePath)
	}

	return nil
}

// FindTaskByName searches for a task by name in the vault.
func (t *taskStorage) FindTaskByName(
	ctx context.Context,
	vaultPath string,
	name string,
) (*domain.Task, error) {
	tasksDir := filepath.Join(vaultPath, t.config.TasksDir)
	matchedPath, matchedName, err := t.findFileByName(ctx, tasksDir, name)
	if err != nil {
		if task, ok, idErr := t.findTaskByIdentifier(ctx, vaultPath, name, err); ok {
			return task, idErr
		}
		return nil, errors.Wrap(ctx, err, "find task file")
	}
	return t.readTaskFromPath(ctx, matchedPath, matchedName, vaultPath)
}

// ListTasks returns all tasks from the vault, including subdirectories.
// An unreadable task file is skipped rather than failing the listing.
func (t *taskStorage) ListTasks(
	ctx context.Context,
	vaultPath string,
) ([]*domain.Task, error) {
	var tasks []*domain.Task
	if err := t.walkTaskFiles(
		ctx,
		vaultPath,
		func(task *domain.Task, name, _ string, err error) error {
			if err != nil {
				slog.Debug("skipping unreadable task", "file", name, "error", err)
				return nil
			}
			tasks = append(tasks, task)
			return nil
		},
	); err != nil {
		return nil, err
	}

	return tasks, nil
}

// ListTasksStrict returns all tasks from the vault, including subdirectories.
// Unlike ListTasks it does not skip an unreadable task file: the error is
// returned instead, naming the file, so a caller that must not report a
// silently smaller set fails loudly.
func (t *taskStorage) ListTasksStrict(
	ctx context.Context,
	vaultPath string,
) ([]*domain.Task, error) {
	var tasks []*domain.Task
	if err := t.walkTaskFiles(
		ctx,
		vaultPath,
		func(task *domain.Task, _, path string, err error) error {
			if err != nil {
				return errors.Wrapf(ctx, err, "read task file %s", path)
			}
			tasks = append(tasks, task)
			return nil
		},
	); err != nil {
		return nil, err
	}

	return tasks, nil
}

// ListTasksTolerant returns every task in the vault's configured tasks_dir,
// including subdirectories, and names the files it could not read. A per-file
// read/parse error is skipped and its tasks_dir-relative path recorded; a walk
// error (a missing or unreadable directory) is returned, so a misconfigured
// vault is never reported as an empty one. The skipped names are sorted and
// carry no control characters, so each renders on one line.
func (t *taskStorage) ListTasksTolerant(
	ctx context.Context,
	vaultPath string,
) ([]*domain.Task, []string, error) {
	tasksDir := filepath.Join(vaultPath, t.config.TasksDir)
	var tasks []*domain.Task
	skipped := make([]string, 0)
	if err := t.walkTaskFiles(
		ctx,
		vaultPath,
		func(task *domain.Task, _, path string, err error) error {
			if err != nil {
				skipped = append(skipped, skippedTaskName(tasksDir, path))
				return nil
			}
			tasks = append(tasks, task)
			return nil
		},
	); err != nil {
		return nil, nil, err
	}
	sort.Strings(skipped)
	return tasks, skipped, nil
}

// skippedTaskName reduces an absolute task file path to the path relative to
// tasks_dir, with each control character replaced by a single space so a
// filename can never forge an extra line in a report.
func skippedTaskName(tasksDir, path string) string {
	rel, err := filepath.Rel(tasksDir, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, filepath.ToSlash(rel))
}

// walkTaskFiles walks the vault's configured tasks_dir recursively and calls
// onFile for every *.md file found, with the filename stem as name. A per-file
// read error is handed to onFile as err rather than handled here, so ListTasks
// and ListTasksStrict can differ only in what they do with it. A walk error
// (a missing or unreadable directory) is returned wrapped, naming the directory.
func (t *taskStorage) walkTaskFiles(
	ctx context.Context,
	vaultPath string,
	onFile func(task *domain.Task, name string, path string, err error) error,
) error {
	tasksDir := filepath.Join(vaultPath, t.config.TasksDir)

	err := filepath.WalkDir(tasksDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(ctx, err, "walk tasks dir")
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}

		fileName := strings.TrimSuffix(d.Name(), ".md")
		task, readErr := t.readTaskFromPath(ctx, path, fileName, vaultPath)
		return onFile(task, fileName, path, readErr)
	})
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("walk tasks directory %s", tasksDir))
	}

	return nil
}
