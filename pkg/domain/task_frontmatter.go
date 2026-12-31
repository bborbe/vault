// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/validation"
)

// TaskFrontmatter holds the YAML frontmatter for a Task.
// It uses FrontmatterMap as its backing store so unknown fields survive round-trips.
type TaskFrontmatter struct {
	FrontmatterMap
}

// NewTaskFrontmatter constructs a TaskFrontmatter from a raw map.
func NewTaskFrontmatter(data map[string]any) TaskFrontmatter {
	return TaskFrontmatter{FrontmatterMap: NewFrontmatterMap(data)}
}

// Status reads "status" key and applies NormalizeTaskStatus.
// Returns "" (empty) if value is absent or unrecognized.
func (f TaskFrontmatter) Status() TaskStatus {
	raw := f.GetString("status")
	normalized, ok := NormalizeTaskStatus(raw)
	if !ok {
		return ""
	}
	return normalized
}

// PageType reads "page_type" key, returns string.
func (f TaskFrontmatter) PageType() string { return f.GetString("page_type") }

// Goals reads "goals" key via GetStringSlice.
func (f TaskFrontmatter) Goals() []string { return f.GetStringSlice("goals") }

// Themes reads "themes" key via GetStringSlice.
func (f TaskFrontmatter) Themes() []string { return f.GetStringSlice("themes") }

// Objectives reads "objectives" key via GetStringSlice.
func (f TaskFrontmatter) Objectives() []string { return f.GetStringSlice("objectives") }

// Topics reads "topics" key via GetStringSlice.
func (f TaskFrontmatter) Topics() []string { return f.GetStringSlice("topics") }

// BlockedBy reads the "blocked_by" key as a list of blocker names.
// Only a YAML list is accepted (plain names or [[wikilinks]]); a scalar value
// is malformed and reads as an empty list, so malformed data never blocks.
func (f TaskFrontmatter) BlockedBy() []string { return blockedByList(f.FrontmatterMap) }

// Priority reads "priority" key as int. Returns 0 on missing or parse failure.
func (f TaskFrontmatter) Priority() Priority {
	v := f.Get("priority")
	if v == nil {
		return 0
	}
	switch p := v.(type) {
	case int:
		return Priority(p)
	case int64:
		return Priority(p)
	case float64:
		return Priority(int(p))
	case string:
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0
		}
		return Priority(n)
	default:
		return 0
	}
}

// Flag reads the "flag" key via GetBool coercion.
// Returns true for a YAML bool true or the strings "true"/"yes" (case-insensitive,
// surrounding whitespace trimmed); false for a missing key, a false value, or an
// unrecognised value.
func (f TaskFrontmatter) Flag() bool { return f.GetBool("flag") }

// Running reads the "running" key via GetBool coercion.
// True means "a session should be alive on this page": Start sets it, Stop clears
// it, and the tick reopens a row carrying it that has no live session. False for
// a missing key, a false value, or an unrecognised value.
func (f TaskFrontmatter) Running() bool { return f.GetBool("running") }

// Assignee reads "assignee" key as string.
func (f TaskFrontmatter) Assignee() string { return f.GetString("assignee") }

// Launcher reads "launcher" key as string — the launcher script this task's
// Claude session should start with. Empty means "not set here"; the value falls
// back to the parent goals and then the vault's configured claude_script.
func (f TaskFrontmatter) Launcher() string { return f.GetString("launcher") }

// DeferDate reads "defer_date" key as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) DeferDate() *libtime.DateOrDateTime {
	t := f.GetTime("defer_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// Tags reads "tags" key via GetStringSlice.
func (f TaskFrontmatter) Tags() []string { return f.GetStringSlice("tags") }

// Phase reads "phase" key as string, returns *TaskPhase.
func (f TaskFrontmatter) Phase() *TaskPhase {
	raw := f.GetString("phase")
	if raw == "" {
		return nil
	}
	p := TaskPhase(raw)
	return &p
}

// ClaudeSessionID reads "claude_session_id" key as string.
func (f TaskFrontmatter) ClaudeSessionID() string { return f.GetString("claude_session_id") }

// Recurring reads "recurring" key as string.
func (f TaskFrontmatter) Recurring() string { return f.GetString("recurring") }

// LastCompletedDate reads "last_completed_date" as *libtime.DateOrDateTime.
// Falls back to the legacy "last_completed" key for backward compatibility.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) LastCompletedDate() *libtime.DateOrDateTime {
	if t := f.GetTime("last_completed_date"); t != nil {
		d := libtime.DateOrDateTime(*t)
		return &d
	}
	if t := f.GetTime("last_completed"); t != nil {
		d := libtime.DateOrDateTime(*t)
		return &d
	}
	return nil
}

