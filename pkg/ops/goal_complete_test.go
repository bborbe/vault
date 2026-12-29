// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

// completeGoalContent is a closure-complete goal body. The absent
// # Definition of Done section is grandfathered (no created), so it closes.
func completeGoalContent(status string) domain.Content {
	return domain.Content("---\nstatus: " + status + "\n---\n# Success Criteria\n- [x] done\n")
}

// goalWithTopics builds a closure-complete goal whose frontmatter declares the
// given topics, so the parent cascade has a relation to walk.
func goalWithTopics(status string, topics []string) *domain.Goal {
	return domain.NewGoal(
		map[string]any{"status": status, "topics": topics},
		domain.FileMetadata{Name: "my-goal"},
		completeGoalContent(status),
	)
}

var _ = Describe("GoalCompleteOperation", func() {
	var (
		ctx                        context.Context
		err                        error
		result                     ops.MutationResult
		op                         ops.GoalCompleteOperation
		mockGoalStorage            *mocks.GoalStorage
		mockTopicStorage           *mocks.TopicStorage
		mockTopicCompleteOperation *mocks.TopicCompleteOperation
		currentDateTime            libtime.CurrentDateTime
		vaultPath                  string
		goalName                   string
		vaultName                  string
		force                      bool
		reason                     string
		gateSuccessor              string
		goal                       *domain.Goal
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoalStorage = &mocks.GoalStorage{}
		mockTopicStorage = &mocks.TopicStorage{}
		mockTopicStorage.ListTopicsReturns(nil, nil)
		mockTopicCompleteOperation = &mocks.TopicCompleteOperation{}
		mockTopicCompleteOperation.ExecuteReturns(ops.MutationResult{Success: true}, nil)
		currentDateTime = libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-17T12:00:00Z"))
		op = ops.NewGoalCompleteOperation(
			mockGoalStorage,
			currentDateTime,
			mockTopicCompleteOperation,
			mockTopicStorage,
		)
		vaultPath = "/path/to/vault"
		goalName = "my-goal"
		vaultName = "test-vault"
		force = false

		goal = domain.NewGoal(
			map[string]any{
				"status":         "active",
				"aborted_reason": "test reason",
				"gate_successor": "none",
			},
			domain.FileMetadata{Name: goalName},
			completeGoalContent("active"),
		)
		mockGoalStorage.FindGoalByNameReturns(goal, nil)
		mockGoalStorage.WriteGoalReturns(nil)
		reason = ""
		gateSuccessor = ""
	})

	JustBeforeEach(func() {
		result, err = op.Execute(
			ctx,
			vaultPath,
			goalName,
			vaultName,
			force,
			reason,
			gateSuccessor,
		)
	})

	Context("goal not found", func() {
		BeforeEach(func() {
			mockGoalStorage.FindGoalByNameReturns(nil, ErrTest)
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})

		It("does not write goal", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("goal already completed", func() {
		BeforeEach(func() {
			_ = goal.SetStatus(ctx, domain.GoalStatusCompleted)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal(goalName))
		})

		It("does not write goal", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})

		It("reports no open items", func() {
			Expect(result.OpenItems).To(BeEmpty())
		})
	})

	Context("goal already aborted", func() {
		BeforeEach(func() {
			_ = goal.SetStatus(ctx, domain.GoalStatusAborted)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal(goalName))
		})

		It("does not write goal", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})
	})

	Context("open criterion blocks completion", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: goalName},
				domain.Content(
					"---\nstatus: in_progress\n---\n# Success Criteria\n- [ ] an open criterion\n"+
						"# Definition of Done\n- [x] done\n",
				),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		It("returns an error naming the criterion", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("an open criterion"))
		})

		It("does not write goal", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})

		It("reports the single open item", func() {
			Expect(result.OpenItems).To(HaveLen(1))
		})
	})

	Context("force does not bypass an open criterion", func() {
		BeforeEach(func() {
			force = true
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: goalName},
				domain.Content(
					"---\nstatus: in_progress\n---\n# Success Criteria\n- [ ] an open criterion\n"+
						"# Definition of Done\n- [x] done\n",
				),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		It("returns an error naming the criterion", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("an open criterion"))
		})

		It("does not write goal", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
		})

		It("reports the open item", func() {
			Expect(result.OpenItems).To(ContainElement(ContainSubstring("an open criterion")))
		})
	})

	Context("goal completes without close-out fields", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "active"},
				domain.FileMetadata{Name: goalName},
				completeGoalContent("active"),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("writes the goal in a single write", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})

		It("persists status completed without close-out fields", func() {
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusCompleted))
			Expect(writtenGoal.GetString("aborted_reason")).To(Equal(""))
			Expect(writtenGoal.GetString("gate_successor")).To(Equal(""))
		})

		It("persists phase done", func() {
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("one-step close-out writes reason and successor with the status", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "active"},
				domain.FileMetadata{Name: goalName},
				completeGoalContent("active"),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
			reason = "achieved"
			gateSuccessor = "none"
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("writes the goal in a single write", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
		})

		It("persists reason and successor with the status", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.GetString("aborted_reason")).To(Equal("achieved"))
			Expect(writtenGoal.GetString("gate_successor")).To(Equal("none"))
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusCompleted))
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})
	})

	Context("goal at phase planning completes to phase done", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress", "phase": "planning"},
				domain.FileMetadata{Name: goalName},
				completeGoalContent("in_progress"),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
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

	Context("goal at phase execution completes to phase done", func() {
		BeforeEach(func() {
			goal = domain.NewGoal(
				map[string]any{"status": "in_progress", "phase": "execution"},
				domain.FileMetadata{Name: goalName},
				completeGoalContent("in_progress"),
			)
			mockGoalStorage.FindGoalByNameReturns(goal, nil)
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

	Context("success", func() {
		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("writes goal with completed status", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Status()).To(Equal(domain.GoalStatusCompleted))
			Expect(writtenGoal.Completed()).NotTo(BeNil())
		})

		It("writes goal with done phase", func() {
			Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			_, writtenGoal := mockGoalStorage.WriteGoalArgsForCall(0)
			Expect(writtenGoal.Phase()).NotTo(BeNil())
			Expect(*writtenGoal.Phase()).To(Equal(domain.GoalPhaseDone))
		})

		It("returns result with success true", func() {
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal(goalName))
			Expect(result.Vault).To(Equal(vaultName))
		})
	})

	Context("WriteGoal error", func() {
		BeforeEach(func() {
			mockGoalStorage.WriteGoalReturns(ErrTest)
		})

		It("returns error", func() {
			Expect(err).NotTo(BeNil())
		})
	})

	Context("parent cascade", func() {
		Context("goal with no topics", func() {
			It("does not cascade", func() {
				Expect(mockTopicCompleteOperation.ExecuteCallCount()).To(Equal(0))
				Expect(result.Parents).To(BeEmpty())
			})
		})

		Context("goal declaring a topic", func() {
			BeforeEach(func() {
				mockGoalStorage.FindGoalByNameReturns(
					goalWithTopics("active", []string{"My Topic"}),
					nil,
				)
			})

			It("cascades to the declared topic", func() {
				Expect(mockTopicCompleteOperation.ExecuteCallCount()).To(Equal(1))
				ctxArg, vaultPathArg, topicNameArg, vaultNameArg :=
					mockTopicCompleteOperation.ExecuteArgsForCall(0)
				Expect(ctxArg).To(Equal(ctx))
				Expect(vaultPathArg).To(Equal(vaultPath))
				Expect(topicNameArg).To(Equal("My Topic"))
				Expect(vaultNameArg).To(Equal(vaultName))
				Expect(result.Parents).To(HaveLen(1))
				Expect(result.Parents[0].Result).To(Equal(ops.ParentResultCompleted))
			})
		})

		Context("topic refuses", func() {
			BeforeEach(func() {
				mockGoalStorage.FindGoalByNameReturns(
					goalWithTopics("active", []string{"My Topic"}),
					nil,
				)
				mockTopicCompleteOperation.ExecuteReturns(
					ops.MutationResult{Success: false, OpenItems: []string{"gate item"}},
					ErrTest,
				)
			})

			It("reports a refused topic and still completes the goal", func() {
				Expect(err).To(BeNil())
				Expect(result.Success).To(BeTrue())
				Expect(result.Parents).To(HaveLen(1))
				Expect(result.Parents[0].Result).To(Equal(ops.ParentResultRefused))
				Expect(result.Parents[0].OpenItems).To(Equal([]string{"gate item"}))
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(1))
			})
		})

		Context("topic declared as a wikilink", func() {
			BeforeEach(func() {
				mockGoalStorage.FindGoalByNameReturns(
					goalWithTopics("active", []string{"[[My Topic|label]]"}),
					nil,
				)
			})

			It("normalises the wikilink topic name", func() {
				Expect(mockTopicCompleteOperation.ExecuteCallCount()).To(Equal(1))
				_, _, topicNameArg, _ := mockTopicCompleteOperation.ExecuteArgsForCall(0)
				Expect(topicNameArg).To(Equal("My Topic"))
			})
		})

		Context("goal already completed", func() {
			BeforeEach(func() {
				mockGoalStorage.FindGoalByNameReturns(
					goalWithTopics("completed", []string{"My Topic"}),
					nil,
				)
			})

			It("cascades from an already-completed goal", func() {
				Expect(mockTopicCompleteOperation.ExecuteCallCount()).To(Equal(1))
				Expect(result.Parents).To(HaveLen(1))
				Expect(result.Parents[0].Result).To(Equal(ops.ParentResultCompleted))
				Expect(mockGoalStorage.WriteGoalCallCount()).To(Equal(0))
			})
		})

		Context("goal refuses", func() {
			BeforeEach(func() {
				mockGoalStorage.FindGoalByNameReturns(
					domain.NewGoal(
						map[string]any{"status": "in_progress", "topics": []string{"My Topic"}},
						domain.FileMetadata{Name: goalName},
						domain.Content(
							"---\nstatus: in_progress\n---\n# Success Criteria\n- [ ] an open criterion\n"+
								"# Definition of Done\n- [x] done\n",
						),
					),
					nil,
				)
			})

			It("does not cascade", func() {
				Expect(err).NotTo(BeNil())
				Expect(mockTopicCompleteOperation.ExecuteCallCount()).To(Equal(0))
			})
		})
	})
})

