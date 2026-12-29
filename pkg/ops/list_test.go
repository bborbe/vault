// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"encoding/json"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("ListOperation", func() {
	var ctx context.Context
	var err error
	var listOp ops.ListOperation
	var mockPageStorage *mocks.PageStorage
	var vaultPath string
	var pagesDir string
	var statusFilters []string
	var showAll bool
	var assigneeFilter string
	var goalFilter string
	var tasks []*domain.Page

	BeforeEach(func() {
		ctx = context.Background()
		mockPageStorage = &mocks.PageStorage{}
		listOp = ops.NewListOperation(mockPageStorage)
		vaultPath = "/path/to/vault"
		pagesDir = "Tasks"
		statusFilters = nil
		showAll = false
		assigneeFilter = ""
		goalFilter = ""

		// Default: return some test tasks
		tasks = []*domain.Page{
			domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task A"},
				domain.Content(""),
			),
			domain.NewPage(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: "Task B"},
				domain.Content(""),
			),
			domain.NewPage(
				map[string]any{"status": "completed"},
				domain.FileMetadata{Name: "Task C"},
				domain.Content(""),
			),
			domain.NewPage(
				map[string]any{"status": "hold"},
				domain.FileMetadata{Name: "Task D"},
				domain.Content(""),
			),
		}
		mockPageStorage.ListPagesReturns(tasks, nil)
	})

	JustBeforeEach(func() {
		_, err = listOp.Execute(
			ctx,
			vaultPath,
			"test-vault",
			pagesDir,
			statusFilters,
			showAll,
			assigneeFilter,
			goalFilter,
			false,
		)
	})

	Context("success", func() {
		Context("with default filter (no flags)", func() {
			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("calls ListPages", func() {
				Expect(mockPageStorage.ListPagesCallCount()).To(Equal(1))
				actualCtx, actualVaultPath, actualPagesDir := mockPageStorage.ListPagesArgsForCall(
					0,
				)
				Expect(actualCtx).To(Equal(ctx))
				Expect(actualVaultPath).To(Equal(vaultPath))
				Expect(actualPagesDir).To(Equal(pagesDir))
			})
		})

		Context("with --status filter", func() {
			BeforeEach(func() {
				statusFilters = []string{"in_progress"}
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("calls ListPages", func() {
				Expect(mockPageStorage.ListPagesCallCount()).To(Equal(1))
			})
		})

		Context("with --status filter (case-insensitive)", func() {
			BeforeEach(func() {
				statusFilters = []string{"In_Progress"}
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("calls ListPages", func() {
				Expect(mockPageStorage.ListPagesCallCount()).To(Equal(1))
			})
		})

		Context("with --all flag", func() {
			BeforeEach(func() {
				showAll = true
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("calls ListPages", func() {
				Expect(mockPageStorage.ListPagesCallCount()).To(Equal(1))
			})

			Context(
				"with tasks of all statuses including backlog, completed, hold, aborted",
				func() {
					BeforeEach(func() {
						tasks = []*domain.Page{
							domain.NewPage(
								map[string]any{"status": "todo"},
								domain.FileMetadata{Name: "Task Todo"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "in_progress"},
								domain.FileMetadata{Name: "Task InProgress"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "completed"},
								domain.FileMetadata{Name: "Task Done"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "hold"},
								domain.FileMetadata{Name: "Task Deferred"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "backlog"},
								domain.FileMetadata{Name: "Task Backlog"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "completed"},
								domain.FileMetadata{Name: "Task Completed"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "hold"},
								domain.FileMetadata{Name: "Task Hold"},
								domain.Content(""),
							),
							domain.NewPage(
								map[string]any{"status": "aborted"},
								domain.FileMetadata{Name: "Task Aborted"},
								domain.Content(""),
							),
						}
						mockPageStorage.ListPagesReturns(tasks, nil)
					})

					It("returns no error and processes all task statuses", func() {
						Expect(err).To(BeNil())
					})
				},
			)
		})
	})

	Context("storage error", func() {
		BeforeEach(func() {
			mockPageStorage.ListPagesReturns(nil, ErrTest)
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})
	})

	Context("with --goal filter", func() {
		BeforeEach(func() {
			goalFilter = "Return to Live Trading"
			taskWithGoal := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task With Goal"},
				domain.Content(""),
			)
			taskWithGoal.SetGoals([]string{"Return to Live Trading"})
			taskWithOtherGoal := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task Without Goal"},
				domain.Content(""),
			)
			taskWithOtherGoal.SetGoals([]string{"Other Goal"})
			tasks = []*domain.Page{
				taskWithGoal,
				taskWithOtherGoal,
				domain.NewPage(
					map[string]any{"status": "todo"},
					domain.FileMetadata{Name: "Task No Goals"},
					domain.Content(""),
				),
			}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --goal filter and no matching tasks", func() {
		BeforeEach(func() {
			goalFilter = "Nonexistent Goal"
			taskA := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task A"},
				domain.Content(""),
			)
			taskA.SetGoals([]string{"Some Goal"})
			tasks = []*domain.Page{taskA}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --assignee filter (case-insensitive)", func() {
		BeforeEach(func() {
			assigneeFilter = "localclaw"
			taskMatch := domain.NewPage(
				map[string]any{"status": "todo", "assignee": "LocalClaw"},
				domain.FileMetadata{Name: "Task With Matching Assignee"},
				domain.Content(""),
			)
			taskDiff := domain.NewPage(
				map[string]any{"status": "todo", "assignee": "alice"},
				domain.FileMetadata{Name: "Task With Different Assignee"},
				domain.Content(""),
			)
			taskNoAssignee := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task Without Assignee"},
				domain.Content(""),
			)
			tasks = []*domain.Page{taskMatch, taskDiff, taskNoAssignee}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --assignee filter matching lowercase stored value", func() {
		BeforeEach(func() {
			assigneeFilter = "LocalClaw"
			taskLower := domain.NewPage(
				map[string]any{"status": "todo", "assignee": "localclaw"},
				domain.FileMetadata{Name: "Task With Lowercase Assignee"},
				domain.Content(""),
			)
			tasks = []*domain.Page{taskLower}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --assignee filter not matching different name", func() {
		BeforeEach(func() {
			assigneeFilter = "bob"
			taskAlice := domain.NewPage(
				map[string]any{"status": "todo", "assignee": "alice"},
				domain.FileMetadata{Name: "Task With Alice"},
				domain.Content(""),
			)
			tasks = []*domain.Page{taskAlice}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --goal and --status filters combined", func() {
		BeforeEach(func() {
			goalFilter = "My Goal"
			statusFilters = []string{"in_progress"}
			matchBoth := domain.NewPage(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: "Matching Both"},
				domain.Content(""),
			)
			matchBoth.SetGoals([]string{"My Goal"})
			goalMatchOnly := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Goal Match Status Mismatch"},
				domain.Content(""),
			)
			goalMatchOnly.SetGoals([]string{"My Goal"})
			statusMatchOnly := domain.NewPage(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: "Status Match Goal Mismatch"},
				domain.Content(""),
			)
			statusMatchOnly.SetGoals([]string{"Other Goal"})
			tasks = []*domain.Page{matchBoth, goalMatchOnly, statusMatchOnly}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with --goal filter case sensitivity", func() {
		BeforeEach(func() {
			goalFilter = "my goal"
			taskDiffCase := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task With Different Case"},
				domain.Content(""),
			)
			taskDiffCase.SetGoals([]string{"My Goal"})
			tasks = []*domain.Page{taskDiffCase}
			mockPageStorage.ListPagesReturns(tasks, nil)
		})

		It("returns no error (case-sensitive means no match)", func() {
			Expect(err).To(BeNil())
		})
	})
})

var _ = Describe("ListOperation JSON output", func() {
	var ctx context.Context
	var listOp ops.ListOperation
	var mockPageStorage *mocks.PageStorage
	var items []ops.TaskListItem
	var execErr error

	BeforeEach(func() {
		ctx = context.Background()
		mockPageStorage = &mocks.PageStorage{}
		listOp = ops.NewListOperation(mockPageStorage)
	})

	Context("with all enriched fields populated", func() {
		BeforeEach(func() {
			deferDate := libtime.DateOrDateTime(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))
			plannedDate := libtime.DateOrDateTime(time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC))
			dueDate := libtime.DateOrDateTime(time.Date(2026, 3, 25, 0, 0, 0, 0, time.UTC))
			enrichedTask := domain.NewPage(
				map[string]any{
					"status":            "in_progress",
					"assignee":          "alice",
					"priority":          1,
					"page_type":         "feature",
					"recurring":         "weekly",
					"claude_session_id": "sess-abc123",
					"phase":             "in_progress",
				},
				domain.FileMetadata{Name: "Enriched Task"},
				domain.Content(""),
			)
			enrichedTask.SetDeferDate(&deferDate)
			enrichedTask.SetPlannedDate(&plannedDate)
			enrichedTask.SetDueDate(&dueDate)
			tasks := []*domain.Page{enrichedTask}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("succeeds", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
		})

		It("includes category from page_type", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].Category).To(Equal("feature"))
		})

		It("includes recurring field", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].Recurring).To(Equal("weekly"))
		})

		It("includes defer_date formatted as YYYY-MM-DD", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].DeferDate).To(Equal("2026-03-15"))
		})

		It("includes planned_date formatted as YYYY-MM-DD", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].PlannedDate).To(Equal("2026-03-20"))
		})

		It("includes due_date formatted as YYYY-MM-DD", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].DueDate).To(Equal("2026-03-25"))
		})

		It("includes claude_session_id", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].ClaudeSessionID).To(Equal("sess-abc123"))
		})

		It("includes phase", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].Phase).To(Equal("in_progress"))
		})
	})

	Context("with optional fields empty", func() {
		BeforeEach(func() {
			tasks := []*domain.Page{
				domain.NewPage(
					map[string]any{"status": "todo"},
					domain.FileMetadata{Name: "Minimal Task"},
					domain.Content(""),
				),
			}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("omits empty optional fields", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Category).To(BeEmpty())
			Expect(items[0].Recurring).To(BeEmpty())
			Expect(items[0].DeferDate).To(BeEmpty())
			Expect(items[0].PlannedDate).To(BeEmpty())
			Expect(items[0].DueDate).To(BeEmpty())
			Expect(items[0].ClaudeSessionID).To(BeEmpty())
			Expect(items[0].Phase).To(BeEmpty())
		})

		It("still includes required fields", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Name).To(Equal("Minimal Task"))
			Expect(items[0].Status).To(Equal("next"))
			Expect(items[0].Vault).To(Equal("my-vault"))
		})
	})

	Context("ClaudeSessionID field in TaskListItem", func() {
		It("returns the claude_session_id value from frontmatter", func() {
			taskWithSession := domain.NewPage(
				map[string]any{
					"status":            "todo",
					"claude_session_id": "sess-abc123",
				},
				domain.FileMetadata{Name: "Stamped Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskWithSession}, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].ClaudeSessionID).To(Equal("sess-abc123"))
		})

		It("omits claude_session_id from JSON when empty", func() {
			item := ops.TaskListItem{Name: "X", Status: "todo", Vault: "v"}
			data, marshalErr := json.Marshal(item)
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"claude_session_id"`))
		})

		It("includes claude_session_id in JSON when set", func() {
			item := ops.TaskListItem{
				Name:            "X",
				Status:          "todo",
				Vault:           "v",
				ClaudeSessionID: "sess-abc123",
			}
			data, marshalErr := json.Marshal(item)
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"claude_session_id":"sess-abc123"`))
		})

		It("does not surface the retired manager_session_id", func() {
			retiredTask := domain.NewPage(
				map[string]any{
					"status":             "todo",
					"manager_session_id": "sess-abc123",
				},
				domain.FileMetadata{Name: "Retired Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{retiredTask}, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].ClaudeSessionID).To(BeEmpty())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"manager_session_id"`))
		})
	})

	Context("with --goal filter", func() {
		BeforeEach(func() {
			matchingTask := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Matching Task"},
				domain.Content(""),
			)
			matchingTask.SetGoals([]string{"Target Goal", "Other Goal"})
			nonMatchingTask := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Non-matching Task"},
				domain.Content(""),
			)
			nonMatchingTask.SetGoals([]string{"Different Goal"})
			tasks := []*domain.Page{matchingTask, nonMatchingTask}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"Target Goal",
				false,
			)
		})

		It("returns only tasks matching the goal", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Name).To(Equal("Matching Task"))
		})
	})

	Context("with datetime date fields (non-zero time component)", func() {
		BeforeEach(func() {
			loc := time.FixedZone("CET", 3600)
			deferDate := libtime.DateOrDateTime(time.Date(2026, 3, 18, 16, 0, 0, 0, loc))
			plannedDate := libtime.DateOrDateTime(time.Date(2026, 3, 20, 9, 30, 0, 0, time.UTC))
			dueDate := libtime.DateOrDateTime(time.Date(2026, 3, 25, 0, 0, 0, 0, time.UTC))
			datetimeTask := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Datetime Task"},
				domain.Content(""),
			)
			datetimeTask.SetDeferDate(&deferDate)
			datetimeTask.SetPlannedDate(&plannedDate)
			datetimeTask.SetDueDate(&dueDate)
			tasks := []*domain.Page{datetimeTask}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("formats defer_date with time component as RFC3339", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].DeferDate).To(Equal("2026-03-18T16:00:00+01:00"))
		})

		It("formats planned_date with time component as RFC3339", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].PlannedDate).To(Equal("2026-03-20T09:30:00Z"))
		})

		It("formats due_date at midnight UTC as YYYY-MM-DD", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].DueDate).To(Equal("2026-03-25"))
		})
	})

	Context("with modified_date populated", func() {
		BeforeEach(func() {
			modTime := time.Date(2026, 3, 18, 12, 0, 0, 0, time.UTC)
			tasks := []*domain.Page{
				domain.NewPage(
					map[string]any{"status": "todo"},
					domain.FileMetadata{Name: "Modified Task", ModifiedDate: &modTime},
					domain.Content(""),
				),
			}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("includes non-empty modified_date in result", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].ModifiedDate).To(Equal("2026-03-18T12:00:00Z"))
		})
	})

	Context("with completed_date populated", func() {
		BeforeEach(func() {
			completedTask := domain.NewPage(
				map[string]any{"status": "completed", "completed_date": "2026-03-03T12:00:00Z"},
				domain.FileMetadata{Name: "Completed Task"},
				domain.Content(""),
			)
			tasks := []*domain.Page{completedTask}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("includes completed_date in result", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].CompletedDate).To(Equal("2026-03-03T12:00:00Z"))
		})
	})

	Context("with nil date fields", func() {
		BeforeEach(func() {
			tasks := []*domain.Page{
				domain.NewPage(
					map[string]any{"status": "todo"},
					domain.FileMetadata{Name: "No Dates Task"},
					domain.Content(""),
				),
			}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
		})

		It("omits nil date fields from result", func() {
			Expect(execErr).To(BeNil())
			Expect(items[0].DeferDate).To(BeEmpty())
			Expect(items[0].PlannedDate).To(BeEmpty())
			Expect(items[0].DueDate).To(BeEmpty())
		})
	})

	Context("with multiple --status filters", func() {
		BeforeEach(func() {
			tasks := []*domain.Page{
				domain.NewPage(
					map[string]any{"status": "in_progress"},
					domain.FileMetadata{Name: "IP Task"},
					domain.Content(""),
				),
				domain.NewPage(
					map[string]any{"status": "completed"},
					domain.FileMetadata{Name: "Done Task"},
					domain.Content(""),
				),
				domain.NewPage(
					map[string]any{"status": "todo"},
					domain.FileMetadata{Name: "Todo Task"},
					domain.Content(""),
				),
				domain.NewPage(
					map[string]any{"status": "hold"},
					domain.FileMetadata{Name: "Hold Task"},
					domain.Content(""),
				),
			}
			mockPageStorage.ListPagesReturns(tasks, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				[]string{"in_progress", "completed"},
				false,
				"",
				"",
				false,
			)
		})

		It("includes tasks matching requested statuses", func() {
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(2))
		})

		It("excludes tasks not matching requested statuses", func() {
			Expect(execErr).To(BeNil())
			for _, item := range items {
				Expect(item.Status).NotTo(Equal("todo"))
				Expect(item.Status).NotTo(Equal("hold"))
			}
		})
	})

	Context("Goals field in TaskListItem", func() {
		It("emits goals verbatim with brackets preserved", func() {
			taskWithGoals := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task With Goals"},
				domain.Content(""),
			)
			taskWithGoals.SetGoals([]string{"[[Goal A]]", "[[Goal B]]"})
			mockPageStorage.ListPagesReturns([]*domain.Page{taskWithGoals}, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Goals).To(Equal([]string{"[[Goal A]]", "[[Goal B]]"}))
		})

		It("yields nil Goals for tasks with no goals frontmatter", func() {
			taskNoGoals := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Task No Goals"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskNoGoals}, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items[0].Goals).To(BeNil())
		})

		It("yields empty Goals for tasks with explicit empty goals list", func() {
			// GetStringSlice returns a non-nil empty []string for goals: []any{} because
			// it allocates via make([]string, 0, len(s)) before iterating.
			// encoding/json's omitempty treats empty slices as empty, so "goals" is still dropped.
			taskEmptyGoals := domain.NewPage(
				map[string]any{"status": "todo", "goals": []any{}},
				domain.FileMetadata{Name: "Task Empty Goals"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskEmptyGoals}, nil)
			items, execErr = listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items[0].Goals).To(BeEmpty())
		})

		It("omits goals key from JSON when no goals are set", func() {
			item := ops.TaskListItem{Name: "X", Status: "todo", Vault: "v"}
			data, marshalErr := json.Marshal(item)
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"goals"`))
		})

		It("includes goals in JSON when goals are set", func() {
			item := ops.TaskListItem{
				Name:   "X",
				Status: "todo",
				Vault:  "v",
				Goals:  []string{"[[Goal A]]"},
			}
			data, marshalErr := json.Marshal(item)
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"goals":["[[Goal A]]"]`))
		})
	})

	Context("Flag field in TaskListItem", func() {
		It("includes flag as true in JSON output when frontmatter has flag: true", func() {
			taskWithFlag := domain.NewPage(
				map[string]any{"status": "todo", "flag": true},
				domain.FileMetadata{Name: "Flagged Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskWithFlag}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Flag).To(BeTrue())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"flag":true`))
		})

		It("includes the flag writer and instant in JSON output", func() {
			taskWithProvenance := domain.NewPage(
				map[string]any{
					"status":      "todo",
					"flag":        true,
					"flag_set_by": "agent-x",
					"flag_set_at": time.Date(2026, 9, 30, 8, 0, 0, 0, time.UTC),
				},
				domain.FileMetadata{Name: "Flagged Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskWithProvenance}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].FlagSetBy).To(Equal("agent-x"))
			Expect(items[0].FlagSetAt).To(Equal("2026-09-30T08:00:00Z"))
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"flag_set_by":"agent-x"`))
			Expect(string(data)).To(ContainSubstring(`"flag_set_at":"2026-09-30T08:00:00Z"`))
		})

		It("omits flag from JSON output when frontmatter lacks the key", func() {
			taskNoFlag := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Plain Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{taskNoFlag}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Flag).To(BeFalse())
			Expect(items[0].FlagSetBy).To(Equal(""))
			Expect(items[0].FlagSetAt).To(Equal(""))
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"flag"`))
			Expect(string(data)).NotTo(ContainSubstring(`"flag_set_by"`))
			Expect(string(data)).NotTo(ContainSubstring(`"flag_set_at"`))
		})
	})

	Context("BlockedBy and Blocked fields in TaskListItem", func() {
		It("marks an item blocked when a named blocker page is absent", func() {
			dependent := domain.NewPage(
				map[string]any{"status": "todo", "blocked_by": []any{"A", "B"}},
				domain.FileMetadata{Name: "Dependent"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{dependent}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Blocked).NotTo(BeNil())
			Expect(*items[0].Blocked).To(BeTrue())
			Expect(items[0].BlockedBy).To(Equal([]string{"A", "B"}))
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"blocked":true`))
			Expect(string(data)).To(ContainSubstring(`"blocked_by":["A","B"]`))
		})

		It("marks an item unblocked when all named blockers are completed", func() {
			dependent := domain.NewPage(
				map[string]any{"status": "todo", "blocked_by": []any{"A"}},
				domain.FileMetadata{Name: "Dependent"},
				domain.Content(""),
			)
			blocker := domain.NewPage(
				map[string]any{"status": "completed"},
				domain.FileMetadata{Name: "A"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{dependent, blocker}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			// showAll=true lists both pages; Dependent (todo) sorts before the
			// completed blocker A, so items[0] is the dependent.
			Expect(items).To(HaveLen(2))
			Expect(items[0].Name).To(Equal("Dependent"))
			Expect(items[0].Blocked).NotTo(BeNil())
			Expect(*items[0].Blocked).To(BeFalse())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).To(ContainSubstring(`"blocked":false`))
		})

		It("omits both keys when the task has no dependency list", func() {
			plain := domain.NewPage(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: "Plain Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{plain}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].BlockedBy).To(BeNil())
			Expect(items[0].Blocked).To(BeNil())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"blocked_by"`))
			Expect(string(data)).NotTo(ContainSubstring(`"blocked"`))
		})

		It("omits both keys for an explicit empty dependency list", func() {
			empty := domain.NewPage(
				map[string]any{"status": "todo", "blocked_by": []any{}},
				domain.FileMetadata{Name: "Empty Deps Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{empty}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].BlockedBy).To(BeEmpty())
			Expect(items[0].Blocked).To(BeNil())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"blocked_by"`))
			Expect(string(data)).NotTo(ContainSubstring(`"blocked"`))
		})

		It("treats a malformed scalar blocked_by as no dependency list", func() {
			scalar := domain.NewPage(
				map[string]any{"status": "todo", "blocked_by": "A"},
				domain.FileMetadata{Name: "Scalar Deps Task"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{scalar}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Blocked).To(BeNil())
			data, marshalErr := json.Marshal(items[0])
			Expect(marshalErr).To(BeNil())
			Expect(string(data)).NotTo(ContainSubstring(`"blocked_by"`))
			Expect(string(data)).NotTo(ContainSubstring(`"blocked"`))
		})

		It(
			"resolves against the unfiltered page set even when the blocker is filtered out of the listing",
			func() {
				dependent := domain.NewPage(
					map[string]any{"status": "todo", "blocked_by": []any{"A"}},
					domain.FileMetadata{Name: "Dependent"},
					domain.Content(""),
				)
				blocker := domain.NewPage(
					map[string]any{"status": "completed"},
					domain.FileMetadata{Name: "A"},
					domain.Content(""),
				)
				mockPageStorage.ListPagesReturns([]*domain.Page{dependent, blocker}, nil)
				items, execErr := listOp.Execute(
					ctx,
					"/vault",
					"my-vault",
					"Tasks",
					nil,
					false,
					"",
					"",
					false,
				)
				Expect(execErr).To(BeNil())
				Expect(items).To(HaveLen(1))
				Expect(items[0].Name).To(Equal("Dependent"))
				Expect(items[0].Blocked).NotTo(BeNil())
				Expect(*items[0].Blocked).To(BeFalse())
			},
		)

		It("still lists an item that is blocked", func() {
			dependent := domain.NewPage(
				map[string]any{"status": "todo", "blocked_by": []any{"Ghost"}},
				domain.FileMetadata{Name: "Dependent"},
				domain.Content(""),
			)
			mockPageStorage.ListPagesReturns([]*domain.Page{dependent}, nil)
			items, execErr := listOp.Execute(
				ctx,
				"/vault",
				"my-vault",
				"Tasks",
				nil,
				true,
				"",
				"",
				false,
			)
			Expect(execErr).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].Blocked).NotTo(BeNil())
			Expect(*items[0].Blocked).To(BeTrue())
		})
	})
})
