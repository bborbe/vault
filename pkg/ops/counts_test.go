// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"os"
	"path/filepath"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

// countsGoalPage builds a goal page from a markdown body placed after the
// frontmatter block.
func countsGoalPage(name, body string) *domain.Goal {
	return domain.NewGoal(
		map[string]any{"status": "in_progress"},
		domain.FileMetadata{Name: name, FilePath: "/vault/Goals/" + name + ".md"},
		domain.Content("---\nstatus: in_progress\n---\n"+body),
	)
}

// countsTopicPage builds a topic page from a markdown body.
func countsTopicPage(name, body string) *domain.Topic {
	return domain.NewTopic(
		map[string]any{"status": "in_progress"},
		domain.FileMetadata{Name: name, FilePath: "/vault/Topics/" + name + ".md"},
		domain.Content("---\nstatus: in_progress\n---\n"+body),
	)
}

// countsTask builds a task with the given frontmatter relations.
func countsTask(name, status string, data map[string]any) *domain.Task {
	frontmatter := map[string]any{"status": status}
	for key, value := range data {
		frontmatter[key] = value
	}
	return domain.NewTask(
		frontmatter,
		domain.FileMetadata{Name: name},
		domain.Content(""),
	)
}

var _ = Describe("CountsOperation", func() {
	var (
		ctx       context.Context
		mockGoals *mocks.GoalStorage
		mockTasks *mocks.TaskStorage
		mockTopic *mocks.TopicStorage
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockGoals = &mocks.GoalStorage{}
		mockTasks = &mocks.TaskStorage{}
		mockTopic = &mocks.TopicStorage{}
	})

	Describe("goal child rows", func() {
		It(
			"buckets completed, aborted and open children, counting an empty status as open",
			func() {
				page := countsGoalPage("My Goal", "# Success Criteria\n- [x] done\n")
				mockGoals.FindGoalByNameReturns(page, nil)
				mockTasks.ListTasksTolerantReturns([]*domain.Task{
					countsTask(
						"done",
						"completed",
						map[string]any{"goals": []string{"[[My Goal]]"}},
					),
					countsTask("gone", "aborted", map[string]any{"goals": []string{"[[My Goal]]"}}),
					countsTask("open", "", map[string]any{"goals": []string{"[[My Goal]]"}}),
				}, nil, nil)

				op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
				result, err := op.Execute(ctx, "/vault", "My Goal")

				Expect(err).To(BeNil())
				Expect(result.ChildTotal).To(Equal(3))
				Expect(result.ChildCompleted).To(Equal(1))
				Expect(result.ChildAborted).To(Equal(1))
				Expect(result.ChildOpen).To(Equal(1))
			},
		)

		It("excludes a child naming a different goal", func() {
			page := countsGoalPage("My Goal", "# Success Criteria\n- [x] done\n")
			mockGoals.FindGoalByNameReturns(page, nil)
			mockTasks.ListTasksTolerantReturns([]*domain.Task{
				countsTask("mine", "completed", map[string]any{"goals": []string{"[[My Goal]]"}}),
				countsTask("other", "next", map[string]any{"goals": []string{"[[Other Goal]]"}}),
			}, nil, nil)

			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Goal")

			Expect(err).To(BeNil())
			Expect(result.ChildTotal).To(Equal(1))
			Expect(result.ChildCompleted).To(Equal(1))
			Expect(result.ChildOpen).To(Equal(0))
		})
	})

	Describe("topic child rows", func() {
		It("counts a child linked through goals, topics or the singular topic", func() {
			page := countsTopicPage("My Topic", "# Success Criteria\n- [x] done\n")
			mockTopic.FindTopicByNameReturns(page, nil)
			mockTasks.ListTasksTolerantReturns([]*domain.Task{
				countsTask(
					"via-goal",
					"completed",
					map[string]any{"goals": []string{"[[My Topic]]"}},
				),
				countsTask(
					"via-topics",
					"next",
					map[string]any{"topics": []string{"[[My Topic]]"}},
				),
				countsTask("via-topic", "aborted", map[string]any{"topic": "[[My Topic]]"}),
				countsTask("unrelated", "next", map[string]any{"goals": []string{"[[Other]]"}}),
			}, nil, nil)

			op := ops.NewTopicCountsOperation(mockTopic, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Topic")

			Expect(err).To(BeNil())
			Expect(result.ChildTotal).To(Equal(3))
			Expect(result.ChildCompleted).To(Equal(1))
			Expect(result.ChildAborted).To(Equal(1))
			Expect(result.ChildOpen).To(Equal(1))
		})
	})

	Describe("section counts", func() {
		It("counts one ticked and one unticked Success Criterion", func() {
			page := countsGoalPage(
				"My Goal",
				"# Success Criteria\n- [x] one\n- [ ] two\n# Definition of Done\n- [x] done\n",
			)
			mockGoals.FindGoalByNameReturns(page, nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, nil)

			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Goal")

			Expect(err).To(BeNil())
			Expect(result.SCTicked).To(Equal(1))
			Expect(result.SCTotal).To(Equal(2))
		})

		It("counts the goal Definition of Done", func() {
			page := countsGoalPage(
				"My Goal",
				"# Success Criteria\n- [x] done\n# Definition of Done\n- [x] one\n- [ ] two\n",
			)
			mockGoals.FindGoalByNameReturns(page, nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, nil)

			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Goal")

			Expect(err).To(BeNil())
			Expect(result.DoDTicked).To(Equal(1))
			Expect(result.DoDTotal).To(Equal(2))
		})

		It("counts the topic Completion Gate", func() {
			page := countsTopicPage(
				"My Topic",
				"# Success Criteria\n- [x] done\n# Completion Gate\n- [x] one\n- [ ] two\n",
			)
			mockTopic.FindTopicByNameReturns(page, nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, nil)

			op := ops.NewTopicCountsOperation(mockTopic, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Topic")

			Expect(err).To(BeNil())
			Expect(result.DoDTicked).To(Equal(1))
			Expect(result.DoDTotal).To(Equal(2))
		})
	})

	Describe("Status Summary checks", func() {
		executeGoal := func(body string) ops.CountsResult {
			mockGoals.FindGoalByNameReturns(countsGoalPage("My Goal", body), nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, nil)
			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Goal")
			Expect(err).To(BeNil())
			return result
		}

		executeGoalTasks := func(body string, tasks []*domain.Task) ops.CountsResult {
			mockGoals.FindGoalByNameReturns(countsGoalPage("My Goal", body), nil)
			mockTasks.ListTasksTolerantReturns(tasks, nil, nil)
			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)
			result, err := op.Execute(ctx, "/vault", "My Goal")
			Expect(err).To(BeNil())
			return result
		}

		// childTasks builds children linked to My Goal with the given statuses.
		childTasks := func(statuses ...string) []*domain.Task {
			tasks := make([]*domain.Task, 0, len(statuses))
			for index, status := range statuses {
				tasks = append(tasks, countsTask(
					"child-"+strconv.Itoa(index),
					status,
					map[string]any{"goals": []string{"[[My Goal]]"}},
				))
			}
			return tasks
		}

		It("compares every child figure written on a task-rows line", func() {
			result := executeGoalTasks(
				"# Status Summary\n"+
					"**92 task rows — 75 terminal (66 completed, 9 aborted), 17 open**\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(HaveLen(4))
			Expect(result.Mismatches[0].Field).To(Equal("child_total"))
			Expect(result.Mismatches[0].Written).To(Equal("92"))
			Expect(result.Mismatches[0].Derived).To(Equal("5"))
			Expect(result.Mismatches[1].Field).To(Equal("child_completed"))
			Expect(result.Mismatches[1].Written).To(Equal("66"))
			Expect(result.Mismatches[1].Derived).To(Equal("2"))
			Expect(result.Mismatches[2].Field).To(Equal("child_aborted"))
			Expect(result.Mismatches[2].Written).To(Equal("9"))
			Expect(result.Mismatches[2].Derived).To(Equal("1"))
			Expect(result.Mismatches[3].Field).To(Equal("child_open"))
			Expect(result.Mismatches[3].Written).To(Equal("17"))
			Expect(result.Mismatches[3].Derived).To(Equal("2"))
		})

		It("reports no mismatch when the child figures agree", func() {
			result := executeGoalTasks(
				"# Status Summary\n"+
					"3 task rows — 1 terminal (1 completed, 1 aborted), 1 open\n",
				childTasks("completed", "aborted", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not compare an open figure followed by boxes", func() {
			result := executeGoalTasks(
				"# Status Summary\n5 task rows · 0 open boxes\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not compare a boxes/open tally or a done/open pair", func() {
			result := executeGoalTasks(
				"# Status Summary\n"+
					"5 task rows · 17/17 boxes, 0 open\n"+
					"5 task rows · 12 done / 3 open\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not compare a fraction or a terminal completed/aborted pair", func() {
			result := executeGoalTasks(
				"# Status Summary\n"+
					"5 task rows · 9 of 10 completed\n"+
					"5 task rows · 50 completed/aborted\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not compare goals or a narrative aborted", func() {
			result := executeGoalTasks(
				"# Status Summary\n5 task rows · 9 completed goals · 2 aborted as moot\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not treat a bare rows figure as a child total", func() {
			result := executeGoalTasks(
				"# Status Summary\n5 task rows · 60 rows · 60 ticked\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("compares figures whose status words are backticked", func() {
			statuses := make([]string, 0, 64)
			for i := 0; i < 40; i++ {
				statuses = append(statuses, "completed")
			}
			for i := 0; i < 24; i++ {
				statuses = append(statuses, "aborted")
			}

			result := executeGoalTasks(
				"# Status Summary\n"+
					"**64 member tasks — 41 `completed` · 23 `aborted` · 0 open**\n",
				childTasks(statuses...),
			)

			Expect(result.Mismatches).To(HaveLen(2))
			Expect(result.Mismatches[0].Field).To(Equal("child_completed"))
			Expect(result.Mismatches[0].Written).To(Equal("41"))
			Expect(result.Mismatches[0].Derived).To(Equal("40"))
			Expect(result.Mismatches[1].Field).To(Equal("child_aborted"))
			Expect(result.Mismatches[1].Written).To(Equal("23"))
			Expect(result.Mismatches[1].Derived).To(Equal("24"))
		})

		It("skips a historical snapshot line", func() {
			result := executeGoalTasks(
				"# Status Summary\n"+
					"5 task rows · **Snapshot 2026-11-16T16:35 (historical — superseded by the "+
					"Progress line above; kept for provenance):** **73 terminal · 18 open**\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("reports at most one mismatch per field across lines", func() {
			result := executeGoalTasks(
				"# Status Summary\n5 task rows\n7 task rows\n",
				childTasks("completed", "completed", "aborted", "next", "next"),
			)

			Expect(result.Mismatches).To(HaveLen(1))
			Expect(result.Mismatches[0].Field).To(Equal("child_total"))
			Expect(result.Mismatches[0].Written).To(Equal("7"))
			Expect(result.Mismatches[0].Derived).To(Equal("5"))
		})

		It("ignores the mixed shapes a real goal page carries", func() {
			statuses := make([]string, 0, 64)
			for i := 0; i < 41; i++ {
				statuses = append(statuses, "completed")
			}
			for i := 0; i < 23; i++ {
				statuses = append(statuses, "aborted")
			}

			result := executeGoalTasks(
				"# Status Summary\n"+
					"**64 member tasks — 41 `completed` · 23 `aborted` · 0 open**\n"+
					"12 done / 3 open\n"+
					"17/17 boxes, 0 open\n",
				childTasks(statuses...),
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("reports no mismatch when the written figures are correct", func() {
			result := executeGoal(
				"# Status Summary\nSC 2/2 · DoD 1/2\n" +
					"# Success Criteria\n- [x] one\n- [x] two\n" +
					"# Definition of Done\n- [x] one\n- [ ] two\n",
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("reports one mismatch for a stale number-first figure", func() {
			result := executeGoal(
				"# Status Summary\n1/2 success criteria\n" +
					"# Success Criteria\n- [x] one\n- [x] two\n" +
					"# Definition of Done\n- [x] done\n",
			)

			Expect(result.Mismatches).To(HaveLen(1))
			Expect(result.Mismatches[0].Field).To(Equal("SC"))
			Expect(result.Mismatches[0].Written).To(Equal("1/2"))
			Expect(result.Mismatches[0].Derived).To(Equal("2/2"))
			Expect(result.Mismatches[0].Line).To(ContainSubstring("success criteria"))
		})

		It("reports one mismatch for a stale prefix figure", func() {
			result := executeGoal(
				"# Status Summary\nSC 1/2\n" +
					"# Success Criteria\n- [x] one\n- [x] two\n" +
					"# Definition of Done\n- [x] done\n",
			)

			Expect(result.Mismatches).To(HaveLen(1))
			Expect(result.Mismatches[0].Field).To(Equal("SC"))
			Expect(result.Mismatches[0].Written).To(Equal("1/2"))
			Expect(result.Mismatches[0].Derived).To(Equal("2/2"))
		})

		It("reports no mismatch for prose with no recognizable figure", func() {
			result := executeGoal(
				"# Status Summary\nProgress is steady with no blockers.\n" +
					"# Success Criteria\n- [x] one\n# Definition of Done\n- [x] done\n",
			)

			Expect(result.Mismatches).To(BeEmpty())
		})

		It("does not compare a tasks figure", func() {
			result := executeGoal(
				"# Status Summary\n3/4 tasks\n" +
					"# Success Criteria\n- [x] one\n# Definition of Done\n- [x] done\n",
			)

			Expect(result.Mismatches).To(BeEmpty())
		})
	})

	Describe("error paths", func() {
		It("propagates a not-found error from the goal lookup", func() {
			mockGoals.FindGoalByNameReturns(nil, storage.ErrNotFound)
			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)

			_, err := op.Execute(ctx, "/vault", "Missing")

			Expect(stderrors.Is(err, storage.ErrNotFound)).To(BeTrue())
		})

		It("wraps a task listing failure for a goal", func() {
			mockGoals.FindGoalByNameReturns(countsGoalPage("My Goal", ""), nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, stderrors.New("boom"))
			op := ops.NewGoalCountsOperation(mockGoals, mockTasks)

			_, err := op.Execute(ctx, "/vault", "My Goal")

			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("list tasks"))
		})

		It("propagates a not-found error from the topic lookup", func() {
			mockTopic.FindTopicByNameReturns(nil, storage.ErrNotFound)
			op := ops.NewTopicCountsOperation(mockTopic, mockTasks)

			_, err := op.Execute(ctx, "/vault", "Missing")

			Expect(stderrors.Is(err, storage.ErrNotFound)).To(BeTrue())
		})

		It("wraps a task listing failure for a topic", func() {
			mockTopic.FindTopicByNameReturns(countsTopicPage("My Topic", ""), nil)
			mockTasks.ListTasksTolerantReturns(nil, nil, stderrors.New("boom"))
			op := ops.NewTopicCountsOperation(mockTopic, mockTasks)

			_, err := op.Execute(ctx, "/vault", "My Topic")

			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("list tasks"))
		})
	})

	Describe("read-only behaviour", func() {
		It("leaves the page file byte-identical across two runs", func() {
			vaultPath, err := os.MkdirTemp("", "vault-counts-*")
			Expect(err).To(BeNil())
			defer func() { _ = os.RemoveAll(vaultPath) }()

			Expect(os.MkdirAll(filepath.Join(vaultPath, "Goals"), 0750)).To(Succeed())
			Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0750)).To(Succeed())

			content := "---\nstatus: in_progress\n---\n" +
				"# Status Summary\nSC 1/1 · DoD 1/1\n" +
				"# Success Criteria\n- [x] done\n" +
				"# Definition of Done\n- [x] done\n"
			goalPath := filepath.Join(vaultPath, "Goals", "My Goal.md")
			Expect(os.WriteFile(goalPath, []byte(content), 0600)).To(Succeed())

			config := &storage.Config{TasksDir: "Tasks", GoalsDir: "Goals"}
			op := ops.NewGoalCountsOperation(
				storage.NewGoalStorage(config),
				storage.NewTaskStorage(config),
			)

			before, err := os.ReadFile(goalPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())

			_, err = op.Execute(ctx, vaultPath, "My Goal")
			Expect(err).To(BeNil())
			_, err = op.Execute(ctx, vaultPath, "My Goal")
			Expect(err).To(BeNil())

			after, err := os.ReadFile(goalPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(after).To(Equal(before))
		})
	})

	Describe("tolerant task listing", func() {
		It("counts the readable children and names a frontmatter-less file", func() {
			vaultPath, err := os.MkdirTemp("", "vault-counts-tolerant-*")
			Expect(err).To(BeNil())
			defer func() { _ = os.RemoveAll(vaultPath) }()

			Expect(os.MkdirAll(filepath.Join(vaultPath, "Goals"), 0750)).To(Succeed())
			Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0750)).To(Succeed())

			goalContent := "---\nstatus: in_progress\n---\n" +
				"# Success Criteria\n- [x] done\n"
			Expect(os.WriteFile(
				filepath.Join(vaultPath, "Goals", "My Goal.md"),
				[]byte(goalContent),
				0600,
			)).To(Succeed())

			childContent := "---\nstatus: completed\ngoals:\n  - \"[[My Goal]]\"\n---\n# Child\n"
			Expect(os.WriteFile(
				filepath.Join(vaultPath, "Tasks", "Child.md"),
				[]byte(childContent),
				0600,
			)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(vaultPath, "Tasks", "Broken.md"),
				[]byte("no frontmatter here\n"),
				0600,
			)).To(Succeed())

			config := &storage.Config{TasksDir: "Tasks", GoalsDir: "Goals"}
			op := ops.NewGoalCountsOperation(
				storage.NewGoalStorage(config),
				storage.NewTaskStorage(config),
			)

			result, err := op.Execute(ctx, vaultPath, "My Goal")
			Expect(err).To(BeNil())
			Expect(result.ChildTotal).To(Equal(1))
			Expect(result.ChildCompleted).To(Equal(1))
			Expect(result.Skipped).To(Equal([]string{"Broken.md"}))
		})
	})

	Describe("JSON shape", func() {
		It("renders every key in snake_case, including the nested mismatch", func() {
			result := ops.CountsResult{
				Name:     "My Goal",
				FilePath: "/vault/Goals/My Goal.md",
				Mismatches: []ops.CountMismatch{
					{Line: "SC 1/2", Written: "1/2", Derived: "2/2", Field: "SC"},
				},
				Skipped: []string{"Broken.md"},
			}

			raw, err := json.Marshal(result)
			Expect(err).To(BeNil())

			var decoded map[string]any
			Expect(json.Unmarshal(raw, &decoded)).To(Succeed())
			Expect(decoded).To(HaveKey("name"))
			Expect(decoded).To(HaveKey("file_path"))
			Expect(decoded).To(HaveKey("child_total"))
			Expect(decoded).To(HaveKey("child_completed"))
			Expect(decoded).To(HaveKey("child_aborted"))
			Expect(decoded).To(HaveKey("child_open"))
			Expect(decoded).To(HaveKey("sc_ticked"))
			Expect(decoded).To(HaveKey("sc_total"))
			Expect(decoded).To(HaveKey("dod_ticked"))
			Expect(decoded).To(HaveKey("dod_total"))
			Expect(decoded).To(HaveKey("mismatches"))
			Expect(decoded).To(HaveKey("skipped"))
			Expect(decoded["skipped"]).To(Equal([]any{"Broken.md"}))

			mismatches, ok := decoded["mismatches"].([]any)
			Expect(ok).To(BeTrue())
			Expect(mismatches).To(HaveLen(1))
			nested, ok := mismatches[0].(map[string]any)
			Expect(ok).To(BeTrue())
			Expect(nested).To(HaveKey("line"))
			Expect(nested).To(HaveKey("written"))
			Expect(nested).To(HaveKey("derived"))
			Expect(nested).To(HaveKey("field"))
		})
	})
})
