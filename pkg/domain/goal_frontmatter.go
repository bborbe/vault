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

// GoalFrontmatter holds the YAML frontmatter for a Goal.
// It uses FrontmatterMap as its backing store so unknown fields survive round-trips.
type GoalFrontmatter struct {
	FrontmatterMap
}

// NewGoalFrontmatter constructs a GoalFrontmatter from a raw map.
func NewGoalFrontmatter(data map[string]any) GoalFrontmatter {
	return GoalFrontmatter{FrontmatterMap: NewFrontmatterMap(data)}
}

// Status reads "status" key.
func (f GoalFrontmatter) Status() GoalStatus {
	return GoalStatus(f.GetString("status"))
}

// PageType reads "page_type" key.
func (f GoalFrontmatter) PageType() string { return f.GetString("page_type") }

// Theme reads "theme" key.
func (f GoalFrontmatter) Theme() string { return f.GetString("theme") }

// Priority reads "priority" key as int.
func (f GoalFrontmatter) Priority() Priority {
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

// Assignee reads "assignee" key.
func (f GoalFrontmatter) Assignee() string { return f.GetString("assignee") }

// Running reads the "running" key via GetBool coercion. True means "a session
// should be alive on this page": Start sets it, Stop clears it, and the tick
// reopens a row carrying it that has no live session.
func (f GoalFrontmatter) Running() bool { return f.GetBool("running") }

// Launcher reads "launcher" key — the default launcher script this goal's tasks
// open with. Empty means "not set here"; a task's own launcher overrides it.
func (f GoalFrontmatter) Launcher() string { return f.GetString("launcher") }

// Phase reads "phase" key as string, returns *GoalPhase.
// Returns nil when the key is absent. The raw value is returned as-is
// (no validation, no default substitution) so legacy/hand-typed values survive display.
func (f GoalFrontmatter) Phase() *GoalPhase {
	raw := f.GetString("phase")
	if raw == "" {
		return nil
	}
	p := GoalPhase(raw)
	return &p
}

// ClaudeSessionID reads "claude_session_id" key as string.
func (f GoalFrontmatter) ClaudeSessionID() string { return f.GetString("claude_session_id") }

// StartDate reads "start_date" as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f GoalFrontmatter) StartDate() *libtime.DateOrDateTime {
	t := f.GetTime("start_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// TargetDate reads "target_date" as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f GoalFrontmatter) TargetDate() *libtime.DateOrDateTime {
	t := f.GetTime("target_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// Tags reads "tags" key via GetStringSlice.
func (f GoalFrontmatter) Tags() []string { return f.GetStringSlice("tags") }

// Topics reads "topics" key via GetStringSlice. It is the goal->topic parent
// relation the completion cascade walks; each entry may be a wikilink.
func (f GoalFrontmatter) Topics() []string { return f.GetStringSlice("topics") }

// Themes reads "themes" key via GetStringSlice.
func (f GoalFrontmatter) Themes() []string { return f.GetStringSlice("themes") }

// Objectives reads "objectives" key via GetStringSlice.
func (f GoalFrontmatter) Objectives() []string { return f.GetStringSlice("objectives") }

// BlockedBy reads the "blocked_by" key as a list of blocker names.
// Only a YAML list is accepted (plain names or [[wikilinks]]); a scalar value
// is malformed and reads as an empty list, so malformed data never blocks.
func (f GoalFrontmatter) BlockedBy() []string { return blockedByList(f.FrontmatterMap) }

// Completed reads "completed" key as *libtime.Date.
func (f GoalFrontmatter) Completed() *libtime.Date {
	v := f.Get("completed")
	if v == nil {
		return nil
	}
	if t, ok := v.(time.Time); ok {
		d := libtime.ToDate(t)
		return d.Ptr()
	}
	raw, ok := v.(string)
	if !ok || raw == "" {
		return nil
	}
	// Completed is a context-less value accessor: the parse is pure in-memory
	// and cannot block, so context.TODO() marks the absent caller context.
	t, err := parseFrontmatterTime(context.TODO(), raw)
	if err != nil {
		return nil
	}
	d := libtime.ToDate(*t)
	return d.Ptr()
}

// DeferDate reads "defer_date" key as *libtime.DateOrDateTime.
func (f GoalFrontmatter) DeferDate() *libtime.DateOrDateTime {
	t := f.GetTime("defer_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// SetStatus validates and stores the status in the map.
// The aborted transition is a close-out and is rejected unless the frontmatter
// already holds a non-empty aborted_reason AND a non-empty gate_successor;
// completed never consults the close-out fields (spec 039). The rejection is
// raised before any write, so the frontmatter is left unchanged.
func (f *GoalFrontmatter) SetStatus(ctx context.Context, s GoalStatus) error {
	if err := s.Validate(ctx); err != nil {
		return err
	}
	if s == GoalStatusAborted {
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
	// A terminal goal cannot be running: the tick reopens any row carrying
	// `running` that has no live session, so a completed or aborted goal left with
	// `running: true` would be reopened forever. Clearing here covers both
	// `goal complete` and the generic `goal set <name> status completed|aborted`
	// path. Moving back to a non-terminal status does not restore it.
	if s == GoalStatusCompleted || s == GoalStatusAborted {
		f.ClearRunning()
	}
	return nil
}

// SetPageType stores the page_type in the map.
func (f *GoalFrontmatter) SetPageType(v string) { f.Set("page_type", v) }

// SetTheme stores the theme in the map.
func (f *GoalFrontmatter) SetTheme(v string) { f.Set("theme", v) }

// SetPriority validates the priority and stores it in the map.
func (f *GoalFrontmatter) SetPriority(ctx context.Context, p Priority) error {
	if err := p.Validate(ctx); err != nil {
		return errors.Wrap(ctx, err, "invalid priority")
	}
	f.Set("priority", int(p))
	return nil
}

// SetAssignee stores the assignee in the map.
func (f *GoalFrontmatter) SetAssignee(v string) { f.Set("assignee", v) }

// SetPhase stores the phase pointer in the map. Deletes the key if p is nil.
func (f *GoalFrontmatter) SetPhase(p *GoalPhase) {
	if p == nil {
		f.Delete("phase")
		return
	}
	f.Set("phase", string(*p))
}

// SetClaudeSessionID stores the claude_session_id in the map.
func (f *GoalFrontmatter) SetClaudeSessionID(v string) { f.Set("claude_session_id", v) }

// ClearClaudeSessionID removes the claude_session_id key from the map.
func (f *GoalFrontmatter) ClearClaudeSessionID() { f.Delete("claude_session_id") }

// MetricsSessions reads the "metrics_sessions" field as a slice of MetricsSession,
// with the same shape and normalisation as TaskFrontmatter.MetricsSessions.
// Returns nil when the key is absent, the value is not a list, or every element is malformed.
func (f GoalFrontmatter) MetricsSessions() []MetricsSession {
	return metricsSessionsOf(f.FrontmatterMap)
}

// AppendMetricsSession appends one entry to "metrics_sessions", preserving every
// prior well-formed entry. An empty SessionID is ignored.
func (f *GoalFrontmatter) AppendMetricsSession(entry MetricsSession) {
	appendMetricsSessionTo(&f.FrontmatterMap, entry)
}

// SetStartDate stores the start_date in the map. Deletes key if d is nil.
func (f *GoalFrontmatter) SetStartDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("start_date")
		return
	}
	f.Set("start_date", *d)
}

// SetTargetDate stores the target_date in the map. Deletes key if d is nil.
func (f *GoalFrontmatter) SetTargetDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("target_date")
		return
	}
	f.Set("target_date", *d)
}

// SetTags stores tags in the map. Deletes key if v is nil or empty.
func (f *GoalFrontmatter) SetTags(v []string) {
	if len(v) == 0 {
		f.Delete("tags")
		return
	}
	f.Set("tags", stringSliceToAny(v))
}

// SetBlockedBy stores the blocked_by dependency list in the map. Deletes the key
// if v is nil or empty, mirroring SetGoals / SetTags, so a list emptied by
// `remove` leaves no key behind and the entity reads as unblocked.
func (f *GoalFrontmatter) SetBlockedBy(v []string) {
	if len(v) == 0 {
		f.Delete("blocked_by")
		return
	}
	f.Set("blocked_by", stringSliceToAny(v))
}

// SetTopics stores the goal->topic parent list in the map. Deletes the key if v
// is nil or empty, mirroring SetBlockedBy / SetTags, so a list emptied by
// `remove` leaves no key behind and the goal reads as topic-less.
func (f *GoalFrontmatter) SetTopics(v []string) {
	if len(v) == 0 {
		f.Delete("topics")
		return
	}
	f.Set("topics", stringSliceToAny(v))
}

// SetThemes stores themes in the map. Deletes the key if v is nil or empty.
func (f *GoalFrontmatter) SetThemes(v []string) {
	if len(v) == 0 {
		f.Delete("themes")
		return
	}
	f.Set("themes", stringSliceToAny(v))
}

// SetObjectives stores objectives in the map. Deletes the key if v is nil or empty.
func (f *GoalFrontmatter) SetObjectives(v []string) {
	if len(v) == 0 {
		f.Delete("objectives")
		return
	}
	f.Set("objectives", stringSliceToAny(v))
}

// SetCompleted stores the completed date in the map. Deletes key if d is nil.
func (f *GoalFrontmatter) SetCompleted(d *libtime.Date) {
	if d == nil {
		f.Delete("completed")
		return
	}
	f.Set("completed", d.String())
}

// SetDeferDate stores the defer_date in the map. Deletes key if d is nil.
func (f *GoalFrontmatter) SetDeferDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("defer_date")
		return
	}
	f.Set("defer_date", *d)
}

