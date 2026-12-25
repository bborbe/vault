// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	stderrors "errors"
	"os"
	"path/filepath"
	"strings"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

const gtlTestGoal = "Repro Goal"

type gtlScratchVault struct {
	root     string
	goals    string
	tasks    string
	goalFile string
}

func newGTLScratchVault(rows string) *gtlScratchVault {
	root := GinkgoT().TempDir()
	v := &gtlScratchVault{
		root:     root,
		goals:    filepath.Join(root, "24 Goals"),
		tasks:    filepath.Join(root, "25 Tasks"),
		goalFile: filepath.Join(root, "24 Goals", gtlTestGoal+".md"),
	}
	Expect(os.MkdirAll(v.goals, 0o750)).To(Succeed())
	Expect(os.MkdirAll(v.tasks, 0o750)).To(Succeed())
	Expect(os.WriteFile(v.goalFile, []byte(
		"---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Tasks\n\n"+rows+"\n",
	), 0o600)).To(Succeed())
	return v
}

func (v *gtlScratchVault) addTask(stem string, status string) string {
	path := filepath.Join(v.tasks, stem+".md")
	content := "---\nstatus: " + status + "\nphase: execution\ngoals:\n    - '[[Repro Goal]]'\n---\nTags: [[Task]]\n\n---\n\n# Progress\n\n- working\n"
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	return path
}

func (v *gtlScratchVault) rows() []string {
	content, err := os.ReadFile(v.goalFile)
	Expect(err).NotTo(HaveOccurred())
	rows := make([]string, 0)
	for _, ln := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(ln, "- [") {
			rows = append(rows, ln)
		}
	}
	return rows
}

func newGTLTestOperation() ops.GoalTaskLinkSyncOperation {
	currentDateTime := libtime.NewCurrentDateTime()
	currentDateTime.SetNow(libtimetest.ParseDateTime("2026-12-22T12:00:00Z"))
	return ops.NewGoalTaskLinkSyncOperation(currentDateTime)
}

func runGTLTask(vault *gtlScratchVault, taskFiles ...string) (ops.GoalTaskLinkSyncResult, error) {
	return newGTLTestOperation().Execute(context.Background(), vault.root, ops.GoalTaskLinkSyncOptions{
		TaskFiles: taskFiles,
	})
}

