// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

//counterfeiter:generate -o ../../mocks/complete-operation.go --fake-name CompleteOperation . CompleteOperation
type CompleteOperation interface {
	// Execute marks a task as complete. When force is true the incomplete-subtask
	// guard is bypassed, mirroring the --force flag on goal complete.
	// reason and gateSuccessor are the one-step close-out fields (aborted_reason /
	// gate_successor) and are persisted with the status in a single write when
	// non-empty; they are ignored for recurring tasks, whose status never changes.
	Execute(
		ctx context.Context,
		vaultPath string,
		taskName string,
		vaultName string,
		force bool,
		reason string,
		gateSuccessor string,
	) (MutationResult, error)
}

// NewCompleteOperation creates a new complete operation.
//
// No GoalStorage: completion no longer writes the goal's `# Tasks` list. The
// dependency is absent rather than ignored so that nothing can quietly start
// writing it again — see the comment in Execute for why.
//
// The parent-goal close runs through goalCompleteOperation, so the closure rule
// and the goal close sequence exist once and the task close never writes a goal
// itself.
func NewCompleteOperation(
	taskStorage storage.TaskStorage,
	dailyNoteStorage storage.DailyNoteStorage,
	currentDateTime libtime.CurrentDateTime,
	interactionCounter InteractionCounter,
	goalCompleteOperation GoalCompleteOperation,
	openPullRequestLister OpenPullRequestLister,
) CompleteOperation {
	return &completeOperation{
		taskStorage:           taskStorage,
		dailyNoteStorage:      dailyNoteStorage,
		currentDateTime:       currentDateTime,
		interactionCounter:    interactionCounter,
		goalCompleteOperation: goalCompleteOperation,
		openPullRequestLister: openPullRequestLister,
	}
}

type completeOperation struct {
	taskStorage           storage.TaskStorage
	dailyNoteStorage      storage.DailyNoteStorage
	currentDateTime       libtime.CurrentDateTime
	interactionCounter    InteractionCounter
	goalCompleteOperation GoalCompleteOperation
	openPullRequestLister OpenPullRequestLister
}

