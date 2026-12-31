// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain

import (
	"context"
	"strconv"
	"strings"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/validation"
)

// TopicFrontmatter holds the YAML frontmatter for a Topic.
// It uses FrontmatterMap as its backing store so unknown fields survive round-trips.
type TopicFrontmatter struct {
	FrontmatterMap
}

// NewTopicFrontmatter constructs a TopicFrontmatter from a raw map.
func NewTopicFrontmatter(data map[string]any) TopicFrontmatter {
	return TopicFrontmatter{FrontmatterMap: NewFrontmatterMap(data)}
}

// Tags reads "tags" key via GetStringSlice.
func (f TopicFrontmatter) Tags() []string { return f.GetStringSlice("tags") }

// Themes reads "themes" key via GetStringSlice.
func (f TopicFrontmatter) Themes() []string { return f.GetStringSlice("themes") }

// Running reads the "running" key via GetBool coercion. True means "a session
// should be alive on this page": Start sets it, Stop clears it, and the tick
// reopens a row carrying it that has no live session.
func (f TopicFrontmatter) Running() bool { return f.GetBool("running") }

// SetRunning stores the running flag as a real YAML bool.
func (f *TopicFrontmatter) SetRunning(_ context.Context, v bool) error {
	f.Set("running", v)
	return nil
}

// ClearRunning removes the running key entirely. There is no provenance to
// remove: running carries no writer or ordering stamp.
func (f *TopicFrontmatter) ClearRunning() { f.Delete("running") }

// SetTags stores tags in the map. Deletes key if v is nil or empty.
func (f *TopicFrontmatter) SetTags(v []string) {
	if len(v) == 0 {
		f.Delete("tags")
		return
	}
	f.Set("tags", stringSliceToAny(v))
}

// SetThemes stores themes in the map. Deletes the key if v is nil or empty.
func (f *TopicFrontmatter) SetThemes(v []string) {
	if len(v) == 0 {
		f.Delete("themes")
		return
	}
	f.Set("themes", stringSliceToAny(v))
}

// DeferDate reads "defer_date" key as *libtime.DateOrDateTime.
func (f TopicFrontmatter) DeferDate() *libtime.DateOrDateTime {
	t := f.GetTime("defer_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// SetDeferDate stores the defer_date in the map. Deletes key if d is nil.
func (f *TopicFrontmatter) SetDeferDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("defer_date")
		return
	}
	f.Set("defer_date", *d)
}

// SetCompleted stores the completed date in the map. Deletes key if d is nil.
func (f *TopicFrontmatter) SetCompleted(d *libtime.Date) {
	if d == nil {
		f.Delete("completed")
		return
	}
	f.Set("completed", d.String())
}

// MetricsSessions reads the "metrics_sessions" field as a slice of MetricsSession,
// with the same shape and normalisation as TaskFrontmatter.MetricsSessions.
// Returns nil when the key is absent, the value is not a list, or every element is malformed.
func (f TopicFrontmatter) MetricsSessions() []MetricsSession {
	return metricsSessionsOf(f.FrontmatterMap)
}

// AppendMetricsSession appends one entry to "metrics_sessions", preserving every
// prior well-formed entry. An empty SessionID is ignored.
func (f *TopicFrontmatter) AppendMetricsSession(entry MetricsSession) {
	appendMetricsSessionTo(&f.FrontmatterMap, entry)
}

// Phase reads "phase" key as string, returns *TopicPhase.
// Returns nil when the key is absent. The raw value is returned as-is
// (no validation, no default substitution) so legacy/hand-typed values survive display.
func (f TopicFrontmatter) Phase() *TopicPhase {
	raw := f.GetString("phase")
	if raw == "" {
		return nil
	}
	p := TopicPhase(raw)
	return &p
}

