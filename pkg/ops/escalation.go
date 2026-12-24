// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
)

// Escalation describes one assignee-clear transition to announce.
type Escalation struct {
	// TaskIdentifier is the task's task_identifier frontmatter value.
	TaskIdentifier string
	// TaskName is the task's filename without the .md extension.
	TaskName string
	// PreviousAssignee is the assignee value the task held before the clear.
	PreviousAssignee string
	// Status is the task's status after the clear, as the normalizing Status()
	// accessor reads it. Empty when the frontmatter carries no recognizable
	// status — the peer renders the same empty string in that case.
	Status string
	// Phase is the task's phase after the clear, or the empty string when the
	// frontmatter carries no phase. The peer renders an absent phase the same
	// way, so this is deliberately not defaulted to anything.
	Phase string
	// VaultName is the vault's configured name — the lowercased slug the peer's
	// VAULT_NAME carries — and is what the Obsidian link opens.
	VaultName string
	// TasksDir is the vault's configured tasks directory, joined with the task
	// name to form the vault-relative path the link points at.
	TasksDir string
}

//counterfeiter:generate -o ../../mocks/escalation-publisher.go --fake-name EscalationPublisher . EscalationPublisher

// EscalationPublisher announces an assignee-clear transition. It returns no
// error on purpose: the notification is a side effect, and a failed publish
// must never fail the write that triggered it.
type EscalationPublisher interface {
	PublishEscalation(ctx context.Context, escalation Escalation)
}