// LastCompleted reads "last_completed" (legacy) or "last_completed_date" (canonical)
// as a formatted date string. Kept for backward compatibility.
func (f TaskFrontmatter) LastCompleted() string {
	d := f.LastCompletedDate()
	if d == nil {
		return ""
	}
	return d.String()
}

// CompletedDate reads "completed_date" as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) CompletedDate() *libtime.DateOrDateTime {
	t := f.GetTime("completed_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// CreatedDate reads "created_date" as *libtime.DateOrDateTime.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) CreatedDate() *libtime.DateOrDateTime {
	t := f.GetTime("created_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// PlannedDate reads "planned_date" key as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) PlannedDate() *libtime.DateOrDateTime {
	t := f.GetTime("planned_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// DueDate reads "due_date" key as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f TaskFrontmatter) DueDate() *libtime.DateOrDateTime {
	t := f.GetTime("due_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// TaskIdentifier reads "task_identifier" key as string.
func (f TaskFrontmatter) TaskIdentifier() string { return f.GetString("task_identifier") }

// SetStatus validates and stores the status in the map.
// The aborted transition is a close-out and is rejected unless the frontmatter
// already holds a non-empty aborted_reason AND a non-empty gate_successor;
// completed never consults the close-out fields (spec 039). The rejection is
// raised before any write, so the frontmatter is left unchanged.
func (f *TaskFrontmatter) SetStatus(ctx context.Context, s TaskStatus) error {
	if err := s.Validate(ctx); err != nil {
		return err
	}
	if s == TaskStatusAborted {
		if missing := missingCloseOutFields(f.FrontmatterMap); len(missing) > 0 {
			return errors.Wrapf(
				ctx,
				validation.Error,
				"cannot set status %q: missing close-out field(s) %s; a close-out must record why the work is being closed out (aborted_reason), consider what it owns (trigger / gate / threshold / recurring check), and name where that risk moves (gate_successor, or %q when nothing is inherited)",
				s,
				strings.Join(missing, ", "),
				"none",
			)
		}
	}
	f.Set("status", string(s))
	// A terminal task cannot be running: the tick reopens any row carrying
	// `running` that has no live session, so a completed or aborted row left with
	// `running: true` would be reopened forever. Clearing here covers both
	// `task complete` and the generic `task set <name> status completed|aborted`
	// path, because both reach this method. Moving back to a non-terminal status
	// does not restore it — running is set by Start, not by a status change.
	if s == TaskStatusCompleted || s == TaskStatusAborted {
		f.ClearRunning()
	}
	return nil
}

// SetPageType stores the page_type in the map.
func (f *TaskFrontmatter) SetPageType(v string) { f.Set("page_type", v) }

// SetGoals stores goals in the map. Deletes the key if v is nil or empty.
func (f *TaskFrontmatter) SetGoals(v []string) {
	if len(v) == 0 {
		f.Delete("goals")
		return
	}
	f.Set("goals", stringSliceToAny(v))
}

// SetThemes stores themes in the map. Deletes the key if v is nil or empty.
func (f *TaskFrontmatter) SetThemes(v []string) {
	if len(v) == 0 {
		f.Delete("themes")
		return
	}
	f.Set("themes", stringSliceToAny(v))
}

// SetObjectives stores objectives in the map. Deletes the key if v is nil or empty.
func (f *TaskFrontmatter) SetObjectives(v []string) {
	if len(v) == 0 {
		f.Delete("objectives")
		return
	}
	f.Set("objectives", stringSliceToAny(v))
}

// SetTopics stores topics in the map. Deletes the key if v is nil or empty.
func (f *TaskFrontmatter) SetTopics(v []string) {
	if len(v) == 0 {
		f.Delete("topics")
		return
	}
	f.Set("topics", stringSliceToAny(v))
}

// SetAssignee stores the assignee in the map.
func (f *TaskFrontmatter) SetAssignee(v string) { f.Set("assignee", v) }

// SetClaudeSessionID stores the claude_session_id in the map.
func (f *TaskFrontmatter) SetClaudeSessionID(v string) { f.Set("claude_session_id", v) }

// ClearClaudeSessionID removes the claude_session_id key from the map.
// Distinct from SetClaudeSessionID("") on purpose: the string setter keeps
// store-empty-string semantics so existing callers are unaffected; this
// method deletes the key entirely, which is required when resetting a
// recurring task so the next occurrence gets a fresh session ID.
func (f *TaskFrontmatter) ClearClaudeSessionID() { f.Delete("claude_session_id") }

// SetRecurring stores the recurring value in the map.
func (f *TaskFrontmatter) SetRecurring(v string) { f.Set("recurring", v) }

// SetLastCompletedDate stores the last_completed_date in the map.
// Dual-writes to both "last_completed_date" (canonical) and "last_completed" (legacy)
// for one release cycle to allow external consumers to migrate.
// Deletes both keys if d is nil.
func (f *TaskFrontmatter) SetLastCompletedDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("last_completed_date")
		f.Delete("last_completed")
		return
	}
	f.Set("last_completed_date", *d)
	f.Set("last_completed", *d) // dual-write window
}

// SetLastCompleted stores the last_completed value. Kept for backward compatibility.
// Delegates to SetLastCompletedDate for dual-write behavior.
func (f *TaskFrontmatter) SetLastCompleted(ctx context.Context, v string) {
	if v == "" {
		f.SetLastCompletedDate(nil)
		return
	}
	t, err := parseFrontmatterTime(ctx, v)
	if err != nil {
		f.Set("last_completed", v)
		f.Set("last_completed_date", v)
		return
	}
	d := libtime.DateOrDateTime(*t)
	f.SetLastCompletedDate(&d)
}

// SetCompletedDate stores the completed_date in the map. Deletes the key if d is nil.
func (f *TaskFrontmatter) SetCompletedDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("completed_date")
		return
	}
	f.Set("completed_date", *d)
}

