// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

var _ = Describe("NewGoalGetOperation", func() {
	var (
		ctx             context.Context
		err             error
		result          string
		getOp           ops.EntityGetOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		goalName        string
		key             string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		getOp = ops.NewGoalGetOperation(mockGoalStorage)
		vaultPath = "/path/to/vault"
		goalName = "my-goal"

		startDate := libtime.DateOrDateTime(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
		goal = domain.NewGoal(
			map[string]any{
				"status":    "active",
				"page_type": "goal",
				"theme":     "health",
				"priority":  2,
				"assignee":  "alice",
				"tags":      []string{"urgent", "q1"},
			},
			domain.FileMetadata{Name: goalName, FilePath: "/vault/Goals/my-goal.md"},
			domain.Content("---\nstatus: active\n---\n"),
		)
		goal.SetStartDate(&startDate)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
	})

	JustBeforeEach(func() {
		result, err = getOp.Execute(ctx, vaultPath, goalName, key)
	})

	Context("getting status field", func() {
		BeforeEach(func() {
			key = "status"
		})

		It("returns the status value", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("active"))
		})
	})

	Context("getting tags field", func() {
		BeforeEach(func() {
			key = "tags"
		})

		It("returns comma-joined tags", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("urgent,q1"))
		})
	})

	Context("getting unset optional field", func() {
		BeforeEach(func() {
			key = "assignee"
			goal.SetAssignee("")
		})

		It("returns empty string with no error", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})
	})

	Context("getting defer_date field when set", func() {
		BeforeEach(func() {
			key = "defer_date"
			t := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
			dd := libtime.DateOrDateTime(t)
			goal.SetDeferDate(&dd)
		})

		It("returns the defer_date value", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("2026-04-01"))
		})
	})

	Context("getting defer_date field when unset", func() {
		BeforeEach(func() {
			key = "defer_date"
			goal.SetDeferDate(nil)
		})

		It("returns empty string with no error", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})
	})

	Context("unknown key", func() {
		BeforeEach(func() {
			key = "xyz"
		})

		It("returns empty string with no error for unknown keys", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})
	})

	Context("FindGoalByName fails", func() {
		BeforeEach(func() {
			key = "status"
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find goal")))
		})
	})
})

var _ = Describe("NewGoalSetOperation", func() {
	var (
		ctx             context.Context
		err             error
		setOp           ops.EntitySetOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		goalName        string
		key             string
		value           string
		reason          string
		gateSuccessor   string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		setOp = ops.NewGoalSetOperation(mockGoalStorage, libtime.NewCurrentDateTime(), "")
		vaultPath = "/path/to/vault"
		goalName = "my-goal"

		goal = domain.NewGoal(
			map[string]any{
				"status":         "active",
				"aborted_reason": "test reason",
				"gate_successor": "none",
			},
			domain.FileMetadata{Name: goalName},
			domain.Content(""),
		)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
		mockGoalStorage.WriteGoalReturns(nil)
		reason = ""
		gateSuccessor = ""
	})

	JustBeforeEach(func() {
		err = setOp.Execute(ctx, vaultPath, goalName, key, value, reason, gateSuccessor, "")
	})

	Context("setting a string field", func() {
		BeforeEach(func() {
			key = "status"
			value = "completed"
		})

		It("sets the field and calls WriteGoal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(string(writtenGoal.Status())).To(Equal("completed"))
		})

		It("writes the terminal phase", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("one-step close-out via status set", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "active"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			key = "status"
			value = "aborted"
			reason = "reason text"
			gateSuccessor = "none"
		})

		It("persists reason and successor with the aborted status", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusAborted))
			Expect(writtenGoal.GetString("aborted_reason")).To(Equal("reason text"))
			Expect(writtenGoal.GetString("gate_successor")).To(Equal("none"))
		})

		It("writes the terminal phase in the same write", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("status aborted on a goal at phase execution", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress", "phase": "execution"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			key = "status"
			value = "aborted"
			reason = "probe"
			gateSuccessor = "none"
		})

		It("writes once with aborted status and done phase", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusAborted))
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("status completed on a goal at phase execution", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress", "phase": "execution"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			key = "status"
			value = "completed"
		})

		It("writes once with completed status and done phase", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusCompleted))
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("non-terminal status leaves the phase untouched", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress", "phase": "execution"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			key = "status"
			value = "in_progress"
		})

		It("writes once and keeps the phase at execution", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseExecution))
		})
	})

	Context(
		"a non-status key whose value is a terminal status word leaves the phase untouched",
		func() {
			BeforeEach(func() {
				goal = domain.NewGoal(
					map[string]any{"status": "in_progress", "phase": "execution"},
					domain.FileMetadata{Name: goalName},
					domain.Content(""),
				)
				mockGoalStorage.FindGoalByNameReturns(goal, nil)
				key = "theme"
				value = "completed"
				// Non-empty, so the guard is genuinely exercised: without the
				// key != "status" early return the close-out fields WOULD be written.
				reason = "probe"
				gateSuccessor = "none"
			})

			It("writes and keeps the phase at execution", func() {
				Expect(err).To(BeNil())
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
				_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
				Expect(writtenGoal.Phase()).NotTo(BeNil())
				Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseExecution))
				// The close-out fields must not be written either — reason and
				// gateSuccessor are non-empty here, so the guard is what stops them.
				Expect(writtenGoal.GetString("aborted_reason")).To(BeEmpty())
				Expect(writtenGoal.GetString("gate_successor")).To(BeEmpty())
			})
		},
	)

	Context("setting a *libtime.DateOrDateTime date field", func() {
		BeforeEach(func() {
			key = "start_date"
			value = "2025-06-15"
		})

		It("sets the date and calls WriteGoal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.StartDate()).NotTo(BeNil())
			Expect(writtenGoal.StartDate().Format("2006-01-02")).To(Equal("2025-06-15"))
		})
	})

	Context("setting defer_date field", func() {
		BeforeEach(func() {
			key = "defer_date"
			value = "2026-04-01"
		})

		It("sets defer_date and calls WriteGoal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.DeferDate()).NotTo(BeNil())
			Expect(writtenGoal.DeferDate().Format("2006-01-02")).To(Equal("2026-04-01"))
		})
	})

	Context("invalid date format", func() {
		BeforeEach(func() {
			key = "start_date"
			value = "2025-13-45"
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("invalid date format")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("setting a []string field", func() {
		BeforeEach(func() {
			key = "tags"
			value = "tag-a,tag-b"
		})

		It("sets the slice and calls WriteGoal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Tags()).To(Equal([]string{"tag-a", "tag-b"}))
		})
	})

	Context("setting nil slice with empty string", func() {
		BeforeEach(func() {
			key = "tags"
			value = ""
			goal.SetTags([]string{"old"})
		})

		It("sets tags to nil", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Tags()).To(BeNil())
		})
	})

	Context("unknown field stores as custom key and calls WriteGoal", func() {
		BeforeEach(func() {
			key = "nonexistent"
			value = "val"
		})

		It("stores the value and calls WriteGoal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})
	})

	Context("FindGoalByName fails", func() {
		BeforeEach(func() {
			key = "status"
			value = "active"
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find goal")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("WriteGoal fails", func() {
		BeforeEach(func() {
			key = "status"
			value = "active"
			mockGoalStorage.WriteGoalReturns(errors.New("write failed"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("write goal")))
		})
	})

	Context("goal at phase todo", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"phase": "todo", "status": "next"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		Context("setting phase planning", func() {
			BeforeEach(func() {
				key = "phase"
				value = "planning"
			})

			It("refuses and writes nothing", func() {
				Expect(err).To(MatchError(ContainSubstring("goal approve")))
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
				Expect(goal.Phase()).NotTo(BeNil())
				Expect(*goal.Phase()).To(Equal(domain.GoalPhaseTodo))
			})
		})

		Context("setting phase execution", func() {
			BeforeEach(func() {
				key = "phase"
				value = "execution"
			})

			It("allows the move and writes the goal", func() {
				Expect(err).To(BeNil())
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
				_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
				Expect(writtenGoal.Phase()).NotTo(BeNil())
				Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseExecution))
			})
		})

		Context("setting a non-phase key", func() {
			BeforeEach(func() {
				key = "priority"
				value = "2"
			})

			It("allows the write", func() {
				Expect(err).To(BeNil())
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
				_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
				Expect(writtenGoal.Priority()).To(Equal(domain.Priority(2)))
			})
		})
	})

	Context("goal with no phase key", func() {
		BeforeEach(func() {
			key = "phase"
			value = "planning"
		})

		It("stays exempt from the refusal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})
	})

	Context("goal at phase planning", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"phase": "planning"},
				domain.FileMetadata{Name: goalName},
				domain.Content(""),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			key = "phase"
			value = "planning"
		})

		It("is not guarded", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})
	})
})

