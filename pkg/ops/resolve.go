// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

// ResolveOperation resolves a name to a task, goal or topic for a single vault.
//
//counterfeiter:generate -o ../../mocks/resolve-operation.go --fake-name ResolveOperation . ResolveOperation
type ResolveOperation interface {
	Execute(ctx context.Context, vaultPath string, name string) (domain.ResolveResult, error)
}

// NewResolveOperation creates a new resolve operation.
func NewResolveOperation(
	taskStorage storage.TaskStorage,
	goalStorage storage.GoalStorage,
	topicStorage storage.TopicStorage,
) ResolveOperation {
	return &resolveOperation{
		taskStorage:  taskStorage,
		goalStorage:  goalStorage,
		topicStorage: topicStorage,
	}
}

type resolveOperation struct {
	taskStorage  storage.TaskStorage
	goalStorage  storage.GoalStorage
	topicStorage storage.TopicStorage
}

// Execute resolves a name to a task, goal or topic, probing task storage first,
// then goal and topic storage together.
//
// A name matching a task resolves to "task" (task-first priority) even when it
// also matches a goal or topic: the task is the narrower entity, and every
// existing caller relies on that ordering.
//
// A name matching both a goal and a topic is reported as "ambiguous" with both
// candidates, never guessed — a topic and a goal are the same kind of container
// to a reader, so picking one silently is what the ambiguity exists to prevent.
//
// When the name matches none of the three, it returns a not-found result with no error.
func (o *resolveOperation) Execute(
	ctx context.Context,
	vaultPath string,
	name string,
) (domain.ResolveResult, error) {
	// Task-first: a name matching both a task and anything else resolves to "task".
	if _, err := o.taskStorage.FindTaskByName(ctx, vaultPath, name); err == nil {
		return domain.ResolveResult{Type: "task", Name: name, Found: true}, nil
	}
	_, goalErr := o.goalStorage.FindGoalByName(ctx, vaultPath, name)
	_, topicErr := o.topicStorage.FindTopicByName(ctx, vaultPath, name)
	goalFound := goalErr == nil
	topicFound := topicErr == nil

	if goalFound && topicFound {
		return domain.ResolveResult{
			Type:  "ambiguous",
			Name:  name,
			Found: true,
			Candidates: []domain.ResolveCandidate{
				{Type: "goal", Name: name},
				{Type: "topic", Name: name},
			},
		}, nil
	}
	if goalFound {
		return domain.ResolveResult{Type: "goal", Name: name, Found: true}, nil
	}
	if topicFound {
		return domain.ResolveResult{Type: "topic", Name: name, Found: true}, nil
	}
	return domain.ResolveResult{Type: "", Name: name, Found: false}, nil
}
