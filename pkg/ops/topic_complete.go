// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

//counterfeiter:generate -o ../../mocks/topic-complete-operation.go --fake-name TopicCompleteOperation . TopicCompleteOperation
type TopicCompleteOperation interface {
	Execute(
		ctx context.Context,
		vaultPath string,
		topicName string,
		vaultName string,
	) (MutationResult, error)
}

// NewTopicCompleteOperation creates a new topic complete operation.
//
// The closure gate reads the topic's own `# Success Criteria` and
// `# Completion Gate` sections alone; member goals are never looked up.
func NewTopicCompleteOperation(topicStorage storage.TopicStorage) TopicCompleteOperation {
	return &topicCompleteOperation{
		topicStorage: topicStorage,
	}
}

type topicCompleteOperation struct {
	topicStorage storage.TopicStorage
}

// Execute marks a topic as completed.
//
// The closure gate reads the topic's own Success Criteria and Completion Gate
// boxes alone. Member goals are never looked up, and a member goal file that is
// missing is not an error. A topic already at completed or aborted is a no-op.
// There is no open-task gate and no close-out machinery: topics carry no task
// linkage and no close-out status, so the only observable transition is the
// status field.
func (o *topicCompleteOperation) Execute(
	ctx context.Context,
	vaultPath string,
	topicName string,
	vaultName string,
) (MutationResult, error) {
	topic, err := o.topicStorage.FindTopicByName(ctx, vaultPath, topicName)
	if err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"find topic",
		)
	}

	if status := topic.GetField("status"); status == domain.TopicStatusCompleted ||
		status == "aborted" {
		return MutationResult{Success: true, Name: topic.Name, Vault: vaultName}, nil
	}

	verdict, err := checkClosureGate(ctx, closureKindTopic, string(topic.Content))
	if err != nil {
		return MutationResult{Success: false, Error: err.Error()}, err
	}
	if verdict.Outcome == closureOutcomeTerminal {
		return MutationResult{Success: true, Name: topic.Name, Vault: vaultName}, nil
	}
	if verdict.Outcome != closureOutcomeClose {
		msg := closureRefusalMessage("topic", verdict.OpenItems)
		return MutationResult{Success: false, Error: msg, OpenItems: verdict.OpenItems},
			errors.Errorf(ctx, "%s", msg)
	}

	if err := topic.SetField(ctx, "status", domain.TopicStatusCompleted); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"set status",
		)
	}

	if err := o.topicStorage.WriteTopic(ctx, topic); err != nil {
		return MutationResult{
			Success: false,
			Error:   err.Error(),
		}, errors.Wrap(
			ctx,
			err,
			"write topic",
		)
	}

	return MutationResult{Success: true, Name: topic.Name, Vault: vaultName}, nil
}
