// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"strings"

	"github.com/bborbe/errors"
)

// allowedListFieldsByEntity maps each page type and list mode to the ordered
// list fields that type accepts. The order is part of the allowed-field error
// message, so keep it stable.
var allowedListFieldsByEntity = map[string]map[string][]string{
	"task": {
		"add":    {"goals", "tags", "blocked_by", "themes", "objectives"},
		"remove": {"goals", "tags", "blocked_by", "themes", "objectives", "topics"},
	},
	"goal": {
		"add":    {"tags", "blocked_by", "topics", "themes", "objectives"},
		"remove": {"tags", "blocked_by", "topics", "themes", "objectives"},
	},
	"topic": {
		"add":    {"tags", "themes"},
		"remove": {"tags", "themes"},
	},
	"objective": {
		"add":    {"tags", "themes"},
		"remove": {"tags", "themes"},
	},
	"theme": {
		"add":    {"tags"},
		"remove": {"tags"},
	},
	"vision": {
		"add":    {"tags"},
		"remove": {"tags"},
	},
}

// allowedListFieldsFor returns the allowed list fields for the entity and mode.
func allowedListFieldsFor(entityNoun, mode string) []string {
	return allowedListFieldsByEntity[entityNoun][mode]
}

// listFieldAllowed reports whether key is an allowed list field for the entity
// and mode.
func listFieldAllowed(entityNoun, mode, key string) bool {
	for _, field := range allowedListFieldsFor(entityNoun, mode) {
		if field == key {
			return true
		}
	}
	return false
}

// unknownListFieldError names the fields allowed for the entity and mode.
func unknownListFieldError(ctx context.Context, entityNoun, mode, key string) error {
	return errors.Errorf(
		ctx,
		"unknown field: %q (allowed list fields for %s %s: %s)",
		key,
		entityNoun,
		mode,
		strings.Join(allowedListFieldsFor(entityNoun, mode), ", "),
	)
}

// taskTopicsAddRefusal refuses adding a topic to a task: topics contain goals,
// not tasks, so the link belongs on the goal instead.
func taskTopicsAddRefusal(ctx context.Context, taskName, key string) error {
	if key != "topics" {
		return nil
	}
	return errors.Errorf(
		ctx,
		"cannot add topics on task %q: a topic contains goals, not tasks; link the goal to the topic instead with `vault-cli goal add <goal> topics \"[[<Topic>]]\"`",
		taskName,
	)
}

// taskTopicsSetRefusal refuses setting a non-empty topic on a task. The empty
// value is the documented clear and passes through to SetField.
func taskTopicsSetRefusal(ctx context.Context, taskName, key, value string) error {
	if key != "topics" || value == "" {
		return nil
	}
	return errors.Errorf(
		ctx,
		"cannot set topics on task %q: a topic contains goals, not tasks; link the goal to the topic instead with `vault-cli goal add <goal> topics \"[[<Topic>]]\"`",
		taskName,
	)
}
