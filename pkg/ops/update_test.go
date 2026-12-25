// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("UpdateOperation", func() {
	var (
		ctx                       context.Context
		err                       error
		updateOp                  ops.UpdateOperation
		mockTaskStorage           *mocks.TaskStorage
		mockGoalStorage           *mocks.GoalStorage
		mockOpenPullRequestLister *mocks.OpenPullRequestLister
		vaultPath                 string
		taskName                  string
		task                      *domain.Task
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockGoalStorage = &mocks.GoalStorage{}
		mockOpenPullRequestLister = &mocks.OpenPullRequestLister{}
		updateOp = ops.NewUpdateOperation(
			mockTaskStorage,
			mockGoalStorage,
			mockOpenPullRequestLister,
		)
		vaultPath = "/path/to/vault"
		taskName = "my-task"

		// Default: return a task with mixed checkboxes
		task = domain.NewTask(
			map[string]any{
				"status":         "todo",
				"aborted_reason": "test reason",
				"gate_successor": "none",
			},
			domain.FileMetadata{Name: taskName},
			domain.Content(`---
status: todo
---

# My Task

- [x] First item
- [ ] Second item
- [ ] Third item
`),
		)
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
	})

	JustBeforeEach(func() {
		_, err = updateOp.Execute(ctx, vaultPath, taskName, "test-vault")
	})

	Context("open pull request gate", func() {
		const taskID = "6f989ef4-9254-49b0-aeec-4d105a13c9e3"

		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "in_progress", "task_identifier": taskID},
				domain.FileMetadata{Name: taskName},
				domain.Content(`---
status: in_progress
---

# My Task

- [x] First item
- [x] Second item
`),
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

			It("refuses naming the pull request and writes nothing", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("bborbe/vault-cli#449"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
				Expect(task.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("the pull request was merged or closed", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns(nil, nil)
			})

			It("completes the task", func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				Expect(task.Status()).To(Equal(domain.TaskStatusCompleted))
			})
		})

		Context("GitHub is unreachable", func() {
			BeforeEach(func() {
				mockOpenPullRequestLister.ListOpenPullRequestsReturns(nil, ErrTest)
			})

			It("refuses with a plain GitHub-unreachable message and writes nothing", func() {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("GitHub unreachable"))
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
		})
	})

	Context("success", func() {
		Context("with all checkboxes checked", func() {
			BeforeEach(func() {
				task.Content = `---
status: todo
---

# My Task

- [x] First item
- [x] Second item
- [x] Third item
`
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("sets status to done", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusCompleted))
			})
		})

		Context("with no checkboxes checked", func() {
			BeforeEach(func() {
				task.Content = `---
status: in_progress
---

# My Task

- [ ] First item
- [ ] Second item
- [ ] Third item
`
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("sets status to next", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusNext))
			})
		})

		Context("with a flagged task and no checkboxes checked", func() {
			BeforeEach(func() {
				task = domain.NewTask(
					map[string]any{"status": "next", "flag": true},
					domain.FileMetadata{Name: taskName},
					domain.Content(`---
status: next
---

# My Task

- [ ] First item
- [ ] Second item
`),
				)
				mockTaskStorage.FindTaskByNameReturns(task, nil)
			})

			It("promotes the status to in_progress instead of next", func() {
				Expect(err).To(BeNil())
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("with an unflagged task and no checkboxes checked", func() {
			BeforeEach(func() {
				task = domain.NewTask(
					map[string]any{"status": "next"},
					domain.FileMetadata{Name: taskName},
					domain.Content(`---
status: next
---

# My Task

- [ ] First item
- [ ] Second item
`),
				)
				mockTaskStorage.FindTaskByNameReturns(task, nil)
			})

			It("keeps the existing demotion to next", func() {
				Expect(err).To(BeNil())
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusNext))
			})
		})

		DescribeTableSubtree(
			"with a flagged closed or held task and no checkboxes checked",
			func(frontmatter map[string]any, status domain.TaskStatus) {
				BeforeEach(func() {
					task = domain.NewTask(
						frontmatter,
						domain.FileMetadata{Name: taskName},
						domain.Content(`---
status: placeholder
---

# My Task

- [ ] First item
- [ ] Second item
`),
					)
					mockTaskStorage.FindTaskByNameReturns(task, nil)
				})

				It("keeps the original status", func() {
					Expect(err).To(BeNil())
					_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
					expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
					Expect(writtenTask.Status()).To(Equal(status))
				})
			},
			Entry("hold", map[string]any{"status": "hold", "flag": true}, domain.TaskStatusHold),
			Entry("aborted", map[string]any{
				"status": "aborted", "flag": true,
				"aborted_reason": "test reason", "gate_successor": "none",
			}, domain.TaskStatusAborted),
			Entry(
				"completed",
				map[string]any{"status": "completed", "flag": true},
				domain.TaskStatusCompleted,
			),
		)

		Context("with mixed checkboxes", func() {
			BeforeEach(func() {
				task.Content = `---
status: todo
---

# My Task

- [x] First item
- [ ] Second item
- [ ] Third item
`
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("sets status to in_progress", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("with asterisk-prefixed checkboxes", func() {
			BeforeEach(func() {
				task.Content = `---
status: todo
---

# My Task

* [x] First item
* [ ] Second item
* [ ] Third item
`
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("sets status to in_progress", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, writtenTask := mockTaskStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockTaskStorage, 0, vaultPath)
				Expect(writtenTask.Status()).To(Equal(domain.TaskStatusInProgress))
			})
		})

		Context("with no checkboxes in content", func() {
			BeforeEach(func() {
				task.Content = `---
status: todo
---

# My Task

Just some text without checkboxes.
`
			})

			It("returns no error", func() {
				Expect(err).To(BeNil())
			})

			It("does not call WriteTask", func() {
				Expect(mockTaskStorage.WriteTaskCallCount()).To(Equal(0))
			})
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
	})

	Context("all checkboxes checked without close-out fields", func() {
		BeforeEach(func() {
			task = domain.NewTask(
				map[string]any{"status": "todo"},
				domain.FileMetadata{Name: taskName},
				domain.Content(`---
status: todo
---

# My Task

- [x] First item
- [x] Second item
- [x] Third item
`),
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

	Context("task with associated goal", func() {
		var goal *domain.Goal

		BeforeEach(func() {
			task.SetGoals([]string{"Test Goal"})
			task.Content = `---
status: todo
---

# My Task

- [x] First item
- [ ] Second item
`

			goal = domain.NewGoal(
				map[string]any{"status": "active"},
				domain.FileMetadata{Name: "Test Goal"},
				domain.Content(
					"---\nstatus: active\n---\n# Test Goal\n\n## Tasks\n- [ ] First item\n- [ ] Second item\n",
				),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			mockGoalStorage.WriteGoalReturns(nil)
		})

		It("attempts to sync goal checkboxes", func() {
			Expect(err).To(BeNil())
			Expect(mockGoalStorage.FindGoalByNameCallCount() > 0).To(BeTrue())
		})

		It("updates goal checkboxes to match task", func() {
			Expect(err).To(BeNil())
			if mockGoalStorage.WriteGoalCallCount() > 0 {
				_, updatedGoal := mockGoalStorage.WriteGoalArgsForCall(0)
				// Should have updated first item to checked
				Expect(updatedGoal.Content).To(ContainSubstring("- [x] First item"))
			}
		})
	})

	Context("task with goal not found", func() {
		BeforeEach(func() {
			task.SetGoals([]string{"Missing Goal"})
			mockGoalStorage.FindGoalByNameReturns(nil, ErrTest)
		})

		It("completes task despite goal error", func() {
			// Operation should succeed even if goal sync fails
			Expect(err).To(BeNil())
		})
	})

})