// GetField returns the string representation of any frontmatter field by key.
func (f GoalFrontmatter) GetField(key string) string {
	switch key {
	case "status":
		return string(f.Status())
	case "page_type":
		return f.PageType()
	case "theme":
		return f.Theme()
	case "priority":
		p := f.Priority()
		if p == 0 {
			return ""
		}
		return strconv.Itoa(int(p))
	case "assignee":
		return f.Assignee()
	case "running":
		if f.Get("running") == nil {
			return ""
		}
		return strconv.FormatBool(f.GetBool("running"))
	case "phase":
		ph := f.Phase()
		if ph == nil {
			return ""
		}
		return string(*ph)
	case "start_date":
		return dateFieldString(f.StartDate())
	case "target_date":
		return dateFieldString(f.TargetDate())
	case "tags":
		return strings.Join(f.Tags(), ",")
	case "completed":
		d := f.Completed()
		if d == nil {
			return ""
		}
		return d.String()
	case "defer_date":
		return dateFieldString(f.DeferDate())
	case "claude_session_id":
		return f.ClaudeSessionID()
	default:
		return f.GetString(key)
	}
}

// SetField sets a frontmatter field by key from a string value.
func (f *GoalFrontmatter) SetField(ctx context.Context, key, value string) error {
	switch key {
	case "status":
		return f.SetStatus(ctx, GoalStatus(value))
	case "page_type":
		f.SetPageType(value)
	case "theme":
		f.SetTheme(value)
	case "priority":
		return f.setPriorityFromString(ctx, value)
	case "assignee":
		f.SetAssignee(value)
	case "phase":
		return f.setPhaseField(ctx, value)
	case "start_date":
		return setDateField(ctx, f.SetStartDate, value)
	case "target_date":
		return setDateField(ctx, f.SetTargetDate, value)
	case "tags":
		f.setTagsFromString(value)
	case "completed":
		return f.setCompletedFromString(ctx, value)
	case "defer_date":
		return f.setDeferDateFromString(ctx, value)
	case "claude_session_id":
		f.SetClaudeSessionID(value)
	case "flag":
		return f.setFlagField(ctx, value)
	case "running":
		return f.setRunningField(ctx, value)
	default:
		f.Set(key, value)
	}
	return nil
}

