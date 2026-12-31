// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"slices"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

//counterfeiter:generate -o ../../mocks/task-approve-operation.go --fake-name TaskApproveOperation . TaskApproveOperation
type TaskApproveOperation interface {
	// Execute approves the named task: it moves a task waiting in the approval
	// inbox to phase planning and records, in the same write, who
	// approved it, the instant of the transition, and the task's owner. Any task
	// that is not waiting in the inbox is refused with nothing written. The inbox
	// is phase todo, and also an absent phase on a non-terminal row: such a row has
	// never been approved and the board renders it in its Todo column, so approve
	// is the command that moves it. Any task
	// that already carries `approved_by` and/or `approved_at` is advanced to
	// planning with the record preserved and is not re-approved; no owner is
	// resolved or written on that path.
	//
	// The owner is resolved once, at approval time, by precedence: assignee when
	// non-empty, else the task's existing assignee, else currentUser. An empty
	// assignee means the --assignee flag was not given (a blank flag value is
	// never a request for an unowned task); an empty currentUser means no current
	// user could be resolved. When none of the three names an owner the approval
	// is refused and nothing is written, so an approval never enters planning
	// ownerless. An existing assignee that neither the flag nor currentUser
	// matches is preserved untouched and silently.
	//
	// This rule governs the approval act only. A row that already carries an
	// approval record is advanced to planning without resolving or writing an
	// owner, so such a row may reach planning unassigned — the approval that
	// would have fixed an owner already happened.
	//
	// Approval is unbounded: `task approve` never refuses on a count of approved
	// rows. What opens a task is governed by flag provenance, not by a count — the
	// `/supervisor:open --flagged` selector opens only rows whose `flag_set_by` is
	// `operator` or `legacy`, and that selector is the control the approval path
	// relies on. An agent cannot cause an open by approving a row, however many
	// rows are approved.
	Execute(
		ctx context.Context,
		vaultPath string,
		taskName string,
		vaultName string,
		approvedBy string,
		assignee string,
		currentUser string,
	) (MutationResult, error)
}

// NewTaskApproveOperation creates a new task approve operation.
func NewTaskApproveOperation(
	taskStorage storage.TaskStorage,
	currentDateTime libtime.CurrentDateTime,
) TaskApproveOperation {
	return &taskApproveOperation{
		taskStorage:     taskStorage,
		currentDateTime: currentDateTime,
	}
}

type taskApproveOperation struct {
	taskStorage     storage.TaskStorage
	currentDateTime libtime.CurrentDateTime
}

// Execute approves a task waiting in the approval inbox.
func (o *taskApproveOperation) Execute(
	ctx context.Context,
	vaultPath string,
	taskName string,
	vaultName string,
	approvedBy string,
	assignee string,
	currentUser string,
) (MutationResult, error) {
	// Refuse an empty approver before reading the task: a present-but-blank
	// approved_by is worse than no record at all, and nothing is written here.
	if approvedBy == "" {
		err := errors.Errorf(
			ctx,
			"approved_by must not be empty: refusing to record a blank approver on task %q",
			taskName,
		)
		return MutationResult{Success: false, Error: err.Error()}, err
	}

	task, err := o.taskStorage.FindTaskByName(ctx, vaultPath, taskName)
	if err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(ctx, err, "find task")
	}

	// Read and validate the clock before any guard: a zero instant would be
	// recorded as a placeholder rather than a measurement, so it is refused.
	now := o.currentDateTime.Now()
	if now.Time().IsZero() {
		err := errors.Errorf(
			ctx,
			"approved_at is not a valid instant: refusing to record a zero timestamp on task %q",
			taskName,
		)
		return MutationResult{Success: false, Error: err.Error()}, err
	}

	// The inbox guard: only a task at phase todo is waiting for approval. The
	// message names both the current phase and the expected one so the operator
	// can see what was found and what was required.
	if phase := task.Phase(); !isInboxPhase(phase, task.Status()) {
		current := "(none)"
		if phase != nil {
			current = string(*phase)
		}
		err := errors.Errorf(
			ctx,
			"refusing to approve %q: task is at phase %q, not %q; only a task in the approval inbox (phase %q) can be approved",
			taskName,
			current,
			string(domain.TaskPhaseTodo),
			string(domain.TaskPhaseTodo),
		)
		return MutationResult{Success: false, Error: err.Error()}, err
	}

	// A todo row that already carries an approval record has already been
	// approved; only the phase half of the transition is missing. Advance it and
	// preserve the record exactly as it is: no approval is written, no missing
	// key is invented, and no owner is resolved or required, because the owner
	// rule governs the approval act, which already happened. The act of
	// re-approval is still recorded — its instant goes into reapproved_at —
	// while the approval record itself is left untouched.
	if hasApprovalRecord(task) {
		return o.advanceApprovedTask(ctx, vaultPath, task, taskName, now, vaultName)
	}

	// An approval run from inside a Claude Code session must carry a premise
	// record and a duplicate-search record in the page's # Check section.
	// Callers outside a Claude session (vault-ui, vault-api, a terminal, the
	// operator flag path) are not gated.
	if callerIsClaudeSession() {
		if err := o.checkApprovalCheckSection(ctx, vaultPath, taskName, task, now.Time()); err != nil {
			return MutationResult{Success: false, Error: err.Error()}, err
		}
	}

	// Resolve the owner after every guard and before any mutation. Refusing here
	// — and only here — keeps the four earlier refusals' messages intact while
	// making approval the one moment an owner is fixed.
	owner, err := resolveOwner(ctx, taskName, task, assignee, currentUser)
	if err != nil {
		return MutationResult{Success: false, Error: err.Error()}, err
	}

	// All three keys are composed onto the existing map, then handed to storage
	// in exactly one write — so a row can never end up planned without an
	// approval record beside it. Every other key, known or unknown, survives
	// because the map itself is preserved.
	task.SetPhase(domain.TaskPhasePlanning.Ptr())
	task.Set("approved_by", approvedBy)
	task.Set("approved_at", now.Time())
	// Only write the owner when it differs: a task already carrying the owner
	// the flag or the config would produce is not dirtied by an assignee write.
	if owner != task.Assignee() {
		task.SetAssignee(owner)
	}

	return o.write(ctx, vaultPath, task, vaultName)
}