// SetPhase stores the phase pointer in the map. Deletes the key if p is nil.
func (f *TopicFrontmatter) SetPhase(p *TopicPhase) {
	if p == nil {
		f.Delete("phase")
		return
	}
	f.Set("phase", string(*p))
}

// setPhaseField validates the value against the topic phase enum and stores it,
// or clears the key on empty. Topic phases have no aliases — a non-canonical value is
// rejected. The rejection is the validator's own error, so the canonical set and the
// refusal's wording are defined in exactly one place and are not restated here.
func (f *TopicFrontmatter) setPhaseField(ctx context.Context, value string) error {
	if value == "" {
		f.SetPhase(nil)
		return nil
	}
	phase := TopicPhase(value)
	if err := phase.Validate(ctx); err != nil {
		return errors.Wrap(ctx, err, "invalid topic phase")
	}
	f.SetPhase(&phase)
	return nil
}

func (f *TopicFrontmatter) setDeferDateFromString(ctx context.Context, value string) error {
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

// GetField returns the string representation of any frontmatter field by key.
func (f TopicFrontmatter) GetField(key string) string {
	switch key {
	case "phase":
		// Raw on-disk read: no validation, no default, no normalisation.
		// A topic page with no `phase` line has no key in the map, so Phase()
		// returns nil, this returns "", and the key stays absent from Keys().
		ph := f.Phase()
		if ph == nil {
			return ""
		}
		return string(*ph)
	case "tags":
		return strings.Join(f.Tags(), ",")
	case "running":
		if f.Get("running") == nil {
			return ""
		}
		return strconv.FormatBool(f.GetBool("running"))
	case "defer_date":
		return dateFieldString(f.DeferDate())
	default:
		return f.GetString(key)
	}
}

// SetField sets a frontmatter field by key from a string value.
func (f *TopicFrontmatter) SetField(ctx context.Context, key, value string) error {
	switch key {
	case "phase":
		return f.setPhaseField(ctx, value)
	case "defer_date":
		return f.setDeferDateFromString(ctx, value)
	case "flag":
		return f.setFlagField(ctx, value)
	case "running":
		return f.setRunningField(ctx, value)
	case "tags":
		setStringSliceField(f.SetTags, value)
	case "status":
		f.Set("status", value)
		// A terminal topic cannot be running: the tick reopens any row carrying
		// `running` that has no live session, so a completed or aborted topic left
		// with `running: true` would be reopened forever. Topics have no typed
		// SetStatus, so the clear lives here, on the one path `topic complete` and
		// `topic set status` both reach.
		if value == TopicStatusCompleted || value == "aborted" {
			f.ClearRunning()
		}
	default:
		f.Set(key, value)
	}
	return nil
}

// setFlagField parses a boolean string and stores the flag as a real YAML bool,
// or clears the flag and its provenance on empty. Accepted values match the goal
// path: "true"/"yes" and "false"/"no", case-insensitive, whitespace trimmed.
func (f *TopicFrontmatter) setFlagField(ctx context.Context, value string) error {
	if value == "" {
		f.ClearField("flag")
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes":
		f.Set("flag", true)
	case "false", "no":
		f.Set("flag", false)
	default:
		return errors.Wrapf(
			ctx,
			validation.Error,
			"invalid flag value '%s' (accepted values: true/yes/false/no)",
			value,
		)
	}
	return nil
}

// setRunningField parses a boolean string and stores the running flag, or clears
// on empty. Accepted values match setFlagField: "true"/"yes" and "false"/"no",
// case-insensitive with surrounding whitespace trimmed.
func (f *TopicFrontmatter) setRunningField(ctx context.Context, value string) error {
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

// ClearField removes a frontmatter field by key. Clearing "flag" also removes
// flag_set_by and flag_set_at, so a cleared flag leaves no stale writer behind.
func (f *TopicFrontmatter) ClearField(key string) {
	f.Delete(key)
	if key == "flag" {
		f.Delete("flag_set_by")
		f.Delete("flag_set_at")
	}
}
