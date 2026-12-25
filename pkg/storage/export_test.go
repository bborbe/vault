// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"

	"github.com/bborbe/vault/pkg/domain"
)

// Test-only exports of unexported baseStorage methods.
// These functions are only visible to _test.go files in package storage_test.

// BaseStorageForTest is an exported alias to baseStorage for test-only use.
type BaseStorageForTest = baseStorage

// NewBaseStorageForTest creates a baseStorage instance for testing.
func NewBaseStorageForTest() *BaseStorageForTest {
	return &baseStorage{config: &Config{}}
}

// ParseToFrontmatterMapForTest exposes parseToFrontmatterMap for testing.
func ParseToFrontmatterMapForTest(
	ctx context.Context,
	b *BaseStorageForTest,
	content []byte,
) (map[string]any, error) {
	return b.parseToFrontmatterMap(ctx, content)
}

// SerializeMapAsFrontmatterForTest exposes serializeMapAsFrontmatter for testing.
func SerializeMapAsFrontmatterForTest(
	ctx context.Context,
	b *BaseStorageForTest,
	data map[string]any,
	orig string,
) (string, error) {
	return b.serializeMapAsFrontmatter(ctx, data, orig)
}

// SkippedTaskNameForTest exposes skippedTaskName for testing.
func SkippedTaskNameForTest(tasksDir, path string) string {
	return skippedTaskName(tasksDir, path)
}

// FindFileByNameForTest exposes findFileByName for testing.
func FindFileByNameForTest(
	ctx context.Context,
	b *BaseStorageForTest,
	dir string,
	name string,
) (string, string, error) {
	return b.findFileByName(ctx, dir, name)
}

// SplitFrontmatterForTest exposes splitFrontmatter for testing.
func SplitFrontmatterForTest(content []byte) ([]byte, []byte, bool) {
	return splitFrontmatter(content)
}

// SplitFrontmatterStringForTest exposes splitFrontmatterString for testing.
func SplitFrontmatterStringForTest(content string) (string, string, bool) {
	return splitFrontmatterString(content)
}

// WriteArchivedTaskBackForTest exposes writeArchivedTaskBack with an injected
// remove hook so tests can model a concurrent cleanup or a failed remove.
func WriteArchivedTaskBackForTest(
	ctx context.Context,
	task *domain.Task,
	livePath string,
	content []byte,
	remove func(string) error,
) error {
	store := &taskStorage{
		baseStorage: &baseStorage{config: DefaultConfig()},
		removeFile:  remove,
	}
	return store.writeArchivedTaskBack(ctx, task, livePath, content)
}
