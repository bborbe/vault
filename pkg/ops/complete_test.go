// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

var _ = Describe("CompleteOperation", func() {
	var (
		ctx                       context.Context
		err                       error
		result                    ops.MutationResult
		completeOp                ops.CompleteOperation
		mockTaskStorage           *mocks.TaskStorage
		mockGoalStorage           *mocks.GoalStorage
		mockDailyNoteStorage      *mocks.DailyNoteStorage
		mockInteractionCounter    *mocks.InteractionCounter
		mockGoalCompleteOperation *mocks.GoalCompleteOperation
		mockOpenPullRequestLister *mocks.OpenPullRequestLister
		vaultPath                 string
		taskName                  string
		task                      *domain.Task
		force                     bool
		reason                    string
		gateSuccessor             string
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockGoalStorage = &mocks.GoalStorage{}
		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockInteractionCounter = &mocks.InteractionCounter{}
		mockGoalCompleteOperation = &mocks.GoalCompleteOperation{}
		mockGoalCompleteOperation.ExecuteReturns(
			ops.MutationResult{Success: true, Name: "Test Goal"},
			nil,
		)
		mockOpenPullRequestLister = &mocks.OpenPullRequestLister{}
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		completeOp = ops.NewCompleteOperation(
			mockTaskStorage,
			mockDailyNoteStorage,
			currentDateTime,
			mockInteractionCounter,
			mockGoalCompleteOperation,
			mockOpenPullRequestLister,
		)
		vaultPath = "/path/to/vault"
		taskName = "my-task"

		// Default: return a task
		task = domain.NewTask(
			map[string]any{
				"status":         "todo",
				"aborted_reason": "test reason",
				"gate_successor": "none",
			},
			domain.FileMetadata{Name: taskName},
			domain.Content(""),
		)
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
		force = false
		reason = ""
		gateSuccessor = ""
	})

	JustBeforeEach(func() {
		result, err = completeOp.Execute(
			ctx,
			vaultPath,
			taskName,
			"test-vault",
			force,
			reason,
			gateSuccessor,
		)
	})

	Context("success", func() {
		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("calls FindTaskByName", func() {
			Expect(mockTaskStorage.FindTaskByNameCallCount()).To(Equal(1))
			actualCtx, actualVaultPath, actualTaskName := mockTaskStorage.FindTaskByNameArgsForCall(
				0,
			)
			Expect(actualCtx).To(Equal(ctx))
			Expect(actualVaultPath).To(Equal(vaultPath))
			Expect(actualTaskName).To(Equal(taskName))
		})

		It("marks task as done", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})

		It("calls WriteTask with updated task", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			actualCtx, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(actualCtx).To(Equal(ctx))
			Expect(writtenTask.Name).To(Equal(taskName))
		})
	})

	Context("open pull request gate", func() {
		const taskID = "6f989ef4-9254-49b0-aeec-4d105a13c9e3"

		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "in_progress", "task_identifier": taskID},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		Context("an open pull request names the task", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: " + taskID,
				}}, nil)
			})

			It("refuses completion naming the pull request", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(result.Success).To(BeFalse())
				Expect(result.Reason).To(Equal("open_pull_requests"))
				Expect(result.BlockingPullRequests).To(Equal([]string{"bborbe/vault-cli#449"}))
			})

			It("does not write the task", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
				Expect(task.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("an open pull request names the task and force is set", func() {
			BeforeEach(func() {
				force = true
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: " + taskID,
				}}, nil)
			})

			It("still refuses completion", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
		})

		Context("an open pull request names the task and a gating box is open", func() {
			BeforeEach(func() {
				task = domain.NewTask(
					map[string]any{"status": "in_progress", "task_identifier": taskID},
					domain.FileMetadata{Name: taskName},
					domain.Content("# Success Criteria\n- [ ] open\n"),
				)
				mockTaskStorage.FindTaskByNameReturns(task, nil)
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: " + taskID,
				}}, nil)
			})

			It("refuses naming the pull request rather than the incomplete subtask", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(result.Reason).To(Equal("open_pull_requests"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
		})

		Context("the pull request body has a prefixed or longer Task token", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{
					{
						Owner:  "bborbe",
						Repo:   "vault-cli",
						Number: 449,
						Body:   "MyTask: " + taskID,
					},
					{
						Owner:  "bborbe",
						Repo:   "vault-cli",
						Number: 450,
						Body:   "Task: " + taskID + "x",
					},
				}, nil)
			})

			It("does not match a substring or a longer identifier and completes", func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			})
		})

		Context("the pull request was merged or closed", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns(nil, nil)
			})

			It("completes the task", func() {
				Expect(err).To(BeNil())
				Expect(result.Success).To(BeTrue())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				Expect(task.Status()).To(Equal(domain.TaskStatusCompleted))
			})
		})

		Context("an open pull request names another task", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: 11111111-1111-4111-8111-111111111111",
				}}, nil)
			})

			It("completes the task", func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			})
		})

		Context("the pull request names the task in uppercase", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: " + strings.ToUpper(taskID),
				}}, nil)
			})

			It("matches case-insensitively and refuses naming the pull request", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
		})

		Context("the task identifier is uppercase and the pull request is lowercase", func() {
			BeforeEach(func() {
				task = domain.NewTask(
					map[string]any{
						"status":          "in_progress",
						"task_identifier": strings.ToUpper(taskID),
					},
					domain.FileMetadata{Name: taskName},
					domain.Content(""),
				)
				mockTaskStorage.FindTaskByNameReturns(task, nil)
				mockOpenPullRequestLister.ListOpenPullRequestsReturns([]ops.OpenPullRequest{{
					Owner:  "bborbe",
					Repo:   "vault-cli",
					Number: 449,
					Body:   "Task: " + taskID,
				}}, nil)
			})

			It("matches case-insensitively and refuses naming the pull request", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
		})

		Context("GitHub is unreachable", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns(nil, ErrTest)
			})

			It("refuses with a plain GitHub-unreachable message", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("GitHub unreachable"))
				Expect(result.Success).To(BeFalse())
				Expect(result.Reason).To(Equal("github_unreachable"))
			})

			It("does not write the task", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
				Expect(task.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("the task has no task_identifier", func() {
			BeforeEach(func() {
				task = domain.NewTask(
					map[string]any{"status": "in_progress"},
					domain.FileMetadata{Name: taskName},
					domain.Content(""),
				)
				mockTaskStorage.FindTaskByNameReturns(task, nil)
			})

			It("skips the GitHub lookup and completes the task", func() {
				Expect(err).To(BeNil())
				Expect(mockOpenPullRequestLister.ListOpenPullRequestsCallCount()).To(Equal(0))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			})
		})
	})

	Context("running field", func() {
		BeforeEach(func() {
			Expect(task.SetRunning(ctx, true)).To(Succeed())
		})

		It("clears running when the task completes", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Running()).To(BeFalse())
			Expect(writtenTask.Get("running")).To(BeNil())
		})
	})

	Context("task not found", func() {
		BeforeEach(func() {
			mockTaskStorage.FindTaskByNameReturns(nil, ErrTest)
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})

		It("does not call WriteTask", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("write error", func() {
		BeforeEach(func() {
			mockTaskStorage.WriteTaskReturns(ErrTest)
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})
	})

	Context("task blocked only by in-progress checkboxes", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"# Success Criteria\n\n- [x] done\n- [/] one\n- [/] two\n- [/] three\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
			force = false
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})

		It("names the in-progress count, not just pending", func() {
			Expect(err.Error()).To(ContainSubstring("0 pending, 3 in-progress"))
		})

		It("does not write the task", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("task with incomplete checkboxes", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{
					"status":         "todo",
					"aborted_reason": "test reason",
					"gate_successor": "none",
				},
				domain.FileMetadata{Name: taskName},
				domain.Content("# Success Criteria\n\n- [x] done\n- [ ] still open\n"),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		Context("without force", func() {
			BeforeEach(func() {
				force = false
			})

			It("returns error", func() {
				Expect(err).NotTo(BeNil())
			})

			It("reports the pending count", func() {
				Expect(err.Error()).To(ContainSubstring("incomplete subtasks: 1 pending"))
			})

			It("does not write the task", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})

			It("reports incomplete_items as the reason", func() {
				Expect(result.Reason).To(Equal("incomplete_items"))
			})
		})

		Context("force bypasses the incomplete-checkbox check", func() {
			BeforeEach(func() {
				force = true
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("writes the task", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			})

			It("marks the task completed", func() {
				Expect(task.Status()).To(Equal(domain.TaskStatusCompleted))
			})
		})
	})

	Context("task completes without close-out fields", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("writes the task in a single write", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("persists status completed without close-out fields", func() {
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
			Expect(writtenTask.GetString("aborted_reason")).To(Equal(""))
			Expect(writtenTask.GetString("gate_successor")).To(Equal(""))
		})
	})

	Context("one-step close-out writes reason and successor with the status", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
			reason = "gate moved to X"
			gateSuccessor = "none"
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("writes the task in a single write", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("persists reason and successor with the status", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.GetString("aborted_reason")).To(Equal("gate moved to X"))
			Expect(writtenTask.GetString("gate_successor")).To(Equal("none"))
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("task with associated goals", func() {
		// Completion deliberately does NOT write the goal's `# Tasks` list any
		// more. That list is a denormalised copy of the `goals:` relation and it
		// drifted from it — 111 of 259 non-terminal declarations in the Personal
		// vault had no matching entry on 2026-09-19, and the largest ongoing
		// class was attached to tasks *after* creation, on a path where no code
		// of ours runs at all. The list is derived from frontmatter instead, so
		// there is no checkbox to flip and no `checkbox not found` warning to
		// emit.
		//
		// These cases previously asserted the opposite: that the checkbox WAS
		// flipped (including the `- [/]` in-progress form), that a numbered-list
		// goal was left alone, and that a missing goal or a failing WriteGoal
		// produced a warning rather than an error. All four are now the same
		// claim — no goal is read and none is written — and they are kept as a
		// negative assertion rather than deleted, so that reintroducing a goal
		// write fails here instead of silently restoring the drift.
		BeforeEach(func() {
			task.SetGoals([]string{"Test Goal"})
		})

		It("completes the task without reading any goal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.FindGoalByNameCallCount()).To(Equal(0))
		})

		It("completes the task without writing any goal", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})

		It("emits no goal warning", func() {
			Expect(err).To(BeNil())
			Expect(result.Warnings).To(BeEmpty())
		})

		It("still completes the task itself", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(BeNumerically(">", 0))
		})

		It("cascades to the declared goal", func() {
			Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(1))
			actualCtx, actualVaultPath, actualGoalName, actualVaultName, actualForce, actualReason, actualSuccessor := mockGoalCompleteOperation.ExecuteArgsForCall(
				0,
			)
			Expect(actualCtx).To(Equal(ctx))
			Expect(actualVaultPath).To(Equal(vaultPath))
			Expect(actualGoalName).To(Equal("Test Goal"))
			Expect(actualVaultName).To(Equal("test-vault"))
			Expect(actualForce).To(BeFalse())
			Expect(actualReason).To(Equal(""))
			Expect(actualSuccessor).To(Equal(""))
		})
	})

	Context("parent cascade", func() {
		Context("completed parent", func() {
			BeforeEach(func() {
				task.SetGoals([]string{"Test Goal"})
			})

			It("reports a completed parent", func() {
				Expect(err).To(BeNil())
				Expect(result.Success).To(BeTrue())
				Expect(result.Parents).To(HaveLen(1))
				Expect(result.Parents[0].Name).To(Equal("Test Goal"))
				Expect(result.Parents[0].Result).To(Equal(ops.ParentResultCompleted))
				Expect(result.Parents[0].OpenItems).To(BeEmpty())
			})
		})

		Context("refused parent", func() {
			BeforeEach(func() {
				task.SetGoals([]string{"Test Goal"})
				mockGoalCompleteOperation.ExecuteReturns(
					ops.MutationResult{Success: false, OpenItems: []string{"an open criterion"}},
					ErrTest,
				)
			})

			It("reports a refused parent and still completes the task", func() {
				Expect(err).To(BeNil())
				Expect(result.Success).To(BeTrue())
				Expect(result.Parents).To(HaveLen(1))
				Expect(result.Parents[0].Result).To(Equal(ops.ParentResultRefused))
				Expect(result.Parents[0].OpenItems).To(Equal([]string{"an open criterion"}))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			})
		})

		Context("wikilink parent name", func() {
			BeforeEach(func() {
				task.SetGoals([]string{"[[Test Goal|label]]"})
			})

			It("normalises a wikilink parent name", func() {
				Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(1))
				_, _, actualGoalName, _, _, _, _ := mockGoalCompleteOperation.ExecuteArgsForCall(0)
				Expect(actualGoalName).To(Equal("Test Goal"))
				Expect(result.Parents[0].Name).To(Equal("Test Goal"))
			})
		})

		Context("two goals", func() {
			BeforeEach(func() {
				task.SetGoals([]string{"Goal B", "Goal A"})
			})

			It("attempts every goal in document order", func() {
				Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(2))
				_, _, firstGoal, _, _, _, _ := mockGoalCompleteOperation.ExecuteArgsForCall(0)
				_, _, secondGoal, _, _, _, _ := mockGoalCompleteOperation.ExecuteArgsForCall(1)
				Expect(firstGoal).To(Equal("Goal B"))
				Expect(secondGoal).To(Equal("Goal A"))
				Expect(result.Parents).To(HaveLen(2))
				Expect(result.Parents[0].Name).To(Equal("Goal B"))
				Expect(result.Parents[1].Name).To(Equal("Goal A"))
			})
		})

		Context("recurring task with goals", func() {
			BeforeEach(func() {
				task.SetRecurring("1d")
				task.SetGoals([]string{"Test Goal"})
				task.Content = `---
status: in_progress
recurring: 1d
---
# My Task

No checkboxes here.
`
			})

			It("does not cascade a recurring task", func() {
				Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(0))
				Expect(result.Parents).To(BeEmpty())
			})
		})

		Context("task refuses to complete", func() {
			BeforeEach(func() {
				task.Content = `---
status: todo
---
# My Task

# Success Criteria

- [ ] still open
`
				task.SetGoals([]string{"Test Goal"})
				force = false
			})

			It("does not cascade when the task refuses to complete", func() {
				Expect(err).NotTo(BeNil())
				Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(0))
			})
		})
	})

	Context("updateDailyNote path", func() {
		BeforeEach(func() {
			dailyContent := `# 2026-03-02

## Tasks
- [ ] [[my-task]]
`
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("updates daily note checkbox", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.ReadDailyNoteCallCount()).To(Equal(1))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
		})

		It("marks checkbox as checked in daily note", func() {
			Expect(err).To(BeNil())
			if mockDailyNoteStorage.WriteDailyNoteCallCount() > 0 {
				_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
				Expect(updatedContent).To(ContainSubstring("- [x]"))
			}
		})
	})

	Context("updateDailyNote with in-progress checkbox", func() {
		BeforeEach(func() {
			dailyContent := `# 2026-03-02

## Tasks
- [/] [[my-task]]
`
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("updates daily note checkbox from in-progress to checked", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.ReadDailyNoteCallCount()).To(Equal(1))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
		})

		It("changes [/] to [x] in daily note", func() {
			Expect(err).To(BeNil())
			if mockDailyNoteStorage.WriteDailyNoteCallCount() > 0 {
				_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
				Expect(updatedContent).To(ContainSubstring("- [x] [[my-task]]"))
				Expect(updatedContent).NotTo(ContainSubstring("- [/]"))
			}
		})
	})

	Context("updateDailyNote with asterisk-prefixed in-progress checkbox", func() {
		BeforeEach(func() {
			dailyContent := `# 2026-03-02

## Tasks
* [/] [[my-task]]
`
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("updates daily note checkbox from in-progress to checked", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.ReadDailyNoteCallCount()).To(Equal(1))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
		})

		It("changes [/] to [x] in daily note and preserves asterisk marker", func() {
			Expect(err).To(BeNil())
			if mockDailyNoteStorage.WriteDailyNoteCallCount() > 0 {
				_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
				Expect(updatedContent).To(ContainSubstring("* [x] [[my-task]]"))
				Expect(updatedContent).NotTo(ContainSubstring("* [/]"))
				Expect(updatedContent).NotTo(ContainSubstring("- [x]"))
			}
		})
	})

	Context("ReadDailyNote returns error", func() {
		BeforeEach(func() {
			mockDailyNoteStorage.ReadDailyNoteReturns("", ErrTest)
		})

		It("completes task despite daily note read error", func() {
			// Operation should succeed even if daily note read fails
			Expect(err).To(BeNil())
		})
	})

	Context("WriteDailyNote returns error", func() {
		BeforeEach(func() {
			dailyContent := `# 2026-03-02

## Tasks
- [ ] [[my-task]]
`
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(ErrTest)
		})

		It("completes task despite daily note write error", func() {
			// Operation should succeed even if daily note write fails
			Expect(err).To(BeNil())
		})
	})

	Context("recurring daily task", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.SetClaudeSessionID("test-session-uuid")
			Expect(task.SetRunning(ctx, true)).To(Succeed())
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task

## Checklist
- [x] Item 1
- [x] Item 2
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("resets checkboxes in content", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(string(writtenTask.Content)).To(ContainSubstring("- [ ] Item 1"))
			Expect(string(writtenTask.Content)).To(ContainSubstring("- [ ] Item 2"))
			Expect(string(writtenTask.Content)).NotTo(ContainSubstring("- [x]"))
		})

		It("clears claude_session_id after completion", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Get("claude_session_id")).To(BeNil())
		})

		It("sets last_completed to today", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.LastCompleted()).NotTo(BeEmpty())
		})

		It("bumps defer_date to tomorrow", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
		})

		It("keeps status unchanged", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
		})

		It("clears running so the next occurrence waits for its defer_date", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Running()).To(BeFalse())
			Expect(writtenTask.Get("running")).To(BeNil())
		})
	})

	Context("recurring weekly task", func() {
		BeforeEach(func() {
			task.SetRecurring("weekly")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: weekly
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 7 days", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
		})

		It("keeps status unchanged", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
		})
	})

	Context("recurring monthly task", func() {
		BeforeEach(func() {
			task.SetRecurring("monthly")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: monthly
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 1 month", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
		})

		It("keeps status unchanged", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
		})
	})

	Context("recurring weekdays task", func() {
		BeforeEach(func() {
			task.SetRecurring("weekdays")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: weekdays
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("sets defer_date to a weekday", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())

			// Verify defer_date is a weekday (Monday-Friday)
			weekday := writtenTask.DeferDate().Time().Weekday()
			Expect(weekday).NotTo(Equal(time.Saturday))
			Expect(weekday).NotTo(Equal(time.Sunday))
		})

		It("sets defer_date after today", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())

			now := libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()
			Expect(writtenTask.DeferDate().Time().After(now)).To(BeTrue())
		})

		It("keeps status unchanged", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
		})
	})

	Context("recurring 3d task", func() {
		BeforeEach(func() {
			task.SetRecurring("3d")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: 3d
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 3 days", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
			now := libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()
			expected := libtime.ToDate(now.AddDate(0, 0, 3)).Time()
			Expect(writtenTask.DeferDate().Time()).To(Equal(expected))
		})
	})

	Context("recurring quarterly task", func() {
		BeforeEach(func() {
			task.SetRecurring("quarterly")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: quarterly
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 3 months", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
			now := libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()
			expected := libtime.ToDate(now.AddDate(0, 3, 0)).Time()
			Expect(writtenTask.DeferDate().Time()).To(Equal(expected))
		})
	})

	Context("recurring 2w task", func() {
		BeforeEach(func() {
			task.SetRecurring("2w")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: 2w
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 14 days", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
			now := libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()
			expected := libtime.ToDate(now.AddDate(0, 0, 14)).Time()
			Expect(writtenTask.DeferDate().Time()).To(Equal(expected))
		})
	})

	Context("recurring yearly task", func() {
		BeforeEach(func() {
			task.SetRecurring("yearly")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: yearly
---
# My Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("bumps defer_date by 1 year", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.DeferDate()).NotTo(BeNil())
			now := libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()
			expected := libtime.ToDate(now.AddDate(1, 0, 0)).Time()
			Expect(writtenTask.DeferDate().Time()).To(Equal(expected))
		})
	})

	Context("non-recurring task still marked as done", func() {
		BeforeEach(func() {
			task.SetRecurring("")
			_ = task.SetStatus(ctx, domain.TaskStatusTodo)
		})

		It("marks task as done", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("non-recurring task sets completed_date", func() {
		BeforeEach(func() {
			task.SetRecurring("")
			_ = task.SetStatus(ctx, domain.TaskStatusTodo)
		})

		It("sets completed_date to a non-empty ISO 8601 datetime", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.CompletedDate()).NotTo(BeNil())
			Expect(writtenTask.GetField("completed_date")).To(Equal("2026-03-03T12:00:00Z"))
		})
	})

	Context("non-recurring task sets phase to done", func() {
		BeforeEach(func() {
			task.SetRecurring("")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.SetPhase(domain.TaskPhaseHumanReview.Ptr())
		})

		It("sets phase to done", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
			Expect(writtenTask.Phase()).NotTo(BeNil())
			Expect(*writtenTask.Phase()).To(Equal(domain.TaskPhaseDone))
		})
	})

	Context("recurring task does not set completed_date", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task
`
		})

		It("does not set completed_date", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.CompletedDate()).To(BeNil())
		})
	})

	Context("recurring task with planned_date before new defer_date", func() {
		var oldPlannedDate time.Time

		BeforeEach(func() {
			oldPlannedDate = libtimetest.ParseDateTime("2026-03-03T12:00:00Z").
				Time().
				AddDate(0, 0, -1)
				// Yesterday
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			dd := libtime.DateOrDateTime(libtime.ToDate(oldPlannedDate).Time())
			task.SetPlannedDate(dd.Ptr())
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task
`
		})

		It("clears planned_date", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.PlannedDate()).To(BeNil())
		})
	})

	Context("task with unchecked checkboxes", func() {
		BeforeEach(func() {
			task.Content = `---
status: todo
---
# My Task

# Success Criteria
- [ ] Unchecked item 1
- [x] Checked item 1
- [/] In-progress item 1
`
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})

		It("does not complete task", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("result has incomplete reason", func() {
			Expect(result.Reason).To(Equal("incomplete_items"))
			Expect(result.Success).To(BeFalse())
		})
	})

	Context("task with all checked checkboxes", func() {
		BeforeEach(func() {
			task.Content = `---
status: todo
---
# My Task

## Subtasks
- [x] Checked item 1
- [x] Checked item 2
- [x] Checked item 3
`
		})

		It("completes task normally", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("task with no checkboxes", func() {
		BeforeEach(func() {
			task.Content = `---
status: todo
---
# My Task

Just a simple task with no subtasks.
`
		})

		It("completes task normally", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("recurring task with phase set clears phase", func() {
		BeforeEach(func() {
			task.SetRecurring("weekly")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.SetPhase(domain.TaskPhasePlanning.Ptr())
			task.Content = `---
status: in_progress
recurring: weekly
phase: planning
---
# My Task
`
		})

		It("clears phase after complete", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Phase()).To(BeNil())
		})
	})

	Context("recurring task with nil phase keeps phase nil", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.SetPhase(nil)
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task
`
		})

		It("phase remains nil after complete", func() {
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.Phase()).To(BeNil())
		})
	})

	Context("recurring task with unchecked checkboxes", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task

## Subtasks
- [ ] Unchecked item 1
- [x] Checked item 1
- [/] In-progress item 1
`
		})

		It("resets task without blocking", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			// Recurring tasks do not get marked as done
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
			// Checkboxes should be reset
			Expect(string(writtenTask.Content)).To(ContainSubstring("- [ ] Unchecked item 1"))
			Expect(string(writtenTask.Content)).To(ContainSubstring("- [ ] Checked item 1"))
			Expect(string(writtenTask.Content)).NotTo(ContainSubstring("- [x]"))
		})
	})

	Context("updateDailyNote with a mention line above the own entry", func() {
		BeforeEach(func() {
			taskName = "Turn on hell - 2026W32-sat"
			task = domain.NewTask(
				map[string]any{
					"status":         "todo",
					"aborted_reason": "test reason",
					"gate_successor": "none",
				},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)

			dailyContent := "# 2026-03-03\n\n## Must\n" +
				"- [x] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Turn on hell - 2026W32-sat]].\n" +
				"- [/] [[Turn on hell - 2026W32-sat]] — nuke-reboot chain, due today\n"
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("flips the own entry to checked", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(
				updatedContent,
			).To(ContainSubstring("- [x] [[Turn on hell - 2026W32-sat]] — nuke-reboot chain, due today"))
			Expect(updatedContent).NotTo(ContainSubstring("- [/]"))
		})

		It("leaves the mention line byte-identical", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(
				updatedContent,
			).To(ContainSubstring("- [x] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Turn on hell - 2026W32-sat]]."))
		})
	})

	Context("updateDailyNote with the own entry twice", func() {
		BeforeEach(func() {
			taskName = "Turn on hell - 2026W32-sat"
			task = domain.NewTask(
				map[string]any{
					"status":         "todo",
					"aborted_reason": "test reason",
					"gate_successor": "none",
				},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)

			dailyContent := "# 2026-03-03\n\n## Must\n" +
				"- [x] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Turn on hell - 2026W32-sat]].\n" +
				"- [/] [[Turn on hell - 2026W32-sat]] — nuke-reboot chain, due today\n" +
				"- [ ] [[Turn on hell - 2026W32-sat]]\n"
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("checks every own entry, not just the first", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(
				strings.Count(updatedContent, "- [x] [[Turn on hell - 2026W32-sat]]"),
			).To(Equal(2))
			Expect(updatedContent).NotTo(ContainSubstring("- [/] [[Turn on hell"))
			Expect(updatedContent).NotTo(ContainSubstring("- [ ] [[Turn on hell"))
		})

		It("leaves the mention line byte-identical", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(
				updatedContent,
			).To(ContainSubstring("- [x] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Turn on hell - 2026W32-sat]]."))
		})
	})

	Context("updateDailyNote when the note holds only a mention", func() {
		BeforeEach(func() {
			taskName = "Turn on hell - 2026W32-sat"
			task = domain.NewTask(
				map[string]any{
					"status":         "todo",
					"aborted_reason": "test reason",
					"gate_successor": "none",
				},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)

			dailyContent := "# 2026-03-03\n\n## Must\n" +
				"- [x] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Turn on hell - 2026W32-sat]].\n"
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("leaves the note untouched and still succeeds", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(0))
			Expect(result.Success).To(BeTrue())
		})
	})

	Context("updateDailyNote with a decorated own entry", func() {
		BeforeEach(func() {
			taskName = "Feed Worms"
			task = domain.NewTask(
				map[string]any{
					"status":         "todo",
					"aborted_reason": "test reason",
					"gate_successor": "none",
				},
				domain.FileMetadata{Name: taskName},
				domain.Content(""),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)

			dailyContent := "# 2026-03-03\n\n## Must\n" +
				"- [/] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Feed Worms]].\n" +
				"- [/] 🐟 [[Feed Worms]]\n"
			mockDailyNoteStorage.ReadDailyNoteReturns(dailyContent, nil)
			mockDailyNoteStorage.WriteDailyNoteReturns(nil)
		})

		It("flips the decorated own entry and preserves the decoration", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(updatedContent).To(ContainSubstring("- [x] 🐟 [[Feed Worms]]"))
		})

		It("leaves the decorated mention line byte-identical", func() {
			Expect(err).To(BeNil())
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(1))
			_, _, _, updatedContent := mockDailyNoteStorage.WriteDailyNoteArgsForCall(0)
			Expect(
				updatedContent,
			).To(ContainSubstring("- [/] 🔧 Nuke-reboot chain — [[Shutdown K3s - 2026W32-sat]] → [[Feed Worms]]."))
		})
	})

	Context("non-recurring worked task records interaction count", func() {
		BeforeEach(func() {
			start := libtime.DateOrDateTime(
				libtimetest.ParseDateTime("2026-03-03T10:00:00Z").Time(),
			)
			task.AppendMetricsSession(domain.MetricsSession{SessionID: "s1", StartedAt: start})
			mockInteractionCounter.CountReturns(7)
			mockInteractionCounter.CountOperatorPromptsReturns(3)
		})

		It(
			"Non-recurring worked: writes metrics_completed_at and metrics_interaction_count in the same write",
			func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.MetricsCompletedAt()).NotTo(BeNil())
				Expect(*writtenTask.MetricsCompletedAt()).To(Equal(
					libtime.DateOrDateTime(
						libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time(),
					),
				))
				Expect(writtenTask.MetricsInteractionCount()).NotTo(BeNil())
				Expect(*writtenTask.MetricsInteractionCount()).To(Equal(7))
				Expect(mockInteractionCounter.CountCallCount()).To(Equal(1))
				_, sessionIDs := mockInteractionCounter.CountArgsForCall(0)
				Expect(sessionIDs).To(Equal([]string{"s1"}))

				Expect(writtenTask.MetricsOperatorPromptCount()).NotTo(BeNil())
				Expect(*writtenTask.MetricsOperatorPromptCount()).To(Equal(3))
				Expect(mockInteractionCounter.CountOperatorPromptsCallCount()).To(Equal(1))
				_, operatorSessionIDs := mockInteractionCounter.CountOperatorPromptsArgsForCall(0)
				Expect(operatorSessionIDs).To(Equal([]string{"s1"}))
			},
		)
	})

	Context("non-recurring task with no metrics sessions", func() {
		It(
			"Non-recurring no-anchor: writes metrics_completed_at but no metrics_interaction_count",
			func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.MetricsCompletedAt()).NotTo(BeNil())
				Expect(writtenTask.MetricsInteractionCount()).To(BeNil())
				Expect(writtenTask.MetricsOperatorPromptCount()).To(BeNil())
				Expect(mockInteractionCounter.CountCallCount()).To(Equal(0))
				Expect(mockInteractionCounter.CountOperatorPromptsCallCount()).To(Equal(0))
			},
		)
	})

	Context("recurring worked task archives a cycle", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.SetClaudeSessionID("test-session-uuid")
			early := libtime.DateOrDateTime(
				libtimetest.ParseDateTime("2026-03-03T10:00:00Z").Time(),
			)
			late := libtime.DateOrDateTime(libtimetest.ParseDateTime("2026-03-03T11:00:00Z").Time())
			// Appended out of chronological order on purpose: the archived StartedAt
			// must be the minimum regardless of the order sessions were recorded.
			task.AppendMetricsSession(domain.MetricsSession{SessionID: "s1", StartedAt: late})
			task.AppendMetricsSession(domain.MetricsSession{SessionID: "s2", StartedAt: early})
			mockInteractionCounter.CountReturns(7)
			task.SetMetricsOperatorPromptCount(9)
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task
`
		})

		It("Recurring worked: archives one cycle and clears the accumulator", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			cycles := writtenTask.MetricsCycles()
			Expect(cycles).To(HaveLen(1))
			Expect(cycles[0].StartedAt).To(Equal(
				libtime.DateOrDateTime(libtimetest.ParseDateTime("2026-03-03T10:00:00Z").Time()),
			))
			Expect(cycles[0].CompletedAt).To(Equal(
				libtime.DateOrDateTime(libtimetest.ParseDateTime("2026-03-03T12:00:00Z").Time()),
			))
			Expect(cycles[0].InteractionCount).To(Equal(7))
			Expect(writtenTask.MetricsSessions()).To(BeNil())
			Expect(writtenTask.MetricsCompletedAt()).To(BeNil())
			Expect(writtenTask.MetricsInteractionCount()).To(BeNil())
			Expect(writtenTask.Get("metrics_operator_prompt_count")).To(BeNil())
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
			Expect(writtenTask.Get("claude_session_id")).To(BeNil())
		})
	})

	Context("recurring task with no metrics sessions", func() {
		BeforeEach(func() {
			task.SetRecurring("daily")
			_ = task.SetStatus(ctx, domain.TaskStatusInProgress)
			task.Content = `---
status: in_progress
recurring: daily
---
# My Task
`
		})

		It("Recurring not worked: archives no cycle and leaves no accumulator keys", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(writtenTask.MetricsCycles()).To(BeNil())
			Expect(writtenTask.Get("metrics_sessions")).To(BeNil())
			Expect(writtenTask.Get("metrics_completed_at")).To(BeNil())
			Expect(writtenTask.Get("metrics_interaction_count")).To(BeNil())
			Expect(writtenTask.Get("metrics_operator_prompt_count")).To(BeNil())
			Expect(mockInteractionCounter.CountCallCount()).To(Equal(0))
		})
	})

	Context("count never fails completion", func() {
		BeforeEach(func() {
			start := libtime.DateOrDateTime(
				libtimetest.ParseDateTime("2026-03-03T10:00:00Z").Time(),
			)
			task.AppendMetricsSession(domain.MetricsSession{SessionID: "s1", StartedAt: start})
			mockInteractionCounter.CountStub = func(ctx context.Context, sessionIDs []string) int {
				return 0
			}
		})

		It("Count never fails: completion still succeeds even when counting returns zero", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
			Expect(*writtenTask.MetricsInteractionCount()).To(Equal(0))
		})
	})
})

var _ = Describe("Closure gate: task completion reads its own criteria", func() {
	var (
		ctx                       context.Context
		err                       error
		result                    ops.MutationResult
		completeOp                ops.CompleteOperation
		mockTaskStorage           *mocks.TaskStorage
		mockDailyNoteStorage      *mocks.DailyNoteStorage
		mockInteractionCounter    *mocks.InteractionCounter
		mockGoalCompleteOperation *mocks.GoalCompleteOperation
		taskName                  string
		task                      *domain.Task
		force                     bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockInteractionCounter = &mocks.InteractionCounter{}
		mockGoalCompleteOperation = &mocks.GoalCompleteOperation{}
		mockGoalCompleteOperation.ExecuteReturns(
			ops.MutationResult{Success: true, Name: "Test Goal"},
			nil,
		)
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		completeOp = ops.NewCompleteOperation(
			mockTaskStorage,
			mockDailyNoteStorage,
			currentDateTime,
			mockInteractionCounter,
			mockGoalCompleteOperation,
			&mocks.OpenPullRequestLister{},
		)
		taskName = "my-task"
		mockTaskStorage.WriteTaskReturns(nil)
		force = false
	})

	JustBeforeEach(func() {
		result, err = completeOp.Execute(
			ctx,
			"/path/to/vault",
			taskName,
			"test-vault",
			force,
			"",
			"",
		)
	})

	Context("ticked gating sections with an open # Tasks row", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"# Success Criteria\n- [x] sc done\n"+
						"# Definition of Done\n- [X] dod done\n"+
						"# Tasks\n- [ ] open work row\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("completes the task and writes status completed", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, "/path/to/vault")
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("open box in # Success Criteria", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"# Success Criteria\n- [x] done\n- [ ] open\n"+
						"# Definition of Done\n- [x] dod\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("refuses with the gating counts", func() {
			Expect(err).NotTo(BeNil())
			Expect(result.Reason).To(Equal("incomplete_items"))
			Expect(
				err.Error(),
			).To(ContainSubstring("incomplete subtasks: 1 pending, 0 in-progress"))
			Expect(result.Pending).To(Equal(1))
			Expect(result.InProgress).To(Equal(0))
			Expect(result.Completed).To(Equal(2))
			Expect(result.Total).To(Equal(3))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})

		Context("with force", func() {
			BeforeEach(func() {
				force = true
			})

			It("bypasses the refusal and completes", func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, "/path/to/vault")
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
			})
		})
	})

	Context("open box in # Definition of Done", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"# Success Criteria\n- [x] done\n"+
						"# Definition of Done\n- [x] dod done\n- [ ] dod open\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("refuses with the gating counts", func() {
			Expect(err).NotTo(BeNil())
			Expect(result.Reason).To(Equal("incomplete_items"))
			Expect(
				err.Error(),
			).To(ContainSubstring("incomplete subtasks: 1 pending, 0 in-progress"))
			Expect(result.Pending).To(Equal(1))
			Expect(result.InProgress).To(Equal(0))
			Expect(result.Completed).To(Equal(2))
			Expect(result.Total).To(Equal(3))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
		})
	})

	Context("open boxes under # Out of Scope and # Progress", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"# Success Criteria\n- [x] done\n"+
						"# Out of Scope\n- [ ] deferred\n"+
						"# Progress\n- [ ] progress note\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("completes", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, "/path/to/vault")
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("marker mapping and fenced code blocks", func() {
		BeforeEach(func() {
			content := "# Success Criteria\n" +
				"- [x] done lowercase\n" +
				"- [X] done uppercase\n" +
				"- [/] in progress\n" +
				"- [ ] open\n" +
				"- [-] dash\n" +
				"* [ ] star\n" +
				"+ [ ] plus\n" +
				"# Definition of Done\n" +
				"```\n" +
				"- [ ] backtick fenced\n" +
				"```\n" +
				"~~~\n" +
				"- [ ] tilde fenced\n" +
				"~~~\n"
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(content),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("maps markers and ignores fenced boxes", func() {
			Expect(err).NotTo(BeNil())
			Expect(
				err.Error(),
			).To(ContainSubstring("incomplete subtasks: 4 pending, 1 in-progress"))
			Expect(result.Reason).To(Equal("incomplete_items"))
			Expect(result.Completed).To(Equal(2))
			Expect(result.InProgress).To(Equal(1))
			Expect(result.Pending).To(Equal(4))
			Expect(result.Total).To(Equal(7))
		})
	})

	Context("level 2 Success Criteria heading", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content("# My Task\n## Success Criteria\n- [ ] open\n"),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("contributes zero boxes and completes", func() {
			Expect(err).To(BeNil())
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockTaskStorage, 0, "/path/to/vault")
			Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
		})
	})

	Context("no gating sections at all", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content("# My Task\n\n- [ ] open\n"),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("completes with total 0", func() {
			Expect(err).To(BeNil())
			Expect(result.Total).To(Equal(0))
			Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
		})
	})

	Context("BOM-prefixed CRLF document", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(
					"\ufeff---\r\nstatus: todo\r\n---\r\n# Success Criteria\r\n- [ ] open\r\n",
				),
			)
			mockTaskStorage.FindTaskByNameReturns(task, nil)
		})

		It("counts the gating box", func() {
			Expect(err).NotTo(BeNil())
			Expect(result.Reason).To(Equal("incomplete_items"))
			Expect(
				err.Error(),
			).To(ContainSubstring("incomplete subtasks: 1 pending, 0 in-progress"))
			Expect(result.Pending).To(Equal(1))
			Expect(result.Total).To(Equal(1))
		})
	})
})

