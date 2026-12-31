// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
)

// populatedListSetFields names the list fields whose `set` verb refuses a
// non-empty value while the field already holds entries. Replacing a populated
// list with a scalar would silently discard every existing entry, so the
// operator is pointed at `add` and `remove` instead.
var populatedListSetFields = map[string]bool{
	"themes":     true,
	"objectives": true,
	"topics":     true,
}

// populatedListSetRefusal returns an error when a `set` invocation targets a
// populated themes, objectives or topics list with a non-empty value.
//
// Three cases stay legal and return nil:
//   - the key is not one of themes, objectives or topics;
//   - value is empty — the documented clear (`set <field> ""`);
//   - the current list is empty — an absent or empty field can still be set.
//
// There is no --force, --coerce or --allow-scalar bypass and no config key or
// environment variable that downgrades this to a warning. Nothing is written on
// the refusal path: the check runs before any mutation, so the file on disk is
// byte-identical.
func populatedListSetRefusal(
	ctx context.Context,
	entityNoun, entityName, key, value string,
	current []string,
) error {
	if !populatedListSetFields[key] || value == "" || len(current) == 0 {
		return nil
	}
	return errors.Errorf(
		ctx,
		"cannot set %s on %s %q: the field already holds a list; use `vault-cli %s add %q %s \"[[<Entry>]]\"` or `vault-cli %s remove %q %s \"[[<Entry>]]\"`; to clear the field use `vault-cli %s set %q %s \"\"`",
		key,
		entityNoun,
		entityName,
		entityNoun,
		entityName,
		key,
		entityNoun,
		entityName,
		key,
		entityNoun,
		entityName,
		key,
	)
}

// taskSetListRefusals runs the task list-field set refusals in order:
// blocked_by's unconditional non-empty refusal, the non-empty topics refusal,
// and the populated-list refusal. All run before any mutation.
func taskSetListRefusals(
	ctx context.Context,
	task *domain.Task,
	taskName, key, value string,
) error {
	if err := blockedBySetRefusal(ctx, "task", taskName, key, value); err != nil {
		return err
	}
	if err := taskTopicsSetRefusal(ctx, taskName, key, value); err != nil {
		return err
	}
	return populatedListSetRefusal(
		ctx, "task", taskName, key, value, taskListFieldCurrent(task, key),
	)
}
