// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"io/fs"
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
	// removeFile is os.Remove in production; tests inject it to model a
	// concurrent cleanup removing the archive copy between write and remove.
	removeFile func(path string) error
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

// WriteTask writes a task to a markdown file. An archived page is written in
// place when the status being written is terminal (completed or aborted), so a
// maintenance write never reopens it; an archived page whose new status is not
// terminal moves back to its live path first (exclusive create, so a concurrent
// live task is never overwritten), then its archived copy is removed.
func (t *taskStorage) WriteTask(ctx context.Context, vaultPath string, task *domain.Task) error {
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
	moved, err := t.moveArchivedTaskBackIfOpen(ctx, vaultPath, task, []byte(content))
	if err != nil {
		return err
	}
	if moved {
		return nil
	}
	if err := os.WriteFile(task.FilePath, []byte(content), 0600); err != nil { //#nosec G306 -- task files require 0600
		return errors.Wrapf(ctx, err, "write file %s", task.FilePath)
	}

	return nil
}

// moveArchivedTaskBackIfOpen writes an archived task back to its live path when
// the status being written is not terminal and reports true; a live task and an
// archived task whose new status is terminal are left for the caller to write
// in place.
func (t *taskStorage) moveArchivedTaskBackIfOpen(
	ctx context.Context,
	vaultPath string,
	task *domain.Task,
	content []byte,
) (bool, error) {
	livePath, archived, err := archiveMoveBackPath(
		ctx, vaultPath, task.FilePath, t.config.TasksDir,
	)
	if err != nil {
		return false, errors.Wrapf(
			ctx,
			err,
			"resolve live path for archived task %s",
			task.FilePath,
		)
	}
	if !archived || archiveWriteStatusTerminal(task) {
		return false, nil
	}
	if err := t.writeArchivedTaskBack(ctx, task, livePath, content); err != nil {
		return false, errors.Wrapf(ctx, err, "write archived task back to %s", livePath)
	}
	return true, nil
}

// archiveWriteStatusTerminal reports whether the status being written is
// completed or aborted. Missing and unknown statuses normalize to "" and count
// as not terminal, matching the entity model (Task.Status and every
// completed/aborted check), so such an archived page moves back like any other
// non-terminal status.
func archiveWriteStatusTerminal(task *domain.Task) bool {
	status := task.Status()
	return status == domain.TaskStatusCompleted || status == domain.TaskStatusAborted
}

// writeArchivedTaskBack writes the new content to livePath with an exclusive
// create and then removes task.FilePath. A failed create or write leaves the
// archived page untouched. When the archived copy is already gone (ErrNotExist,
// e.g. a concurrent cleanup), the live copy is kept. On any other removal
// failure the live copy is rolled back only after the archived copy has been
// verified to still exist with its original content; otherwise both copies stay
// and the error names them.
func (t *taskStorage) writeArchivedTaskBack(
	ctx context.Context,
	task *domain.Task,
	livePath string,
	content []byte,
) error {
	if isSymlink(livePath) {
		return errors.Errorf(ctx, "refusing to write through symlink: %s", livePath)
	}
	original, readErr := os.ReadFile(task.FilePath)
	archiveExisted := readErr == nil
	if readErr != nil && !stderrors.Is(readErr, fs.ErrNotExist) {
		return errors.Wrapf(ctx, readErr, "read archived task %s before move", task.FilePath)
	}
	if err := writeExclusiveFile(ctx, livePath, content); err != nil {
		return err
	}
	removeErr := t.removeArchivedFile(task.FilePath)
	if removeErr == nil || stderrors.Is(removeErr, fs.ErrNotExist) {
		task.FilePath = livePath
		return nil
	}
	current, verifyErr := os.ReadFile(task.FilePath)
	if !archiveExisted || verifyErr != nil || !bytes.Equal(current, original) {
		return errors.Wrapf(
			ctx,
			removeErr,
			"remove archived task %s failed; kept live copy at %s because the archived copy could not be verified",
			task.FilePath,
			livePath,
		)
	}
	if rollbackErr := os.Remove(livePath); rollbackErr != nil {
		return errors.Wrapf(
			ctx, removeErr,
			"remove archived task %s failed (rollback of %s failed: %v)",
			task.FilePath, livePath, rollbackErr,
		)
	}
	return errors.Wrapf(ctx, removeErr, "remove archived task %s", task.FilePath)
}

// removeArchivedFile removes path through the injectable hook when set.
func (t *taskStorage) removeArchivedFile(path string) error {
	if t.removeFile != nil {
		return t.removeFile(path)
	}
	return os.Remove(path)
}

// writeExclusiveFile creates path and writes content, failing when path already
// exists (including a symlink). A partial file is removed on failure.
func writeExclusiveFile(ctx context.Context, path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if stderrors.Is(err, fs.ErrExist) {
			return errors.Errorf(
				ctx,
				"refusing to move archived task: live task already exists: %s",
				path,
			)
		}
		return errors.Wrapf(ctx, err, "create live task %s", path)
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return errors.Wrapf(ctx, err, "write live task %s", path)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return errors.Wrapf(ctx, err, "close live task %s", path)
	}
	return nil
}

// archiveMoveBackPath returns the live tasks-folder destination for a task file
// stored at exactly <tasksDir>/archive/YYYY/MM/DD/<name>.md relative to
// vaultPath. ok is false when filePath is a live task (including nested live
// folders) or does not match that archive layout; a path outside the tasks
// folder is not an archived task. The real vaultPath is used, never a marker
// search, so a vault path that itself contains <tasksDir>/archive/ cannot
// misclassify a live task.
func archiveMoveBackPath(
	ctx context.Context,
	vaultPath string,
	filePath string,
	tasksDir string,
) (string, bool, error) {
	tasksRoot := filepath.Join(vaultPath, tasksDir)
	rel, err := filepath.Rel(tasksRoot, filePath)
	if err != nil {
		return "", false, errors.Wrapf(ctx, err, "resolve path %s under %s", filePath, tasksRoot)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, nil
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 5 || parts[0] != "archive" {
		return "", false, nil
	}
	if !archiveDateSegment(parts[1], 4) || !archiveDateSegment(parts[2], 2) ||
		!archiveDateSegment(parts[3], 2) {
		return "", false, nil
	}
	name := parts[4]
	if name == "" || name == "." || name == ".." || !strings.HasSuffix(name, ".md") {
		return "", false, nil
	}
	livePath := filepath.Join(tasksRoot, name)
	return livePath, true, nil
}

// archiveDateSegment reports whether segment is exactly width ASCII digits.
func archiveDateSegment(segment string, width int) bool {
	if len(segment) != width {
		return false
	}
	for i := 0; i < len(segment); i++ {
		if segment[i] < '0' || segment[i] > '9' {
			return false
		}
	}
	return true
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
