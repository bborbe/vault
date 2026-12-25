// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	liberrors "github.com/bborbe/errors"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("TaskRequestReviewOperation", func() {
	var (
		ctx       context.Context
		mockStore *mocks.Storage
		reviewOp  ops.TaskRequestReviewOperation
	)

	// taskContent builds a full task document with the given phase frontmatter
	// and markdown body, mirroring what storage returns in Task.Content.
	taskContent := func(phase string, body string) domain.Content {
		return domain.Content(
			"---\npage_type: task\nphase: " + phase + "\nstatus: in_progress\n---\n" + body,
		)
	}

	seedTask := func(fields map[string]any, content domain.Content) *domain.Task {
		task := domain.NewTask(fields, domain.FileMetadata{Name: "Alpha"}, content)
		mockStore.FindTaskByNameReturns(task, nil)
		return task
	}

	BeforeEach(func() {
		ctx = context.Background()
		mockStore = &mocks.Storage{}
		mockStore.WriteTaskReturns(nil)
		reviewOp = ops.NewTaskRequestReviewOperation(mockStore)
	})

	It("moves an execution task with all # Tasks boxes ticked to human_review", func() {
		seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent("execution", `# Success Criteria
- [ ] Verdict from operator
- [x] Measured evidence

# Tasks
- [x] First task
- [X] Second task

# Definition of Done
- [ ] Operator signs off
`),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(result.Name).To(Equal("Alpha"))
		Expect(result.Vault).To(Equal("vault-a"))

		Expect(mockStore.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStore.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStore, 0, "/vault")
		Expect(written.Phase()).To(Equal(domain.TaskPhaseHumanReview.Ptr()))
	})

	It("refuses an execution task with an open - [ ] # Tasks box and writes nothing", func() {
		task := seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent("execution", `# Tasks
- [x] Done
- [ ] Still open
`),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("1 open box"))
		Expect(result.Success).To(BeFalse())
		Expect(result.Error).To(Equal(execErr.Error()))
		Expect(task.Phase()).To(Equal(domain.TaskPhaseExecution.Ptr()))
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It(
		"refuses an execution task with an in-progress - [/] # Tasks box and writes nothing",
		func() {
			task := seedTask(
				map[string]any{"status": "in_progress", "phase": "execution"},
				taskContent("execution", `# Tasks
- [/] In progress
`),
			)

			result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("1 open box"))
			Expect(result.Success).To(BeFalse())
			Expect(task.Phase()).To(Equal(domain.TaskPhaseExecution.Ptr()))
			Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
		},
	)

	It("does not let a fenced # line truncate the # Tasks section", func() {
		task := seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent(
				"execution",
				"# Tasks\n- [x] Done\n\n```\n# not a heading\n```\n\n- [ ] Still open\n",
			),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("1 open box"))
		Expect(result.Success).To(BeFalse())
		Expect(task.Phase()).To(Equal(domain.TaskPhaseExecution.Ptr()))
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It("does not let a fenced # Tasks heading shadow the real one", func() {
		task := seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent(
				"execution",
				"```\n# Tasks\n- [x] Inside a fence\n```\n\n# Tasks\n- [ ] Real open box\n",
			),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("1 open box"))
		Expect(result.Success).To(BeFalse())
		Expect(task.Phase()).To(Equal(domain.TaskPhaseExecution.Ptr()))
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It("refuses a task with an unterminated code fence and writes nothing", func() {
		task := seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent("execution", "# Tasks\n- [x] Done\n\n```\nunterminated\n"),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("unterminated code fence"))
		Expect(result.Success).To(BeFalse())
		Expect(task.Phase()).To(Equal(domain.TaskPhaseExecution.Ptr()))
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It("moves an execution task with no # Tasks section to human_review", func() {
		seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent("execution", `# Success Criteria
- [ ] Operator verdict
`),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		Expect(mockStore.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStore.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStore, 0, "/vault")
		Expect(written.Phase()).To(Equal(domain.TaskPhaseHumanReview.Ptr()))
	})

	DescribeTable("refuses a task not at phase execution",
		func(phase string, status string, expectedCurrent string) {
			task := seedTask(
				map[string]any{"status": status, "phase": phase},
				taskContent(phase, "# Tasks\n- [x] Done\n"),
			)

			result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring(expectedCurrent))
			Expect(execErr.Error()).To(ContainSubstring("execution"))
			Expect(result.Success).To(BeFalse())
			Expect(task.Phase()).To(Equal(domain.TaskPhase(phase).Ptr()))
			Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
		},
		Entry("planning", "planning", "in_progress", "planning"),
		Entry("todo", "todo", "next", "todo"),
		Entry("human_review", "human_review", "in_progress", "human_review"),
		Entry("done", "done", "in_progress", "done"),
	)

	It("refuses a task with no phase key and writes nothing", func() {
		task := seedTask(
			map[string]any{"status": "in_progress"},
			taskContent("execution", "# Tasks\n- [x] Done\n"),
		)

		result, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("(none)"))
		Expect(result.Success).To(BeFalse())
		Expect(task.Phase()).To(BeNil())
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It("wraps a find failure", func() {
		mockStore.FindTaskByNameReturns(nil, liberrors.New(ctx, "boom"))

		_, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("find task"))
		Expect(mockStore.WriteTaskCallCount()).To(Equal(0))
	})

	It("wraps a write failure", func() {
		seedTask(
			map[string]any{"status": "in_progress", "phase": "execution"},
			taskContent("execution", "# Tasks\n- [x] Done\n"),
		)
		mockStore.WriteTaskReturns(liberrors.New(ctx, "boom"))

		_, execErr := reviewOp.Execute(ctx, "/vault", "Alpha", "vault-a")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("write task"))
	})
})
