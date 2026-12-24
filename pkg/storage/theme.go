// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
)

type themeStorage struct {
	*baseStorage
}

// ReadTheme reads a theme from a markdown file.
func (t *themeStorage) ReadTheme(
	ctx context.Context,
	vaultPath string,
	themeID domain.ThemeID,
) (*domain.Theme, error) {
	filePath := filepath.Join(vaultPath, t.config.ThemesDir, themeID.String()+".md")
	return t.readThemeFromPath(ctx, filePath, themeID.String(), vaultPath)
}

//nolint:dupl // Theme, Objective, Vision have similar storage structure
func (t *themeStorage) readThemeFromPath(
	ctx context.Context,
	filePath string,
	name string,
	vaultPath string,
) (*domain.Theme, error) {
	if isSymlinkOutsideVault(filePath, vaultPath) {
		return nil, errors.Errorf(ctx, "symlink outside vault: %s", filePath)
	}
	content, err := os.ReadFile(filePath) //#nosec G304 -- user-controlled vault path
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read file %s", filePath)
	}

	var modTime *time.Time
	if info, err := os.Stat(filePath); err == nil {
		mt := info.ModTime().UTC()
		modTime = &mt
	}

	data, err := t.parseToFrontmatterMap(ctx, content)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "parse frontmatter")
	}

	meta := domain.FileMetadata{Name: name, FilePath: filePath, ModifiedDate: modTime}
	return domain.NewTheme(data, meta, domain.Content(content)), nil
}

// FindThemeByName searches for a theme by name in the vault.
func (t *themeStorage) FindThemeByName(
	ctx context.Context,
	vaultPath string,
	name string,
) (*domain.Theme, error) {
	themesDir := filepath.Join(vaultPath, t.config.ThemesDir)
	matchedPath, matchedName, err := t.findFileByName(ctx, themesDir, name)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "find theme file")
	}
	return t.readThemeFromPath(ctx, matchedPath, matchedName, vaultPath)
}

// WriteTheme writes a theme to a markdown file.
func (t *themeStorage) WriteTheme(ctx context.Context, theme *domain.Theme) error {
	if isSymlink(theme.FilePath) {
		return errors.Errorf(ctx, "refusing to write through symlink: %s", theme.FilePath)
	}
	content, err := t.serializeMapAsFrontmatter(ctx, theme.RawMap(), string(theme.Content))
	if err != nil {
		return errors.Wrap(ctx, err, "serialize frontmatter")
	}

	if err := os.WriteFile(theme.FilePath, []byte(content), 0600); err != nil {
		return errors.Wrapf(ctx, err, "write file %s", theme.FilePath)
	}

	return nil
}