// MutationResult represents the result of a mutation operation.
type MutationResult struct {
	Success   bool     `json:"success"`
	Name      string   `json:"name,omitempty"`
	Vault     string   `json:"vault,omitempty"`
	Error     string   `json:"error,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	SessionID string   `json:"session_id,omitempty"`
	Message   string   `json:"message,omitempty"`
	// Subtask blocking fields (used when a task cannot be completed due to incomplete subtasks)
	Reason     string `json:"reason,omitempty"`
	Pending    int    `json:"pending,omitempty"`
	InProgress int    `json:"inprogress,omitempty"`
	Completed  int    `json:"completed,omitempty"`
	Total      int    `json:"total,omitempty"`
	// OpenItems lists every closure item that blocks a goal or topic close, in
	// document order. Populated only on a closure-gate refusal.
	OpenItems []string `json:"open_items,omitempty"`
	// BlockingPullRequests lists the open pull requests that refuse a task
	// close, each as owner/repo#N. Populated only on an open-pull-request
	// refusal.
	BlockingPullRequests []string `json:"blocking_pull_requests,omitempty"`
	// Parents reports one entry per parent page the completion cascade
	// attempted, in document order. Omitted when no attempt ran.
	Parents []ParentAttempt `json:"parents,omitempty"`
}

// Execute marks a task as complete and updates the associated goal.
func (c *completeOperation) Execute(
	ctx context.Context,
	vaultPath string,
	taskName string,
	vaultName string,
	force bool,
	reason string,
	gateSuccessor string,
) (MutationResult, error) {
	var warnings []string

	// Find and read the task
	task, err := c.taskStorage.FindTaskByName(ctx, vaultPath, taskName)
	if err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"find task",
		)
	}

	// Handle recurring tasks differently
	if task.Recurring() != "" {
		return c.handleRecurringTask(ctx, task, vaultPath, vaultName, warnings)
	}

	// A terminal task is a no-op: report success and still run the parent
	// cascade so a parent goal that did not close on an earlier run can close
	// on a later tick, but leave the task file byte-identical. This mirrors
	// the terminal early return in goal_complete.go.
	if task.Status() == domain.TaskStatusCompleted || task.Status() == domain.TaskStatusAborted {
		result := MutationResult{Success: true, Name: task.Name, Vault: vaultName}
		c.applyParentCascade(ctx, vaultPath, task, vaultName, &result)
		return result, nil
	}

	// Open-pull-request gate: a task cannot complete while an open bborbe/*
	// pull request names it in its `Task:` line. It runs before the
	// incomplete-subtask check so the external blocker is named first, and
	// --force does not bypass it — --force is scoped to the subtask guard.
	if result, shouldBlock, blockErr := c.checkOpenPullRequests(ctx, task); shouldBlock {
		return result, blockErr
	}

	// Check subtask completion for non-recurring tasks, unless forced
	if !force {
		if result, shouldBlock, blockErr := c.checkSubtaskCompletion(ctx, task); shouldBlock {
			return result, blockErr
		}
	}

	// One-step close-out: persist reason and successor before the status
	// transition so both land in a single WriteTask. Fields are written only
	// when provided — the two-step close-out (fields already in the file) works
	// unchanged, and recurring tasks (status never changes) are untouched.
	if result, err := c.setCompletedStatus(ctx, task, reason, gateSuccessor); err != nil {
		return result, err
	}
	task.SetPhase(domain.TaskPhaseDone.Ptr())
	nowTime := c.currentDateTime.Now().Time()
	completedD := libtime.DateOrDateTime(nowTime)
	task.SetCompletedDate(&completedD)
	c.applyCompletionMetrics(ctx, task, completedD)

	// Write updated task
	if err := c.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"write task",
		)
	}

	// The goal's `# Tasks` list is deliberately NOT written here any more.
	//
	// A task declares its parent in `goals:` frontmatter; the goal-side list is a
	// denormalised copy of that relation, and it drifted from it. Measured
	// 2026-09-19 in the Personal vault: 111 of 259 non-terminal declarations had
	// no matching entry. The largest ongoing class was not created by this
	// command's counterpart at all — those declarations were attached to an
	// existing task *after* creation, on a path where no code of ours runs (a
	// hand edit in Obsidian, or `vault-cli task add goals`, which writes the
	// task's own frontmatter). A copy that no writer can keep in step is not
	// repaired by writing harder on the one path that does run.
	//
	// So the list is derived from `goals:` frontmatter, and rollup reads the
	// frontmatter rather than flipping a checkbox that may never have existed.
	// Removing the write also removes the `checkbox not found for task %s in
	// goal %s` warning, which was the only signal that the two directions had
	// diverged — a signal that fired on every completion of an unregistered task
	// and so could not be acted on.

	// Update today's daily note
	today := c.currentDateTime.Now().Format("2006-01-02")
	if err := c.updateDailyNote(ctx, vaultPath, today, task.Name, true); err != nil {
		warning := fmt.Sprintf("failed to update daily note: %v", err)
		warnings = append(warnings, warning)
		slog.Warn("complete warning", "warning", warning)
	}

	result := MutationResult{
		Success:  true,
		Name:     task.Name,
		Vault:    vaultName,
		Warnings: warnings,
	}
	c.applyParentCascade(ctx, vaultPath, task, vaultName, &result)
	return result, nil
}

// applyParentCascade attempts to close each goal the task declares in its
// `goals:` frontmatter, recording one ParentAttempt per attempt in result.
// A refusal never fails the child: cascadeParents swallows the parent's error
// and the caller still returns the completed task.
func (c *completeOperation) applyParentCascade(
	ctx context.Context,
	vaultPath string,
	task *domain.Task,
	vaultName string,
	result *MutationResult,
) {
	result.Parents = cascadeParents(
		ctx,
		task.Goals(),
		func(ctx context.Context, goalName string) (MutationResult, error) {
			return c.goalCompleteOperation.Execute(
				ctx,
				vaultPath,
				goalName,
				vaultName,
				false,
				"",
				"",
			)
		},
	)
}

// applyCompletionMetrics writes the passive metrics fields into the task before
// the completion write: metrics_completed_at always, and metrics_interaction_count
// and metrics_operator_prompt_count only when the task was worked on (it has
// metrics_sessions). A task that was never worked on keeps both counts unknown —
// never forged as zero.
func (c *completeOperation) applyCompletionMetrics(
	ctx context.Context,
	task *domain.Task,
	completedD libtime.DateOrDateTime,
) {
	task.SetMetricsCompletedAt(&completedD)
	if sessions := task.MetricsSessions(); len(sessions) > 0 {
		sessionIDs := metricsSessionIDs(sessions)
		task.SetMetricsInteractionCount(c.interactionCounter.Count(ctx, sessionIDs))
		task.SetMetricsOperatorPromptCount(
			c.interactionCounter.CountOperatorPrompts(ctx, sessionIDs),
		)
	}
}