var _ = Describe("GoalTaskLinkSyncOperation", func() {
	Describe("reader marker rules (test_goal_task_link_duplicate.py ReaderMarkerTest)", func() {
		It("counts every checkbox marker as membership so no row is duplicated", func() {
			vault := newGTLScratchVault(
				"- [ ] [[Open Task]]\n" +
					"- [x] [[Done Task]]\n" +
					"- [/] [[In Progress Task]]\n" +
					"- [X] [[Capital Task]]\n" +
					"- [v] [[Checked Task]]",
			)
			before := vault.rows()
			for _, stem := range []string{
				"Open Task", "Done Task", "In Progress Task", "Capital Task", "Checked Task",
			} {
				status := "in_progress"
				if stem == "Done Task" {
					status = "completed"
				}
				result, err := runGTLTask(vault, vault.addTask(stem, status))
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Changes).To(BeEmpty(), stem+" was not counted as membership")
			}
			Expect(vault.rows()).To(Equal(before))
		})

		It("closes the forward gap for a task listed as an in-progress row", func() {
			vault := newGTLScratchVault("- [/] [[In Progress Task]]")
			result, err := runGTLTask(vault, vault.addTask("In Progress Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(BeEmpty())
			Expect(vault.rows()).To(Equal([]string{"- [/] [[In Progress Task]]"}))
		})
	})

	Describe("writer idempotency (test_goal_task_link_duplicate.py WriterIdempotencyTest)", func() {
		var vault *gtlScratchVault
		BeforeEach(func() {
			vault = newGTLScratchVault("- [/] [[Existing Task]]")
		})

		It("does not duplicate a row for an in-progress task", func() {
			_, err := runGTLTask(vault, vault.addTask("Existing Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vault.rows()).To(Equal([]string{"- [/] [[Existing Task]]"}))
		})

		It("writes exactly one row for a genuinely new task", func() {
			_, err := runGTLTask(vault, vault.addTask("Brand New Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vault.rows()).To(ContainElement("- [ ] [[Brand New Task]]"))
		})

		It("is idempotent on a repeat write", func() {
			task := vault.addTask("Brand New Task", "in_progress")
			_, err := runGTLTask(vault, task)
			Expect(err).NotTo(HaveOccurred())
			_, err = runGTLTask(vault, task)
			Expect(err).NotTo(HaveOccurred())
			count := 0
			for _, row := range vault.rows() {
				if row == "- [ ] [[Brand New Task]]" {
					count++
				}
			}
			Expect(count).To(Equal(1))
		})
	})

	Describe("writer box rules (test_goal_task_row_box.py WriterBoxTest)", func() {
		var vault *gtlScratchVault
		BeforeEach(func() {
			vault = newGTLScratchVault(
				"- [ ] [[Done Task]] — closes SC1\n" +
					"- [ ] [[Aborted Task]] — no criterion: not measured\n" +
					"- [ ] [[Open Task]] — supports SC2",
			)
		})

		It("ticks a completed task's row", func() {
			_, err := runGTLTask(vault, vault.addTask("Done Task", "completed"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vault.rows()).To(ContainElement("- [x] [[Done Task]] — closes SC1"))
		})

		It("leaves an aborted task's row unticked", func() {
			_, err := runGTLTask(vault, vault.addTask("Aborted Task", "aborted"))
			Expect(err).NotTo(HaveOccurred())
			Expect(
				vault.rows(),
			).To(ContainElement("- [ ] [[Aborted Task]] — no criterion: not measured"))
		})

		It("leaves a non-terminal task's row unticked", func() {
			_, err := runGTLTask(vault, vault.addTask("Open Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vault.rows()).To(ContainElement("- [ ] [[Open Task]] — supports SC2"))
		})

		It("changes only the box and keeps the suffix byte-identical", func() {
			before := vault.rows()
			_, err := runGTLTask(vault, vault.addTask("Done Task", "completed"))
			Expect(err).NotTo(HaveOccurred())
			after := vault.rows()
			Expect(after).To(HaveLen(len(before)))
			done := make([]string, 0)
			for _, ln := range after {
				if strings.Contains(ln, "Done Task") {
					done = append(done, ln)
				}
			}
			Expect(done).To(Equal([]string{"- [x] [[Done Task]] — closes SC1"}))
		})

		It("never unticks a reopened task", func() {
			vault = newGTLScratchVault("- [x] [[Open Task]] — supports SC2")
			_, err := runGTLTask(vault, vault.addTask("Open Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vault.rows()).To(ContainElement("- [x] [[Open Task]] — supports SC2"))
		})
	})

	Describe("sync-boxes (test_goal_task_row_box.py WriterSyncBoxesTest)", func() {
		It("ticks completed rows across goals and adds no row", func() {
			vault := newGTLScratchVault(
				"- [ ] [[Done Task]]\n- [ ] [[Open Task]]\n- [ ] [[Ghost Task]]",
			)
			_ = vault.addTask("Done Task", "completed")
			_ = vault.addTask("Open Task", "in_progress")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{SyncBoxes: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(Equal([]string{"  x Repro Goal  (1 row)"}))
			Expect(vault.rows()).To(Equal([]string{
				"- [x] [[Done Task]]",
				"- [ ] [[Open Task]]",
				"- [ ] [[Ghost Task]]",
			}))
		})
	})

	Describe(
		"leading-link rule (Goal-Task-Link-Write Sync-Boxes Ticks a Row From Any Completed Wikilink)",
		func() {
			It(
				"leaves an open leading row unticked when its description links a completed task",
				func() {
					vault := newGTLScratchVault(
						"- [ ] [[Open Task]] — blocked by [[Done Task]]\n" +
							"- [ ] [[Done Task]] — closes SC1",
					)
					_ = vault.addTask("Open Task", "in_progress")
					_ = vault.addTask("Done Task", "completed")
					result, err := newGTLTestOperation().Execute(
						context.Background(),
						vault.root,
						ops.GoalTaskLinkSyncOptions{SyncBoxes: true},
					)
					Expect(err).NotTo(HaveOccurred())
					Expect(result.Changes).To(Equal([]string{"  x Repro Goal  (1 row)"}))
					Expect(vault.rows()).To(Equal([]string{
						"- [ ] [[Open Task]] — blocked by [[Done Task]]",
						"- [x] [[Done Task]] — closes SC1",
					}))
				},
			)

			It(
				"ticks a leading completed link even when the description links an open task",
				func() {
					vault := newGTLScratchVault(
						"- [ ] [[Done Task]] — supports [[Open Task]]",
					)
					_ = vault.addTask("Done Task", "completed")
					_ = vault.addTask("Open Task", "in_progress")
					result, err := runGTLTask(vault, vault.addTask("Done Task", "completed"))
					Expect(err).NotTo(HaveOccurred())
					Expect(result.Changes).To(Equal([]string{"  x Repro Goal  <- Done Task"}))
					Expect(
						vault.rows(),
					).To(Equal([]string{"- [x] [[Done Task]] — supports [[Open Task]]"}))
				},
			)

			It("leaves an open leading row unticked on the task hook path too", func() {
				vault := newGTLScratchVault("- [ ] [[Open Task]] — blocked by [[Done Task]]")
				_ = vault.addTask("Done Task", "completed")
				result, err := runGTLTask(vault, vault.addTask("Open Task", "in_progress"))
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Changes).To(BeEmpty())
				Expect(
					vault.rows(),
				).To(Equal([]string{"- [ ] [[Open Task]] — blocked by [[Done Task]]"}))
			})
		},
	)

	Describe("insert row rules (w5)", func() {
		It("creates a # Tasks section above # Related when none exists", func() {
			vault := newGTLScratchVault("")
			content := "---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Success Criteria\n\n- [ ] SC1\n\n# Related\n\n- [[Other]]\n"
			Expect(os.WriteFile(vault.goalFile, []byte(content), 0o600)).To(Succeed())
			_, err := runGTLTask(vault, vault.addTask("New Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			written, err := os.ReadFile(vault.goalFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(written)).To(Equal(
				"---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Success Criteria\n\n- [ ] SC1\n\n# Tasks\n\n- [ ] [[New Task]]\n\n# Related\n\n- [[Other]]\n",
			))
		})

		It("creates a # Tasks section at end of file when neither heading exists", func() {
			vault := newGTLScratchVault("")
			content := "---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Impact\n\n- text\n"
			Expect(os.WriteFile(vault.goalFile, []byte(content), 0o600)).To(Succeed())
			_, err := runGTLTask(vault, vault.addTask("New Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			written, err := os.ReadFile(vault.goalFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(written)).To(Equal(
				"---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Impact\n\n- text\n\n# Tasks\n\n- [ ] [[New Task]]\n",
			))
		})

		It("skips a dangling parent goal silently", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			task := filepath.Join(vault.tasks, "Dangling Task.md")
			Expect(os.WriteFile(task, []byte(
				"---\nstatus: in_progress\ngoals:\n    - '[[No Such Goal]]'\n---\n",
			), 0o600)).To(Succeed())
			result, err := runGTLTask(vault, task)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(BeEmpty())
		})
	})

	Describe("--goal ticks completed rows and EOF frontmatter", func() {
		It("ticks a completed task's unticked row on the --goal path", func() {
			vault := newGTLScratchVault("- [ ] [[Done Task]] — closes SC1")
			_ = vault.addTask("Done Task", "completed")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{Goal: gtlTestGoal},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(Equal([]string{"  x Repro Goal  <- Done Task"}))
			Expect(vault.rows()).To(Equal([]string{"- [x] [[Done Task]] — closes SC1"}))
		})

		It("still adds no row for a completed task on the --goal path", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			_ = vault.addTask("Existing Task", "in_progress")
			_ = vault.addTask("Done Task", "completed")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{Goal: gtlTestGoal},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(BeEmpty())
			Expect(vault.rows()).To(Equal([]string{"- [ ] [[Existing Task]]"}))
		})

		It("reads frontmatter whose closing --- has no trailing newline", func() {
			vault := newGTLScratchVault("- [ ] [[Done Task]]")
			task := filepath.Join(vault.tasks, "Done Task.md")
			Expect(os.WriteFile(task, []byte(
				"---\nstatus: completed\ngoals:\n    - '[[Repro Goal]]'\n---",
			), 0o600)).To(Succeed())
			result, err := runGTLTask(vault, task)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(Equal([]string{"  x Repro Goal  <- Done Task"}))
			Expect(vault.rows()).To(Equal([]string{"- [x] [[Done Task]]"}))
		})
	})

	Describe("CRLF goal pages", func() {
		It("ticks a completed row on a CRLF goal page and writes LF, as Python did", func() {
			vault := newGTLScratchVault("- [ ] [[Done Task]]")
			crlf := "---\r\nstatus: in_progress\r\n---\r\nTags: [[Goal]]\r\n\r\n---\r\n\r\n# Tasks\r\n\r\n- [ ] [[Done Task]]\r\n"
			Expect(os.WriteFile(vault.goalFile, []byte(crlf), 0o600)).To(Succeed())
			_ = vault.addTask("Done Task", "completed")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{SyncBoxes: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(Equal([]string{"  x Repro Goal  (1 row)"}))
			written, err := os.ReadFile(vault.goalFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(written)).NotTo(ContainSubstring("\r"))
			Expect(string(written)).To(ContainSubstring("- [x] [[Done Task]]"))
		})

		It("appends a missing row inside the existing # Tasks section on a CRLF goal page", func() {
			vault := newGTLScratchVault("")
			crlf := "---\r\nstatus: in_progress\r\n---\r\nTags: [[Goal]]\r\n\r\n---\r\n\r\n# Tasks\r\n\r\n- [ ] [[Existing Task]]\r\n\r\n# Related\r\n\r\n- [[Other]]\r\n"
			Expect(os.WriteFile(vault.goalFile, []byte(crlf), 0o600)).To(Succeed())
			_, err := runGTLTask(vault, vault.addTask("New Task", "in_progress"))
			Expect(err).NotTo(HaveOccurred())
			written, err := os.ReadFile(vault.goalFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(written)).To(Equal(
				"---\nstatus: in_progress\n---\nTags: [[Goal]]\n\n---\n\n# Tasks\n\n- [ ] [[Existing Task]]\n- [ ] [[New Task]]\n\n# Related\n\n- [[Other]]\n",
			))
		})
	})

	Describe("modes and errors", func() {
		It("dry-run reports the change and writes nothing", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{
					TaskFiles: []string{vault.addTask("Brand New Task", "in_progress")},
					DryRun:    true,
				},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Changes).To(Equal([]string{"  + Repro Goal  <- Brand New Task"}))
			Expect(result.Mode).To(Equal("DRY RUN (nothing written)"))
			Expect(vault.rows()).To(Equal([]string{"- [ ] [[Existing Task]]"}))
		})

		It("reconciles one goal with --goal and reports its scope", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			_ = vault.addTask("Existing Task", "in_progress")
			_ = vault.addTask("Missing Task", "in_progress")
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{Goal: gtlTestGoal},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Scope).To(Equal("--goal " + gtlTestGoal))
			Expect(result.TasksExamined).To(Equal(2))
			Expect(result.Changes).To(Equal([]string{"  + Repro Goal  <- Missing Task"}))
		})

		It("refuses --sync-boxes together with --task as an input error", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			_, err := newGTLTestOperation().Execute(
				context.Background(),
				vault.root,
				ops.GoalTaskLinkSyncOptions{
					SyncBoxes: true,
					TaskFiles: []string{vault.addTask("Existing Task", "in_progress")},
				},
			)
			Expect(err).To(HaveOccurred())
			var inputErr ops.GoalTaskLinkInputError
			Expect(stderrors.As(err, &inputErr)).To(BeTrue())
		})

		It("reports a missing task file as an input error", func() {
			vault := newGTLScratchVault("- [ ] [[Existing Task]]")
			_, err := runGTLTask(vault, filepath.Join(vault.tasks, "nope.md"))
			Expect(err).To(HaveOccurred())
			var inputErr ops.GoalTaskLinkInputError
			Expect(stderrors.As(err, &inputErr)).To(BeTrue())
		})

		It("reports a missing tasks dir as an input error", func() {
			root := GinkgoT().TempDir()
			_, err := newGTLTestOperation().Execute(
				context.Background(),
				root,
				ops.GoalTaskLinkSyncOptions{SyncBoxes: true},
			)
			Expect(err).To(HaveOccurred())
			var inputErr ops.GoalTaskLinkInputError
			Expect(stderrors.As(err, &inputErr)).To(BeTrue())
		})
	})
})

var _ = Describe("GoalTaskLinkSyncOperation Archive tasks", func() {
	newArchiveVault := func() (string, string, string) {
		root := GinkgoT().TempDir()
		archiveDir := filepath.Join(root, "25 Tasks", "archive", "2026", "12", "15")
		goalsDir := filepath.Join(root, "24 Goals")
		Expect(os.MkdirAll(archiveDir, 0o750)).To(Succeed())
		Expect(os.MkdirAll(goalsDir, 0o750)).To(Succeed())

		taskContent := "---\nstatus: completed\ngoals:\n  - '[[G]]'\n---\n# Archived Task\n"
		Expect(os.WriteFile(
			filepath.Join(archiveDir, "Archived Task.md"),
			[]byte(taskContent),
			0o600,
		)).To(Succeed())

		goalFile := filepath.Join(goalsDir, "G.md")
		goalContent := "---\nstatus: in_progress\n---\n# Tasks\n\n- [ ] [[Archived Task]]\n"
		Expect(os.WriteFile(goalFile, []byte(goalContent), 0o600)).To(Succeed())
		return root, goalFile, filepath.Join(archiveDir, "Archived Task.md")
	}

	Context("Archive sync-boxes", func() {
		It("Archive sync-boxes ticks the archived completed task goal row and counts it", func() {
			root, goalFile, _ := newArchiveVault()
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				root,
				ops.GoalTaskLinkSyncOptions{SyncBoxes: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.TasksExamined).To(Equal(1))

			content, err := os.ReadFile(goalFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(content)).To(ContainSubstring("- [x] [[Archived Task]]"))
		})
	})

	Context("Archive goal sync", func() {
		It("Archive goal sync finds the archived task declaring the goal", func() {
			root, _, archivedTaskPath := newArchiveVault()
			result, err := newGTLTestOperation().Execute(
				context.Background(),
				root,
				ops.GoalTaskLinkSyncOptions{Goal: "G"},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.TasksExamined).To(BeNumerically(">=", 1))
			Expect(archivedTaskPath).To(ContainSubstring("archive"))
			Expect(strings.Join(result.Changes, "\n")).To(ContainSubstring("Archived Task"))
		})
	})
})
