// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage //nolint:dupl // Objective and Vision storage have similar structure but operate on different entity types

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
)

type visionStorage struct {
	*baseStorage
}

// ReadVision reads a vision from a markdown file.
func (v *visionStorage) ReadVision(
	ctx context.Context,
	vaultPath string,
	visionID domain.VisionID,
) (*domain.Vision, error) {
	filePath := filepath.Join(vaultPath, v.config.VisionDir, visionID.String()+".md")
	return v.readVisionFromPath(ctx, filePath, visionID.String(), vaultPath)
}

//nolint:dupl // Theme, Objective, Vision have similar storage structure
func (v *visionStorage) readVisionFromPath(
	ctx context.Context,
	filePath string,
	name string,
	vaultPath string,
) (*domain.Vision, error) {
	if isSymlinkOutsideVault(filePath, vaultPath) {
		return nil, errors.Errorf(ctx, "symlink outside vault: %s", filePath)
	}
	content, err := os.ReadFile(filePath) //#nosec G304 -- user-controlled vault path
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read file %s", filePath)
	}

	var modTime *time.Time
	if info, err := os.Stat(filePath); err == nil {
		t := info.ModTime().UTC()
		modTime = &t
	}

	data, err := v.parseToFrontmatterMap(ctx, content)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "parse frontmatter")
	}

	meta := domain.FileMetadata{Name: name, FilePath: filePath, ModifiedDate: modTime}
	return domain.NewVision(data, meta, domain.Content(content)), nil
}

// WriteVision writes a vision to a markdown file.
func (v *visionStorage) WriteVision(ctx context.Context, vision *domain.Vision) error {
	if isSymlink(vision.FilePath) {
		return errors.Errorf(ctx, "refusing to write through symlink: %s", vision.FilePath)
	}
	content, err := v.serializeMapAsFrontmatter(ctx, vision.RawMap(), string(vision.Content))
	if err != nil {
		return errors.Wrap(ctx, err, "serialize frontmatter")
	}

	if err := os.WriteFile(vision.FilePath, []byte(content), 0600); err != nil {
		return errors.Wrapf(ctx, err, "write file %s", vision.FilePath)
	}

	return nil
}

// FindVisionByName searches for a vision by name in the vault.
func (v *visionStorage) FindVisionByName(
	ctx context.Context,
	vaultPath string,
	name string,
) (*domain.Vision, error) {
	visionDir := filepath.Join(vaultPath, v.config.VisionDir)
	matchedPath, matchedName, err := v.findFileByName(ctx, visionDir, name)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "find vision file")
	}
	return v.readVisionFromPath(ctx, matchedPath, matchedName, vaultPath)
}
