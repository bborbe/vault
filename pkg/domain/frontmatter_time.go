// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain

import (
	"context"
	"time"

	libtime "github.com/bborbe/time"
)

// frontmatterLocalTimeLayouts are the zone-less ISO datetime shapes a vault file
// can carry — Obsidian's Properties editor writes the "T" separator with no
// offset ("2026-12-18T07:00:00"). Go's time.Parse accepts a fractional second
// after the seconds field even when the layout omits it, so one layout covers
// both "07:00:00" and "07:00:00.520437".
var frontmatterLocalTimeLayouts = []string{
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
}

// parseFrontmatterTime parses a datetime value read from or written to
// frontmatter, accepting both formats the vault carries:
//
//   - a zoned RFC3339 timestamp — "2026-12-15T00:00:00Z",
//     "2026-12-15T18:48:28+01:00" — delegated to libtime.ParseTime, which also
//     keeps the date-only and "NOW+1h" forms it already accepts;
//   - the zone-less ISO datetime Obsidian's Properties editor writes —
//     "2026-12-18T07:00:00" — which yaml.v3 leaves as a string (its timestamp
//     resolver requires a zone on the "T" form) and libtime.ParseTime rejects.
//
// A zone-less value is the operator's local wall clock, never UTC — the same
// rule vault-ui's parseVaultDate and claude-supervisor's ParseDeferDate apply
// to the same frontmatter field, so every reader agrees on the instant.
func parseFrontmatterTime(ctx context.Context, value string) (*time.Time, error) {
	parsed, err := libtime.ParseTime(ctx, value)
	if err == nil {
		return parsed, nil
	}
	for _, layout := range frontmatterLocalTimeLayouts {
		if t, parseErr := time.ParseInLocation(layout, value, time.Local); parseErr == nil {
			return &t, nil
		}
	}
	return nil, err
}