// setCompletedStatus persists the one-step close-out fields (when provided)
// and transitions the task to completed. completed never consults the
// close-out fields (spec 039), so this cannot fail on the guard; the error
// return is kept for status-set failure propagation. Recurring tasks are
// handled before this is reached, so the status always changes here.
//
//nolint:dupl // Structurally parallel to the goal variant; frozen field names prevent dedup
func (c *completeOperation) setCompletedStatus(
	ctx context.Context,
	task *domain.Task,
	reason, gateSuccessor string,
) (MutationResult, error) {
	if reason != "" {
		if err := task.SetField(ctx, "aborted_reason", reason); err != nil {
			return MutationResult{
				Success: false,
				Error:   err.Error(),
			}, errors.Wrap(ctx, err, "set aborted_reason")
		}
	}
	if gateSuccessor != "" {
		if err := task.SetField(ctx, "gate_successor", gateSuccessor); err != nil {
			return MutationResult{
				Success: false,
				Error:   err.Error(),
			}, errors.Wrap(ctx, err, "set gate_successor")
		}
	}
	if err := task.SetStatus(ctx, domain.TaskStatusCompleted); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(ctx, err, "set status")
	}
	return MutationResult{}, nil
}

// checkSubtaskCompletion checks if all subtasks are complete.
// Returns (result, true, error) if task should not be completed (incomplete items).
// Returns (MutationResult{}, false, nil) if task can proceed to completion.
func (c *completeOperation) checkSubtaskCompletion(
	ctx context.Context,
	task *domain.Task,
) (MutationResult, bool, error) {
	completed, inProgress, pending := countGatingCheckboxStates(string(task.Content))
	total := completed + inProgress + pending

	// If no checkboxes or all complete, proceed normally
	if total == 0 || (pending == 0 && inProgress == 0) {
		return MutationResult{}, false, nil
	}

	result := MutationResult{
		Success:    false,
		Reason:     "incomplete_items",
		Pending:    pending,
		InProgress: inProgress,
		Completed:  completed,
		Total:      total,
	}
	return result, true, errors.Errorf(
		ctx,
		"incomplete subtasks: %d pending, %d in-progress",
		pending,
		inProgress,
	)
}

// checkOpenPullRequests refuses completion while any open bborbe/* pull
// request names the task in its `Task: <task_identifier>` line. Returns
// (result, true, error) on a refusal; (MutationResult{}, false, nil) when the
// task can proceed. GitHub being unreachable is also a refusal — the gate
// never silently passes.
func (c *completeOperation) checkOpenPullRequests(
	ctx context.Context,
	task *domain.Task,
) (MutationResult, bool, error) {
	return openPullRequestBlock(ctx, c.openPullRequestLister, task, "refusing to complete")
}

// handleRecurringTask handles completion of a recurring task.
func (c *completeOperation) handleRecurringTask(
	ctx context.Context,
	task *domain.Task,
	vaultPath string,
	vaultName string,
	warnings []string,
) (MutationResult, error) {
	now := c.currentDateTime.Now().Time()
	today := now.Format("2006-01-02")

	// 1. Reset all checkboxes in content
	task.Content = domain.Content(resetCheckboxes(string(task.Content)))

	// Clear phase so next cycle starts fresh
	task.SetPhase(nil)

	// 2. Set last_completed_date to today (canonical; also dual-writes last_completed)
	lastCompletedT := libtime.ToDate(now).Time()
	lastCompletedD := libtime.DateOrDateTime(lastCompletedT)
	task.SetLastCompletedDate(&lastCompletedD)

	// 3. Bump defer_date based on recurring interval
	newDeferDate := calculateNextDeferDate(ctx, task.Recurring(), now)
	task.SetDeferDate(newDeferDate.Ptr())

	// 4. If planned_date exists and < new defer_date, clear it
	if task.PlannedDate() != nil && task.PlannedDate().Before(newDeferDate) {
		task.SetPlannedDate(nil)
	}

	// 5. Clear claude_session_id so next occurrence starts fresh
	task.ClearClaudeSessionID()

	// 5a. Clear running as well. A recurring task never reaches a terminal
	// status — the occurrence is reset, not completed — so the clear in
	// TaskFrontmatter.SetStatus does not run here. Without this, the finished
	// occurrence keeps `running: true`, has no live session, and the tick reopens
	// it immediately instead of waiting for its next defer_date.
	task.ClearRunning()

	// 6. Status remains as-is (do NOT set to completed)

	// 7. Archive this cycle's metrics and clear the active accumulator so the next
	// cycle measures fresh. A recurring task that was never worked on archives
	// nothing, but stale accumulator fields are still cleared.
	if sessions := task.MetricsSessions(); len(sessions) > 0 {
		task.AppendMetricsCycle(domain.MetricsCycle{
			StartedAt:        earliestStartedAt(sessions),
			CompletedAt:      libtime.DateOrDateTime(now),
			InteractionCount: c.interactionCounter.Count(ctx, metricsSessionIDs(sessions)),
		})
	}
	task.ClearMetricsSessions()
	task.ClearMetricsCompletedAt()
	task.ClearMetricsInteractionCount()
	task.ClearMetricsOperatorPromptCount()

	// Write updated task
	if err := c.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return MutationResult{
			Success: false,
			Vault:   vaultName,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"write recurring task",
		)
	}

	// Update today's daily note (mark checkbox as checked for completion)
	if err := c.updateDailyNote(ctx, vaultPath, today, task.Name, true); err != nil {
		warning := fmt.Sprintf("failed to update daily note: %v", err)
		warnings = append(warnings, warning)
		slog.Warn("complete warning", "warning", warning)
	}

	nextDateStr := newDeferDate.Time().Format("2006-01-02")

	return MutationResult{
		Success:  true,
		Name:     task.Name,
		Vault:    vaultName,
		Warnings: warnings,
		Message:  nextDateStr,
	}, nil
}