func (f *GoalFrontmatter) setPriorityFromString(ctx context.Context, value string) error {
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

func (f *GoalFrontmatter) setTagsFromString(value string) {
	if value == "" {
		f.SetTags(nil)
	} else {
		f.SetTags(strings.Split(value, ","))
	}
}

func (f *GoalFrontmatter) setCompletedFromString(ctx context.Context, value string) error {
	if value == "" {
		f.SetCompleted(nil)
		return nil
	}
	t, err := parseFrontmatterTime(ctx, value)
	if err != nil {
		return errors.Wrap(ctx, err, "invalid date format (expected YYYY-MM-DD)")
	}
	f.SetCompleted(libtime.ToDate(*t).Ptr())
	return nil
}

// setPhaseField validates the value against the goal phase enum and stores it,
// or clears the key on empty. Goal phases have no aliases — a non-canonical value is rejected.
func (f *GoalFrontmatter) setPhaseField(ctx context.Context, value string) error {
	if value == "" {
		f.SetPhase(nil)
		return nil
	}
	phase := GoalPhase(value)
	if err := phase.Validate(ctx); err != nil {
		return err
	}
	f.SetPhase(&phase)
	return nil
}

func (f *GoalFrontmatter) setDeferDateFromString(ctx context.Context, value string) error {
	if value == "" {
		f.SetDeferDate(nil)
		return nil
	}
	t, err := parseFrontmatterTime(ctx, value)
	if err != nil {
		return errors.Wrap(ctx, err, "invalid date format")
	}
	d := libtime.DateOrDateTime(*t)
	f.SetDeferDate(&d)
	return nil
}

// setFlagField parses a boolean string and stores the flag, or clears on empty.
// Accepted values match GetBool's coercion: "true"/"yes" and "false"/"no",
// case-insensitive with surrounding whitespace trimmed. The canonical form
// stored is a real YAML bool (true or false).
func (f *GoalFrontmatter) setFlagField(ctx context.Context, value string) error {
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

// SetFlag stores the flag in the map as a real bool. A bool has no invalid
// state, so this setter mirrors TaskFrontmatter.SetFlag: it always returns nil
// and validation happens at the string boundary in setFlagField. The parameter
// is named `_` because the unparam linter rejects an unused named parameter.
func (f *GoalFrontmatter) SetFlag(_ context.Context, v bool) error {
	f.Set("flag", v)
	return nil
}

// SetRunning stores the running flag as a real YAML bool, mirroring SetFlag: it
// always returns nil and validation happens at the string boundary in
// setRunningField.
func (f *GoalFrontmatter) SetRunning(_ context.Context, v bool) error {
	f.Set("running", v)
	return nil
}

// ClearRunning removes the running key entirely. There is no provenance to
// remove: running carries no writer or ordering stamp.
func (f *GoalFrontmatter) ClearRunning() { f.Delete("running") }

// setRunningField parses a boolean string and stores the running flag, or clears
// on empty. Accepted values match setFlagField: "true"/"yes" and "false"/"no",
// case-insensitive with surrounding whitespace trimmed.
func (f *GoalFrontmatter) setRunningField(ctx context.Context, value string) error {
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

// ClearFlag removes the flag key entirely, so the goal reads back as un-flagged
// and the key is never emitted on the next write. The two provenance keys are
// removed with it: a cleared flag has no writer to attribute, and leaving
// flag_set_by behind would make the next reader attribute a stale actor to a
// flag that is no longer set.
func (f *GoalFrontmatter) ClearFlag() {
	f.Delete("flag")
	f.Delete("flag_set_by")
	f.Delete("flag_set_at")
}

// ClearField removes a frontmatter field by key.
func (f *GoalFrontmatter) ClearField(key string) {
	f.Delete(key)
	if key == "flag" {
		f.Delete("flag_set_by")
		f.Delete("flag_set_at")
	}
}