var _ = Describe("NewGoalClearOperation", func() {
	var (
		ctx             context.Context
		err             error
		clearOp         ops.EntityClearOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		goalName        string
		key             string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		clearOp = ops.NewGoalClearOperation(mockGoalStorage)
		vaultPath = "/path/to/vault"
		goalName = "my-goal"

		startDate := libtime.DateOrDateTime(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
		goal = domain.NewGoal(
			map[string]any{
				"status":   "active",
				"assignee": "alice",
				"tags":     []string{"urgent"},
			},
			domain.FileMetadata{Name: goalName},
			domain.Content(""),
		)
		goal.SetStartDate(&startDate)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
		mockGoalStorage.WriteGoalReturns(nil)
	})

	JustBeforeEach(func() {
		err = clearOp.Execute(ctx, vaultPath, goalName, key)
	})

	Context("clearing string field", func() {
		BeforeEach(func() {
			key = "assignee"
		})

		It("sets the field to empty string", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Assignee()).To(Equal(""))
		})
	})

	Context("clearing pointer field", func() {
		BeforeEach(func() {
			key = "start_date"
		})

		It("sets the field to nil", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.StartDate()).To(BeNil())
		})
	})

	Context("clearing defer_date field", func() {
		BeforeEach(func() {
			key = "defer_date"
			t := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
			dd := libtime.DateOrDateTime(t)
			goal.SetDeferDate(&dd)
		})

		It("sets defer_date to nil", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.DeferDate()).To(BeNil())
		})
	})

	Context("clearing slice field", func() {
		BeforeEach(func() {
			key = "tags"
		})

		It("sets the field to nil", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Tags()).To(BeNil())
		})
	})

	Context("clearing unknown field is a no-op that still calls WriteGoal", func() {
		BeforeEach(func() {
			key = "nonexistent"
		})

		It("calls WriteGoal without error", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})
	})
})