var _ = Describe("Closure gate: goal_close_exempt is inert", func() {
	var (
		ctx                       context.Context
		completeOp                ops.CompleteOperation
		mockDailyNoteStorage      *mocks.DailyNoteStorage
		mockInteractionCounter    *mocks.InteractionCounter
		mockGoalCompleteOperation *mocks.GoalCompleteOperation
		vaultPath                 string
		taskPath                  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-complete-exempt-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(vaultPath) })
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0750)).To(Succeed())

		taskPath = filepath.Join(vaultPath, "Tasks", "Exempt Task.md")
		content := "---\n" +
			"status: next\n" +
			"goal_close_exempt: true\n" +
			"---\n" +
			"# Success Criteria\n- [x] sc done\n" +
			"# Definition of Done\n- [x] dod done\n" +
			"# Tasks\n- [ ] open row\n"
		Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockInteractionCounter = &mocks.InteractionCounter{}
		mockGoalCompleteOperation = &mocks.GoalCompleteOperation{}
		mockGoalCompleteOperation.ExecuteReturns(ops.MutationResult{Success: true}, nil)
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		completeOp = ops.NewCompleteOperation(
			storage.NewTaskStorage(&storage.Config{TasksDir: "Tasks"}),
			mockDailyNoteStorage,
			currentDateTime,
			mockInteractionCounter,
			mockGoalCompleteOperation,
			&mocks.OpenPullRequestLister{},
		)
	})

	It("completes the task and keeps the goal_close_exempt key in frontmatter", func() {
		result, err := completeOp.Execute(
			ctx,
			vaultPath,
			"Exempt Task",
			"test-vault",
			false,
			"",
			"",
		)
		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())

		written, err := os.ReadFile(taskPath) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(written)).To(ContainSubstring("status: completed"))
		Expect(string(written)).To(ContainSubstring("goal_close_exempt: true"))
	})
})

