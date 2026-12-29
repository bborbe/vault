// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"regexp"
	"strings"
)

// datedEntryKind classifies a line as the start of a dated entry or not.
type datedEntryKind int

const (
	// datedEntryNone means the line does not start a dated entry.
	datedEntryNone datedEntryKind = iota
	// datedEntryBullet means the line starts a dated top-level bullet entry.
	datedEntryBullet
	// datedEntryHeading means the line starts a dated level-2 heading entry.
	datedEntryHeading
)

// datedEntryRange is the half-open line range [Start, End) of one dated entry
// inside a strings.Split(content, "\n") slice.
type datedEntryRange struct {
	Start int
	End   int
}

// datedTimePattern matches the optional time that may follow an ISO date in a
// dated entry: ` HH:MM`, ` HH:MM–HH:MM`, ` HH:MMZ`, `~HH:MM`, a fuzzy `HH:Mx`
// minute, `THH:MM`, `THH:MM:SS`, `THH:MMZ` or `THH:MM+01:00`.
const datedTimePattern = `(?: ?~?\d{2}:[0-9x]{2}(?:–\d{2}:[0-9x]{2})?Z?|T\d{2}:[0-9x]{2}(?::[0-9x]{2})?(?:Z|[+-]\d{2}:\d{2})?)?`

// datedZonePattern matches an optional time-zone word after the time.
const datedZonePattern = `(?: local| UTC| CET| manager)?`

// datedAttributionPattern matches an optional parenthetical attribution between
// the date/time and the separator, e.g. `(manager 6da09b05)` or
// `(goal manager, session `476751ff`)`. Its body may carry parentheses of its
// own (`SC7(a)`), so the closing parenthesis is the one followed by the
// separator.
const datedAttributionPattern = `(?: \(.*?\))?`

// datedSuffixPattern matches the ISO date (optionally a `YYYY-MM-DD/DD` range),
// optional time, zone and attribution, and the `:`, ` — `, `. ` or ` **`
// separator that identify a dated entry. A bare space is not a separator:
// `- 2026-06-15 Renew domain` is an ordinary planning bullet, not a log entry.
// Bold text directly after the date or time (`- 2026-11-29 **…**`) is a
// separator of its own.
const datedSuffixPattern = `\d{4}-\d{2}-\d{2}(?:/\d{2})?` + datedTimePattern + datedZonePattern + datedAttributionPattern + `(?::| — |\. | \*\*)`

var (
	// datedBulletRegex matches a dated top-level bullet entry.
	datedBulletRegex = regexp.MustCompile(`^- ` + datedSuffixPattern)

	// datedHeadingRegex matches a dated level-2 heading entry.
	datedHeadingRegex = regexp.MustCompile(`^## ` + datedSuffixPattern)

	// logHeadingRegex matches any ATX heading line, used to end a bullet entry.
	logHeadingRegex = regexp.MustCompile(`^#{1,6} `)
)

// datedEntryKindOf returns the dated entry kind of line, or datedEntryNone when
// line does not start a dated entry. A trailing `\r` is stripped before matching.
func datedEntryKindOf(line string) datedEntryKind {
	trimmed := strings.TrimSuffix(line, "\r")
	switch {
	case datedHeadingRegex.MatchString(trimmed):
		return datedEntryHeading
	case datedBulletRegex.MatchString(trimmed):
		return datedEntryBullet
	default:
		return datedEntryNone
	}
}

// datedEntryEnds reports whether line ends an entry of the given kind. A bullet
// entry ends at the next top-level list item or heading; a heading entry ends at
// the next level-2 or level-1 heading.
func datedEntryEnds(kind datedEntryKind, line string) bool {
	trimmed := strings.TrimSuffix(line, "\r")
	if kind == datedEntryHeading {
		return strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "# ")
	}
	return strings.HasPrefix(trimmed, "- ") || logHeadingRegex.MatchString(trimmed)
}

// findDatedEntries returns the line range of every dated entry in lines, in file
// order. It is the single source of truth for entry extents.
func findDatedEntries(lines []string) []datedEntryRange {
	entries := make([]datedEntryRange, 0)
	for i := 0; i < len(lines); {
		kind := datedEntryKindOf(lines[i])
		if kind == datedEntryNone {
			i++
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if datedEntryEnds(kind, lines[j]) {
				end = j
				break
			}
		}
		entries = append(entries, datedEntryRange{Start: i, End: end})
		i = end
	}
	return entries
}

// progressBulletRegex matches any top-level bullet whose line starts with an
// ISO date. Inside the `# Progress` section every dated line is an entry, so
// the separator rules are not applied there: `- 2026-10-18 Necessity: …`,
// `- 2026-12-06, …`, `- 2026-12-14 14:1x, …` and `- 2026-11-22 00:15+01:00 — …`
// all count. Outside the section the strict datedEntryKindOf applies, because
// `- 2026-06-15 Renew domain` is a plan there.
var progressBulletRegex = regexp.MustCompile(`^- \d{4}-\d{2}-\d{2}`)

// progressHeadingRegex matches a level-2 heading whose text starts with an ISO
// date: `## 2026-10-19`, `## 2026-11-27 13:10`, `## 2026-09-23 CEST — …`.
var progressHeadingRegex = regexp.MustCompile(`^## \d{4}-\d{2}-\d{2}`)

// progressEntryKindOf classifies a line of the `# Progress` section: any dated
// bullet or dated level-2 heading, without the separator rules.
func progressEntryKindOf(line string) datedEntryKind {
	trimmed := strings.TrimSuffix(line, "\r")
	switch {
	case progressHeadingRegex.MatchString(trimmed):
		return datedEntryHeading
	case progressBulletRegex.MatchString(trimmed):
		return datedEntryBullet
	default:
		return datedEntryNone
	}
}

// findProgressDatedEntries returns the line range of every dated entry of a
// `# Progress` section, in file order: the same extents as findDatedEntries,
// but a dated line needs no separator — see progressEntryKindOf.
func findProgressDatedEntries(lines []string) []datedEntryRange {
	entries := make([]datedEntryRange, 0)
	for i := 0; i < len(lines); {
		kind := progressEntryKindOf(lines[i])
		if kind == datedEntryNone {
			i++
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if datedEntryEnds(kind, lines[j]) {
				end = j
				break
			}
		}
		entries = append(entries, datedEntryRange{Start: i, End: end})
		i = end
	}
	return entries
}

// ParseLogEntries returns every dated entry in content as its lines joined with
// `\n`, unchanged, in file order. A content with no dated entry returns an empty
// (non-nil) slice.
func ParseLogEntries(content string) []string {
	lines := strings.Split(content, "\n")
	ranges := findDatedEntries(lines)
	entries := make([]string, 0, len(ranges))
	for _, r := range ranges {
		entries = append(entries, strings.Join(lines[r.Start:r.End], "\n"))
	}
	return entries
}

// FormatLogEntry renders a dated bullet entry as `- <date> — <text>`. Every
// line after the first in a multi-line text is prefixed with two spaces; an
// empty continuation line stays empty.
func FormatLogEntry(date string, text string) string {
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = "  " + lines[i]
		}
	}
	return "- " + date + " — " + strings.Join(lines, "\n")
}
