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
)

// ObjectiveFrontmatter holds the YAML frontmatter for an Objective.
// It uses FrontmatterMap as its backing store so unknown fields survive round-trips.
type ObjectiveFrontmatter struct {
	FrontmatterMap
}

// NewObjectiveFrontmatter constructs an ObjectiveFrontmatter from a raw map.
func NewObjectiveFrontmatter(data map[string]any) ObjectiveFrontmatter {
	return ObjectiveFrontmatter{FrontmatterMap: NewFrontmatterMap(data)}
}

// Status reads "status" key.
func (f ObjectiveFrontmatter) Status() ObjectiveStatus {
	return ObjectiveStatus(f.GetString("status"))
}

// PageType reads "page_type" key.
func (f ObjectiveFrontmatter) PageType() string { return f.GetString("page_type") }

// Priority reads "priority" key as int.
func (f ObjectiveFrontmatter) Priority() Priority {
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
func (f ObjectiveFrontmatter) Assignee() string { return f.GetString("assignee") }

// StartDate reads "start_date" as *libtime.DateOrDateTime.
// Handles both time.Time (YAML-parsed) and string (hand-authored) forms.
// Returns nil on missing or unparseable value.
func (f ObjectiveFrontmatter) StartDate() *libtime.DateOrDateTime {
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
func (f ObjectiveFrontmatter) TargetDate() *libtime.DateOrDateTime {
	t := f.GetTime("target_date")
	if t == nil {
		return nil
	}
	d := libtime.DateOrDateTime(*t)
	return &d
}

// Tags reads "tags" key via GetStringSlice.
func (f ObjectiveFrontmatter) Tags() []string { return f.GetStringSlice("tags") }

// Themes reads "themes" key via GetStringSlice.
func (f ObjectiveFrontmatter) Themes() []string { return f.GetStringSlice("themes") }

// Completed reads "completed" key as *libtime.Date.
func (f ObjectiveFrontmatter) Completed() *libtime.Date {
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

// SetStatus validates and stores the status in the map.
func (f *ObjectiveFrontmatter) SetStatus(ctx context.Context, s ObjectiveStatus) error {
	if err := s.Validate(ctx); err != nil {
		return err
	}
	f.Set("status", string(s))
	return nil
}

// SetPageType stores the page_type in the map.
func (f *ObjectiveFrontmatter) SetPageType(v string) { f.Set("page_type", v) }

// SetPriority validates the priority and stores it in the map.
func (f *ObjectiveFrontmatter) SetPriority(ctx context.Context, p Priority) error {
	if err := p.Validate(ctx); err != nil {
		return errors.Wrap(ctx, err, "invalid priority")
	}
	f.Set("priority", int(p))
	return nil
}

// SetAssignee stores the assignee in the map.
func (f *ObjectiveFrontmatter) SetAssignee(v string) { f.Set("assignee", v) }

// SetStartDate stores the start_date in the map. Deletes key if d is nil.
func (f *ObjectiveFrontmatter) SetStartDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("start_date")
		return
	}
	f.Set("start_date", *d)
}

// SetTargetDate stores the target_date in the map. Deletes key if d is nil.
func (f *ObjectiveFrontmatter) SetTargetDate(d *libtime.DateOrDateTime) {
	if d == nil {
		f.Delete("target_date")
		return
	}
	f.Set("target_date", *d)
}

// SetTags stores tags in the map. Deletes key if v is nil or empty.
func (f *ObjectiveFrontmatter) SetTags(v []string) {
	if len(v) == 0 {
		f.Delete("tags")
		return
	}
	f.Set("tags", stringSliceToAny(v))
}

// SetThemes stores themes in the map. Deletes the key if v is nil or empty.
func (f *ObjectiveFrontmatter) SetThemes(v []string) {
	if len(v) == 0 {
		f.Delete("themes")
		return
	}
	f.Set("themes", stringSliceToAny(v))
}

// SetCompleted stores the completed date in the map. Deletes key if d is nil.
func (f *ObjectiveFrontmatter) SetCompleted(d *libtime.Date) {
	if d == nil {
		f.Delete("completed")
		return
	}
	f.Set("completed", d.String())
}

// GetField returns the string representation of any frontmatter field by key.
func (f ObjectiveFrontmatter) GetField(key string) string {
	switch key {
	case "status":
		return string(f.Status())
	case "page_type":
		return f.PageType()
	case "priority":
		p := f.Priority()
		if p == 0 {
			return ""
		}
		return strconv.Itoa(int(p))
	case "assignee":
		return f.Assignee()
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
	default:
		return f.GetString(key)
	}
}

// SetField sets a frontmatter field by key from a string value.
func (f *ObjectiveFrontmatter) SetField(ctx context.Context, key, value string) error {
	switch key {
	case "status":
		return f.SetStatus(ctx, ObjectiveStatus(value))
	case "page_type":
		f.SetPageType(value)
	case "priority":
		if value == "" {
			f.Delete("priority")
			return nil
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return errors.Wrap(ctx, err, "priority must be an integer")
		}
		return f.SetPriority(ctx, Priority(n))
	case "assignee":
		f.SetAssignee(value)
	case "start_date":
		return setDateField(ctx, f.SetStartDate, value)
	case "target_date":
		return setDateField(ctx, f.SetTargetDate, value)
	case "tags":
		if value == "" {
			f.SetTags(nil)
		} else {
			f.SetTags(strings.Split(value, ","))
		}
	case "completed":
		if value == "" {
			f.SetCompleted(nil)
			return nil
		}
		t, err := parseFrontmatterTime(ctx, value)
		if err != nil {
			return errors.Wrap(ctx, err, "invalid date format (expected YYYY-MM-DD)")
		}
		f.SetCompleted(libtime.ToDate(*t).Ptr())
	default:
		f.Set(key, value)
	}
	return nil
}

// ClearField removes a frontmatter field by key.
func (f *ObjectiveFrontmatter) ClearField(key string) {
	f.Delete(key)
}