// SetCreatedDate stores the created_date in the map. Deletes the key if d is nil.
func (f *TaskFrontmatter) SetCreatedDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("created_date")
		return
	}
	f.Set("created_date", *d)
}

// SetTaskIdentifier stores the task_identifier value in the map.
func (f *TaskFrontmatter) SetTaskIdentifier(v string) { f.Set("task_identifier", v) }

// SetTags stores tags in the map. Deletes the key if v is nil or empty.
func (f *TaskFrontmatter) SetTags(v []string) {
	if len(v) == 0 {
		f.Delete("tags")
		return
	}
	f.Set("tags", stringSliceToAny(v))
}

// SetBlockedBy stores the blocked_by dependency list in the map. Deletes the key
// if v is nil or empty, mirroring SetGoals / SetTags, so a list emptied by
// `remove` leaves no key behind and the entity reads as unblocked.
func (f *TaskFrontmatter) SetBlockedBy(v []string) {
	if len(v) == 0 {
		f.Delete("blocked_by")
		return
	}
	f.Set("blocked_by", stringSliceToAny(v))
}

// SetPriority validates the priority and stores it in the map.
// Returns an error when the value is negative, per spec AC #6.
func (f *TaskFrontmatter) SetPriority(ctx context.Context, p Priority) error {
	if err := p.Validate(ctx); err != nil {
		return errors.Wrap(ctx, err, "invalid priority")
	}
	f.Set("priority", int(p))
	return nil
}

// SetFlag stores the flag in the map. A bool has no invalid state, so this
// setter mirrors the SetPriority signature (ctx + error) for the validated
// field family and always returns nil; value validation happens at the string
// boundary in setFlagField. The parameter is named `_` because the unparam
// linter (enabled in .golangci.yml) rejects an unused named parameter.
func (f *TaskFrontmatter) SetFlag(_ context.Context, v bool) error {
	f.Set("flag", v)
	return nil
}

// ClearFlag removes the flag key entirely, so the task reads back as un-flagged
// and the key is never emitted on the next write. The two provenance keys are
// removed with it: a cleared flag has no writer to attribute, and leaving
// flag_set_by behind would make the next reader attribute a stale actor to a
// flag that is no longer set.
func (f *TaskFrontmatter) ClearFlag() {
	f.Delete("flag")
	f.Delete("flag_set_by")
	f.Delete("flag_set_at")
}

// SetRunning stores the running flag as a real YAML bool. A bool has no invalid
// state, so this setter mirrors SetFlag: it always returns nil and validation
// happens at the string boundary in setRunningField. The parameter is named `_`
// because the unparam linter rejects an unused named parameter.
func (f *TaskFrontmatter) SetRunning(_ context.Context, v bool) error {
	f.Set("running", v)
	return nil
}

// ClearRunning removes the running key entirely, so the task reads back as not
// running and the key is never emitted on the next write. There is no provenance
// to remove: unlike the flag, running carries no writer or ordering stamp — the
// tick reads the boolean, never a timestamp.
func (f *TaskFrontmatter) ClearRunning() { f.Delete("running") }