// calculateNextDeferDate calculates the next defer date based on recurring interval.
func calculateNextDeferDate(
	ctx context.Context,
	recurring string,
	now time.Time,
) libtime.DateOrDateTime {
	// weekdays is a special case: check before ParseRecurringInterval
	if recurring == "weekdays" {
		next := now.AddDate(0, 0, 1) // tomorrow
		switch next.Weekday() {
		case time.Saturday:
			return libtime.DateOrDateTime(
				libtime.ToDate(now.AddDate(0, 0, 3)).Time(),
			) // Saturday → Monday
		case time.Sunday:
			return libtime.DateOrDateTime(
				libtime.ToDate(now.AddDate(0, 0, 2)).Time(),
			) // Sunday → Monday
		default:
			return libtime.DateOrDateTime(libtime.ToDate(next).Time())
		}
	}

	interval, ok := domain.ParseRecurringIntervalDefault(
		ctx,
		recurring,
		domain.RecurringInterval{Days: 1},
	)
	if !ok {
		slog.Warn("unknown recurring interval, treating as daily", "interval", recurring)
	}
	return libtime.DateOrDateTime(libtime.ToDate(interval.AddTo(now)).Time())
}

// resetCheckboxes resets all checked checkboxes in content to unchecked.
func resetCheckboxes(content string) string {
	// Replace all "- [x]" with "- [ ]"
	return strings.ReplaceAll(content, "- [x]", "- [ ]")
}

// countGatingCheckboxStates counts checkbox states in a task's own gating
// sections (`# Success Criteria` and `# Definition of Done`). Boxes outside
// those sections — work-tracking rows, progress notes — never block close.
func countGatingCheckboxStates(content string) (completed, inProgress, pending int) {
	doc := normaliseDocument(content)
	body, ok := frontmatterBody(doc)
	if !ok {
		body = doc
	}
	body, _ = stripFencedBlocks(body)
	for _, heading := range []string{"# Success Criteria", "# Definition of Done"} {
		lines, found := findSection(body, heading)
		if !found {
			continue
		}
		c, ip, p := sectionCheckboxStates(lines)
		completed += c
		inProgress += ip
		pending += p
	}
	return completed, inProgress, pending
}

// updateDailyNote updates the daily note to mark the task as complete.
func (c *completeOperation) updateDailyNote(
	ctx context.Context,
	vaultPath string,
	date string,
	taskName string,
	checked bool,
) error {
	content, err := c.dailyNoteStorage.ReadDailyNote(ctx, vaultPath, date)
	if err != nil {
		return errors.Wrap(ctx, err, "read daily note")
	}

	if content == "" {
		return nil // No daily note exists, skip
	}

	// Find and update checkbox for this task
	lines := strings.Split(content, "\n")
	modified := false

	for i, line := range lines {
		if matches := storage.CheckboxRegex.FindStringSubmatch(line); len( //nolint:nestif
			matches,
		) == 4 {
			taskText := matches[3]
			if IsOwnDailyNoteEntry(taskText, taskName) {
				if checked {
					// Replace any checkbox state with [x]
					lines[i] = storage.CheckboxCompleteRegex.ReplaceAllString(line, "$1 [x]")
				} else {
					// Replace [x] with [ ], preserving list marker
					lines[i] = storage.CheckboxUncompleteRegex.ReplaceAllString(line, "$1 [ ]")
				}
				modified = true
			}
		}
	}

	if !modified {
		return nil // Task not found in daily note, that's ok
	}

	// Write updated daily note
	updatedContent := strings.Join(lines, "\n")
	if err := c.dailyNoteStorage.WriteDailyNote(ctx, vaultPath, date, updatedContent); err != nil {
		return errors.Wrap(ctx, err, "write daily note")
	}

	return nil
}
