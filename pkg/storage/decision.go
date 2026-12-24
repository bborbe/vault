// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/domain"
)

type decisionStorage struct {
	*baseStorage
}

// readDecisionFromPath reads a decision file and returns a populated Decision.
func (d *decisionStorage) readDecisionFromPath(
	ctx context.Context,
	filePath string,
	name string,
) (*domain.Decision, error) {
	content, err := os.ReadFile(filePath) //#nosec G304 -- user-controlled vault path
	if err != nil {
		return nil, errors.Wrap(ctx, err, fmt.Sprintf("read file %s", filePath))
	}

	data, parseErr := d.parseToFrontmatterMap(ctx, content)
	if parseErr != nil {
		return nil, errors.Wrap(ctx, parseErr, "parse frontmatter")
	}

	return domain.NewDecision(data, name, string(content), filePath), nil
}

// ListDecisions scans the entire vault recursively and returns all decisions with needs_review: true.
func (d *decisionStorage) ListDecisions(
	ctx context.Context,
	vaultPath string,
) ([]*domain.Decision, error) {
	decisions := make([]*domain.Decision, 0)

	err := filepath.WalkDir(vaultPath, func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(ctx, err, "walk vault %s", vaultPath)
		}
		if de.IsDir() {
			if d.isExcluded(vaultPath, path) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".md") {
			return nil
		}
		if isSymlinkOutsideVault(path, vaultPath) {
			slog.Debug("skipping symlink outside vault", "path", path)
			return nil
		}

		rel, relErr := filepath.Rel(vaultPath, path)
		if relErr != nil {
			slog.Debug("skipping file, failed to get relative path", "path", path, "error", relErr)
			return nil
		}
		name := strings.TrimSuffix(rel, ".md")

		decision, decErr := d.readDecisionFromPath(
			ctx,
			path,
			name,
		) //#nosec G122 -- path validated against vault root above
		if decErr != nil {
			slog.Debug("skipping non-decision file", "path", path, "error", decErr)
			return nil
		}

		if decision.NeedsReview {
			decisions = append(decisions, decision)
		}
		return nil
	})

	if err != nil {
		return nil, errors.Wrap(ctx, err, fmt.Sprintf("walk vault %s", vaultPath))
	}

	return decisions, nil
}

// findByPathMatch searches decisions using path prefix/suffix matching (case-insensitive).
// Returns the single matching decision, or nil if zero or multiple match.
// Returns nil early when ctx is cancelled — a large vault scan must not outlive its caller.
func findByPathMatch(
	ctx context.Context,
	decisions []*domain.Decision,
	normalizedName string,
) *domain.Decision {
	lowerNorm := strings.ToLower(normalizedName)
	var matches []*domain.Decision
	for _, dec := range decisions {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		lowerDec := strings.ToLower(filepath.ToSlash(dec.Name))
		if strings.HasSuffix(lowerDec, lowerNorm) || strings.HasPrefix(lowerDec, lowerNorm) {
			matches = append(matches, dec)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
}

// FindDecisionByName searches for a decision by exact or unambiguous partial name match.
func (d *decisionStorage) FindDecisionByName(
	ctx context.Context,
	vaultPath string,
	name string,
) (*domain.Decision, error) {
	// Path traversal guard
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		if part == ".." {
			return nil, errors.Errorf(ctx, "invalid decision name: %s", name)
		}
	}

	decisions, err := d.ListDecisions(ctx, vaultPath)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "list decisions")
	}

	normalizedName := filepath.ToSlash(name)

	// Exact match first
	for _, dec := range decisions {
		if filepath.ToSlash(dec.Name) == normalizedName {
			return dec, nil
		}
	}

	// Path-suffix/prefix match: when identifier contains '/', try matching against the decision path.
	if strings.Contains(normalizedName, "/") {
		if dec := findByPathMatch(ctx, decisions, normalizedName); dec != nil {
			return dec, nil
		}
		// Zero or multiple path matches — fall through to substring match
	}

	return findByPartialMatch(ctx, decisions, name)
}

// findByPartialMatch resolves a decision by case-insensitive substring match on its name.
// Returns an error when zero decisions match, or when the name is ambiguous across several.
// Returns early when ctx is cancelled — a large vault scan must not outlive its caller.
func findByPartialMatch(
	ctx context.Context,
	decisions []*domain.Decision,
	name string,
) (*domain.Decision, error) {
	var matches []*domain.Decision
	lowerName := strings.ToLower(name)
	for _, dec := range decisions {
		select {
		case <-ctx.Done():
			return nil, errors.Wrap(ctx, ctx.Err(), "find decision by name")
		default:
		}
		if strings.Contains(strings.ToLower(dec.Name), lowerName) {
			matches = append(matches, dec)
		}
	}

	switch len(matches) {
	case 0:
		return nil, errors.Errorf(ctx, "decision not found: %s", name)
	case 1:
		return matches[0], nil
	default:
		names := make([]string, len(matches))
		for i, dec := range matches {
			names[i] = dec.Name
		}
		return nil, errors.Errorf(
			ctx,
			"ambiguous match: %q matches %d decisions: %s",
			name,
			len(matches),
			strings.Join(names, ", "),
		)
	}
}

// WriteDecision writes a decision to its markdown file, preserving both the body
// content and every frontmatter key that was parsed from the file.
//
// The preserved map is written first and the six managed keys are overlaid last,
// so a managed value always wins over a preserved key of the same name.
func (d *decisionStorage) WriteDecision(ctx context.Context, decision *domain.Decision) error {
	preserved := decision.RawMap()
	data := make(map[string]any, len(preserved)+6)
	maps.Copy(data, preserved)

	// Managed overlay — applied last so managed values win over preserved ones.
	data["needs_review"] = decision.NeedsReview
	if decision.Reviewed {
		data["reviewed"] = decision.Reviewed
	}
	if decision.ReviewedDate != nil {
		data["reviewed_date"] = formatReviewedDate(decision.ReviewedDate)
	}
	if decision.Status != "" {
		data["status"] = decision.Status
	}
	if decision.Type != "" {
		data["type"] = decision.Type
	}
	if decision.PageType != "" {
		data["page_type"] = decision.PageType
	}

	content, err := d.serializeMapAsFrontmatter(ctx, data, decision.Content)
	if err != nil {
		return errors.Wrap(ctx, err, "serialize frontmatter")
	}

	if err := os.WriteFile(decision.FilePath, []byte(content), 0600); err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("write file %s", decision.FilePath))
	}

	return nil
}

// formatReviewedDate serializes a *libtime.DateOrDateTime to string for YAML storage.
// Midnight-UTC values format as YYYY-MM-DD; others as RFC3339 with timezone.
func formatReviewedDate(d *libtime.DateOrDateTime) string {
	if d == nil {
		return ""
	}
	t := d.Time().UTC()
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
		return t.Format(time.DateOnly)
	}
	return d.Time().Format(time.RFC3339)
}