var _ = Describe("NewGoalListAddOperation", func() {
	var (
		ctx             context.Context
		err             error
		addOp           ops.EntityListAddOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		goalName        string
		field           string
		value           string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		addOp = ops.NewGoalListAddOperation(mockGoalStorage)
		vaultPath = "/path/to/vault"
		goalName = "my-goal"

		goal = domain.NewGoal(
			map[string]any{
				"status": "active",
				"tags":   []string{"existing"},
			},
			domain.FileMetadata{Name: goalName},
			domain.Content(""),
		)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
		mockGoalStorage.WriteGoalReturns(nil)
	})

	JustBeforeEach(func() {
		err = addOp.Execute(ctx, vaultPath, goalName, field, value)
	})

	Context("successfully adding value to tags field", func() {
		BeforeEach(func() {
			field = "tags"
			value = "new-tag"
		})

		It("calls FindGoalByName and WriteGoal with updated tags", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.FindGoalByNameCallCount()).To(Equal(1))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Tags()).To(ContainElement("new-tag"))
			Expect(writtenGoal.Tags()).To(ContainElement("existing"))
		})
	})

	Context("successfully adding a topic to the topics field", func() {
		BeforeEach(func() {
			field = "topics"
			value = "[[My Topic]]"
		})

		It("appends the topic and writes the goal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Topics()).To(Equal([]string{"[[My Topic]]"}))
		})

	})

	Context("the goal already declares a topic", func() {
		BeforeEach(func() {
			goal.SetTopics([]string{"[[Existing Topic]]"})
			field = "topics"
			value = "[[My Topic]]"
		})

		It("keeps the existing topic alongside the new one", func() {
			Expect(err).To(BeNil())
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Topics()).To(Equal([]string{"[[Existing Topic]]", "[[My Topic]]"}))
		})
	})

	Context("value already in list", func() {
		BeforeEach(func() {
			field = "tags"
			value = "existing"
		})

		It("returns error containing 'already exists' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("already exists")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("field is scalar (not a list)", func() {
		BeforeEach(func() {
			field = "status"
			value = "active"
		})

		It("returns error containing 'not a list field' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "nonexistent"
			value = "val"
		})

		It("returns error containing 'unknown field' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("FindGoalByName fails", func() {
		BeforeEach(func() {
			field = "tags"
			value = "new-tag"
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find goal")))
		})
	})

	Context("WriteGoal fails", func() {
		BeforeEach(func() {
			field = "tags"
			value = "new-tag"
			mockGoalStorage.WriteGoalReturns(errors.New("write failed"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("write goal")))
		})
	})
})

var _ = Describe("NewGoalListRemoveOperation", func() {
	var (
		ctx             context.Context
		err             error
		removeOp        ops.EntityListRemoveOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		goalName        string
		field           string
		value           string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		removeOp = ops.NewGoalListRemoveOperation(mockGoalStorage)
		vaultPath = "/path/to/vault"
		goalName = "my-goal"

		goal = domain.NewGoal(
			map[string]any{
				"status": "active",
				"tags":   []string{"existing", "other"},
			},
			domain.FileMetadata{Name: goalName},
			domain.Content(""),
		)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
		mockGoalStorage.WriteGoalReturns(nil)
	})

	JustBeforeEach(func() {
		err = removeOp.Execute(ctx, vaultPath, goalName, field, value)
	})

	Context("successfully removing value from tags field", func() {
		BeforeEach(func() {
			field = "tags"
			value = "existing"
		})

		It("calls WriteGoal with updated tags", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Tags()).NotTo(ContainElement("existing"))
			Expect(writtenGoal.Tags()).To(ContainElement("other"))
		})
	})

	Context("removing the only topic from the topics field", func() {
		BeforeEach(func() {
			goal.SetTopics([]string{"[[My Topic]]"})
			field = "topics"
			value = "[[My Topic]]"
		})

		It("empties the list and writes the goal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Topics()).To(BeEmpty())
		})
	})

	Context("removing one of two topics", func() {
		BeforeEach(func() {
			goal.SetTopics([]string{"[[My Topic]]", "[[Other Topic]]"})
			field = "topics"
			value = "[[My Topic]]"
		})

		It("keeps the other topic", func() {
			Expect(err).To(BeNil())
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Topics()).To(Equal([]string{"[[Other Topic]]"}))
		})
	})

	Context("value not in list", func() {
		BeforeEach(func() {
			field = "tags"
			value = "absent"
		})

		It("returns error containing 'not found' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("not found")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("field is scalar (not a list)", func() {
		BeforeEach(func() {
			field = "status"
			value = "active"
		})

		It("returns error containing 'not a list field' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "nonexistent"
			value = "val"
		})

		It("returns error containing 'unknown field' and does not call WriteGoal", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("FindGoalByName fails", func() {
		BeforeEach(func() {
			field = "tags"
			value = "existing"
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find goal")))
		})
	})

	Context("WriteGoal fails", func() {
		BeforeEach(func() {
			field = "tags"
			value = "existing"
			mockGoalStorage.WriteGoalReturns(errors.New("write failed"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("write goal")))
		})
	})
})

var _ = Describe("NewTaskListAddOperation", func() {
	var (
		ctx             context.Context
		err             error
		addOp           ops.EntityListAddOperation
		mockTaskStorage *mocks.TaskStorage
		vaultPath       string
		taskName        string
		field           string
		value           string
		task            *domain.Task
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		addOp = ops.NewTaskListAddOperation(mockTaskStorage)
		vaultPath = "/path/to/vault"
		taskName = "my-task"

		task = func() *domain.Task {
			t := domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			t.SetGoals([]string{"existing-goal"})
			return t
		}()
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
	})

	JustBeforeEach(func() {
		err = addOp.Execute(ctx, vaultPath, taskName, field, value)
	})

	Context("successfully adding value to goals field", func() {
		BeforeEach(func() {
			field = "goals"
			value = "new-goal"
		})

		It("calls FindTaskByName and WriteTask with updated goals", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.FindTaskByNameCallCount()).To(Equal(1))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Goals()).To(ContainElement("new-goal"))
			Expect(writtenTask.Goals()).To(ContainElement("existing-goal"))
		})
	})

	Context("value already in list", func() {
		BeforeEach(func() {
			field = "goals"
			value = "existing-goal"
		})

		It("returns error containing 'already exists' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("already exists")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("field is scalar (not a list)", func() {
		BeforeEach(func() {
			field = "status"
			value = "todo"
		})

		It("returns error containing 'not a list field' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "nonexistent"
			value = "val"
		})

		It("returns error containing 'unknown field' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("FindTaskByName fails", func() {
		BeforeEach(func() {
			field = "goals"
			value = "new-goal"
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find task")))
		})
	})

	Context("WriteTask fails", func() {
		BeforeEach(func() {
			field = "goals"
			value = "new-goal"
			mockTaskStorage.WriteTaskReturns(errors.New("write failed"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("write task")))
		})
	})
})