var _ = Describe("CompleteOperation: terminal task idempotency", func() {
	var (
		ctx                       context.Context
		completeOp                ops.CompleteOperation
		currentDateTime           libtime.CurrentDateTime
		mockDailyNoteStorage      *mocks.DailyNoteStorage
		mockInteractionCounter    *mocks.InteractionCounter
		mockGoalCompleteOperation *mocks.GoalCompleteOperation
		vaultPath                 string
	)

	writeFixture := func(name, content string) string {
		path := filepath.Join(vaultPath, "Tasks", name+".md")
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}

	readFixture := func(path string) string {
		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		return string(content)
	}

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-complete-terminal-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(vaultPath) })
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0750)).To(Succeed())

		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockInteractionCounter = &mocks.InteractionCounter{}
		mockGoalCompleteOperation = &mocks.GoalCompleteOperation{}
		mockGoalCompleteOperation.ExecuteReturns(
			ops.MutationResult{Success: true, Name: "Test Goal"},
			nil,
		)
		currentDateTime = libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T13:00:00Z"))
		completeOp = ops.NewCompleteOperation(
			storage.NewTaskStorage(&storage.Config{TasksDir: "Tasks"}),
			mockDailyNoteStorage,
			currentDateTime,
			mockInteractionCounter,
			mockGoalCompleteOperation,
			&mocks.OpenPullRequestLister{},
		)
	})

	Context("already-completed task", func() {
		It("leaves the file byte-identical across two runs with an advancing clock", func() {
			taskPath := writeFixture("Completed Task",
				"---\n"+
					"status: completed\n"+
					"phase: done\n"+
					"completed_date: 2026-01-15\n"+
					"metrics_completed_at: 2026-01-15\n"+
					"metrics_interaction_count: 7\n"+
					"---\n"+
					"# Success Criteria\n- [ ] open\n")
			before := readFixture(taskPath)

			first, err := completeOp.Execute(
				ctx, vaultPath, "Completed Task", "test-vault", false, "", "",
			)
			Expect(err).To(BeNil())
			Expect(first.Success).To(BeTrue())
			Expect(first.Name).To(Equal("Completed Task"))
			Expect(readFixture(taskPath)).To(Equal(before))

			currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-04T09:00:00Z"))

			second, err := completeOp.Execute(
				ctx, vaultPath, "Completed Task", "test-vault", false, "", "",
			)
			Expect(err).To(BeNil())
			Expect(second.Success).To(BeTrue())
			Expect(second.Name).To(Equal(first.Name))

			after := readFixture(taskPath)
			Expect(after).To(Equal(before))
			Expect(after).To(ContainSubstring("completed_date: 2026-01-15"))
			Expect(after).To(ContainSubstring("metrics_completed_at: 2026-01-15"))
			Expect(after).To(ContainSubstring("metrics_interaction_count: 7"))
			Expect(after).To(ContainSubstring("status: completed"))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(0))
		})

		It("is a no-op with force set", func() {
			taskPath := writeFixture("Forced Terminal Task",
				"---\n"+
					"status: completed\n"+
					"phase: done\n"+
					"completed_date: 2026-01-15\n"+
					"metrics_completed_at: 2026-01-15\n"+
					"metrics_interaction_count: 7\n"+
					"---\n"+
					"# Success Criteria\n- [ ] open\n")
			before := readFixture(taskPath)

			result, err := completeOp.Execute(
				ctx, vaultPath, "Forced Terminal Task", "test-vault", true, "", "",
			)
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(readFixture(taskPath)).To(Equal(before))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(0))
		})

		It("still runs the parent cascade", func() {
			taskPath := writeFixture("Cascading Terminal Task",
				"---\n"+
					"status: completed\n"+
					"goals:\n"+
					"  - Test Goal\n"+
					"---\n"+
					"# Success Criteria\n- [x] done\n")
			before := readFixture(taskPath)

			result, err := completeOp.Execute(
				ctx, vaultPath, "Cascading Terminal Task", "test-vault", false, "", "",
			)
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockGoalCompleteOperation.ExecuteCallCount()).To(Equal(1))
			Expect(result.Parents).To(HaveLen(1))
			Expect(result.Parents[0].Name).To(Equal("Test Goal"))
			Expect(result.Parents[0].Result).To(Equal(ops.ParentResultCompleted))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(0))
			Expect(readFixture(taskPath)).To(Equal(before))
		})
	})

	Context("already-aborted task", func() {
		It("leaves the file byte-identical and stays aborted", func() {
			taskPath := writeFixture("Aborted Task",
				"---\n"+
					"status: aborted\n"+
					"phase: done\n"+
					"completed_date: 2026-01-15\n"+
					"metrics_completed_at: 2026-01-15\n"+
					"metrics_interaction_count: 3\n"+
					"---\n"+
					"# Success Criteria\n- [ ] open\n")
			before := readFixture(taskPath)

			result, err := completeOp.Execute(
				ctx, vaultPath, "Aborted Task", "test-vault", false, "", "",
			)
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal("Aborted Task"))

			after := readFixture(taskPath)
			Expect(after).To(Equal(before))
			Expect(after).To(ContainSubstring("status: aborted"))
			Expect(after).NotTo(ContainSubstring("status: completed"))
			Expect(mockDailyNoteStorage.WriteDailyNoteCallCount()).To(Equal(0))
		})
	})
})