// SetPhase stores the phase pointer in the map. Deletes the key if p is nil.
func (f *TaskFrontmatter) SetPhase(p *TaskPhase) {
	if p == nil {
		f.Delete("phase")
		return
	}
	f.Set("phase", string(*p))
}

// SetDeferDate stores the defer_date in the map. Deletes the key if d is nil.
func (f *TaskFrontmatter) SetDeferDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("defer_date")
		return
	}
	f.Set("defer_date", *d)
}

// SetPlannedDate stores the planned_date in the map. Deletes the key if d is nil.
func (f *TaskFrontmatter) SetPlannedDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("planned_date")
		return
	}
	f.Set("planned_date", *d)
}

// SetDueDate stores the due_date in the map. Deletes the key if d is nil.
func (f *TaskFrontmatter) SetDueDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("due_date")
		return
	}
	f.Set("due_date", *d)
}

// GetField returns the string representation of any frontmatter field by key.
// Known fields return formatted values. Unknown fields return the raw string.
// Returns "" if the key is absent.
func (f TaskFrontmatter) GetField(key string) string {
	switch key {
	case "status":
		return string(f.Status())
	case "page_type":
		return f.PageType()
	case "goals":
		return strings.Join(f.Goals(), ",")
	case "priority":
		p := f.Priority()
		if p == 0 {
			return ""
		}
		return strconv.Itoa(int(p))
	case "flag", "running":
		return f.boolFieldString(key)
	case "assignee":
		return f.Assignee()
	case "defer_date":
		return dateFieldString(f.DeferDate())
	case "tags":
		return strings.Join(f.Tags(), ",")
	case "phase":
		ph := f.Phase()
		if ph == nil {
			return ""
		}
		return string(*ph)
	case "claude_session_id":
		return f.ClaudeSessionID()
	case "recurring":
		return f.Recurring()
	case "last_completed":
		return f.LastCompleted()
	case "last_completed_date":
		return dateFieldString(f.LastCompletedDate())
	case "completed_date":
		return dateFieldString(f.CompletedDate())
	case "created_date":
		return dateFieldString(f.CreatedDate())
	case "planned_date":
		return dateFieldString(f.PlannedDate())
	case "due_date":
		return dateFieldString(f.DueDate())
	case "task_identifier":
		return f.TaskIdentifier()
	default:
		return f.GetString(key)
	}
}

// setStringSliceField parses a comma-separated string and calls setter, or clears on empty.
func setStringSliceField(setter func([]string), value string) {
	if value == "" {
		setter(nil)
	} else {
		setter(strings.Split(value, ","))
	}
}

// setDateField parses a date string and calls setter, or clears on empty.
func setDateField(ctx context.Context, setter func(*libtime.DateOrDateTime), value string) error {
	if value == "" {
		setter(nil)
		return nil
	}
	t, err := parseFrontmatterTime(ctx, value)
	if err != nil {
		return errors.Wrap(ctx, err, "invalid date format")
	}
	d := libtime.DateOrDateTime(*t)
	setter(&d)
	return nil
}

// setPriorityField parses an integer string and stores the priority, or deletes on empty.
func (f *TaskFrontmatter) setPriorityField(ctx context.Context, value string) error {
	if value == "" {
		f.Delete("priority")
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return errors.Wrap(ctx, err, "priority must be an integer")
	}
	return f.SetPriority(ctx, Priority(n))
}

// setFlagField parses a boolean string and stores the flag, or deletes on empty.
// Accepted values match GetBool's coercion: "true"/"yes" and "false"/"no",
// case-insensitive with surrounding whitespace trimmed. The canonical form
// stored is a real YAML bool (true or false).
func (f *TaskFrontmatter) setFlagField(ctx context.Context, value string) error {
	if value == "" {
		f.ClearFlag()
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes":
		return f.SetFlag(ctx, true)
	case "false", "no":
		return f.SetFlag(ctx, false)
	default:
		return errors.Wrapf(
			ctx,
			validation.Error,
			"invalid flag value '%s' (accepted values: true/yes/false/no)",
			value,
		)
	}
}

// setRunningField parses a boolean string and stores the running flag, or clears
// on empty. Accepted values match GetBool's coercion: "true"/"yes" and
// "false"/"no", case-insensitive with surrounding whitespace trimmed. The
// canonical form stored is a real YAML bool (true or false).
func (f *TaskFrontmatter) setRunningField(ctx context.Context, value string) error {
	if value == "" {
		f.ClearRunning()
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes":
		return f.SetRunning(ctx, true)
	case "false", "no":
		return f.SetRunning(ctx, false)
	default:
		return errors.Wrapf(
			ctx,
			validation.Error,
			"invalid running value '%s' (accepted values: true/yes/false/no)",
			value,
		)
	}
}