var _ = Describe("NewTaskListRemoveOperation", func() {
	var (
		ctx             context.Context
		err             error
		removeOp        ops.EntityListRemoveOperation
		mockTaskStorage *mocks.TaskStorage
		vaultPath       string
		taskName        string
		field           string
		value           string
		task            *domain.Task
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		removeOp = ops.NewTaskListRemoveOperation(mockTaskStorage)
		vaultPath = "/path/to/vault"
		taskName = "my-task"

		task = func() *domain.Task {
			t := domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			t.SetGoals([]string{"goal-a", "goal-b"})
			return t
		}()
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
	})

	JustBeforeEach(func() {
		err = removeOp.Execute(ctx, vaultPath, taskName, field, value)
	})

	Context("successfully removing value from goals field", func() {
		BeforeEach(func() {
			field = "goals"
			value = "goal-a"
		})

		It("calls WriteTask with updated goals", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Goals()).NotTo(ContainElement("goal-a"))
			Expect(writtenTask.Goals()).To(ContainElement("goal-b"))
		})
	})

	Context("value not in list", func() {
		BeforeEach(func() {
			field = "goals"
			value = "absent"
		})

		It("returns error containing 'not found' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("not found")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("field is scalar (not a list)", func() {
		BeforeEach(func() {
			field = "status"
			value = "todo"
		})

		It("returns error containing 'not a list field' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "nonexistent"
			value = "val"
		})

		It("returns error containing 'unknown field' and does not call WriteTask", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("FindTaskByName fails", func() {
		BeforeEach(func() {
			field = "goals"
			value = "goal-a"
			mockTaskStorage.FindTaskByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find task")))
		})
	})

	Context("WriteTask fails", func() {
		BeforeEach(func() {
			field = "goals"
			value = "goal-a"
			mockTaskStorage.WriteTaskReturns(errors.New("write failed"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("write task")))
		})
	})
})

var _ = Describe("NewGoalShowOperation", func() {
	var (
		ctx             context.Context
		err             error
		result          ops.EntityShowResult
		showOp          ops.EntityShowOperation
		mockGoalStorage *mocks.GoalStorage
		vaultPath       string
		vaultName       string
		goalName        string
		goal            *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		showOp = ops.NewGoalShowOperation(mockGoalStorage)
		vaultPath = "/path/to/vault"
		vaultName = "my-vault"
		goalName = "my-goal"

		goal = domain.NewGoal(
			map[string]any{
				"status":    "active",
				"page_type": "goal",
				"theme":     "health",
				"tags":      []string{"important"},
			},
			domain.FileMetadata{Name: goalName, FilePath: "/vault/Goals/my-goal.md"},
			domain.Content("---\nstatus: active\n---\n"),
		)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
	})

	JustBeforeEach(func() {
		result, err = showOp.Execute(ctx, vaultPath, vaultName, goalName)
	})

	Context("success", func() {
		It("succeeds without error", func() {
			Expect(err).To(BeNil())
		})

		It("returns the goal name", func() {
			Expect(result.Name).To(Equal(goalName))
		})

		It("returns the vault name", func() {
			Expect(result.Vault).To(Equal(vaultName))
		})

		It("returns fields", func() {
			Expect(result.Fields).NotTo(BeEmpty())
		})

		It("returns field order", func() {
			Expect(result.FieldOrder).NotTo(BeEmpty())
		})
	})

	Context("find fails", func() {
		BeforeEach(func() {
			mockGoalStorage.FindGoalByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error", func() {
			Expect(err).To(MatchError(ContainSubstring("find goal")))
		})
	})
})

var _ = Describe("NewTopicGetOperation", func() {
	var (
		ctx              context.Context
		err              error
		result           string
		getOp            ops.EntityGetOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		key              string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		getOp = ops.NewTopicGetOperation(mockTopicStorage)
		vaultPath = "/path/to/vault"
		topicName = "my-topic"

		topic = domain.NewTopic(
			map[string]any{
				"status":    "in_progress",
				"page_type": "topic",
				"phase":     "planning",
				"assignee":  "alice",
				"tags":      []string{"attention", "routing"},
			},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content("---\nstatus: in_progress\n---\n"),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
	})

	JustBeforeEach(func() {
		result, err = getOp.Execute(ctx, vaultPath, topicName, key)
	})

	Context("getting the status field", func() {
		BeforeEach(func() {
			key = "status"
		})

		It("returns the status value", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("in_progress"))
		})
	})

	Context("getting the phase field", func() {
		BeforeEach(func() {
			key = "phase"
		})

		It("returns the raw on-disk phase value", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("planning"))
		})
	})

	Context("getting the phase field when the page carries none", func() {
		BeforeEach(func() {
			key = "phase"
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("returns an empty string with no error and no default substituted", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})

		It("leaves the phase key absent from the topic", func() {
			Expect(topic.Keys()).NotTo(ContainElement("phase"))
		})
	})

	Context("getting a non-canonical phase value", func() {
		BeforeEach(func() {
			key = "phase"
			topic = domain.NewTopic(
				map[string]any{"phase": "whatever-the-vault-holds"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("surfaces the raw string without rejecting the page", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("whatever-the-vault-holds"))
		})
	})

	Context("getting the tags field", func() {
		BeforeEach(func() {
			key = "tags"
		})

		It("returns comma-joined tags", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal("attention,routing"))
		})
	})

	Context("getting an unset optional field", func() {
		BeforeEach(func() {
			key = "defer_date"
		})

		It("returns an empty string with no error", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})
	})

	Context("unknown key", func() {
		BeforeEach(func() {
			key = "xyz"
		})

		It("returns an empty string with no error", func() {
			Expect(err).To(BeNil())
			Expect(result).To(Equal(""))
		})
	})

	Context("FindTopicByName fails", func() {
		BeforeEach(func() {
			key = "status"
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})
})

