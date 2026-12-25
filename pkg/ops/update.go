// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

//counterfeiter:generate -o ../../mocks/update-operation.go --fake-name UpdateOperation . UpdateOperation
type UpdateOperation interface {
	Execute(
		ctx context.Context,
		vaultPath string,
		taskName string,
		vaultName string,
	) (MutationResult, error)
}

// NewUpdateOperation creates a new update operation.
func NewUpdateOperation(
	taskStorage storage.TaskStorage,
	goalStorage storage.GoalStorage,
	openPullRequestLister OpenPullRequestLister,
) UpdateOperation {
	return &updateOperation{
		taskStorage:           taskStorage,
		goalStorage:           goalStorage,
		openPullRequestLister: openPullRequestLister,
	}
}

type updateOperation struct {
	taskStorage           storage.TaskStorage
	goalStorage           storage.GoalStorage
	openPullRequestLister OpenPullRequestLister
}

// Execute syncs checkbox progress from the task content.
func (u *updateOperation) Execute(
	ctx context.Context,
	vaultPath string,
	taskName string,
	vaultName string,
) (MutationResult, error) {
	var warnings []string

	task, err := u.taskStorage.FindTaskByName(ctx, vaultPath, taskName)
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

	checkboxes := u.parseCheckboxes(string(task.Content))
	if len(checkboxes) == 0 {
		warning := "No checkboxes found in task"
		return MutationResult{
			Success:  true,
			Name:     taskName,
			Vault:    vaultName,
			Warnings: []string{warning},
		}, nil
	}

	completed, total := u.countCompleted(checkboxes)
	target, keepStatus := flagAdjustedTarget(task, u.statusFromProgress(completed, total))
	// Open-pull-request gate: a task cannot close while an open bborbe/*
	// pull request names it in its `Task:` line. Nothing is written on a
	// refusal, so the task file stays byte-identical.
	if !keepStatus && target == domain.TaskStatusCompleted {
		if result, shouldBlock, blockErr := openPullRequestBlock(
			ctx, u.openPullRequestLister, task, "refusing to update",
		); shouldBlock {
			return result, blockErr
		}
	}
	if !keepStatus {
		if err := task.SetStatus(ctx, target); err != nil {
			return MutationResult{
				Success: false,
				Error:   err.Error(),
			}, errors.Wrap(
				ctx,
				err,
				"set status",
			)
		}
	}

	if err := u.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"write task",
		)
	}

	warnings = u.syncGoals(ctx, vaultPath, task.Goals(), checkboxes, warnings)

	message := fmt.Sprintf(
		"%s/%s: %d/%d checkboxes complete",
		taskName,
		vaultName,
		completed,
		total,
	)
	return MutationResult{
		Success:  true,
		Name:     taskName,
		Vault:    vaultName,
		Warnings: warnings,
		Message:  message,
	}, nil
}

func (u *updateOperation) countCompleted(checkboxes []domain.CheckboxItem) (int, int) {
	completed := 0
	for _, cb := range checkboxes {
		if cb.Checked {
			completed++
		}
	}
	return completed, len(checkboxes)
}

func (u *updateOperation) statusFromProgress(completed, total int) domain.TaskStatus {
	if completed == total {
		return domain.TaskStatusCompleted
	}
	if completed > 0 {
		return domain.TaskStatusInProgress
	}
	return domain.TaskStatusNext
}

// flagAdjustedTarget applies the flagged-row guard to a checkbox-derived target.
// A flagged row that checkbox progress would re-park at next is instead promoted
// to in_progress, so the flagged-open selector does not skip a row the operator
// flagged. A flagged row already closed (completed/aborted) or held keeps its
// status — the guard never resurrects it — and the second return value tells the
// caller to skip SetStatus entirely, because SetStatus re-validates close-out
// fields and would error on a pre-existing reason-less aborted row.
func flagAdjustedTarget(
	task *domain.Task,
	target domain.TaskStatus,
) (domain.TaskStatus, bool) {
	if target != domain.TaskStatusNext || !task.Flag() {
		return target, false
	}
	switch task.Status() {
	case domain.TaskStatusCompleted, domain.TaskStatusAborted, domain.TaskStatusHold:
		return task.Status(), true
	default:
		return domain.TaskStatusInProgress, false
	}
}

func (u *updateOperation) syncGoals(
	ctx context.Context,
	vaultPath string,
	goals []string,
	checkboxes []domain.CheckboxItem,
	warnings []string,
) []string {
	for _, goalName := range goals {
		if err := u.syncGoalCheckboxes(ctx, vaultPath, goalName, checkboxes); err != nil {
			warning := fmt.Sprintf("failed to sync goal %s: %v", goalName, err)
			warnings = append(warnings, warning)
			slog.Warn("update warning", "warning", warning)
		}
	}
	return warnings
}

// parseCheckboxes extracts checkbox items from markdown content.
func (u *updateOperation) parseCheckboxes(content string) []domain.CheckboxItem {
	var items []domain.CheckboxItem
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if matches := storage.CheckboxRegex.FindStringSubmatch(line); len(matches) == 4 {
			state := matches[2]
			items = append(items, domain.CheckboxItem{
				Line:    i,
				Checked: state == "x",
				Text:    matches[3],
				RawLine: line,
			})
		}
	}

	return items
}

// syncGoalCheckboxes updates checkboxes in the goal based on task progress.
func (u *updateOperation) syncGoalCheckboxes(
	ctx context.Context,
	vaultPath string,
	goalName string,
	taskCheckboxes []domain.CheckboxItem,
) error {
	goal, err := u.goalStorage.FindGoalByName(ctx, vaultPath, goalName)
	if err != nil {
		return errors.Wrap(ctx, err, "find goal")
	}

	lines := strings.Split(string(goal.Content), "\n")
	modified := false

	// For each checkbox in the task, try to find matching checkbox in goal
	for _, taskCb := range taskCheckboxes {
		for i, line := range lines {
			if strings.Contains(line, "- [") &&
				strings.Contains(strings.ToLower(line), strings.ToLower(taskCb.Text)) {
				// Update if different
				if taskCb.Checked && strings.Contains(line, "- [ ]") {
					lines[i] = strings.Replace(line, "- [ ]", "- [x]", 1)
					modified = true
				} else if !taskCb.Checked && strings.Contains(line, "- [x]") {
					lines[i] = strings.Replace(line, "- [x]", "- [ ]", 1)
					modified = true
				}
				break
			}
		}
	}

	if !modified {
		return nil
	}

	// Update goal content and write
	goal.Content = domain.Content(strings.Join(lines, "\n"))
	if err := u.goalStorage.WriteGoal(ctx, goal); err != nil {
		return errors.Wrap(ctx, err, "write goal")
	}

	return nil
}