var _ = Describe("Closure gate: goal closes on its own criteria", func() {
	var (
		ctx       context.Context
		vaultPath string
		op        ops.GoalCompleteOperation
	)

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-goal-closure-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(vaultPath) })

		Expect(os.MkdirAll(filepath.Join(vaultPath, "Goals"), 0750)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0750)).To(Succeed())

		config := &storage.Config{
			TasksDir:  "Tasks",
			GoalsDir:  "Goals",
			TopicsDir: "Topics",
		}
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-17T12:00:00Z"))
		op = ops.NewGoalCompleteOperation(
			storage.NewGoalStorage(config),
			currentDateTime,
			ops.NewTopicCompleteOperation(storage.NewTopicStorage(config), currentDateTime),
			storage.NewTopicStorage(config),
		)
	})

	writeFile := func(rel, content string) string {
		path := filepath.Join(vaultPath, rel)
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}

	readFile := func(path string) []byte {
		data, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		return data
	}

	writeChildren := func() (string, string) {
		first := writeFile(
			filepath.Join("Tasks", "First Task.md"),
			"---\nstatus: in_progress\nphase: execution\nclaude_session_id: sess-1\n"+
				"goals:\n  - \"[[My Goal]]\"\n---\n# First Task\n",
		)
		second := writeFile(
			filepath.Join("Tasks", "Second Task.md"),
			"---\nstatus: next\nphase: planning\nclaude_session_id: sess-2\n"+
				"goals:\n  - \"[[My Goal]]\"\n---\n# Second Task\n",
		)
		return first, second
	}

	It("closes the goal while both linked task files stay byte-identical", func() {
		goalPath := writeFile(
			filepath.Join("Goals", "My Goal.md"),
			"---\nstatus: in_progress\n---\n# Success Criteria\n- [x] done\n"+
				"# Definition of Done\n- [x] done\n",
		)
		firstPath, secondPath := writeChildren()
		firstBefore := readFile(firstPath)
		secondBefore := readFile(secondPath)

		result, err := op.Execute(ctx, vaultPath, "My Goal", "test-vault", false, "", "")

		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(string(readFile(goalPath))).To(ContainSubstring("status: completed"))
		Expect(readFile(firstPath)).To(Equal(firstBefore))
		Expect(readFile(secondPath)).To(Equal(secondBefore))
		Expect(string(readFile(firstPath))).To(ContainSubstring("status: in_progress"))
		Expect(string(readFile(firstPath))).To(ContainSubstring("phase: execution"))
		Expect(string(readFile(firstPath))).To(ContainSubstring("claude_session_id: sess-1"))
		Expect(string(readFile(secondPath))).To(ContainSubstring("status: next"))
		Expect(string(readFile(secondPath))).To(ContainSubstring("phase: planning"))
		Expect(string(readFile(secondPath))).To(ContainSubstring("claude_session_id: sess-2"))
	})

	It(
		"refuses an open Success Criteria box and leaves the goal and linked tasks untouched",
		func() {
			goalPath := writeFile(
				filepath.Join("Goals", "My Goal.md"),
				"---\nstatus: in_progress\n---\n# Success Criteria\n- [ ] an open criterion\n"+
					"# Definition of Done\n- [x] done\n",
			)
			firstPath, secondPath := writeChildren()
			firstBefore := readFile(firstPath)
			secondBefore := readFile(secondPath)

			result, err := op.Execute(ctx, vaultPath, "My Goal", "test-vault", false, "", "")

			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("an open criterion"))
			Expect(result.Success).To(BeFalse())
			Expect(string(readFile(goalPath))).To(ContainSubstring("status: in_progress"))
			Expect(readFile(firstPath)).To(Equal(firstBefore))
			Expect(readFile(secondPath)).To(Equal(secondBefore))
		},
	)
})
