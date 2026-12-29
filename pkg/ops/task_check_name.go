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

	"github.com/bborbe/vault/pkg/storage"
)

// TaskCheckNameResult reports whether a task name is already taken.
type TaskCheckNameResult struct {
	Name         string `json:"name"`
	Found        bool   `json:"found"`
	ExistingPath string `json:"existing_path,omitempty"`
}

// TaskCheckNameOperation checks the live tasks folder and the archive for an
// existing page with the given name or task_identifier.
//
//counterfeiter:generate -o ../../mocks/task-check-name-operation.go --fake-name TaskCheckNameOperation . TaskCheckNameOperation
type TaskCheckNameOperation interface {
	Execute(
		ctx context.Context,
		vaultPath string,
		tasksDir string,
		name string,
	) (TaskCheckNameResult, error)
}

// NewTaskCheckNameOperation creates the check-name operation.
func NewTaskCheckNameOperation() TaskCheckNameOperation {
	return &taskCheckNameOperation{}
}

type taskCheckNameOperation struct{}

// Execute checks the live tasks folder and the archive for an existing page
// with the given filename stem or task_identifier. The name may carry a
// trailing .md, which is stripped before checking. A missing archive directory
// is not an error; unreadable or unparseable files are skipped.
func (o *taskCheckNameOperation) Execute(
	ctx context.Context,
	vaultPath string,
	tasksDir string,
	name string,
) (TaskCheckNameResult, error) {
	stem := strings.TrimSuffix(name, ".md")
	if err := validateTaskCheckName(ctx, name, stem); err != nil {
		return TaskCheckNameResult{}, err
	}

	result := TaskCheckNameResult{Name: stem}
	liveDir := filepath.Join(vaultPath, tasksDir)
	livePath := filepath.Join(liveDir, stem+".md")
	if _, err := os.Stat(livePath); err == nil {
		result.Found = true
		result.ExistingPath = livePath
		return result, nil
	}

	archiveDir := filepath.Join(liveDir, "archive")
	archivePath, archived, err := findArchivedTaskByName(ctx, archiveDir, stem)
	if err != nil {
		return TaskCheckNameResult{}, err
	}
	if archived {
		result.Found = true
		result.ExistingPath = archivePath
		return result, nil
	}

	identifierPath, matched, err := findTaskPathByIdentifier(ctx, liveDir, archiveDir, stem)
	if err != nil {
		return TaskCheckNameResult{}, err
	}
	if matched {
		result.Found = true
		result.ExistingPath = identifierPath
	}
	return result, nil
}

// validateTaskCheckName rejects an empty stem or a stem that could escape the
// tasks directory.
func validateTaskCheckName(ctx context.Context, original, stem string) error {
	if stem == "" || stem == "." || stem == ".." ||
		strings.ContainsAny(stem, `/\`) {
		return errors.Errorf(ctx, "invalid task name %q", original)
	}
	return nil
}

// findArchivedTaskByName walks the archive directory and returns the path of
// the first *.md file whose filename stem equals stem exactly. A missing archive
// directory yields not found and no error.
func findArchivedTaskByName(
	ctx context.Context,
	archiveDir string,
	stem string,
) (string, bool, error) {
	if _, err := os.Stat(archiveDir); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, errors.Wrapf(ctx, err, "stat archive dir %s", archiveDir)
	}

	var found string
	err := filepath.WalkDir(archiveDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.Wrapf(ctx, walkErr, "walk archive dir")
		}
		select {
		case <-ctx.Done():
			return errors.Wrap(ctx, ctx.Err(), "check task name cancelled")
		default:
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		if strings.TrimSuffix(d.Name(), ".md") != stem {
			return nil
		}
		found = path
		return filepath.SkipAll
	})
	if err != nil {
		return "", false, errors.Wrap(ctx, err, "find archived task by name")
	}
	if found == "" {
		return "", false, nil
	}
	return found, true, nil
}

// findTaskPathByIdentifier scans the live top-level *.md files and then the
// archived *.md files recursively for one whose task_identifier frontmatter
// value equals identifier exactly. Unreadable or unparseable files are skipped.
func findTaskPathByIdentifier(
	ctx context.Context,
	liveDir string,
	archiveDir string,
	identifier string,
) (string, bool, error) {
	livePath, matched, err := findIdentifierInLiveDir(ctx, liveDir, identifier)
	if err != nil || matched {
		return livePath, matched, err
	}
	return findIdentifierInArchiveDir(ctx, archiveDir, identifier)
}

// findIdentifierInLiveDir scans only the top-level *.md files in dir.
func findIdentifierInLiveDir(
	ctx context.Context,
	dir string,
	identifier string,
) (string, bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, errors.Wrapf(ctx, err, "read tasks dir %s", dir)
	}
	for _, entry := range entries {
		select {
		case <-ctx.Done():
			return "", false, errors.Wrap(ctx, ctx.Err(), "check task name cancelled")
		default:
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if matchesTaskIdentifier(ctx, path, identifier) {
			return path, true, nil
		}
	}
	return "", false, nil
}

// findIdentifierInArchiveDir walks the archive recursively for a task_identifier
// match. A missing archive directory yields not found and no error.
func findIdentifierInArchiveDir(
	ctx context.Context,
	archiveDir string,
	identifier string,
) (string, bool, error) {
	if _, err := os.Stat(archiveDir); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, errors.Wrapf(ctx, err, "stat archive dir %s", archiveDir)
	}

	var found string
	err := filepath.WalkDir(archiveDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.Wrapf(ctx, walkErr, "walk archive dir")
		}
		select {
		case <-ctx.Done():
			return errors.Wrap(ctx, ctx.Err(), "check task name cancelled")
		default:
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		if matchesTaskIdentifier(ctx, path, identifier) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", false, errors.Wrap(ctx, err, "find archived task by identifier")
	}
	if found == "" {
		return "", false, nil
	}
	return found, true, nil
}

// matchesTaskIdentifier reports whether path's frontmatter task_identifier
// equals identifier exactly. The raw-byte pre-filter mirrors
// findTaskByIdentifier: a file whose bytes do not contain identifier cannot
// carry it as its task_identifier, so it is skipped without parsing.
func matchesTaskIdentifier(ctx context.Context, path, identifier string) bool {
	content, err := os.ReadFile(
		path,
	) //#nosec G122 G304 -- path comes from the vault's own tasks dir
	if err != nil || !bytes.Contains(content, []byte(identifier)) {
		return false
	}
	frontmatter, err := storage.ParseFrontmatterMap(ctx, content)
	if err != nil {
		return false
	}
	value, ok := frontmatter["task_identifier"].(string)
	return ok && value == identifier
}