// setPhaseField normalises the value (accepting aliases) and stores the phase, or clears on empty.
func (f *TaskFrontmatter) setPhaseField(ctx context.Context, value string) error {
	if value == "" {
		f.SetPhase(nil)
		return nil
	}
	canonical, ok := NormalizeTaskPhase(value)
	if !ok {
		return errors.Wrapf(ctx, validation.Error, "unknown task phase '%s'", value)
	}
	f.SetPhase(&canonical)
	return nil
}

// SetField sets a frontmatter field by key from a string value.
// Known fields apply type coercion and validation; unknown fields are stored as-is.
func (f *TaskFrontmatter) SetField(ctx context.Context, key, value string) error {
	switch key {
	case "status":
		canonical, ok := NormalizeTaskStatus(value)
		if !ok {
			return errors.Wrapf(ctx, validation.Error, "unknown task status '%s'", value)
		}
		return f.SetStatus(ctx, canonical)
	case "page_type":
		f.SetPageType(value)
	case "goals":
		setStringSliceField(f.SetGoals, value)
	case "priority":
		return f.setPriorityField(ctx, value)
	case "flag":
		return f.setFlagField(ctx, value)
	case "running":
		return f.setRunningField(ctx, value)
	case "assignee":
		f.SetAssignee(value)
	case "defer_date":
		return setDateField(ctx, f.SetDeferDate, value)
	case "tags":
		setStringSliceField(f.SetTags, value)
	case "phase":
		return f.setPhaseField(ctx, value)
	case "claude_session_id":
		f.SetClaudeSessionID(value)
	case "recurring":
		f.SetRecurring(value)
	case "last_completed":
		f.SetLastCompleted(ctx, value)
	case "last_completed_date":
		return setDateField(ctx, f.SetLastCompletedDate, value)
	case "completed_date":
		return setDateField(ctx, f.SetCompletedDate, value)
	case "created_date":
		return setDateField(ctx, f.SetCreatedDate, value)
	case "planned_date":
		return setDateField(ctx, f.SetPlannedDate, value)
	case "due_date":
		return setDateField(ctx, f.SetDueDate, value)
	case "task_identifier":
		f.SetTaskIdentifier(value)
	default:
		// Unknown field — store as string without validation
		f.Set(key, value)
	}
	return nil
}

// ClearField removes a frontmatter field by key.
// Works for both known and unknown fields.
//
// Clearing "flag" also removes flag_set_by and flag_set_at, so a cleared flag
// never leaves its provenance behind: the three keys describe one act, and a
// reader that sees flag_set_by without a flag would attribute a writer to a
// flag that is no longer set.
func (f *TaskFrontmatter) ClearField(key string) {
	f.Delete(key)
	if key == "flag" {
		f.Delete("flag_set_by")
		f.Delete("flag_set_at")
	}
}

// boolFieldString renders a boolean frontmatter key as "true"/"false", or "" when
// the key is absent. Shared by the flag and running cases so GetField stays
// within the function-length budget.
func (f TaskFrontmatter) boolFieldString(key string) string {
	if f.Get(key) == nil {
		return ""
	}
	return strconv.FormatBool(f.GetBool(key))
}

// dateFieldString returns d.String() when d is non-nil, empty string otherwise.
func dateFieldString(d *libtime.DateOrDateTime) string {
	if d == nil {
		return ""
	}
	return d.String()
}

// stringSliceToAny converts []string to []any for map storage.
func stringSliceToAny(ss []string) []any {
	if ss == nil {
		return nil
	}
	result := make([]any, len(ss))
	for i, s := range ss {
		result[i] = s
	}
	return result
}

// formatTimeAsDate serializes a time.Time to YYYY-MM-DD for midnight-UTC values,
// RFC3339 preserving timezone otherwise.
//
// Kept (//keep) per spec 018 Non-goals: "Do NOT remove or modify
// formatTimeAsDate(time.Time) string." Retained as a stable, type-agnostic
// formatter for any future caller that needs to format a raw time.Time without
// going through the libtime.DateOrDateTime wrapper. No current callers; this
// is deliberate API surface preservation, not dead code.
//
//nolint:unused
func formatTimeAsDate(t time.Time) string {
	tUTC := t.UTC()
	if tUTC.Hour() == 0 && tUTC.Minute() == 0 && tUTC.Second() == 0 && tUTC.Nanosecond() == 0 {
		return tUTC.Format(time.DateOnly)
	}
	return t.Format(time.RFC3339)
}
