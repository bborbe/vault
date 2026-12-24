// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("ResolveOperation", func() {
	var (
		ctx              context.Context
		resolveOp        ops.ResolveOperation
		mockTaskStorage  *mocks.TaskStorage
		mockGoalStorage  *mocks.GoalStorage
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		inputName        string
		result           domain.ResolveResult
		err              error
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockGoalStorage = &mocks.GoalStorage{}
		mockTopicStorage = &mocks.TopicStorage{}
		mockTopicStorage.FindTopicByNameReturns(nil, errors.New("file not found"))
		resolveOp = ops.NewResolveOperation(mockTaskStorage, mockGoalStorage, mockTopicStorage)
		vaultPath = "/path/to/vault"
		inputName = "my-entity"
	})

	JustBeforeEach(func() {
		result, err = resolveOp.Execute(ctx, vaultPath, inputName)
	})

	Context("task match", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(&domain.Task{}, nil)
		})

		It("returns found=true with type task", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal("task"))
			Expect(result.Found).To(BeTrue())
			Expect(result.Name).To(Equal(inputName))
			Expect(result.Candidates).To(BeEmpty())
		})

		It("does not consult goal or topic storage (short-circuit)", func() {
			Expect(mockGoalStorage.FindGoalByNameCallCount()).To(Equal(0))
			Expect(mockTopicStorage.FindTopicByNameCallCount()).To(Equal(0))
		})
	})

	Context("goal match (task not found)", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("file not found"))
			mockGoalStorage.FindGoalByNameReturns(&domain.Goal{}, nil)
		})

		It("returns found=true with type goal", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal("goal"))
			Expect(result.Found).To(BeTrue())
			Expect(result.Name).To(Equal(inputName))
			Expect(result.Candidates).To(BeEmpty())
		})
	})

	Context("topic match (task and goal not found)", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("file not found"))
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("file not found"))
			mockTopicStorage.FindTopicByNameReturns(&domain.Topic{}, nil)
		})

		It("returns found=true with type topic", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal("topic"))
			Expect(result.Found).To(BeTrue())
			Expect(result.Name).To(Equal(inputName))
			Expect(result.Candidates).To(BeEmpty())
		})
	})

	Context("goal and topic both match", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("file not found"))
			mockGoalStorage.FindGoalByNameReturns(&domain.Goal{}, nil)
			mockTopicStorage.FindTopicByNameReturns(&domain.Topic{}, nil)
		})

		It("reports ambiguous instead of guessing", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal("ambiguous"))
			Expect(result.Found).To(BeTrue())
			Expect(result.Name).To(Equal(inputName))
		})

		It("names both candidates", func() {
			Expect(result.Candidates).To(Equal([]domain.ResolveCandidate{
				{Type: "goal", Name: inputName},
				{Type: "topic", Name: inputName},
			}))
		})
	})

	Context("task-first priority", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(&domain.Task{}, nil)
			mockGoalStorage.FindGoalByNameReturns(&domain.Goal{}, nil)
			mockTopicStorage.FindTopicByNameReturns(&domain.Topic{}, nil)
		})

		It("returns task type even when goal and topic also match", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal("task"))
			Expect(result.Found).To(BeTrue())
		})

		It("never consults goal or topic storage", func() {
			Expect(mockGoalStorage.FindGoalByNameCallCount()).To(Equal(0))
			Expect(mockTopicStorage.FindTopicByNameCallCount()).To(Equal(0))
		})
	})

	Context("not found", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("file not found"))
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("file not found"))
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("file not found"))
		})

		It("returns found=false with empty type", func() {
			Expect(err).To(BeNil())
			Expect(result.Type).To(Equal(""))
			Expect(result.Found).To(BeFalse())
			Expect(result.Candidates).To(BeEmpty())
		})

		It("echoes the input name", func() {
			Expect(result.Name).To(Equal(inputName))
		})
	})

	Context("name is echoed correctly", func() {
		BeforeEach(func() {
			inputName = "Does Not Exist"
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("file not found"))
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("file not found"))
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("file not found"))
		})

		It("result.Name equals the exact input name", func() {
			Expect(result.Name).To(Equal("Does Not Exist"))
		})
	})
})