var _ = Describe("NewTopicSetOperation", func() {
	var (
		ctx              context.Context
		err              error
		setOp            ops.EntitySetOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		key              string
		value            string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		setOp = ops.NewTopicSetOperation(mockTopicStorage, libtime.NewCurrentDateTime(), "")
		vaultPath = "/path/to/vault"
		topicName = "my-topic"
		key = "status"
		value = "in_progress"

		topic = domain.NewTopic(
			map[string]any{"status": "backlog"},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content(""),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
		mockTopicStorage.WriteTopicReturns(nil)
	})

	JustBeforeEach(func() {
		err = setOp.Execute(ctx, vaultPath, topicName, key, value, "", "", "")
	})

	Context("setting a string field", func() {
		It("sets the field and calls WriteTopic", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal("in_progress"))
		})
	})

	Context("setting the phase field", func() {
		BeforeEach(func() {
			key = "phase"
			value = "planning"
		})

		It("stores the value verbatim", func() {
			Expect(err).To(BeNil())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("phase")).To(Equal("planning"))
		})
	})

	Context("setting each canonical phase value", func() {
		DescribeTableSubtree("accepts each canonical topic phase value",
			func(canonical string) {
				BeforeEach(func() {
					key = "phase"
					value = canonical
				})

				It("writes the canonical phase", func() {
					Expect(err).To(BeNil())
					Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
					_, written := mockTopicStorage.WriteTopicArgsForCall(0)
					Expect(written.GetField("phase")).To(Equal(canonical))
				})
			},
			Entry("todo", "todo"),
			Entry("planning", "planning"),
			Entry("execution", "execution"),
			Entry("ai_review", "ai_review"),
			Entry("human_review", "human_review"),
			Entry("done", "done"),
		)
	})

	Context("setting an invalid phase value", func() {
		Context("a non-canonical value", func() {
			BeforeEach(func() {
				key = "phase"
				value = "bogus"
			})

			It("rejects a non-canonical value and does not write", func() {
				Expect(err).To(MatchError(ContainSubstring("unknown topic phase 'bogus'")))
				Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
			})
		})

		Context("the task-only phase in_progress", func() {
			BeforeEach(func() {
				key = "phase"
				value = "in_progress"
			})

			It("rejects the task-only phase in_progress", func() {
				Expect(err).To(MatchError(ContainSubstring("unknown topic phase")))
				Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
			})
		})
	})

	Context("setting defer_date with an ISO date", func() {
		BeforeEach(func() {
			key = "defer_date"
			value = "2026-12-31"
		})

		It("sets defer_date and calls WriteTopic", func() {
			Expect(err).To(BeNil())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.DeferDate()).NotTo(BeNil())
			Expect(
				written.DeferDate().Time(),
			).To(Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)))
		})
	})

	Context("setting defer_date with an invalid date", func() {
		BeforeEach(func() {
			key = "defer_date"
			value = "not-a-date"
		})

		It("returns an error and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("set field \"defer_date\"")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("setting an unknown field stores it as a custom key", func() {
		BeforeEach(func() {
			key = "custom_field"
			value = "custom-value"
		})

		It("stores the value and calls WriteTopic", func() {
			Expect(err).To(BeNil())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("custom_field")).To(Equal("custom-value"))
		})
	})

	Context("reason and gateSuccessor are ignored", func() {
		It("writes no close-out fields", func() {
			Expect(err).To(BeNil())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("aborted_reason")).To(Equal(""))
			Expect(written.GetField("gate_successor")).To(Equal(""))
		})
	})

	Context("FindTopicByName fails", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})

	Context("WriteTopic fails", func() {
		BeforeEach(func() {
			mockTopicStorage.WriteTopicReturns(errors.New("write failed"))
		})

		It("returns an error wrapped with write topic", func() {
			Expect(err).To(MatchError(ContainSubstring("write topic")))
		})
	})

	Context("topic at phase todo", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"phase": "todo", "status": "next"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		Context("setting phase planning", func() {
			BeforeEach(func() {
				key = "phase"
				value = "planning"
			})

			It("refuses and writes nothing", func() {
				Expect(err).To(MatchError(ContainSubstring("topic approve")))
				Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
				Expect(topic.Phase()).NotTo(BeNil())
				Expect(*topic.Phase()).To(Equal(domain.TopicPhaseTodo))
			})
		})

		Context("setting phase execution", func() {
			BeforeEach(func() {
				key = "phase"
				value = "execution"
			})

			It("allows the move and writes the topic", func() {
				Expect(err).To(BeNil())
				Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
				_, written := mockTopicStorage.WriteTopicArgsForCall(0)
				Expect(written.GetField("phase")).To(Equal("execution"))
			})
		})

		Context("setting a non-phase key", func() {
			BeforeEach(func() {
				key = "priority"
				value = "2"
			})

			It("allows the write", func() {
				Expect(err).To(BeNil())
				Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
				_, written := mockTopicStorage.WriteTopicArgsForCall(0)
				Expect(written.GetField("priority")).To(Equal("2"))
			})
		})
	})

	Context("topic with no phase key", func() {
		BeforeEach(func() {
			key = "phase"
			value = "planning"
		})

		It("stays exempt from the refusal", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
		})
	})

	Context("topic at phase planning", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"phase": "planning"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
			key = "phase"
			value = "planning"
		})

		It("is not guarded", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
		})
	})
})

