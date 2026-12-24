// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/bborbe/errors"
	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/pkg/domain"
)

// The frontmatter delimiters: the opening line and the closing line with the
// newline that ends the block. Delimiters, not enum values, so they stay untyped.
const (
	frontmatterOpen  = "---\n"
	frontmatterClose = "\n---\n"
)

// splitFrontmatter splits content into its YAML frontmatter block and the body
// after it. content must open with "---\n"; the block runs to the first "\n---\n"
// at or after the end of that opening line, and the body is everything after the
// closing line. ok is false when content does not open with "---\n" or has no
// closing line.
//
// This is a byte scan on purpose. The equivalent regexp,
// `(?s)^---\n(.*?)\n---\n(.*)$`, captured the body too, so every call walked the
// whole page through the regexp engine — about 1000x slower than this scan, and
// the dominant CPU cost of a full vault index build. The storage tests pin the
// scan against that regexp.
func splitFrontmatter(content []byte) (block, body []byte, ok bool) {
	if !bytes.HasPrefix(content, []byte(frontmatterOpen)) {
		return nil, nil, false
	}
	rest := content[len(frontmatterOpen):]
	end := bytes.Index(rest, []byte(frontmatterClose))
	if end < 0 {
		return nil, nil, false
	}
	return rest[:end], rest[end+len(frontmatterClose):], true
}

// splitFrontmatterString is splitFrontmatter for string content.
func splitFrontmatterString(content string) (block, body string, ok bool) {
	if !strings.HasPrefix(content, frontmatterOpen) {
		return "", "", false
	}
	rest := content[len(frontmatterOpen):]
	end := strings.Index(rest, frontmatterClose)
	if end < 0 {
		return "", "", false
	}
	return rest[:end], rest[end+len(frontmatterClose):], true
}

