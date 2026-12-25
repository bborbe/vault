// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

//counterfeiter:generate -o ../../mocks/task-request-review-operation.go --fake-name TaskRequestReviewOperation . TaskRequestReviewOperation
type TaskRequestReviewOperation interface {
	// Execute moves the named task from phase execution to phase human_review
	// when only the operator's verdict remains. A task that is not at phase
	// execution is refused with its current phase named and nothing written.
	// A task with any open checkbox in its `# Tasks` section — including
	// in-progress `- [/]` boxes — is refused with nothing written, so a task
	// with real work left never lands in human_review. Open boxes in other
	// sections (such as `# Success Criteria` or `# Definition of Done`) do not
	// block the transition.
	Execute(
		ctx context.Context,
		vaultPath string,
		taskName string,
		vaultName string,
	) (MutationResult, error)
}

// NewTaskRequestReviewOperation creates a new task request-review operation.
func NewTaskRequestReviewOperation(
	taskStorage storage.TaskStorage,
) TaskRequestReviewOperation {
	return &taskRequestReviewOperation{taskStorage: taskStorage}
}

type taskRequestReviewOperation struct {
	taskStorage storage.TaskStorage
}

// Execute moves a task from phase execution to phase human_review.
func (o *taskRequestReviewOperation) Execute(
	ctx context.Context,
	vaultPath string,
	taskName string,
	vaultName string,
) (MutationResult, error) {
	task, err := o.taskStorage.FindTaskByName(ctx, vaultPath, taskName)
	if err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(ctx, err, "find task")
	}

	// The phase guard: only a task at phase execution can be sent to review.
	// The message names the current phase (or "(none)") and the expected one.
	if phase := task.Phase(); phase == nil || *phase != domain.TaskPhaseExecution {
		current := "(none)"
		if phase != nil {
			current = string(*phase)
		}
		err := errors.Errorf(
			ctx,
			"refusing to request review of %q: task is at phase %q, not %q; only a task at phase %q can be sent to review",
			taskName,
			current,
			string(domain.TaskPhaseExecution),
			string(domain.TaskPhaseExecution),
		)
		return MutationResult{Success: false, Error: err.Error()}, err
	}

	// The open-work guard: any open checkbox in `# Tasks` means real work
	// remains, so the task must not land in human_review. The body is stripped
	// of frontmatter before the section lookup; Task.Content includes it.
	// Fenced code blocks are stripped too, so a `#` line inside a fence cannot
	// truncate the section and a fenced `# Tasks` heading cannot shadow the
	// real one. An unterminated fence cannot be measured reliably, so it is
	// refused with nothing written.
	body := countsPageBody(string(task.Content))
	body, fenceOK := stripFencedBlocks(body)
	if !fenceOK {
		err := errors.Errorf(
			ctx,
			"refusing to request review of %q: unterminated code fence in task body — cannot measure the # Tasks section",
			taskName,
		)
		return MutationResult{Success: false, Error: err.Error()}, err
	}
	if lines, found := findSection(body, "# Tasks"); found {
		open, _ := sectionCheckboxItems(lines)
		if len(open) > 0 {
			err := errors.Errorf(
				ctx,
				"refusing to request review of %q: %d open box(es) remain in # Tasks",
				taskName, len(open),
			)
			return MutationResult{Success: false, Error: err.Error()}, err
		}
	}

	task.SetPhase(domain.TaskPhaseHumanReview.Ptr())
	if err := o.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(ctx, err, "write task")
	}
	return MutationResult{Success: true, Name: task.Name, Vault: vaultName}, nil
}