var _ = Describe("NewTopicClearOperation", func() {
	var (
		ctx              context.Context
		err              error
		clearOp          ops.EntityClearOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		key              string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		clearOp = ops.NewTopicClearOperation(mockTopicStorage)
		vaultPath = "/path/to/vault"
		topicName = "my-topic"
		key = "status"

		topic = domain.NewTopic(
			map[string]any{"status": "in_progress", "assignee": "alice"},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content(""),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
		mockTopicStorage.WriteTopicReturns(nil)
	})

	JustBeforeEach(func() {
		err = clearOp.Execute(ctx, vaultPath, topicName, key)
	})

	Context("clearing a string field", func() {
		It("removes the key and calls WriteTopic", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal(""))
			Expect(written.Keys()).NotTo(ContainElement("status"))
		})
	})

	Context("clearing the phase field", func() {
		BeforeEach(func() {
			key = "phase"
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress", "phase": "planning"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("removes the phase key entirely", func() {
			Expect(err).To(BeNil())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.Keys()).NotTo(ContainElement("phase"))
		})
	})

	Context("clearing an unknown field is a no-op that still calls WriteTopic", func() {
		BeforeEach(func() {
			key = "nonexistent"
		})

		It("calls WriteTopic without error", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
		})
	})

	Context("FindTopicByName fails", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})

	Context("WriteTopic fails", func() {
		BeforeEach(func() {
			mockTopicStorage.WriteTopicReturns(errors.New("write failed"))
		})

		It("returns an error wrapped with write topic", func() {
			Expect(err).To(MatchError(ContainSubstring("write topic")))
		})
	})
})

var _ = Describe("NewTopicListAddOperation", func() {
	var (
		ctx              context.Context
		err              error
		addOp            ops.EntityListAddOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		field            string
		value            string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		addOp = ops.NewTopicListAddOperation(mockTopicStorage)
		vaultPath = "/path/to/vault"
		topicName = "my-topic"
		field = "tags"
		value = "new-tag"

		topic = domain.NewTopic(
			map[string]any{"status": "in_progress", "tags": []string{"existing"}},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content(""),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
		mockTopicStorage.WriteTopicReturns(nil)
	})

	JustBeforeEach(func() {
		err = addOp.Execute(ctx, vaultPath, topicName, field, value)
	})

	Context("adding a value to the tags field", func() {
		It("calls FindTopicByName and WriteTopic with updated tags", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.FindTopicByNameCallCount()).To(Equal(1))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.Tags()).To(ConsistOf("existing", "new-tag"))
		})
	})

	Context("value already in the list", func() {
		BeforeEach(func() {
			value = "existing"
		})

		It("returns an error containing 'already exists' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("already exists")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("field is a scalar (not a list)", func() {
		BeforeEach(func() {
			field = "phase"
			value = "planning"
		})

		It("returns an error containing 'not a list field' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "goals"
			value = "some-goal"
		})

		It("returns an error containing 'unknown field' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("FindTopicByName fails", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})

	Context("WriteTopic fails", func() {
		BeforeEach(func() {
			mockTopicStorage.WriteTopicReturns(errors.New("write failed"))
		})

		It("returns an error wrapped with write topic", func() {
			Expect(err).To(MatchError(ContainSubstring("write topic")))
		})
	})
})

var _ = Describe("NewTopicListRemoveOperation", func() {
	var (
		ctx              context.Context
		err              error
		removeOp         ops.EntityListRemoveOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		field            string
		value            string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		removeOp = ops.NewTopicListRemoveOperation(mockTopicStorage)
		vaultPath = "/path/to/vault"
		topicName = "my-topic"
		field = "tags"
		value = "existing"

		topic = domain.NewTopic(
			map[string]any{"status": "in_progress", "tags": []string{"existing", "keep"}},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content(""),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
		mockTopicStorage.WriteTopicReturns(nil)
	})

	JustBeforeEach(func() {
		err = removeOp.Execute(ctx, vaultPath, topicName, field, value)
	})

	Context("removing a value from the tags field", func() {
		It("calls WriteTopic with the remaining tags", func() {
			Expect(err).To(BeNil())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.Tags()).To(ConsistOf("keep"))
		})
	})

	Context("value not in the list", func() {
		BeforeEach(func() {
			value = "absent"
		})

		It("returns an error containing 'not found' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("not found")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("field is a scalar (not a list)", func() {
		BeforeEach(func() {
			field = "status"
			value = "in_progress"
		})

		It("returns an error containing 'not a list field' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("not a list field")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("unknown field", func() {
		BeforeEach(func() {
			field = "nonexistent"
			value = "val"
		})

		It("returns an error containing 'unknown field' and does not call WriteTopic", func() {
			Expect(err).To(MatchError(ContainSubstring("unknown field")))
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("FindTopicByName fails", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})

	Context("WriteTopic fails", func() {
		BeforeEach(func() {
			mockTopicStorage.WriteTopicReturns(errors.New("write failed"))
		})

		It("returns an error wrapped with write topic", func() {
			Expect(err).To(MatchError(ContainSubstring("write topic")))
		})
	})
})

var _ = Describe("NewTopicShowOperation", func() {
	var (
		ctx              context.Context
		err              error
		result           ops.EntityShowResult
		showOp           ops.EntityShowOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		vaultName        string
		topicName        string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		showOp = ops.NewTopicShowOperation(mockTopicStorage)
		vaultPath = "/path/to/vault"
		vaultName = "my-vault"
		topicName = "my-topic"

		topic = domain.NewTopic(
			map[string]any{
				"status":    "in_progress",
				"page_type": "topic",
				"phase":     "planning",
				"tags":      []string{"attention"},
			},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			domain.Content("---\nstatus: in_progress\n---\n"),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
	})

	JustBeforeEach(func() {
		result, err = showOp.Execute(ctx, vaultPath, vaultName, topicName)
	})

	Context("success", func() {
		It("succeeds without error", func() {
			Expect(err).To(BeNil())
		})

		It("returns the topic name", func() {
			Expect(result.Name).To(Equal(topicName))
		})

		It("returns the vault name", func() {
			Expect(result.Vault).To(Equal(vaultName))
		})

		It("returns the file path and content", func() {
			Expect(result.FilePath).To(Equal("/vault/Topics/my-topic.md"))
			Expect(result.Content).To(Equal("---\nstatus: in_progress\n---\n"))
		})

		It("returns fields including the raw phase value", func() {
			Expect(result.Fields).NotTo(BeEmpty())
			Expect(result.Fields["phase"]).To(Equal("planning"))
			Expect(result.FieldOrder).To(ContainElement("phase"))
		})
	})

	Context("when the page carries no phase line", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("omits the phase key entirely rather than emitting it empty", func() {
			Expect(err).To(BeNil())
			Expect(result.Fields).To(HaveKey("status"))
			_, ok := result.Fields["phase"]
			Expect(ok).To(BeFalse())
			Expect(result.FieldOrder).NotTo(ContainElement("phase"))
		})
	})

	Context("when the page carries a non-canonical phase value", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"phase": "whatever-the-vault-holds"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("surfaces the raw string without rejecting the page", func() {
			Expect(err).To(BeNil())
			Expect(result.Fields["phase"]).To(Equal("whatever-the-vault-holds"))
		})
	})

	Context("find fails", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, errors.New("not found"))
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).To(MatchError(ContainSubstring("find topic")))
		})
	})
})