var (
	// CheckboxRegex matches a Markdown checkbox line with either `-` or `*` as
	// the list marker. Capture groups: 1=leading whitespace, 2=state (` `, `x`,
	// or `/`), 3=task text. Shared across storage and ops packages to keep the
	// parser shape in one place.
	CheckboxRegex = regexp.MustCompile(`^(\s*)[-*] \[([ x/])\] (.+)$`)

	// CheckboxCompleteRegex matches an unchecked or in-progress checkbox marker
	// (` ` or `/`) and is used by rewriters that force a line to checked.
	// Capture groups: 1=list marker (`-` or `*`), 2=state (` ` or `/`).
	CheckboxCompleteRegex = regexp.MustCompile(`([-*]) \[([ /])\]`)

	// CheckboxUncompleteRegex matches a checked checkbox marker and is used by
	// rewriters that force a line to unchecked. Capture group 1=list marker.
	CheckboxUncompleteRegex = regexp.MustCompile(`([-*]) \[x\]`)

	// bareWikilinkMappingRegex matches a frontmatter mapping line whose value is
	// exactly a bare Obsidian wikilink, at any indentation: `related_task: [[X]]`.
	// Capture groups: 1=indentation plus the `key: ` prefix, 2=the wikilink value.
	// A trailing YAML comment defeats the match by design — see quoteBareWikilinks.
	bareWikilinkMappingRegex = regexp.MustCompile(
		`^( *[A-Za-z0-9_][A-Za-z0-9_.-]*:[ \t]+)(\[\[.+\]\])[ \t]*$`,
	)

	// bareWikilinkSequenceRegex matches a block-sequence entry whose value is
	// exactly a bare Obsidian wikilink, at any indentation: `    - [[A Theme]]`.
	// Capture groups: 1=indentation plus the `- ` marker, 2=the wikilink value.
	bareWikilinkSequenceRegex = regexp.MustCompile(
		`^( *-[ \t]+)(\[\[.+\]\])[ \t]*$`,
	)

	// blockScalarStartRegex matches a mapping or sequence line that opens a block
	// scalar (`|` or `>`, with optional chomping and indentation indicators).
	// Capture group 1 is the introducing line's indentation, used to find where the
	// scalar's body ends. Lines inside a block scalar are literal text, never YAML,
	// so the quoting pass must leave them alone.
	blockScalarStartRegex = regexp.MustCompile(
		`^( *)(?:[A-Za-z0-9_][A-Za-z0-9_.-]*:|-)[ \t]+[|>][+-]?[0-9]*[ \t]*$`,
	)

	// markdownHeadingRegex matches an ATX markdown heading. Capture groups:
	// 1=the `#` run (its length is the heading level), 2=the heading text.
	markdownHeadingRegex = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)[ \t]*$`)

	// openQuestionItemRegex matches a list item line. Capture groups: 1=leading
	// indentation, 2=the list marker (`-`, `*`, or `N.`), 3=the whitespace after
	// the marker, 4=the item text. The reader accepts only items whose
	// indentation is empty (the section's top level); the marker and its
	// whitespace are remembered so a rewriter can preserve the file's list style.
	openQuestionItemRegex = regexp.MustCompile(`^([ \t]*)([-*]|\d+\.)([ \t]+)(.*)$`)
)

// openQuestionsSectionHeading is the exact heading text that introduces a task's
// Open Questions section, at any heading level.
const openQuestionsSectionHeading = "Open Questions"

type baseStorage struct {
	config *Config
}

// ParseFrontmatterMap parses the YAML frontmatter block from content into a
// map[string]any, preserving all fields including unknown ones.
// Returns an error if no frontmatter block is found or YAML is invalid.
// A bare Obsidian wikilink value is quoted before unmarshal — see
// quoteBareWikilinks — so it is read as a string rather than a nested list.
func ParseFrontmatterMap(ctx context.Context, content []byte) (map[string]any, error) {
	block, _, ok := splitFrontmatter(content)
	if !ok {
		return nil, errors.Errorf(ctx, "no frontmatter found")
	}

	var m map[string]any
	if err := yaml.Unmarshal(quoteBareWikilinks(ctx, block), &m); err != nil {
		return nil, errors.Wrap(ctx, err, "unmarshal yaml frontmatter")
	}
	if m == nil {
		m = make(map[string]any)
	}
	return m, nil
}

// parseToFrontmatterMap is the baseStorage method form of ParseFrontmatterMap.
func (b *baseStorage) parseToFrontmatterMap(
	ctx context.Context,
	content []byte,
) (map[string]any, error) {
	return ParseFrontmatterMap(ctx, content)
}

// quoteBareWikilinks rewrites frontmatter lines whose value is exactly a bare
// Obsidian wikilink into a single-quoted YAML scalar, and returns the rewritten
// frontmatter block.
//
// A bare wikilink is well-formed YAML flow-sequence syntax: `k: [[X]]` unmarshals
// to []any{[]any{"X"}} and marshals back as the nested block sequence `k:\n - - X`,
// silently destroying the link and its backlink. Neither yaml.Unmarshal nor
// yaml.Marshal is wrong on its own terms — the corruption emerges only from the
// round-trip, which is why nothing detects it. Quoting the value before
// yaml.Unmarshal ever sees it keeps the in-memory value a plain string, so the
// existing serializer writes it back as a working wikilink with no change to
// serializeMapAsFrontmatter.
//
// Only quoting changes; YAML shape never does. A bare wikilink under a
// conventionally-list key (`themes: [[A Theme]]`) becomes the quoted *scalar*
// `themes: '[[A Theme]]'`, not a one-element sequence — the authored form is
// preserved as authored.
//
// Left byte-identical: an already-quoted value, a value that merely contains a
// wikilink among other text, a value carrying a trailing YAML comment, a value
// spanning multiple lines, the body of a block scalar, and an already-destroyed
// nested list. The pass is a pure text transform and cannot introduce a parse
// error it did not receive; it is also idempotent, because a quoted value no
// longer starts with `[[`.
//
// The line loop honours ctx cancellation: on cancel it returns the frontmatter
// unmodified, so a cancelled parse degrades to pre-fix behaviour rather than
// emitting a half-rewritten block.
func quoteBareWikilinks(ctx context.Context, frontmatter []byte) []byte {
	if !bytes.Contains(frontmatter, []byte("[[")) {
		return frontmatter
	}
	lines := strings.Split(string(frontmatter), "\n")
	changed := false
	blockScalarIndent := -1
	for i, line := range lines {
		select {
		case <-ctx.Done():
			return frontmatter
		default:
		}
		if blockScalarIndent >= 0 && isBlockScalarBody(line, blockScalarIndent) {
			continue
		}
		blockScalarIndent = -1
		if m := blockScalarStartRegex.FindStringSubmatch(line); len(m) == 2 {
			blockScalarIndent = len(m[1])
			continue
		}
		rewritten, ok := quoteBareWikilinkLine(line)
		if !ok {
			continue
		}
		lines[i] = rewritten
		changed = true
	}
	if !changed {
		return frontmatter
	}
	return []byte(strings.Join(lines, "\n"))
}

// isBlockScalarBody reports whether line belongs to the body of a block scalar
// whose introducing key is indented by keyIndent spaces. A blank line and any
// line indented deeper than the key are part of the body; the first line at or
// left of the key's indentation ends it.
func isBlockScalarBody(line string, keyIndent int) bool {
	if strings.TrimSpace(line) == "" {
		return true
	}
	return len(line)-len(strings.TrimLeft(line, " ")) > keyIndent
}

// quoteBareWikilinkLine returns the single-quoted rewrite of line and true when
// line's value is exactly one bare wikilink; otherwise it returns line unchanged
// and false.
//
// Single quotes inside the title are escaped by doubling, so `[[Ben's Task]]`
// emits '[[Ben”s Task]]' and re-parses to the original title. A line holding
// more than one wikilink (`k: [[A]] and [[B]]`) is rejected: its value is not
// exactly a wikilink, and it is not valid YAML today either, so the pass leaves
// the pre-existing parse error intact rather than silently making it parse.
func quoteBareWikilinkLine(line string) (string, bool) {
	matches := bareWikilinkMappingRegex.FindStringSubmatch(line)
	if len(matches) != 3 {
		matches = bareWikilinkSequenceRegex.FindStringSubmatch(line)
	}
	if len(matches) != 3 {
		return line, false
	}
	value := matches[2]
	if strings.Contains(value[2:len(value)-2], "]]") {
		return line, false
	}
	return matches[1] + "'" + strings.ReplaceAll(value, "'", "''") + "'", true
}

// SerializeFrontmatter serializes data as YAML frontmatter, replacing the
// frontmatter block in originalContent and preserving the markdown body.
// Fields are written in YAML library key order (alphabetical); this may differ
// from the original file's key order, which is acceptable per the spec.
//
// It is exported so a caller that writes the rendered bytes through a remote
// store, rather than through this package's own writer, renders through the
// same serializer. Marshalling YAML itself would duplicate this logic and let
// the two paths drift, so such a caller must use this function instead.
func SerializeFrontmatter(
	ctx context.Context,
	data map[string]any,
	originalContent string,
) (string, error) {
	_, body, _ := splitFrontmatterString(originalContent)

	yamlBytes, err := yaml.Marshal(data)
	if err != nil {
		return "", errors.Wrap(ctx, err, "marshal yaml frontmatter")
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(yamlBytes)
	buf.WriteString("---\n")
	buf.WriteString(body)
	return buf.String(), nil
}

// serializeMapAsFrontmatter is the baseStorage method form of
// SerializeFrontmatter.
func (b *baseStorage) serializeMapAsFrontmatter(
	ctx context.Context,
	data map[string]any,
	originalContent string,
) (string, error) {
	return SerializeFrontmatter(ctx, data, originalContent)
}

func (b *baseStorage) findFileByName(
	ctx context.Context,
	dir string,
	name string,
) (string, string, error) {
	name = strings.TrimPrefix(name, "[[")
	name = strings.TrimSuffix(name, "]]")

	exactPath := filepath.Join(dir, name+".md")
	if _, err := os.Stat(exactPath); err == nil {
		return exactPath, name, nil
	}

	// A vault may be configured with a directory that was never created (e.g. a
	// task-only vault with no goals_dir). Report that as not-found so
	// ops.VaultDispatcher.FirstSuccess moves on to the next vault instead of
	// aborting the whole cross-vault search on an unrelated vault's error.
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return "", "", errors.Wrapf(ctx, ErrNotFound, "%s", name)
	}

	nameLower := strings.ToLower(name)
	var matchedPath, matchedName string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(ctx, err, "walk directory")
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		fileName := strings.TrimSuffix(d.Name(), ".md")
		if fileName == name {
			matchedPath = path
			matchedName = fileName
			return filepath.SkipAll
		}
		if strings.Contains(strings.ToLower(fileName), nameLower) {
			matchedPath = path
			matchedName = fileName
		}
		return nil
	})
	if err != nil {
		return "", "", errors.Wrap(ctx, err, fmt.Sprintf("walk directory %s", dir))
	}

	if matchedPath != "" {
		return matchedPath, matchedName, nil
	}

	return "", "", errors.Wrapf(ctx, ErrNotFound, "%s", name)
}

func (b *baseStorage) parseCheckboxes(content string) []domain.CheckboxItem {
	var items []domain.CheckboxItem
	lines := strings.Split(content, "\n")

	for i, line := range lines {
		if matches := CheckboxRegex.FindStringSubmatch(line); len(matches) == 4 {
			state := matches[2]
			items = append(items, domain.CheckboxItem{
				Line:       i,
				Checked:    state == "x",
				InProgress: state == "/",
				Text:       matches[3],
				RawLine:    line,
			})
		}
	}

	return items
}

// OpenQuestionItem is one item of a task's `Open Questions` section.
//
// Index is POSITIONAL — the item's ordinal among the section's items, counted
// from 1 — and not the numeric list marker the file happens to render. A section
// written as `1.` / `3.` reports indices 1 and 2. Callers address items by this
// index; the marker is preserved on write but never interpreted.
//
// Question and Answer are the item's text split at its trailing
// ` → **<answer>**` marker, which is the form this package's writer produces.
// Splitting here, once, is what keeps the reader and any rewriter agreeing on
// what "the question" is — a rewriter that re-derived the split could disagree
// and edit the wrong text. Answer is empty for an item that carries none.
//
// Line is the item's index into strings.Split(content, "\n") and Marker is its
// list prefix (indentation, list marker and the whitespace after it), so a
// rewriter can address the same physical line the reader counted and preserve
// the file's own list style.
type OpenQuestionItem struct {
	Index    int
	Question string
	Answer   string
	Marker   string
	Line     int
}

// AnswerDelimiter separates an item's question from its recorded answer. It is
// exported so a writer can refuse an answer containing it: an answer that
// carried the delimiter would make the line ambiguous, and re-answering would
// then split at the wrong place and destroy the previous answer.
const AnswerDelimiter = " → **"

// FormatOpenQuestionItem renders an item with the given answer, preserving the
// item's own list marker, indentation and line ending. answer must contain
// neither AnswerDelimiter nor `**` — the caller enforces both — which is what
// lets ParseOpenQuestions split the result back into the same question and
// answer. An answer carrying `**` would close the emphasis early and read back
// with extra asterisks: `**critical**` becomes `***critical**`.
func FormatOpenQuestionItem(item OpenQuestionItem, answer string, ending string) string {
	return item.Marker + item.Question + AnswerDelimiter + answer + "**" + ending
}

// splitAnswer splits an item's text into its question and its recorded answer at
// the LAST AnswerDelimiter, requiring the text to end with the closing `**`.
// Text with no such suffix is entirely question. Splitting at the last delimiter
// (rather than the first) means a question that itself contains the delimiter
// keeps it, and an answer is required never to contain it, so a line this
// package writes always splits back to what it wrote.
func splitAnswer(text string) (string, string) {
	// The closing `**` is REQUIRED. Without this check a question that merely
	// contains the delimiter — `Should we pick A → **B?`, which ends in `?` —
	// would split, truncating the question to `Should we pick A`; a later
	// `task answer` would then write that truncated text back and the rest of
	// the question would be gone from the vault for good.
	if !strings.HasSuffix(text, "**") {
		return text, ""
	}
	trimmed := strings.TrimSuffix(text, "**")
	idx := strings.LastIndex(trimmed, AnswerDelimiter)
	if idx < 0 {
		return text, ""
	}
	return trimmed[:idx], trimmed[idx+len(AnswerDelimiter):]
}

// ParseOpenQuestions returns the top-level list items of the first `Open
// Questions` section in content, in section order, each carrying its 1-based
// index and the line it occupies. A content without such a section yields an
// empty (non-nil) slice, so a caller can serialize it as `[]` rather than
// `null`. A blank list item is skipped rather than yielding an empty question,
// and the index counts only the items returned.
//
// The heading is matched EXACTLY and case-sensitively against `Open Questions`
// at any level. A variant such as `Open questions` or `Open Questions:` is not
// recognised, and the section then reads as absent — an empty list with no
// error, which is the documented contract in docs/task-writing.md.
//
// This is the single parse both the reader and any rewriter use, so the index a
// caller names always addresses the line the rewriter edits and both agree on
// where the question ends and the answer begins.
func ParseOpenQuestions(ctx context.Context, content string) ([]OpenQuestionItem, error) {
	items := make([]OpenQuestionItem, 0)
	lines := strings.Split(content, "\n")
	start, end := openQuestionsSectionBounds(lines)
	if start < 0 {
		return items, nil
	}

	index := 0
	for i := start + 1; i < end; i++ {
		select {
		case <-ctx.Done():
			// Returning the partial list would report a task as having fewer
			// questions than it holds, with no signal — and a caller addressing a
			// question by index could then edit the wrong one. Return nothing and
			// the reason instead.
			return nil, errors.Wrap(ctx, ctx.Err(), "parse open questions")
		default:
		}
		marker, text, ok := openQuestionItem(lines[i])
		if !ok {
			continue
		}
		if text == "" {
			continue
		}
		index++
		question, answer := splitAnswer(text)
		items = append(items, OpenQuestionItem{
			Index:    index,
			Question: question,
			Answer:   answer,
			Marker:   marker,
			Line:     i,
		})
	}
	return items, nil
}

// openQuestionsSectionBounds returns the half-open line range [start+1, end) of
// the body of the first `Open Questions` section in lines, where start is the
// heading's own line index. The section ends at the NEXT heading of any level,
// or at the end of the file. Ending at any heading rather than only one at the
// same or a higher level keeps a sub-heading's bullets from being counted as
// questions — they would take indices, and a caller addressing a real question
// by index could then edit a note instead. It returns (-1, -1) when no such
// heading exists.
func openQuestionsSectionBounds(lines []string) (int, int) {
	start := -1
	for i, line := range lines {
		_, text, ok := parseMarkdownHeading(line)
		if !ok {
			continue
		}
		if start < 0 {
			if text == openQuestionsSectionHeading {
				start = i
			}
			continue
		}
		return start, i
	}
	if start < 0 {
		return -1, -1
	}
	return start, len(lines)
}

// parseMarkdownHeading returns the level and text of an ATX markdown heading
// line, and false for any line that is not a heading.
//
// A CRLF file leaves a trailing \r on every line produced by splitting on "\n".
// `.` matches \r and `$` without (?m) is end-of-text, so the capture would keep
// it and every exact-text comparison against the heading would fail — the
// section would silently never be found. Strip it here so a CRLF file parses the
// same as an LF one.
func parseMarkdownHeading(line string) (int, string, bool) {
	matches := markdownHeadingRegex.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if len(matches) != 3 {
		return 0, "", false
	}
	return len(matches[1]), matches[2], true
}

// openQuestionItem returns the marker (indentation plus list marker plus the
// whitespace after it) and the trimmed text of a top-level list item line, and
// false for any other line. An indented item is not a top-level item and is
// rejected.
func openQuestionItem(line string) (string, string, bool) {
	matches := openQuestionItemRegex.FindStringSubmatch(line)
	if len(matches) != 5 || matches[1] != "" {
		return "", "", false
	}
	return matches[2] + matches[3], strings.TrimSpace(matches[4]), true
}

// readEntityComponentsFromPath reads a vault file and returns its parsed frontmatter,
// file metadata, and raw content. Both readTaskFromPath and readPageFromPath delegate
// to this helper to avoid duplicating the file-reading and parsing logic.
func (b *baseStorage) readEntityComponentsFromPath(
	ctx context.Context,
	filePath string,
	name string,
	vaultPath string,
) (map[string]any, domain.FileMetadata, domain.Content, error) {
	if isSymlinkOutsideVault(filePath, vaultPath) {
		return nil, domain.FileMetadata{}, "", errors.Errorf(
			ctx,
			"symlink outside vault: %s",
			filePath,
		)
	}
	content, err := os.ReadFile(filePath) //#nosec G304 -- user-controlled vault path
	if err != nil {
		return nil, domain.FileMetadata{}, "", errors.Wrap(
			ctx,
			err,
			fmt.Sprintf("read file %s", filePath),
		)
	}

	var modTime *time.Time
	if info, err := os.Stat(filePath); err == nil {
		t := info.ModTime().UTC()
		modTime = &t
	}

	data, parseErr := b.parseToFrontmatterMap(ctx, content)
	if parseErr != nil {
		return nil, domain.FileMetadata{}, "", errors.Wrap(ctx, parseErr, "parse frontmatter")
	}

	meta := domain.FileMetadata{
		Name:         name,
		FilePath:     filePath,
		ModifiedDate: modTime,
	}

	return data, meta, domain.Content(content), nil
}

func (b *baseStorage) readTaskFromPath(
	ctx context.Context,
	filePath string,
	name string,
	vaultPath string,
) (*domain.Task, error) {
	data, meta, content, err := b.readEntityComponentsFromPath(ctx, filePath, name, vaultPath)
	if err != nil {
		return nil, err
	}
	return domain.NewTask(data, meta, content), nil
}

// isExcluded returns true when the given path falls under an excluded directory prefix.
func (b *baseStorage) isExcluded(vaultPath, path string) bool {
	rel, err := filepath.Rel(vaultPath, path)
	if err != nil {
		return false
	}
	relSlash := filepath.ToSlash(rel)
	for _, exclude := range b.config.Excludes {
		if strings.HasPrefix(relSlash, exclude) {
			return true
		}
	}
	return false
}

// isSymlinkOutsideVault returns true when path is a symlink resolving outside vaultPath.
// Returns false for non-symlink files.
func isSymlinkOutsideVault(path, vaultPath string) bool {
	// First check if path is actually a symlink
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return false
	}

	// Resolve vault path (handles if vault path itself is a symlink)
	resolvedVault, err := filepath.EvalSymlinks(vaultPath)
	if err != nil {
		return false
	}
	absVault, err := filepath.Abs(resolvedVault)
	if err != nil {
		return false
	}

	// Evaluate the symlink target
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return true // Broken symlink - treat as unsafe
	}
	absResolved, err := filepath.Abs(resolved)
	if err != nil {
		return true
	}
	return !strings.HasPrefix(absResolved, absVault)
}

// isSymlink returns true if the path is a symlink.
func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