// write persists the task and returns the success result, so the approval
// write and the already-approved repair share exactly one write path.
func (o *taskApproveOperation) write(
	ctx context.Context,
	vaultPath string,
	task *domain.Task,
	vaultName string,
) (MutationResult, error) {
	if err := o.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(ctx, err, "write task")
	}
	return MutationResult{Success: true, Name: task.Name, Vault: vaultName}, nil
}

// isInboxPhase reports whether the task is waiting in the approval inbox.
//
// An absent phase is the inbox for every non-terminal status: the board renders
// such a row in its Todo column and it has never been approved, so approving it
// is the only command that can move it — refusing it as "(none)" leaves the row
// stuck in Todo with no way out.
//
// A terminal row with no phase is not the inbox: approving it would pair a
// completed or aborted status with a planning phase — the pair
// checkPhaseRegression refuses for completed and detectStatusPhaseMismatch
// reports for aborted — so it is refused here rather than advanced.
//
// A terminal row at an explicit phase todo keeps its previous behaviour and is
// refused further down, by advanceApprovedTask, with its own message; narrowing
// that case belongs to a change that also rewords that refusal.
func isInboxPhase(phase *domain.TaskPhase, status domain.TaskStatus) bool {
	if phase == nil {
		return status != domain.TaskStatusCompleted && status != domain.TaskStatusAborted
	}
	return *phase == domain.TaskPhaseTodo
}

// hasApprovalRecord reports whether the task already carries an approved_by
// or an approved_at key. Presence, not value, is the test: a key carrying an
// empty value still means an approval was recorded, and the repair advances
// the phase without rewriting or completing that record.
//
// Presence is read from the key set, never from Get. Get is a raw map lookup
// that returns nil for a key present with a null value — `approved_by:` with
// nothing after the colon — which the lint rule's line-anchored matcher counts
// as a record. Testing Get would let approve and lint disagree on exactly that
// shape: lint would advance the row while approve treated it as unrecorded,
// resolved an owner, and either wrote a fabricated approval or refused for want
// of one, which is the deadlock this repair exists to close.
func hasApprovalRecord(task *domain.Task) bool {
	keys := task.Keys()
	return slices.Contains(keys, "approved_by") || slices.Contains(keys, "approved_at")
}

// advanceApprovedTask completes the phase half of a transition for a todo row
// that already carries an approval record. It preserves the record exactly as
// it is, invents no missing key, and resolves no owner.
func (o *taskApproveOperation) advanceApprovedTask(
	ctx context.Context,
	vaultPath string,
	task *domain.Task,
	taskName string,
	now libtime.DateTime,
	vaultName string,
) (MutationResult, error) {
	// A terminal row is refused rather than advanced: moving it to planning
	// would produce the status/phase pair checkPhaseRegression refuses and
	// detectStatusPhaseMismatch reports — the same pair the lint rule marks
	// non-fixable. Refusing keeps approve and lint in agreement about a
	// finished row instead of having each repair what the other refuses.
	if status := task.Status(); status == domain.TaskStatusCompleted ||
		status == domain.TaskStatusAborted {
		terminalErr := errors.Errorf(
			ctx,
			"refusing to advance %q: it carries an approval record at phase %q but its status is %q; advancing the phase would produce the status/phase pair checkPhaseRegression refuses. A finished row is not re-opened by an approval — decide deliberately whether it is mis-phased",
			taskName,
			string(domain.TaskPhaseTodo),
			status,
		)
		return MutationResult{Success: false, Error: terminalErr.Error()}, terminalErr
	}
	task.SetPhase(domain.TaskPhasePlanning.Ptr())
	// The re-approval is an event with a time of its own: record it in a
	// separate key, beside the preserved approval record, in the same single
	// write. A first approval never writes this key, so a row that carries it
	// was re-approved and the value is when.
	task.Set("reapproved_at", now.Time())
	return o.write(ctx, vaultPath, task, vaultName)
}

// resolveOwner fixes the task's owner by the precedence the approval contract
// states: the --assignee flag, else the task's own assignee (preserved as it
// is), else the configured current user. It returns a refusal error when none
// of the three names an owner, so the caller writes nothing.
func resolveOwner(
	ctx context.Context,
	taskName string,
	task *domain.Task,
	assignee string,
	currentUser string,
) (string, error) {
	owner := assignee
	if owner == "" {
		owner = task.Assignee()
	}
	if owner == "" {
		owner = currentUser
	}
	if owner == "" {
		return "", errors.Errorf(
			ctx,
			"assignee must not be empty: task %q has no assignee, no --assignee was given, and no current_user is configured; refusing to approve an unowned task",
			taskName,
		)
	}
	return owner, nil
}