// The goal flag contract mirrors the task flag contract: the flag is stored as
// a real YAML boolean and its provenance is composed onto the same map and
// persisted by the operation's single WriteGoal, so the serialized file — not
// just the in-memory map — carries the unquoted boolean and the attribution.
var _ = Describe("NewGoalSetOperation flag provenance", func() {
	var (
		ctx       context.Context
		err       error
		setOp     ops.EntitySetOperation
		clearOp   ops.EntityClearOperation
		pinned    libtime.CurrentDateTime
		vaultPath string
		goalsDir  string
		goalPath  string
	)

	const goalFixture = `---
status: in_progress
page_type: goal
---
body line
`

	BeforeEach(func() {
		ctx = context.Background()
		pinned = libtime.NewCurrentDateTime()
		pinned.SetNow(libtimetest.ParseDateTime("2026-09-30T08:00:00Z"))

		vaultPath, err = os.MkdirTemp("", "vault-goal-flag-*")
		Expect(err).NotTo(HaveOccurred())
		goalsDir = filepath.Join(vaultPath, "23 Goals")
		Expect(os.MkdirAll(goalsDir, 0755)).To(Succeed())
		goalPath = filepath.Join(goalsDir, "Alpha.md")
		Expect(os.WriteFile(goalPath, []byte(goalFixture), 0600)).To(Succeed())

		cfg := &storage.Config{GoalsDir: "23 Goals"}
		goalStore := storage.NewGoalStorage(cfg)
		setOp = ops.NewGoalSetOperation(goalStore, pinned, "")
		clearOp = ops.NewGoalClearOperation(goalStore)
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	read := func() string {
		raw, readErr := os.ReadFile(goalPath)
		Expect(readErr).NotTo(HaveOccurred())
		return string(raw)
	}

	It("writes flag true as an unquoted boolean", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("flag: true"))
		Expect(out).NotTo(ContainSubstring(`flag: "true"`))
	})

	It("writes flag false as an unquoted boolean", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "false", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("flag: false"))
		Expect(out).NotTo(ContainSubstring(`flag: "false"`))
	})

	It("records the actor and a parseable instant in the same write", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("flag_set_by: operator"))
		Expect(out).To(ContainSubstring("flag_set_at: 2026-09-30T08:00:00Z"))
		Expect(out).NotTo(ContainSubstring(`flag_set_at: "2026-09-30T08:00:00Z"`))

		var parsed map[string]any
		Expect(yaml.Unmarshal([]byte(out), &parsed)).To(Succeed())
		_, ok := parsed["flag_set_at"].(time.Time)
		Expect(ok).To(BeTrue())
	})

	It("refuses a blank actor on a truthy flag and leaves the file byte-identical", func() {
		before := read()

		err = setOp.Execute(ctx, vaultPath, "Alpha", "flag", "true", "", "", "")

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("flag_set_by"))
		Expect(read()).To(Equal(before))
	})

	It("refuses a direct provenance write and names the goal verb", func() {
		before := read()

		err = setOp.Execute(ctx, vaultPath, "Alpha", "flag_set_by", "someone", "", "", "operator")

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("goal set"))
		Expect(read()).To(Equal(before))
	})

	It("removes the flag and both provenance keys on clear", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())
		Expect(read()).To(ContainSubstring("flag_set_by: operator"))

		Expect(clearOp.Execute(ctx, vaultPath, "Alpha", "flag")).To(Succeed())

		out := read()
		Expect(out).NotTo(ContainSubstring("flag:"))
		Expect(out).NotTo(ContainSubstring("flag_set_by"))
		Expect(out).NotTo(ContainSubstring("flag_set_at"))
	})

	It("promotes a next goal to in_progress on a truthy flag", func() {
		Expect(os.WriteFile(goalPath, []byte(`---
status: next
page_type: goal
---
body line
`), 0600)).To(Succeed())

		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("status: in_progress"))
		Expect(out).To(ContainSubstring("flag_set_by: operator"))
	})

	It("promotes a backlog goal to in_progress on a truthy flag", func() {
		Expect(os.WriteFile(goalPath, []byte(`---
status: backlog
page_type: goal
---
body line
`), 0600)).To(Succeed())

		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		Expect(read()).To(ContainSubstring("status: in_progress"))
	})

	It("leaves a completed goal at completed on a truthy flag", func() {
		Expect(os.WriteFile(goalPath, []byte(`---
status: completed
page_type: goal
---
body line
`), 0600)).To(Succeed())

		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		Expect(read()).To(ContainSubstring("status: completed"))
	})

	It("round-trips a non-boolean goal field unchanged", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "phase", "execution", "", "", "",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("phase: execution"))
		Expect(strings.Count(out, "phase:")).To(Equal(1))
	})
})

