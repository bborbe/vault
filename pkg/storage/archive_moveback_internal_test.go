// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/bborbe/vault/pkg/domain"
)

func newMoveBackTaskStorage() *taskStorage {
	return &taskStorage{baseStorage: &baseStorage{config: DefaultConfig()}}
}

func writeInternalMovebackFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestWriteArchivedTaskBackArchiveRemovedInBetweenKeepsLiveCopy(t *testing.T) {
	ctx := context.Background()
	vaultPath := t.TempDir()
	archivePath := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15", "Arch.md")
	livePath := filepath.Join(vaultPath, "Tasks", "Arch.md")
	writeInternalMovebackFile(t, archivePath, "---\nstatus: completed\n---\n\nold\n")

	store := newMoveBackTaskStorage()
	store.removeFile = func(path string) error {
		// A concurrent cleanup removes the archive copy just before our remove.
		_ = os.Remove(path)
		return fs.ErrNotExist
	}
	task := domain.NewTask(
		map[string]any{"status": "completed"},
		domain.FileMetadata{Name: "Arch", FilePath: archivePath},
		domain.Content(""),
	)
	if err := store.writeArchivedTaskBack(ctx, task, livePath, []byte("new content")); err != nil {
		t.Fatalf("expected ErrNotExist to succeed, got %v", err)
	}
	if task.FilePath != livePath {
		t.Fatalf("expected task path %s, got %s", livePath, task.FilePath)
	}
	got, err := os.ReadFile(livePath)
	if err != nil {
		t.Fatalf("live copy missing: %v", err)
	}
	if string(got) != "new content" {
		t.Fatalf("unexpected live content %q", string(got))
	}
	if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
		t.Fatalf("expected archive gone, stat err=%v", err)
	}
}

func TestWriteArchivedTaskBackRemoveFailureRollsBackOnlyVerifiedArchive(t *testing.T) {
	ctx := context.Background()
	vaultPath := t.TempDir()
	archivePath := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15", "Arch.md")
	livePath := filepath.Join(vaultPath, "Tasks", "Arch.md")
	writeInternalMovebackFile(t, archivePath, "---\nstatus: completed\n---\n\nold\n")

	store := newMoveBackTaskStorage()
	store.removeFile = func(path string) error {
		return &os.PathError{Op: "remove", Path: path, Err: fs.ErrPermission}
	}
	task := domain.NewTask(
		map[string]any{"status": "completed"},
		domain.FileMetadata{Name: "Arch", FilePath: archivePath},
		domain.Content(""),
	)
	err := store.writeArchivedTaskBack(ctx, task, livePath, []byte("new content"))
	if err == nil {
		t.Fatalf("expected remove error")
	}
	if _, statErr := os.Stat(livePath); !os.IsNotExist(statErr) {
		t.Fatalf("expected live rollback, stat err=%v", statErr)
	}
	got, readErr := os.ReadFile(archivePath)
	if readErr != nil || string(got) != "---\nstatus: completed\n---\n\nold\n" {
		t.Fatalf("archive not intact: %v %q", readErr, string(got))
	}
}

func TestWriteArchivedTaskBackKeepsLiveWhenArchiveUnverified(t *testing.T) {
	ctx := context.Background()
	vaultPath := t.TempDir()
	archivePath := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15", "Arch.md")
	livePath := filepath.Join(vaultPath, "Tasks", "Arch.md")
	writeInternalMovebackFile(t, archivePath, "---\nstatus: completed\n---\n\nold\n")

	store := newMoveBackTaskStorage()
	store.removeFile = func(path string) error {
		// The archived copy changed before our remove failed: never delete the
		// live copy because the other copy is not verified to hold the full old content.
		_ = os.WriteFile(path, []byte("changed"), 0o600)
		return errors.New("remove failed")
	}
	task := domain.NewTask(
		map[string]any{"status": "completed"},
		domain.FileMetadata{Name: "Arch", FilePath: archivePath},
		domain.Content(""),
	)
	err := store.writeArchivedTaskBack(ctx, task, livePath, []byte("new content"))
	if err == nil {
		t.Fatalf("expected remove error")
	}
	got, readErr := os.ReadFile(livePath)
	if readErr != nil || string(got) != "new content" {
		t.Fatalf("expected live copy kept, err=%v content=%q", readErr, string(got))
	}
}