// The topic flag contract mirrors the goal one: the flag is a real YAML boolean
// and its provenance (flag_set_by, flag_set_at) is composed onto the same map
// and persisted by the operation's single WriteTopic. Without it the Vault UI's
// topic flag toggle writes an unattributed flag that every provenance-gated
// reader refuses.
var _ = Describe("NewTopicSetOperation flag provenance", func() {
	var (
		ctx       context.Context
		err       error
		setOp     ops.EntitySetOperation
		clearOp   ops.EntityClearOperation
		pinned    libtime.CurrentDateTime
		vaultPath string
		topicPath string
	)

	const topicFixture = `---
status: in_progress
page_type: topic
---
body line
`

	BeforeEach(func() {
		ctx = context.Background()
		pinned = libtime.NewCurrentDateTime()
		pinned.SetNow(libtimetest.ParseDateTime("2026-09-30T08:00:00Z"))

		vaultPath, err = os.MkdirTemp("", "vault-topic-flag-*")
		Expect(err).NotTo(HaveOccurred())
		topicsDir := filepath.Join(vaultPath, "23 Topics")
		Expect(os.MkdirAll(topicsDir, 0755)).To(Succeed())
		topicPath = filepath.Join(topicsDir, "Alpha.md")
		Expect(os.WriteFile(topicPath, []byte(topicFixture), 0600)).To(Succeed())

		topicStore := storage.NewTopicStorage(&storage.Config{TopicsDir: "23 Topics"})
		setOp = ops.NewTopicSetOperation(topicStore, pinned, "")
		clearOp = ops.NewTopicClearOperation(topicStore)
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	read := func() string {
		raw, readErr := os.ReadFile(topicPath)
		Expect(readErr).NotTo(HaveOccurred())
		return string(raw)
	}

	It("records the actor and a parseable instant next to an unquoted boolean flag", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("flag: true"))
		Expect(out).NotTo(ContainSubstring(`flag: "true"`))
		Expect(out).To(ContainSubstring("flag_set_by: operator"))
		Expect(out).To(ContainSubstring("flag_set_at: 2026-09-30T08:00:00Z"))

		var parsed map[string]any
		Expect(yaml.Unmarshal([]byte(out), &parsed)).To(Succeed())
		_, ok := parsed["flag_set_at"].(time.Time)
		Expect(ok).To(BeTrue())
	})

	It("refuses a blank actor on a truthy flag and leaves the file byte-identical", func() {
		before := read()

		err = setOp.Execute(ctx, vaultPath, "Alpha", "flag", "true", "", "", "")

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("flag_set_by"))
		Expect(read()).To(Equal(before))
	})

	It("refuses a direct provenance write and names the topic verb", func() {
		before := read()

		err = setOp.Execute(ctx, vaultPath, "Alpha", "flag_set_by", "someone", "", "", "operator")

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("topic set"))
		Expect(read()).To(Equal(before))
	})

	It("removes the provenance keys when the flag is set false", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "false", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("flag: false"))
		Expect(out).NotTo(ContainSubstring("flag_set_by"))
		Expect(out).NotTo(ContainSubstring("flag_set_at"))
	})

	It("leaves a next topic at next on a truthy flag", func() {
		Expect(os.WriteFile(topicPath, []byte(`---
status: next
page_type: topic
---
body line
`), 0600)).To(Succeed())

		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		out := read()
		Expect(out).To(ContainSubstring("status: next"))
		Expect(out).To(ContainSubstring("flag_set_by: operator"))
	})

	It("removes the flag and both provenance keys on clear", func() {
		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "flag", "true", "", "", "operator",
		)).To(Succeed())

		Expect(clearOp.Execute(ctx, vaultPath, "Alpha", "flag")).To(Succeed())

		out := read()
		Expect(out).NotTo(ContainSubstring("flag:"))
		Expect(out).NotTo(ContainSubstring("flag_set_by"))
		Expect(out).NotTo(ContainSubstring("flag_set_at"))
	})
})
