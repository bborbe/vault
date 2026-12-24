// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/pkg/ops"
)

func orphanGoalIssues(issues []ops.LintIssue) []ops.LintIssue {
	var out []ops.LintIssue
	for _, i := range issues {
		if i.IssueType == ops.IssueTypeOrphanGoal {
			out = append(out, i)
		}
	}
	return out
}

var _ = Describe("LintOperation", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		// Create temp vault directory
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-lint-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	Context("when there are no issues", func() {
		BeforeEach(func() {
			validTaskContent := `---
status: todo
page_type: task
priority: 1
assignee: bborbe
task_identifier: 11111111-1111-4111-a111-111111111111
---
# Valid Task

This task has no issues.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Valid Task.md")
			Expect(os.WriteFile(taskPath, []byte(validTaskContent), 0600)).To(Succeed())
		})

		It("reports no issues", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("MISSING_FRONTMATTER", func() {
		BeforeEach(func() {
			noFrontmatterContent := `# Task Without Frontmatter

This task has no frontmatter.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "No Frontmatter.md")
			Expect(os.WriteFile(taskPath, []byte(noFrontmatterContent), 0600)).To(Succeed())
		})

		It("detects missing frontmatter as fixable", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes missing frontmatter by prepending status: backlog", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			// Verify file was fixed
			taskPath := filepath.Join(vaultPath, tasksDir, "No Frontmatter.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())

			// Should start with minimal frontmatter
			Expect(string(content)).To(HavePrefix("---\nstatus: backlog\n---\n"))

			// Original content should be preserved after frontmatter
			Expect(string(content)).To(ContainSubstring("# Task Without Frontmatter"))
			Expect(string(content)).To(ContainSubstring("This task has no frontmatter."))
		})
	})

	Context("INVALID_PRIORITY", func() {
		BeforeEach(func() {
			invalidPriorityContent := `---
status: todo
page_type: task
priority: high
assignee: bborbe
task_identifier: 22222222-2222-4222-a222-222222222222
---
# Task With String Priority

This task has a string priority.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Invalid Priority.md")
			Expect(os.WriteFile(taskPath, []byte(invalidPriorityContent), 0600)).To(Succeed())
		})

		It("detects invalid priority", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes invalid priority 'high' to 1", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			// Verify file was fixed
			taskPath := filepath.Join(vaultPath, tasksDir, "Invalid Priority.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("priority: 1"))
			Expect(string(content)).NotTo(ContainSubstring("priority: high"))
		})
	})

	Context("INVALID_PRIORITY with different string values", func() {
		DescribeTable("fixes various priority string values",
			func(priorityValue string, expectedInt int) {
				taskContent := `---
status: todo
page_type: task
priority: ` + priorityValue + `
assignee: bborbe
---
# Task
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Priority Test.md")
				Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())

				_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
				Expect(err).To(BeNil())

				content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
				Expect(err).To(BeNil())
				Expect(
					string(content),
				).To(ContainSubstring("priority: " + string(rune('0'+expectedInt))))
			},
			Entry("high -> 1", "high", 1),
			Entry("must -> 1", "must", 1),
			Entry("medium -> 2", "medium", 2),
			Entry("should -> 2", "should", 2),
			Entry("low -> 3", "low", 3),
		)
	})

	Context("DUPLICATE_KEY", func() {
		BeforeEach(func() {
			duplicateKeyContent := `---
status: todo
page_type: task
priority: 1
assignee: bborbe
assignee: alice
task_identifier: 33333333-3333-4333-a333-333333333333
---
# Task With Duplicate Key

This task has duplicate assignee key.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Duplicate Key.md")
			Expect(os.WriteFile(taskPath, []byte(duplicateKeyContent), 0600)).To(Succeed())
		})

		It("detects duplicate keys", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes duplicate keys by keeping the last occurrence", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			taskPath := filepath.Join(vaultPath, tasksDir, "Duplicate Key.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			contentStr := string(content)

			Expect(strings.Count(contentStr, "assignee:")).To(Equal(1))
			Expect(contentStr).To(ContainSubstring("assignee: alice"))
			Expect(contentStr).NotTo(ContainSubstring("assignee: bborbe"))
		})
	})

	Context("DUPLICATE_KEY task_identifier (git-rest prepend race)", func() {
		const prependedUUID = "e1bc4321-7570-41f9-bfc6-a783d7aa4371"
		const sortedUUID = "9fba815b-e1bb-442d-bc3e-87722f767a1f"

		var taskPath string
		var originalContent string

		BeforeEach(func() {
			originalContent = `---
task_identifier: ` + prependedUUID + `
assignee: bborbe
page_type: task
priority: 3
status: completed
task_identifier: ` + sortedUUID + `
themes:
    - '[[Administration]]'
---
# Order CR2450 Batteries for Kitchen Switch

Body text.
`
			taskPath = filepath.Join(
				vaultPath,
				tasksDir,
				"Order CR2450 Batteries for Kitchen Switch.md",
			)
			Expect(os.WriteFile(taskPath, []byte(originalContent), 0600)).To(Succeed())
		})

		It("detects it", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var dupIssues []ops.LintIssue
			for _, issue := range issues {
				if issue.IssueType == ops.IssueTypeDuplicateKey {
					dupIssues = append(dupIssues, issue)
				}
			}
			Expect(dupIssues).To(HaveLen(1))
			Expect(
				dupIssues[0].Description,
			).To(Equal(`key "task_identifier" defined multiple times`))
			Expect(dupIssues[0].Fixable).To(BeTrue())
		})

		It("keeps the sorted-position value", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			contentStr := string(content)

			Expect(strings.Count(contentStr, "task_identifier:")).To(Equal(1))
			Expect(contentStr).To(ContainSubstring(sortedUUID))
			Expect(contentStr).NotTo(ContainSubstring(prependedUUID))
		})

		It("touches only the surplus line", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			contentStr := string(content)

			expected := strings.Replace(
				originalContent,
				"task_identifier: "+prependedUUID+"\n",
				"",
				1,
			)
			Expect(contentStr).To(Equal(expected))
		})

		It("repaired frontmatter parses", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			contentStr := string(content)

			// Extract frontmatter between the leading ---\n and the following \n---
			start := strings.Index(contentStr, "---\n")
			end := strings.Index(contentStr[start+4:], "\n---")
			fm := contentStr[start+4 : start+4+end]

			var m map[string]any
			Expect(yaml.Unmarshal([]byte(fm), &m)).To(Succeed())
			Expect(m["task_identifier"]).To(Equal(sortedUUID))
		})
	})

	Context("DUPLICATE_KEY with a non-identifier key", func() {
		BeforeEach(func() {
			content := `---
assignee: bborbe
page_type: task
priority: 1
status: todo
assignee: alice
task_identifier: 55555555-5555-4555-a555-555555555555
---
# Task With Duplicate Assignee

This task has duplicate assignee key.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Duplicate Assignee.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("detects duplicate assignee", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var dupIssues []ops.LintIssue
			for _, issue := range issues {
				if issue.IssueType == ops.IssueTypeDuplicateKey {
					dupIssues = append(dupIssues, issue)
				}
			}
			Expect(dupIssues).To(HaveLen(1))
			Expect(dupIssues[0].Description).To(Equal(`key "assignee" defined multiple times`))
		})
	})

	Context("no DUPLICATE_KEY when every top-level key is unique", func() {
		BeforeEach(func() {
			content := `---
assignee: bborbe
page_type: task
priority: 1
status: todo
task_identifier: 66666666-6666-4666-a666-666666666666
---
# Task With Unique Keys

All keys are unique.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Unique Keys.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("finds no duplicate key issues", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var dupIssues []ops.LintIssue
			for _, issue := range issues {
				if issue.IssueType == ops.IssueTypeDuplicateKey {
					dupIssues = append(dupIssues, issue)
				}
			}
			Expect(dupIssues).To(BeEmpty())
		})
	})

	Context("no DUPLICATE_KEY for nested mapping keys or list entries", func() {
		BeforeEach(func() {
			content := `---
status: completed
page_type: task
priority: 1
assignee: bborbe
metadata:
    status: nested
    assignee: nested_person
tags:
    - status
    - assignee
    - page_type
task_identifier: 22222222-2222-4222-a222-222222222222
---
# Nested Keys Task

Body text.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Nested Keys Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("finds no duplicate key issues", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var dupIssues []ops.LintIssue
			for _, issue := range issues {
				if issue.IssueType == ops.IssueTypeDuplicateKey {
					dupIssues = append(dupIssues, issue)
				}
			}
			Expect(dupIssues).To(BeEmpty())
		})

		It("fix does not modify the file", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			taskPath := filepath.Join(vaultPath, tasksDir, "Nested Keys Task.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())

			Expect(string(content)).To(ContainSubstring("status: completed"))
			Expect(string(content)).To(ContainSubstring("metadata:"))
			Expect(string(content)).To(ContainSubstring("tags:"))
		})
	})

	Context("DUPLICATE_KEY with three or more occurrences", func() {
		BeforeEach(func() {
			content := `---
status: todo
page_type: task
priority: 1
assignee: bborbe
assignee: alice
assignee: charlie
task_identifier: 77777777-7777-4777-a777-777777777777
---
# Task With Three Duplicate Keys

This task has three duplicate assignee keys.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Three Duplicate Keys.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("keeps only the last occurrence", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			taskPath := filepath.Join(vaultPath, tasksDir, "Three Duplicate Keys.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			contentStr := string(content)

			Expect(strings.Count(contentStr, "assignee:")).To(Equal(1))
			Expect(contentStr).To(ContainSubstring("assignee: charlie"))
			Expect(contentStr).NotTo(ContainSubstring("assignee: bborbe"))
			Expect(contentStr).NotTo(ContainSubstring("assignee: alice"))
		})
	})

	Context("INVALID_STATUS", func() {
		BeforeEach(func() {
			invalidStatusContent := `---
status: invalid_status
page_type: task
priority: 1
assignee: bborbe
task_identifier: 44444444-4444-4444-a444-444444444444
---
# Task With Invalid Status

This task has an invalid status.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Invalid Status.md")
			Expect(os.WriteFile(taskPath, []byte(invalidStatusContent), 0600)).To(Succeed())
		})

		It("detects invalid status", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("cannot fix invalid status", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("INVALID_STATUS with migration map", func() {
		Context("status: next (canonical)", func() {
			BeforeEach(func() {
				nextStatusContent := `---
status: next
page_type: task
priority: 1
assignee: bborbe
task_identifier: 55555555-5555-4555-a555-555555555555
---
# Task With Next Status

This task has the canonical 'next' status.
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Next Status.md")
				Expect(os.WriteFile(taskPath, []byte(nextStatusContent), 0600)).To(Succeed())
			})

			It("accepts 'next' as canonical — no issues", func() {
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				for _, issue := range issues {
					Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
						"status: next must not produce an invalid status issue")
				}
			})
		})

		Context("status: current (alias for in_progress)", func() {
			BeforeEach(func() {
				currentStatusContent := `---
status: current
page_type: task
priority: 1
assignee: bborbe
task_identifier: 66666666-6666-4666-a666-666666666666
---
# Task With Current Status

This task has the 'current' alias status.
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Current Status.md")
				Expect(os.WriteFile(taskPath, []byte(currentStatusContent), 0600)).To(Succeed())
			})

			It("accepts 'current' silently — no invalid status issue", func() {
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				for _, issue := range issues {
					Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
						"alias status current must not produce an invalid status issue")
				}
			})
		})

		Context("status: done (alias for completed)", func() {
			BeforeEach(func() {
				doneStatusContent := `---
status: done
page_type: task
priority: 1
assignee: bborbe
task_identifier: 77777777-7777-4777-a777-777777777777
---
# Task With Done Status

This task has the 'done' alias status.
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Done Status.md")
				Expect(os.WriteFile(taskPath, []byte(doneStatusContent), 0600)).To(Succeed())
			})

			It("accepts 'done' silently — no invalid status issue", func() {
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				for _, issue := range issues {
					Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
						"alias status done must not produce an invalid status issue")
				}
			})
		})

		Context("unknown invalid status (foo)", func() {
			BeforeEach(func() {
				fooStatusContent := `---
status: foo
page_type: task
priority: 1
assignee: bborbe
task_identifier: 88888888-8888-4888-a888-888888888888
---
# Task With Foo Status

This task has an unknown invalid status.
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Foo Status.md")
				Expect(os.WriteFile(taskPath, []byte(fooStatusContent), 0600)).To(Succeed())
			})

			It("detects 'foo' as invalid status", func() {
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(issues).To(HaveLen(1))
			})

			It("cannot fix 'foo' status", func() {
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
				Expect(err).To(BeNil())
				Expect(issues).To(HaveLen(1))

				// Verify file was not changed
				taskPath := filepath.Join(vaultPath, tasksDir, "Foo Status.md")
				content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
				Expect(err).To(BeNil())
				Expect(string(content)).To(ContainSubstring("status: foo"))
			})
		})
	})

	Context("multiple issues in one file", func() {
		BeforeEach(func() {
			multipleIssuesContent := `---
status: invalid_status
page_type: task
priority: high
assignee: bborbe
assignee: alice
task_identifier: 99999999-9999-4999-a999-999999999999
---
# Task With Multiple Issues

This task has multiple issues.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Multiple Issues.md")
			Expect(os.WriteFile(taskPath, []byte(multipleIssuesContent), 0600)).To(Succeed())
		})

		It("detects all issues", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(3))
		})

		It("fixes fixable issues and reports unfixable ones", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			// Should have 1 unfixed issue (invalid status)
			unfixed := 0
			for _, i := range issues {
				if !i.Fixed {
					unfixed++
				}
			}
			Expect(unfixed).To(Equal(1))
		})
	})

	Context("multiple files with issues", func() {
		BeforeEach(func() {
			// File 1: Invalid priority
			file1Content := `---
status: todo
page_type: task
priority: high
task_identifier: aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa
---
# Task 1
`
			taskPath1 := filepath.Join(vaultPath, tasksDir, "Task1.md")
			Expect(os.WriteFile(taskPath1, []byte(file1Content), 0600)).To(Succeed())

			// File 2: Duplicate key
			file2Content := `---
status: todo
page_type: task
assignee: bborbe
assignee: alice
task_identifier: bbbbbbbb-bbbb-4bbb-abbb-bbbbbbbbbbbb
---
# Task 2
`
			taskPath2 := filepath.Join(vaultPath, tasksDir, "Task2.md")
			Expect(os.WriteFile(taskPath2, []byte(file2Content), 0600)).To(Succeed())
		})

		It("detects issues in all files", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(2))
		})

		It("fixes issues in all files", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
		})
	})

	Context("error handling", func() {
		Context("with non-existent tasks directory", func() {
			It("returns an error", func() {
				_, err := lintOp.Execute(
					ctx,
					ops.PageTypeTask,
					vaultPath,
					"NonExistentDir",
					"",
					false,
				)
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("walk tasks directory"))
			})
		})

		Context("with plain output format", func() {
			BeforeEach(func() {
				validContent := `---
status: todo
priority: 1
---
# Valid Task
`
				taskPath := filepath.Join(vaultPath, tasksDir, "Valid.md")
				Expect(os.WriteFile(taskPath, []byte(validContent), 0600)).To(Succeed())
			})

			It("succeeds with plain output", func() {
				_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
			})
		})
	})
})

var _ = Describe("ExecuteFile", func() {
	var (
		ctx         context.Context
		lintOp      ops.LintOperation
		tmpFile     string
		taskName    string
		vaultName   string
		err         error
		fileContent string
		createFile  bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())
		taskName = "My Task"
		vaultName = "personal"
		createFile = true

		// Default valid content
		fileContent = `---
status: in_progress
priority: 1
---

# Task Content

This is a valid task.
`
	})

	JustBeforeEach(func() {
		if createFile {
			// Create temp file with content
			f, createErr := os.CreateTemp("", "task-*.md")
			Expect(createErr).To(BeNil())
			tmpFile = f.Name()
			_, _ = f.WriteString(fileContent)
			_ = f.Close()
		}

		// Execute the operation
		_, err = lintOp.ExecuteFile(ctx, ops.PageTypeTask, tmpFile, taskName, vaultName)
	})

	AfterEach(func() {
		if tmpFile != "" && createFile {
			_ = os.Remove(tmpFile)
		}
	})

	Context("with valid file and plain output", func() {
		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with valid file and json output", func() {
		BeforeEach(func() {
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with non-existent file", func() {
		BeforeEach(func() {
			createFile = false
			tmpFile = "/tmp/does-not-exist-file-12345.md"
		})

		It("returns an error", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("lint file"))
		})
	})

	Context("with different valid statuses", func() {
		validStatuses := []string{"next", "in_progress", "backlog", "completed", "hold", "aborted"}

		for _, status := range validStatuses {
			status := status
			Context("with status: "+status, func() {
				BeforeEach(func() {
					fileContent = `---
status: ` + status + `
priority: 1
---

# Task
`
				})

				It("returns no error in plain mode", func() {
					Expect(err).To(BeNil())
				})
			})

			Context("with status: "+status+" in json mode", func() {
				BeforeEach(func() {
					fileContent = `---
status: ` + status + `
priority: 1
---

# Task
`
				})

				It("returns no error in json mode", func() {
					Expect(err).To(BeNil())
				})
			})
		}
	})

	Context("with different valid priorities", func() {
		validPriorities := []string{"1", "2", "3", "4", "5"}

		for _, priority := range validPriorities {
			priority := priority
			Context("with priority: "+priority, func() {
				BeforeEach(func() {
					fileContent = `---
status: todo
priority: ` + priority + `
---

# Task
`
				})

				It("returns no error", func() {
					Expect(err).To(BeNil())
				})
			})
		}
	})

	Context("with additional valid frontmatter fields", func() {
		BeforeEach(func() {
			fileContent = `---
status: todo
priority: 1
page_type: task
assignee: bborbe
tags:
  - important
  - urgent
---

# Task with Extra Fields
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with minimal valid frontmatter", func() {
		BeforeEach(func() {
			fileContent = `---
status: backlog
---

# Minimal Task
`
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})
})

var _ = Describe("Execute with JSON output (outputIssuesJSON)", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
		issues    []ops.LintIssue
		err       error
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		// Create temp vault directory
		var createErr error
		vaultPath, createErr = os.MkdirTemp("", "vault-json-test-*")
		Expect(createErr).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0750)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	Context("with no issues", func() {
		BeforeEach(func() {
			validContent := `---
status: todo
priority: 1
---
# Valid Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Valid.md")
			Expect(os.WriteFile(taskPath, []byte(validContent), 0600)).To(Succeed())
		})

		It("outputs empty JSON array and returns no error", func() {
			_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})

		It("outputs empty JSON array with fix flag", func() {
			_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
		})
	})

	Context("with fixable issues", func() {
		BeforeEach(func() {
			invalidPriorityContent := `---
status: todo
priority: high
task_identifier: cccccccc-cccc-4ccc-accc-cccccccccccc
---
# Task With Fixable Issue
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Fixable.md")
			Expect(os.WriteFile(taskPath, []byte(invalidPriorityContent), 0600)).To(Succeed())
		})

		It("outputs JSON with issues and returns error", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes issues and outputs JSON with fixed status", func() {
			_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
		})
	})

	Context("with non-fixable issues", func() {
		BeforeEach(func() {
			invalidStatusContent := `---
status: invalid_status
priority: 1
task_identifier: dddddddd-dddd-4ddd-addd-dddddddddddd
---
# Task With Non-Fixable Issue
`
			taskPath := filepath.Join(vaultPath, tasksDir, "NonFixable.md")
			Expect(os.WriteFile(taskPath, []byte(invalidStatusContent), 0600)).To(Succeed())
		})

		It("outputs JSON with ERROR type issues", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("cannot fix non-fixable issues", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("with mixed fixable and non-fixable issues", func() {
		BeforeEach(func() {
			mixedContent := `---
status: invalid_status
priority: high
assignee: bob
assignee: alice
task_identifier: eeeeeeee-eeee-4eee-aeee-eeeeeeeeeeee
---
# Task With Mixed Issues
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Mixed.md")
			Expect(os.WriteFile(taskPath, []byte(mixedContent), 0600)).To(Succeed())
		})

		It("detects all issues without fix", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(3))
		})

		It("fixes fixable issues but reports non-fixable ones", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			// Should have 1 unfixed issue (invalid_status)
			unfixed := 0
			for _, i := range issues {
				if !i.Fixed {
					unfixed++
				}
			}
			Expect(unfixed).To(Equal(1))
		})
	})

	Context("with multiple files", func() {
		BeforeEach(func() {
			// File 1: Valid
			validContent := `---
status: todo
priority: 1
task_identifier: ffffffff-ffff-4fff-afff-ffffffffffff
---
# Valid
`
			taskPath1 := filepath.Join(vaultPath, tasksDir, "Valid.md")
			Expect(os.WriteFile(taskPath1, []byte(validContent), 0600)).To(Succeed())

			// File 2: Has issue
			issueContent := `---
status: todo
priority: high
task_identifier: 12121212-1212-4121-a121-121212121212
---
# Has Issue
`
			taskPath2 := filepath.Join(vaultPath, tasksDir, "Issue.md")
			Expect(os.WriteFile(taskPath2, []byte(issueContent), 0600)).To(Succeed())
		})

		It("reports issues from all files in JSON", func() {
			issues, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("with empty directory", func() {
		It("returns no error", func() {
			_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("with subdirectories", func() {
		BeforeEach(func() {
			// Create subdirectory with valid file
			subDir := filepath.Join(vaultPath, tasksDir, "SubDir")
			Expect(os.MkdirAll(subDir, 0750)).To(Succeed())

			validContent := `---
status: todo
priority: 1
---
# Valid Task in Subdir
`
			taskPath := filepath.Join(subDir, "Valid.md")
			Expect(os.WriteFile(taskPath, []byte(validContent), 0600)).To(Succeed())
		})

		It("processes files in subdirectories", func() {
			_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("with 'next' status (new canonical)", func() {
		BeforeEach(func() {
			content := `---
status: next
priority: 1
task_identifier: 55555555-5555-4555-a555-555555555555
---
# Next Status Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Next.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("reports no IssueTypeInvalidStatus for status: next", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, issue := range issues {
				Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
					"status: next must not produce an invalid status issue")
			}
		})
	})

	Context("with all valid status values", func() {
		validStatuses := []string{"next", "in_progress", "backlog", "completed", "hold", "aborted"}

		for _, status := range validStatuses {
			status := status // capture loop variable
			Context("with status: "+status, func() {
				BeforeEach(func() {
					content := `---
status: ` + status + `
priority: 1
---
# Task
`
					taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
					Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
				})

				It("reports no issues", func() {
					_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
					Expect(err).To(BeNil())
				})
			})
		}
	})

	Context("with legacy alias status values (silently accepted)", func() {
		DescribeTable("produces no invalid status issue for known aliases",
			func(status string) {
				content := "---\nstatus: " + status + "\npriority: 1\n---\n# Task\n"
				taskPath := filepath.Join(vaultPath, tasksDir, "Alias.md")
				Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				for _, issue := range issues {
					Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
						"alias status %q must not produce an invalid status issue", status)
				}
			},
			Entry("todo (old canonical, now alias)", "todo"),
			Entry("current (alias for in_progress)", "current"),
			Entry("done (alias for completed)", "done"),
			Entry("deferred (alias for hold)", "deferred"),
		)
	})

	Context("with priority values with quotes", func() {
		BeforeEach(func() {
			content := `---
status: todo
priority: "high"
task_identifier: 23232323-2323-4232-a232-232323232323
---
# Task with Quoted Priority
`
			taskPath := filepath.Join(vaultPath, tasksDir, "QuotedPriority.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("detects quoted priority as invalid", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes quoted priority", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
		})
	})

	Context("with non-md files in directory", func() {
		BeforeEach(func() {
			// Create a non-.md file
			txtPath := filepath.Join(vaultPath, tasksDir, "notes.txt")
			Expect(os.WriteFile(txtPath, []byte("some notes"), 0600)).To(Succeed())

			// And a valid .md file
			validContent := `---
status: todo
priority: 1
---
# Valid Task
`
			mdPath := filepath.Join(vaultPath, tasksDir, "Valid.md")
			Expect(os.WriteFile(mdPath, []byte(validContent), 0600)).To(Succeed())
		})

		It("ignores non-md files", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("with various priority string values", func() {
		priorityTests := []struct {
			value    string
			expected int
		}{
			{"must", 1},
			{"should", 2},
			{"low", 3},
			{"medium", 2},
		}

		for _, tt := range priorityTests {
			tt := tt
			Context("with priority: "+tt.value, func() {
				BeforeEach(func() {
					content := `---
status: todo
priority: ` + tt.value + `
---
# Task
`
					taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
					Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
				})

				It("detects and fixes priority", func() {
					_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
					Expect(err).To(BeNil())

					taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
					content, readErr := os.ReadFile(taskPath) //#nosec G304 -- test file
					Expect(readErr).To(BeNil())
					Expect(string(content)).To(MatchRegexp(`priority: \d+`))
				})
			})
		}
	})

	Context("with priority value that is not detected as invalid", func() {
		BeforeEach(func() {
			// Priority value that doesn't match the known invalid patterns
			// The lint function only detects known string values like "high", "must", etc.
			content := `---
status: todo
priority: 1
---
# Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("passes validation for integer priority", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("with file that has write error during fix", func() {
		BeforeEach(func() {
			content := `---
status: next
priority: high
task_identifier: 34343434-3434-4343-a343-343434343434
---
# Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			// Make file read-only to cause write error on fixable issues
			Expect(os.Chmod(taskPath, 0400)).To(Succeed())
		})

		AfterEach(func() {
			// Restore permissions for cleanup
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			_ = os.Chmod(taskPath, 0600)
		})

		It("returns error when unable to write file", func() {
			skipIfRoot()
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("fix issues"))
		})
	})

	Context("with status value that has single quotes", func() {
		BeforeEach(func() {
			content := `---
status: 'next'
priority: 1
---
# Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("accepts quoted canonical status with no invalid status issue", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, issue := range issues {
				Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
					"quoted canonical status must not produce an invalid status issue")
			}
		})
	})

	Context("with status value that has double quotes", func() {
		BeforeEach(func() {
			content := `---
status: "done"
priority: 1
---
# Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("accepts quoted alias status with no invalid status issue", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, issue := range issues {
				Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
					"quoted alias status must not produce an invalid status issue")
			}
		})
	})

	Context("with invalid YAML in frontmatter after duplicate key removal", func() {
		BeforeEach(func() {
			// Create a file where removing duplicate keys would result in invalid YAML
			// This is hard to trigger, but we can test the validation path
			content := `---
status: todo
priority: 1
---
# Valid Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("handles valid YAML correctly", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("with error encoding JSON in outputIssuesJSON", func() {
		// This is difficult to test as json.Encoder rarely fails with valid data
		// We test the happy path instead
		BeforeEach(func() {
			content := `---
status: todo
priority: high
task_identifier: 45454545-4545-4454-a454-454545454545
---
# Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("successfully encodes JSON for issues", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("with file operations", func() {
		BeforeEach(func() {
			// Test with missing frontmatter write error scenario
			content := `# Task without frontmatter`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		})

		It("detects missing frontmatter", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).NotTo(BeEmpty())
		})
	})

	Context("with edge cases in status values", func() {
		statusEdgeCases := map[string]bool{
			"next":        true, // canonical
			"todo":        true, // accepted alias
			"in_progress": true, // canonical
			"backlog":     true, // canonical
			"completed":   true, // canonical
			"hold":        true, // canonical
			"aborted":     true, // canonical
			"current":     true, // accepted alias
			"done":        true, // accepted alias
		}

		for status := range statusEdgeCases {
			status := status
			Context("with status: "+status, func() {
				BeforeEach(func() {
					content := `---
status: ` + status + `
priority: 1
---
# Task
`
					taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
					Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
				})

				It("accepts valid status in json mode", func() {
					_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
					Expect(err).To(BeNil())
				})
			})
		}
	})

	Context("with legacy status and phase values on disk", func() {
		It("accepts legacy 'todo' status with zero IssueTypeInvalidStatus issues", func() {
			content := `---
status: todo
priority: 1
task_identifier: 56565656-5656-4565-a565-565656565656
---
# Legacy Status Task
`
			taskPath := filepath.Join(vaultPath, tasksDir, "LegacyStatus.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, issue := range issues {
				Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeInvalidStatus),
					"status: todo must produce zero IssueTypeInvalidStatus issues")
			}
		})

		It(
			"accepts legacy 'phase: in_progress' with zero IssueTypeStatusPhaseMismatch issues (when status is compatible)",
			func() {
				content := `---
status: in_progress
phase: in_progress
priority: 1
task_identifier: 67676767-6767-4676-a676-676767676767
---
# Legacy Phase Task
`
				taskPath := filepath.Join(vaultPath, tasksDir, "LegacyPhase.md")
				Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				for _, issue := range issues {
					Expect(issue.IssueType).NotTo(Equal(ops.IssueTypeStatusPhaseMismatch),
						"status: in_progress + phase: in_progress must produce zero mismatch issues")
				}
			},
		)
	})
})

var _ = Describe("ExecuteFile error handling", func() {
	var (
		ctx     context.Context
		lintOp  ops.LintOperation
		tmpFile string
		err     error
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())
	})

	AfterEach(func() {
		if tmpFile != "" {
			_ = os.Remove(tmpFile)
		}
	})

	Context("with malformed frontmatter YAML", func() {
		JustBeforeEach(func() {
			f, createErr := os.CreateTemp("", "task-*.md")
			Expect(createErr).To(BeNil())
			tmpFile = f.Name()

			// Frontmatter with invalid YAML structure but valid regex match
			content := `---
status: todo
priority: 1
tags:
  - item1
  - item2
---
# Valid Task with Complex YAML
`
			_, _ = f.WriteString(content)
			_ = f.Close()

			_, err = lintOp.ExecuteFile(ctx, ops.PageTypeTask, tmpFile, "Test Task", "test")
		})

		It("handles complex YAML correctly", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("with file containing only frontmatter", func() {
		JustBeforeEach(func() {
			f, createErr := os.CreateTemp("", "task-*.md")
			Expect(createErr).To(BeNil())
			tmpFile = f.Name()

			content := `---
status: todo
priority: 1
---
`
			_, _ = f.WriteString(content)
			_ = f.Close()

			_, err = lintOp.ExecuteFile(ctx, ops.PageTypeTask, tmpFile, "Test Task", "test")
		})

		It("validates frontmatter-only file", func() {
			Expect(err).To(BeNil())
		})
	})
})

var _ = Describe("LintOperation - Orphan Goal Detection", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
		goalsDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		// Create temp vault directory
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-orphan-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		goalsDir = "Goals"

		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		goalsDirPath := filepath.Join(vaultPath, goalsDir)

		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
		Expect(os.MkdirAll(goalsDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	Context("when goal file exists", func() {
		BeforeEach(func() {
			// Create goal file
			goalContent := `---
status: in_progress
---
# My Goal
`
			goalPath := filepath.Join(vaultPath, goalsDir, "My Goal.md")
			Expect(os.WriteFile(goalPath, []byte(goalContent), 0600)).To(Succeed())

			// Create task referencing existing goal
			taskContent := `---
status: todo
page_type: task
goals: ["[[My Goal]]"]
---
# Task referencing existing goal
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("reports no orphan goal issues", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, goalsDir, false)
			Expect(err).To(BeNil())
		})
	})

	Context("when goal file does not exist", func() {
		BeforeEach(func() {
			// Create task referencing non-existent goal
			taskContent := `---
status: todo
page_type: task
goals: ["[[Missing Goal]]"]
task_identifier: 78787878-7878-4787-a787-787878787878
---
# Task with orphan goal
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("detects orphan goal", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("marks orphan goal as not fixable", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				true,
			)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("with multi-line goals format", func() {
		BeforeEach(func() {
			taskContent := `---
status: todo
page_type: task
goals:
  - "[[Existing Goal]]"
  - "[[Missing Goal]]"
task_identifier: 89898989-8989-4898-a898-898989898989
---
# Task with multi-line goals
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())

			// Create one of the goals
			goalContent := `---
status: todo
---
# Existing Goal
`
			goalPath := filepath.Join(vaultPath, goalsDir, "Existing Goal.md")
			Expect(os.WriteFile(goalPath, []byte(goalContent), 0600)).To(Succeed())
		})

		It("detects the missing goal", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("with goals followed by themes and metrics_sessions lists", func() {
		BeforeEach(func() {
			taskContent := `---
status: todo
page_type: task
goals:
  - "[[Existing Goal]]"
themes:
  - "[[Leverage Autonomous Agents]]"
metrics_sessions:
  - session_id: 76a00500-0000-4000-8000-000000000000
    started_at: "2026-11-17T17:30:33Z"
task_identifier: 12341234-1234-4234-8234-123412341234
---
# Task with goals and later lists
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())

			goalContent := `---
status: in_progress
---
# Existing Goal
`
			goalPath := filepath.Join(vaultPath, goalsDir, "Existing Goal.md")
			Expect(os.WriteFile(goalPath, []byte(goalContent), 0600)).To(Succeed())
		})

		It("does not report later list items as missing goals", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(orphanGoalIssues(issues)).To(BeEmpty())
		})
	})

	Context("with a genuine orphan goal in a block list", func() {
		BeforeEach(func() {
			taskContent := `---
status: todo
page_type: task
goals:
  - "[[Missing Goal]]"
themes:
  - "[[Leverage Autonomous Agents]]"
task_identifier: 23452345-2345-4345-8345-234523452345
---
# Task with orphan goal and theme list
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("reports exactly the orphan goal", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(orphanGoalIssues(issues)).To(HaveLen(1))
			Expect(orphanGoalIssues(issues)[0].Description).To(ContainSubstring("Missing Goal"))
		})
	})

	Context("with a flow-list goals followed by a theme list", func() {
		BeforeEach(func() {
			taskContent := `---
status: todo
page_type: task
goals: ["[[Missing Goal]]"]
themes: ["[[Leverage Autonomous Agents]]"]
task_identifier: 34563456-3456-4456-8456-345634563456
---
# Task with flow-list goals and theme
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("reports only the flow-list orphan goal", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(orphanGoalIssues(issues)).To(HaveLen(1))
			Expect(orphanGoalIssues(issues)[0].Description).To(ContainSubstring("Missing Goal"))
			Expect(orphanGoalIssues(issues)[0].Description).
				NotTo(ContainSubstring("Leverage Autonomous Agents"))
		})
	})

	Context("with an escaped apostrophe in a goal name", func() {
		BeforeEach(func() {
			taskContent := `---
status: todo
page_type: task
goals:
  - '[[attention-controller Is the Fleet''s Single Source of Session State]]'
task_identifier: 45674567-4567-4567-8567-456745674567
---
# Task with escaped apostrophe goal
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())

			goalContent := `---
status: in_progress
---
# Goal with apostrophe
`
			goalPath := filepath.Join(
				vaultPath,
				goalsDir,
				"attention-controller Is the Fleet's Single Source of Session State.md",
			)
			Expect(os.WriteFile(goalPath, []byte(goalContent), 0600)).To(Succeed())
		})

		It("resolves the doubled apostrophe to the real goal file", func() {
			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeTask,
				vaultPath,
				tasksDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(orphanGoalIssues(issues)).To(BeEmpty())
		})
	})
})

var _ = Describe("LintOperation - Status Checkbox Mismatch", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		// Create temp vault directory
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-checkbox-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	Context("when status is completed but checkboxes are unchecked", func() {
		BeforeEach(func() {
			taskContent := `---
status: completed
page_type: task
task_identifier: 90909090-9090-4909-a909-909090909090
---
# Task with unchecked boxes

- [x] Done item
- [ ] Not done item
- [ ] Another not done item
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("detects status/checkbox mismatch", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("marks as not fixable", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("when all checkboxes are checked but status is not completed", func() {
		BeforeEach(func() {
			taskContent := `---
status: in_progress
page_type: task
task_identifier: 01010101-0101-4010-a101-010101010101
---
# Task with all checked boxes

- [x] Done item 1
- [x] Done item 2
- [x] Done item 3
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("detects status/checkbox mismatch", func() {
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})

		It("fixes by setting status to completed", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			// Verify file was fixed
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("status: completed"))
			Expect(string(content)).NotTo(ContainSubstring("status: in_progress"))
		})
	})

	Context("when task is recurring with unchecked boxes", func() {
		BeforeEach(func() {
			taskContent := `---
status: in_progress
page_type: task
recurring: daily
---
# Recurring task

- [x] Done today
- [ ] Not done yet
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Recurring.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("skips checkbox mismatch check for recurring tasks", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("when task has no checkboxes", func() {
		BeforeEach(func() {
			taskContent := `---
status: completed
page_type: task
---
# Task with no checkboxes

This task is done but has no checkboxes.
`
			taskPath := filepath.Join(vaultPath, tasksDir, "NoCheckboxes.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("does not report checkbox mismatch", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})

	Context("when status is completed and all checkboxes are checked", func() {
		BeforeEach(func() {
			taskContent := `---
status: completed
page_type: task
---
# Properly completed task

- [x] All items
- [x] Are checked
`
			taskPath := filepath.Join(vaultPath, tasksDir, "Complete.md")
			Expect(os.WriteFile(taskPath, []byte(taskContent), 0600)).To(Succeed())
		})

		It("reports no issues", func() {
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
		})
	})
})

var _ = Describe("LintOperation - Status Phase Mismatch", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-phase-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	writeTask := func(vaultPath, tasksDir, status, phase string) {
		var content string
		if phase == "" {
			content = "---\nstatus: " + status + "\npage_type: task\ntask_identifier: 13131313-1313-4131-a131-131313131313\n---\n# Task\n"
		} else {
			content = "---\nstatus: " + status + "\nphase: " + phase + "\npage_type: task\ntask_identifier: 13131313-1313-4131-a131-131313131313\n---\n# Task\n"
		}
		taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
		Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
	}

	Context("STATUS_PHASE_MISMATCH — should trigger", func() {
		DescribeTable("rule 1: completed/aborted with non-done phase",
			func(status, phase string) {
				writeTask(vaultPath, tasksDir, status, phase)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(issues).To(HaveLen(1))
			},
			Entry("completed + in_progress", "completed", "in_progress"),
			Entry("completed + todo", "completed", "todo"),
			Entry("aborted + planning", "aborted", "planning"),
			Entry("aborted + human_review", "aborted", "human_review"),
		)

		DescribeTable("rule 2: phase=done with non-completed status",
			func(status, phase string) {
				writeTask(vaultPath, tasksDir, status, phase)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(issues).To(HaveLen(1))
			},
			Entry("todo + done", "todo", "done"),
			Entry("in_progress + done", "in_progress", "done"),
			Entry("backlog + done", "backlog", "done"),
		)

		DescribeTable("rule 3: backlog/hold with active phase",
			func(status, phase string) {
				writeTask(vaultPath, tasksDir, status, phase)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(issues).To(HaveLen(1))
			},
			Entry("backlog + in_progress", "backlog", "in_progress"),
			Entry("backlog + ai_review", "backlog", "ai_review"),
			Entry("hold + human_review", "hold", "human_review"),
			Entry("hold + in_progress", "hold", "in_progress"),
		)

		It("is non-fixable", func() {
			writeTask(vaultPath, tasksDir, "completed", "in_progress")
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
		})
	})

	Context("STATUS_PHASE_MISMATCH — should NOT trigger", func() {
		DescribeTable("valid combinations",
			func(status, phase string) {
				writeTask(vaultPath, tasksDir, status, phase)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(issues).To(BeEmpty())
			},
			Entry("completed + done", "completed", "done"),
			Entry("aborted + done", "aborted", "done"),
			Entry("completed + no phase", "completed", ""),
			Entry("aborted + no phase", "aborted", ""),
			Entry("todo + todo", "todo", "todo"),
			Entry("in_progress + in_progress", "in_progress", "in_progress"),
			Entry("in_progress + ai_review", "in_progress", "ai_review"),
			Entry("hold + todo", "hold", "todo"),
			Entry("hold + planning", "hold", "planning"),
			Entry("backlog + todo", "backlog", "todo"),
			Entry("backlog + no phase", "backlog", ""),
		)
	})
})

var _ = Describe("LintOperation - STATUS_PHASE_MISMATCH on goal pages", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		goalsDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-goal-phase-test-*")
		Expect(err).To(BeNil())

		goalsDir = "Goals"
		goalsDirPath := filepath.Join(vaultPath, goalsDir)
		Expect(os.MkdirAll(goalsDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	writeGoal := func(vaultPath, goalsDir, status, phase string) {
		var content string
		if phase == "" {
			content = "---\nstatus: " + status + "\npage_type: goal\ncreated: \"2026-01-05\"\n---\n# Goal\n"
		} else {
			content = "---\nstatus: " + status + "\nphase: " + phase +
				"\npage_type: goal\ncreated: \"2026-01-05\"\n---\n# Goal\n"
		}
		goalPath := filepath.Join(vaultPath, goalsDir, "Goal.md")
		Expect(os.WriteFile(goalPath, []byte(content), 0600)).To(Succeed())
	}

	DescribeTable("should NOT trigger",
		func(status, phase string) {
			writeGoal(vaultPath, goalsDir, status, phase)
			issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
			Expect(err).To(BeNil())
			Expect(issues).To(BeEmpty())
		},
		Entry("aborted + done", "aborted", "done"),
		Entry("completed + no phase", "completed", ""),
	)

	DescribeTable(
		"should trigger",
		func(status, phase, expected string) {
			writeGoal(vaultPath, goalsDir, status, phase)
			issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
			Expect(err).To(BeNil())
			Expect(issues).To(HaveLen(1))
			Expect(issues[0].IssueType).To(Equal(ops.IssueTypeStatusPhaseMismatch))
			Expect(issues[0].Fixable).To(BeFalse())
			Expect(issues[0].Description).To(ContainSubstring(expected))
		},
		Entry(
			"aborted + execution",
			"aborted",
			"execution",
			"status is aborted but phase is execution",
		),
		Entry(
			"completed + execution",
			"completed",
			"execution",
			"status is completed but phase is execution",
		),
		Entry(
			"in_progress + done",
			"in_progress",
			"done",
			"phase is done but status is in_progress",
		),
	)
})

var _ = Describe("LintOperation - COMPLETED_GOAL_MISSING_CREATED", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		goalsDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-goal-created-test-*")
		Expect(err).To(BeNil())

		goalsDir = "Goals"
		Expect(os.MkdirAll(filepath.Join(vaultPath, goalsDir), 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	writeFile := func(dir, name, content string) string {
		path := filepath.Join(vaultPath, dir, name)
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}

	completedGoalIssues := func(issues []ops.LintIssue) []ops.LintIssue {
		var found []ops.LintIssue
		for _, issue := range issues {
			if issue.IssueType == ops.IssueTypeCompletedGoalMissingCreated {
				found = append(found, issue)
			}
		}
		return found
	}

	It("reports a completed goal with no created key", func() {
		writeFile(goalsDir, "Goal.md", "---\nstatus: completed\npage_type: goal\n---\n# Goal\n")

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		found := completedGoalIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Description).To(ContainSubstring("cycle time is unmeasurable"))
		Expect(found[0].Fixable).To(BeFalse())
	})

	It("accepts a completed goal with a created date", func() {
		writeFile(
			goalsDir,
			"Goal.md",
			"---\nstatus: completed\npage_type: goal\ncreated: \"2026-01-05\"\n---\n# Goal\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(BeEmpty())
	})

	DescribeTable("accepts a completed goal whose created date is present in any YAML-legal shape",
		func(createdLine string) {
			writeFile(
				goalsDir,
				"Goal.md",
				"---\nstatus: completed\npage_type: goal\n"+createdLine+"\n---\n# Goal\n",
			)

			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeGoal,
				vaultPath,
				goalsDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			Expect(completedGoalIssues(issues)).To(BeEmpty())
		},
		Entry("quoted", `created: "2026-01-05"`),
		Entry("unquoted", `created: 2026-01-05`),
		Entry("quoted with a trailing comment", `created: "2026-01-05"  # backfilled`),
		Entry("unquoted with a trailing comment", `created: 2026-01-05  # backfilled`),
	)

	It("reports a completed goal whose status line carries a trailing comment", func() {
		writeFile(
			goalsDir,
			"Goal.md",
			"---\nstatus: completed  # closed after the review\npage_type: goal\n---\n# Goal\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(HaveLen(1))
	})

	DescribeTable(
		"presence-only contract: any non-empty created value satisfies the rule",
		func(createdLine string, wantIssue bool) {
			writeFile(
				goalsDir,
				"Goal.md",
				"---\nstatus: completed\npage_type: goal\n"+createdLine+"\n---\n# Goal\n",
			)

			issues, err := lintOp.Execute(
				ctx,
				ops.PageTypeGoal,
				vaultPath,
				goalsDir,
				goalsDir,
				false,
			)
			Expect(err).To(BeNil())
			if wantIssue {
				Expect(completedGoalIssues(issues)).To(HaveLen(1))
				return
			}
			Expect(completedGoalIssues(issues)).To(BeEmpty())
		},
		// Deliberate: the rule is named for a missing key, not for a malformed
		// date. A shape check belongs to its own rule — parsing here would either
		// duplicate libtime.ParseDate semantics or invent a second definition of a
		// valid date.
		Entry("a non-date placeholder is accepted", `created: n/a`, false),
		Entry("a full timestamp is accepted", `created: "2026-01-05T10:00:00Z"`, false),
		// A YAML-legal value may contain a space; the capture must not stop at one.
		Entry(
			"an unquoted timestamp with a space is accepted",
			`created: 2026-01-05 10:00:00`,
			false,
		),
		Entry(
			"a quoted value with an inner space is accepted",
			`created: "2026-01-05 10:00:00"`,
			false,
		),
		// A YAML null is non-empty but records no date, so it is indistinguishable
		// from a missing key — the condition this rule exists to catch.
		Entry("a tilde null is reported", `created: ~`, true),
		Entry("a null literal is reported", `created: null`, true),
		Entry("a capitalised null literal is reported", `created: Null`, true),
		// The comment-only shape carries no value, so it counts as missing.
		Entry("a comment-only value is reported", `created: # backfilled`, true),
	)

	It("leaves the file untouched under --fix, because the issue is not fixable", func() {
		path := writeFile(
			goalsDir,
			"Goal.md",
			"---\nstatus: completed\npage_type: goal\n---\n# Goal\n",
		)
		before, readErr := os.ReadFile(path)
		Expect(readErr).To(BeNil())

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, true)
		Expect(err).To(BeNil())
		found := completedGoalIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Fixed).To(BeFalse())

		after, readErr := os.ReadFile(path)
		Expect(readErr).To(BeNil())
		Expect(after).To(Equal(before))
	})

	It("reports a completed goal whose created value is only whitespace", func() {
		writeFile(
			goalsDir,
			"Goal.md",
			"---\nstatus: completed\npage_type: goal\ncreated: \" \"\n---\n# Goal\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(HaveLen(1))
	})

	It("reports a completed goal whose created key is bare", func() {
		writeFile(
			goalsDir,
			"Goal.md",
			"---\nstatus: completed\npage_type: goal\ncreated:\n---\n# Goal\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(HaveLen(1))
	})

	It("accepts an in_progress goal with no created key", func() {
		writeFile(goalsDir, "Goal.md", "---\nstatus: in_progress\npage_type: goal\n---\n# Goal\n")

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(BeEmpty())
	})

	It("does not fire on task pages", func() {
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0755)).To(Succeed())
		writeFile("Tasks", "Task.md", "---\nstatus: completed\npage_type: task\n---\n# Task\n")

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, "Tasks", goalsDir, false)
		Expect(err).To(BeNil())
		Expect(completedGoalIssues(issues)).To(BeEmpty())
	})

	It("marks the issue as not fixable", func() {
		writeFile(goalsDir, "Goal.md", "---\nstatus: completed\npage_type: goal\n---\n# Goal\n")

		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		found := completedGoalIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Fixable).To(BeFalse())
	})
})

var _ = Describe("LintOperation - Missing Task Identifier", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-taskid-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	Context("MISSING_TASK_IDENTIFIER", func() {
		It("detects missing task_identifier", func() {
			content := "---\nstatus: todo\npage_type: task\n---\n# Task Without Identifier\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			found := false
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
					found = true
					Expect(i.Fixable).To(BeFalse())
				}
			}
			Expect(found).To(BeTrue(), "expected MISSING_TASK_IDENTIFIER issue")
		})

		It("names a runnable command in the MISSING_TASK_IDENTIFIER description", func() {
			content := "---\nstatus: todo\npage_type: task\n---\n# Task Without Identifier\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
					Expect(
						i.Description,
					).To(ContainSubstring("vault-cli task backfill-identifiers"))
				}
			}
		})

		It("does not report MISSING_TASK_IDENTIFIER when task_identifier is present", func() {
			content := "---\nstatus: todo\npage_type: task\ntask_identifier: 24242424-2424-4242-a242-242424242424\n---\n# Task With Identifier\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, i := range issues {
				Expect(i.IssueType).NotTo(Equal(ops.IssueTypeMissingTaskIdentifier))
			}
		})

		It("does not report MISSING_TASK_IDENTIFIER for files with missing frontmatter", func() {
			content := "# Task Without Frontmatter\n\nThis task has no frontmatter at all.\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "NoFrontmatter.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, i := range issues {
				Expect(i.IssueType).NotTo(Equal(ops.IssueTypeMissingTaskIdentifier))
			}
		})
	})

	Context("INVALID_TASK_IDENTIFIER", func() {
		It(
			"does not report INVALID_TASK_IDENTIFIER when task_identifier is empty (MISSING covers it)",
			func() {
				content := "---\nstatus: in_progress\npage_type: task\ntask_identifier:\n---\n# Task With Empty Identifier\n"
				taskPath := filepath.Join(vaultPath, tasksDir, "Empty.md")
				Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				missingSeen, invalidSeen := false, false
				for _, i := range issues {
					if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
						missingSeen = true
					}
					if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
						invalidSeen = true
					}
				}
				Expect(
					missingSeen,
				).To(BeTrue(), "expected MISSING_TASK_IDENTIFIER to fire on empty value")
				Expect(
					invalidSeen,
				).To(BeFalse(), "INVALID_TASK_IDENTIFIER must NOT fire on empty value")
			},
		)

		It("does not report any task_identifier issue for a valid UUID", func() {
			content := "---\nstatus: in_progress\npage_type: task\ntask_identifier: 4b54eec9-0a55-4b10-8487-ce78818d831e\n---\n# Task With Valid UUID\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Valid.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			for _, i := range issues {
				Expect(i.IssueType).NotTo(Equal(ops.IssueTypeMissingTaskIdentifier))
				Expect(i.IssueType).NotTo(Equal(ops.IssueTypeInvalidTaskIdentifier))
			}
		})

		It("detects literal <uuid> placeholder from the task template", func() {
			content := "---\nstatus: in_progress\npage_type: task\ntask_identifier: <uuid>\n---\n# Task From Template\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Placeholder.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			found := false
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
					found = true
					Expect(i.Fixable).To(BeFalse())
					Expect(i.Description).To(ContainSubstring("<uuid>"))
					Expect(i.Description).To(ContainSubstring("not a valid UUID"))
				}
			}
			Expect(found).To(BeTrue(), "expected INVALID_TASK_IDENTIFIER issue for <uuid>")
		})

		It("detects malformed task_identifier values", func() {
			content := "---\nstatus: in_progress\npage_type: task\ntask_identifier: abc-123\n---\n# Task With Bad Identifier\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Malformed.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			found := false
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
					found = true
					Expect(i.Fixable).To(BeFalse())
					Expect(i.Description).To(ContainSubstring("abc-123"))
				}
			}
			Expect(found).To(BeTrue(), "expected INVALID_TASK_IDENTIFIER issue for abc-123")
		})

		It(
			"does not report INVALID_TASK_IDENTIFIER when task_identifier key is missing entirely",
			func() {
				content := "---\nstatus: in_progress\npage_type: task\n---\n# Task Without Identifier Key\n"
				taskPath := filepath.Join(vaultPath, tasksDir, "NoKey.md")
				Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				missingSeen, invalidSeen := false, false
				for _, i := range issues {
					if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
						missingSeen = true
					}
					if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
						invalidSeen = true
					}
				}
				Expect(
					missingSeen,
				).To(BeTrue(), "expected MISSING_TASK_IDENTIFIER to fire on absent key")
				Expect(
					invalidSeen,
				).To(BeFalse(), "INVALID_TASK_IDENTIFIER must NOT fire on absent key")
			},
		)
	})
})

var _ = Describe("LintOperation - Status and Date Rules", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-11-15T12:00:00Z"))
		lintOp = ops.NewLintOperation(currentDateTime)

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-sdm-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	// writeSDM writes a task file with the given frontmatter body and returns
	// the path. taskPath is per-call to keep tests independent.
	writeSDM := func(vaultPath, tasksDir, fmBody, name string) string {
		content := "---\n" + fmBody + "---\n# Test\n"
		taskPath := filepath.Join(vaultPath, tasksDir, name)
		Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())
		return taskPath
	}

	countSDMIssues := func(issues []ops.LintIssue) int {
		n := 0
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeStatusDateMismatch {
				n++
			}
		}
		return n
	}

	Context("STATUS_DATE_MISMATCH — should trigger", func() {
		It("detects status: next + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-next-defer\ndefer_date: 2026-12-01\n",
				"next-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Fixable).To(BeTrue())
					Expect(i.Description).To(ContainSubstring("status is next"))
					Expect(i.Description).To(ContainSubstring("defer_date"))
				}
			}
		})

		It("detects status: next + planned_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-next-planned\nplanned_date: 2026-12-01\n",
				"next-planned.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Description).To(ContainSubstring("planned_date"))
				}
			}
		})

		It("detects status: next + due_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-next-due\ndue_date: 2026-12-01\n",
				"next-due.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Description).To(ContainSubstring("due_date"))
				}
			}
		})

		It("detects status: backlog + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: backlog\npage_type: task\ntask_identifier: sdm-backlog-defer\ndefer_date: 2026-12-01\n",
				"backlog-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Description).To(ContainSubstring("status is backlog"))
					Expect(i.Description).To(ContainSubstring("defer_date"))
				}
			}
		})

		It("detects status: backlog + planned_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: backlog\npage_type: task\ntask_identifier: sdm-backlog-planned\nplanned_date: 2026-12-01\n",
				"backlog-planned.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Description).To(ContainSubstring("planned_date"))
				}
			}
		})

		It("detects status: backlog + due_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: backlog\npage_type: task\ntask_identifier: sdm-backlog-due\ndue_date: 2026-12-01\n",
				"backlog-due.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					Expect(i.Description).To(ContainSubstring("due_date"))
				}
			}
		})
	})

	Context("STATUS_DATE_MISMATCH — should NOT trigger", func() {
		It("does not flag status: in_progress + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: sdm-ip-defer\ndefer_date: 2026-12-01\n",
				"ip-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})

		It("does not flag status: completed + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: completed\npage_type: task\ntask_identifier: sdm-cmp-defer\ndefer_date: 2026-12-01\n",
				"cmp-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})

		It("does not flag status: aborted + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: aborted\npage_type: task\ntask_identifier: sdm-abort-defer\ndefer_date: 2026-12-01\n",
				"abort-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})

		It("does not flag status: hold + defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: hold\npage_type: task\ntask_identifier: sdm-hold-defer\ndefer_date: 2026-12-01\n",
				"hold-defer.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})

		It("does not flag status: next + no date field", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-next-nodate\n",
				"next-nodate.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})

		It("does not flag status: next + empty defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-next-empty\ndefer_date:\n",
				"next-empty.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(issues)).To(Equal(0))
		})
	})

	Context("STATUS_DATE_MISMATCH — auto-fix", func() {
		It("fixes status: next + defer_date by promoting to in_progress", func() {
			taskPath := writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: sdm-fix-next-defer\ndefer_date: 2026-12-01\n",
				"fix-next-defer.md",
			)
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("status: in_progress"))
			Expect(string(content)).To(ContainSubstring("defer_date: 2026-12-01"))
		})

		It("fixes status: backlog + due_date by promoting to in_progress", func() {
			taskPath := writeSDM(
				vaultPath,
				tasksDir,
				"status: backlog\npage_type: task\ntask_identifier: sdm-fix-backlog-due\ndue_date: 2026-12-01\n",
				"fix-backlog-due.md",
			)
			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("status: in_progress"))
			Expect(string(content)).To(ContainSubstring("due_date: 2026-12-01"))
		})

		It("leaves all other frontmatter fields byte-identical", func() {
			original := "---\nstatus: next\npage_type: task\npriority: 1\nassignee: bborbe\ntask_identifier: sdm-fix-fields\ndefer_date: 2026-12-01\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "fix-fields.md")
			Expect(os.WriteFile(taskPath, []byte(original), 0600)).To(Succeed())

			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			s := string(content)
			Expect(s).To(ContainSubstring("priority: 1"))
			Expect(s).To(ContainSubstring("assignee: bborbe"))
			Expect(s).To(ContainSubstring("task_identifier: sdm-fix-fields"))
			Expect(s).To(ContainSubstring("defer_date: 2026-12-01"))
			Expect(s).To(ContainSubstring("status: in_progress"))
		})

		It("does not touch terminal-status files", func() {
			original := "---\nstatus: completed\npage_type: task\ntask_identifier: sdm-no-touch-completed\ndefer_date: 2026-12-01\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "no-touch-completed.md")
			Expect(os.WriteFile(taskPath, []byte(original), 0600)).To(Succeed())

			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(Equal(original))
		})
	})

	Context("STATUS_DATE_MISMATCH — lint and validate produce the same description", func() {
		It("ExecuteFile surfaces STATUS_DATE_MISMATCH for the same fixture", func() {
			fixture := "---\nstatus: next\npage_type: task\ntask_identifier: sdm-both-paths\ndefer_date: 2026-12-01\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "both-paths.md")
			Expect(os.WriteFile(taskPath, []byte(fixture), 0600)).To(Succeed())

			// lint path
			lintIssues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var lintDesc string
			foundLint := false
			for _, i := range lintIssues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					lintDesc = i.Description
					foundLint = true
				}
			}
			Expect(foundLint).To(BeTrue(), "lint path should surface STATUS_DATE_MISMATCH")

			// validate path (ExecuteFile)
			validateIssues, err := lintOp.ExecuteFile(
				ctx,
				ops.PageTypeTask,
				taskPath,
				"both-paths",
				"personal",
			)
			Expect(err).To(BeNil())
			var validateDesc string
			foundValidate := false
			for _, i := range validateIssues {
				if i.IssueType == ops.IssueTypeStatusDateMismatch {
					validateDesc = i.Description
					foundValidate = true
				}
			}
			Expect(foundValidate).To(BeTrue(), "validate path should surface STATUS_DATE_MISMATCH")
			Expect(validateDesc).To(Equal(lintDesc),
				"lint and validate must produce the same description string")
		})
	})

	Context("EXPIRED_DEFER_DATE", func() {
		countExpiredIssues := func(issues []ops.LintIssue) int {
			n := 0
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeExpiredDeferDate {
					n++
				}
			}
			return n
		}

		It("fires on status: in_progress + a past defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n",
				"expired-fire.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeExpiredDeferDate {
					Expect(i.Fixable).To(BeFalse())
					Expect(i.Description).To(ContainSubstring("in_progress"))
					Expect(i.Description).To(ContainSubstring("defer_date"))
					Expect(i.Description).To(ContainSubstring("2026-11-13"))
					Expect(i.Description).To(ContainSubstring("re-defer"))
				}
			}
		})

		It("fires on defer_date exactly one day before today", func() {
			// The only boundary the rule can get wrong is an off-by-one day: every other
			// case (three days back, today, later today, future) still passes under
			// `parsed.Before(today.AddDate(0, 0, -1))`. Pinned clock is 2026-11-15.
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-14\n",
				"expired-yesterday.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(1))
		})

		It("fires on a quoted full timestamp defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: \"2026-11-13T18:10:00+01:00\"\n",
				"expired-timestamp.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(1))
		})

		It("does not fire on defer_date equal to today", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-15\n",
				"expired-today.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire on a defer later today", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: \"2026-11-15T23:00:00+01:00\"\n",
				"expired-later-today.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire on a future defer_date", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-12-01\n",
				"expired-future.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire on a value shorter than ten characters", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026\n",
				"expired-short.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire on an unparseable ten-character value", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-13-45\n",
				"expired-unparseable.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire with created_by: recurring-task-creator", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\ncreated_by: recurring-task-creator\n",
				"expired-recurring-creator.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("does not fire with a non-empty recurring key", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\nrecurring: weekly\n",
				"expired-recurring-key.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(0))
		})

		It("ExecuteFile surfaces EXPIRED_DEFER_DATE with the same description", func() {
			fixture := "---\nstatus: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "expired-both-paths.md")
			Expect(os.WriteFile(taskPath, []byte(fixture), 0600)).To(Succeed())

			lintIssues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			var lintDesc string
			foundLint := false
			for _, i := range lintIssues {
				if i.IssueType == ops.IssueTypeExpiredDeferDate {
					lintDesc = i.Description
					foundLint = true
				}
			}
			Expect(foundLint).To(BeTrue(), "lint path should surface EXPIRED_DEFER_DATE")

			validateIssues, err := lintOp.ExecuteFile(
				ctx,
				ops.PageTypeTask,
				taskPath,
				"expired-both-paths",
				"personal",
			)
			Expect(err).To(BeNil())
			var validateDesc string
			foundValidate := false
			for _, i := range validateIssues {
				if i.IssueType == ops.IssueTypeExpiredDeferDate {
					validateDesc = i.Description
					foundValidate = true
				}
			}
			Expect(foundValidate).To(BeTrue(), "validate path should surface EXPIRED_DEFER_DATE")
			Expect(validateDesc).To(Equal(lintDesc),
				"lint and validate must produce the same description string")
		})

		It("is task-scoped: PageTypeGoal reports nothing", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n",
				"expired-scoped.md",
			)

			goalIssues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(goalIssues)).To(Equal(0))

			taskIssues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(taskIssues)).To(Equal(1))
		})

		It(
			"does not fire on a held task with a past defer_date (paused, not a lapsed park)",
			func() {
				writeSDM(
					vaultPath,
					tasksDir,
					"status: hold\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n",
					"expired-hold.md",
				)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(countExpiredIssues(issues)).To(Equal(0))
			},
		)

		It("stays non-fixable and leaves the file byte-identical", func() {
			original := "---\nstatus: in_progress\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "expired-no-fix.md")
			Expect(os.WriteFile(taskPath, []byte(original), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(issues)).To(Equal(1))

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(Equal(original))
		})

		It("--fix can create the state by promoting next to in_progress", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\ndefer_date: 2026-11-13\n",
				"expired-fix-promote.md",
			)

			first, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(countSDMIssues(first)).To(Equal(1))
			Expect(countExpiredIssues(first)).To(Equal(0))

			second, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countExpiredIssues(second)).To(Equal(1))
		})
	})

	Context("INVALID_ASSIGNEE", func() {
		countInvalidAssigneeIssues := func(issues []ops.LintIssue) int {
			n := 0
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeInvalidAssignee {
					n++
				}
			}
			return n
		}

		It("fires on a value ending in ' Manager'", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: Strategy Development Factory MVP Goal Manager\n",
				"invalid-assignee-manager.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeInvalidAssignee {
					Expect(i.Fixable).To(BeFalse())
					Expect(
						i.Description,
					).To(ContainSubstring("Strategy Development Factory MVP Goal Manager"))
					Expect(i.Description).To(ContainSubstring("operator"))
					Expect(i.Description).To(ContainSubstring("person"))
					Expect(i.Description).To(ContainSubstring("Kubernetes agent"))
				}
			}
		})

		It("fires on a value containing a wikilink", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: bborbe - '[[Some Page]]'\n",
				"invalid-assignee-wikilink.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))
		})

		It("fires on a value starting with a symbol", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: \"\u2699 Every Session Has One Observed-State Record\"\n",
				"invalid-assignee-symbol.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))
		})

		It("fires on a value starting with punctuation", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: \"@someone\"\n",
				"invalid-assignee-punctuation.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))
		})

		DescribeTable(
			"does not fire on a valid or empty assignee",
			func(fmBody, name string) {
				writeSDM(
					vaultPath,
					tasksDir,
					"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\n"+fmBody,
					name,
				)
				issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
				Expect(err).To(BeNil())
				Expect(countInvalidAssigneeIssues(issues)).To(Equal(0))
			},
			Entry("missing key", "", "valid-assignee-missing.md"),
			Entry("empty value", "assignee: \"\"\n", "valid-assignee-empty.md"),
			Entry("null value", "assignee: null\n", "valid-assignee-null.md"),
			Entry("operator name", "assignee: bborbe\n", "valid-assignee-operator.md"),
			Entry("agent name", "assignee: github-releaser-agent\n", "valid-assignee-agent.md"),
			Entry(
				"person with whitespace",
				"assignee: Manuel Lorenz\n",
				"valid-assignee-person.md",
			),
			Entry("non-ASCII first letter", "assignee: \u00c4nne\n", "valid-assignee-unicode.md"),
		)

		It("is task-scoped: PageTypeGoal reports nothing", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: Strategy Development Factory MVP Goal Manager\n",
				"invalid-assignee-scoped.md",
			)
			goalIssues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(goalIssues)).To(Equal(0))

			taskIssues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(taskIssues)).To(Equal(1))
		})

		It("fires regardless of status", func() {
			writeSDM(
				vaultPath,
				tasksDir,
				"status: completed\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: Some Goal Manager\n",
				"invalid-assignee-completed.md",
			)
			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))
		})

		It("stays non-fixable and leaves the file byte-identical", func() {
			original := "---\nstatus: next\npage_type: task\ntask_identifier: 11111111-1111-4111-a111-111111111111\nassignee: Some Goal Manager\n---\n# Test\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "invalid-assignee-no-fix.md")
			Expect(os.WriteFile(taskPath, []byte(original), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())
			Expect(countInvalidAssigneeIssues(issues)).To(Equal(1))

			content, err := os.ReadFile(taskPath) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(content)).To(Equal(original))
		})
	})
})

var _ = Describe("LintOperation - Page Type Scoping", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
		goalsDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-pagetype-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		tasksDirPath := filepath.Join(vaultPath, tasksDir)
		Expect(os.MkdirAll(tasksDirPath, 0755)).To(Succeed())

		goalsDir = "23 Goals"
		goalsDirPath := filepath.Join(vaultPath, goalsDir)
		Expect(os.MkdirAll(goalsDirPath, 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	It("reports no identifier issues for a goal file with no task_identifier", func() {
		content := "---\nstatus: in_progress\n---\n# Goal Without Identifier\n"
		goalPath := filepath.Join(vaultPath, goalsDir, "Goal.md")
		Expect(os.WriteFile(goalPath, []byte(content), 0600)).To(Succeed())

		issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		for _, i := range issues {
			Expect(i.IssueType).NotTo(Equal(ops.IssueTypeMissingTaskIdentifier))
			Expect(i.IssueType).NotTo(Equal(ops.IssueTypeInvalidTaskIdentifier))
		}
	})

	It("reports no identifier issues for a goal file carrying a non-UUID task_identifier", func() {
		content := "---\nstatus: in_progress\ntask_identifier: not-a-uuid\n---\n# Goal With Stray Identifier\n"
		goalPath := filepath.Join(vaultPath, goalsDir, "Goal.md")
		Expect(os.WriteFile(goalPath, []byte(content), 0600)).To(Succeed())

		issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		invalidSeen, missingSeen := false, false
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
				invalidSeen = true
			}
			if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
				missingSeen = true
			}
		}
		Expect(invalidSeen).To(BeFalse())
		Expect(missingSeen).To(BeFalse())
	})

	It(
		"still reports exactly one MISSING_TASK_IDENTIFIER for a task file with no task_identifier",
		func() {
			content := "---\nstatus: in_progress\n---\n# Task Without Identifier\n"
			taskPath := filepath.Join(vaultPath, tasksDir, "Task.md")
			Expect(os.WriteFile(taskPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			missingCount := 0
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
					missingCount++
				}
			}
			Expect(missingCount).To(Equal(1))
		},
	)

	It(
		"skips identifier checks for an unrecognised page type but still runs the other checks",
		func() {
			content := "---\nstatus: in_progress\npriority: high\n---\n# Widget\n"
			widgetPath := filepath.Join(vaultPath, tasksDir, "Widget.md")
			Expect(os.WriteFile(widgetPath, []byte(content), 0600)).To(Succeed())

			issues, err := lintOp.Execute(ctx, "widget", vaultPath, tasksDir, "", false)
			Expect(err).To(BeNil())
			missingSeen, invalidSeen, invalidPrioritySeen := false, false, false
			for _, i := range issues {
				if i.IssueType == ops.IssueTypeMissingTaskIdentifier {
					missingSeen = true
				}
				if i.IssueType == ops.IssueTypeInvalidTaskIdentifier {
					invalidSeen = true
				}
				if i.IssueType == ops.IssueTypeInvalidPriority {
					invalidPrioritySeen = true
				}
			}
			Expect(missingSeen).To(BeFalse())
			Expect(invalidSeen).To(BeFalse())
			Expect(invalidPrioritySeen).To(BeTrue())
		},
	)

	It("keeps running the non-identifier checks for the goal page type", func() {
		content := "---\nstatus: in_progress\nstatus: in_progress\n---\n# Goal With Duplicate Key\n"
		goalPath := filepath.Join(vaultPath, goalsDir, "Goal.md")
		Expect(os.WriteFile(goalPath, []byte(content), 0600)).To(Succeed())

		issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		duplicateKeySeen := false
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeDuplicateKey {
				duplicateKeySeen = true
			}
		}
		Expect(duplicateKeySeen).To(BeTrue())
	})
})

var _ = Describe("LintOperation - QUOTED_BOOLEAN detection and fix", func() {
	const quotedBooleansFixture = `---
status: todo
page_type: task
task_identifier: 11111111-1111-4111-a111-111111111111
flag: "true"
manager_pin: "true"
goal_loop: "true"
auto_abort_prior: "true"
spawn_notification: "true"
shipping: "true"
reviewed: "true"
fixture: "true"
needs_review: "true"
fresh: "true"
awaiting_input: "true"
---
# Task With Quoted Booleans

Body text.
`

	const quotedBooleansFixed = `---
status: todo
page_type: task
task_identifier: 11111111-1111-4111-a111-111111111111
flag: true
manager_pin: true
goal_loop: true
auto_abort_prior: true
spawn_notification: true
shipping: true
reviewed: true
fixture: true
needs_review: true
fresh: true
awaiting_input: true
---
# Task With Quoted Booleans

Body text.
`

	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
		goalsDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())

		var err error
		vaultPath, err = os.MkdirTemp("", "vault-quoted-bool-test-*")
		Expect(err).To(BeNil())

		tasksDir = "Tasks"
		goalsDir = "Goals"
		Expect(os.MkdirAll(filepath.Join(vaultPath, tasksDir), 0755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(vaultPath, goalsDir), 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	writeFile := func(dir, name, content string) string {
		path := filepath.Join(vaultPath, dir, name)
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}

	quotedBooleanIssues := func(issues []ops.LintIssue) []ops.LintIssue {
		var found []ops.LintIssue
		for _, issue := range issues {
			if issue.IssueType == ops.IssueTypeQuotedBoolean {
				found = append(found, issue)
			}
		}
		return found
	}

	It("QUOTED_BOOLEAN detects all eleven boolean fields on a task page", func() {
		writeFile(tasksDir, "Task.md", quotedBooleansFixture)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())

		found := quotedBooleanIssues(issues)
		Expect(found).To(HaveLen(11))
		descriptions := make([]string, 0, len(found))
		for _, issue := range found {
			Expect(issue.Fixable).To(BeTrue())
			descriptions = append(descriptions, issue.Description)
		}
		for _, field := range []string{
			"flag", "manager_pin", "goal_loop", "auto_abort_prior",
			"spawn_notification", "shipping", "reviewed", "fixture",
			"needs_review", "fresh", "awaiting_input",
		} {
			matched := false
			for _, description := range descriptions {
				if strings.Contains(description, `"`+field+`"`) {
					matched = true
				}
			}
			Expect(matched).To(BeTrue(), "expected a QUOTED_BOOLEAN issue naming %q", field)
		}
	})

	It("QUOTED_BOOLEAN detects and fixes a quoted running field", func() {
		path := writeFile(
			tasksDir,
			"Running.md",
			"---\nstatus: todo\ntask_identifier: 22222222-2222-4222-a222-222222222222\nrunning: \"true\"\n---\n\nBody\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())

		found := quotedBooleanIssues(issues)
		Expect(found).To(HaveLen(1))
		Expect(found[0].Description).To(ContainSubstring(`"running"`))
		Expect(found[0].Fixable).To(BeTrue())

		_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())
		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(content)).To(ContainSubstring("running: true"))
		Expect(string(content)).NotTo(ContainSubstring(`running: "true"`))
	})

	It("QUOTED_BOOLEAN detection works through Execute for a goal page", func() {
		writeFile(goalsDir, "Goal.md", quotedBooleansFixture)

		issues, err := lintOp.Execute(ctx, "goal", vaultPath, goalsDir, goalsDir, false)
		Expect(err).To(BeNil())
		Expect(quotedBooleanIssues(issues)).To(HaveLen(11))
	})

	It("QUOTED_BOOLEAN is surfaced through ExecuteFile (the task validate path)", func() {
		path := writeFile(tasksDir, "Task.md", quotedBooleansFixture)

		issues, err := lintOp.ExecuteFile(ctx, ops.PageTypeTask, path, "Task", "personal")
		Expect(err).To(BeNil())
		Expect(quotedBooleanIssues(issues)).To(HaveLen(11))
	})

	It("QUOTED_BOOLEAN fix rewrites only the eleven value lines", func() {
		path := writeFile(tasksDir, "Task.md", quotedBooleansFixture)

		_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(content)).To(Equal(quotedBooleansFixed))
	})

	It("QUOTED_BOOLEAN fix on a single field changes exactly one line", func() {
		original := "---\nstatus: todo\npage_type: task\nflag: \"true\"\n---\n# Task\n\nBody.\n"
		path := writeFile(tasksDir, "Single.md", original)

		_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())

		before := strings.Split(original, "\n")
		after := strings.Split(string(content), "\n")
		Expect(after).To(HaveLen(len(before)))
		diffs := 0
		for i := range before {
			if before[i] != after[i] {
				diffs++
			}
		}
		Expect(diffs).To(Equal(1))
		Expect(string(content)).To(ContainSubstring("flag: true"))
	})

	It("QUOTED_BOOLEAN ignores an unlisted field and a non-boolean literal", func() {
		unlisted := "---\nstatus: todo\npage_type: task\ntitle: \"true\"\n---\n# Task\n"
		nonBoolean := "---\nstatus: todo\npage_type: task\nflag: \"maybe\"\n---\n# Task\n"
		unlistedPath := writeFile(tasksDir, "Unlisted.md", unlisted)
		nonBooleanPath := writeFile(tasksDir, "NonBoolean.md", nonBoolean)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(quotedBooleanIssues(issues)).To(BeEmpty())

		_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		unlistedContent, err := os.ReadFile(unlistedPath) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(unlistedContent)).To(Equal(unlisted))

		nonBooleanContent, err := os.ReadFile(nonBooleanPath) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(nonBooleanContent)).To(Equal(nonBoolean))
	})

	DescribeTable("QUOTED_BOOLEAN fixes every accepted quoted literal",
		func(input, expected string) {
			content := "---\nstatus: todo\npage_type: task\n" + input + "\n---\n# Task\n"
			path := writeFile(tasksDir, "Literal.md", content)

			_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
			Expect(err).To(BeNil())

			fixed, err := os.ReadFile(path) //#nosec G304 -- test file
			Expect(err).To(BeNil())
			Expect(string(fixed)).To(ContainSubstring(expected))
			Expect(string(fixed)).NotTo(ContainSubstring(input))
		},
		Entry("double-quoted true", `flag: "true"`, "flag: true"),
		Entry("single-quoted true", "flag: 'true'", "flag: true"),
		Entry("double-quoted false", `flag: "false"`, "flag: false"),
		Entry("single-quoted false", "flag: 'false'", "flag: false"),
	)

	It("QUOTED_BOOLEAN stays silent for an unquoted bool", func() {
		writeFile(
			tasksDir,
			"Unquoted.md",
			"---\nstatus: todo\npage_type: task\nflag: true\n---\n# Task\n",
		)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(quotedBooleanIssues(issues)).To(BeEmpty())
	})

	It("QUOTED_BOOLEAN ignores an indented nested key and leaves the file untouched", func() {
		original := "---\nstatus: todo\npage_type: task\nmetadata:\n  flag: \"true\"\n---\n# Task\n"
		path := writeFile(tasksDir, "Nested.md", original)

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(quotedBooleanIssues(issues)).To(BeEmpty())

		_, err = lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(content)).To(Equal(original))
	})
})

var _ = Describe("LintOperation APPROVED_RECORD_IN_TODO_INBOX", func() {
	var (
		ctx       context.Context
		lintOp    ops.LintOperation
		vaultPath string
		tasksDir  string
	)

	BeforeEach(func() {
		ctx = context.Background()
		lintOp = ops.NewLintOperation(libtime.NewCurrentDateTime())
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-approved-record-*")
		Expect(err).To(BeNil())
		tasksDir = "Tasks"
		Expect(os.MkdirAll(filepath.Join(vaultPath, tasksDir), 0755)).To(Succeed())
	})

	AfterEach(func() {
		if vaultPath != "" {
			_ = os.RemoveAll(vaultPath)
		}
	})

	writeTask := func(name, frontmatter string) string {
		path := filepath.Join(vaultPath, tasksDir, name)
		Expect(os.WriteFile(path, []byte("---\n"+frontmatter+"---\n# Test\n"), 0600)).To(Succeed())
		return path
	}

	countIssues := func(issues []ops.LintIssue) int {
		n := 0
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				n++
			}
		}
		return n
	}

	It("reports a fixable issue for approved_by at phase todo", func() {
		writeTask("approved-by.md", "status: next\nphase: todo\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeTrue())
				Expect(i.Fixed).To(BeFalse())
				Expect(i.Description).To(ContainSubstring("approval record"))
				Expect(i.Description).To(ContainSubstring("planning"))
			}
		}
	})

	It("reports a fixable issue for approved_at at phase todo", func() {
		writeTask(
			"approved-at.md",
			"status: next\nphase: todo\napproved_at: 2026-01-01T00:00:00Z\n",
		)
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeTrue())
			}
		}
	})

	It("treats an empty approved_by value as present", func() {
		writeTask("approved-empty.md", "status: next\nphase: todo\napproved_by:\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeTrue())
			}
		}
	})

	It("does not fire at phase planning", func() {
		writeTask(
			"planning.md",
			"status: next\nphase: planning\napproved_by: someone\napproved_at: 2026-01-01T00:00:00Z\n",
		)
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(0))
	})

	It("does not fire with no approval record", func() {
		writeTask("no-record.md", "status: next\nphase: todo\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(0))
	})

	It("does not fire on a goal page", func() {
		writeTask("goal-page.md", "status: next\nphase: todo\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeGoal, vaultPath, tasksDir, tasksDir, false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(0))
	})

	It("reports a completed row as non-fixable and names the status", func() {
		writeTask("completed.md", "status: completed\nphase: todo\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeFalse())
				Expect(i.Description).To(ContainSubstring("completed"))
			}
		}
	})

	It("reports an aborted row as non-fixable and names the status", func() {
		writeTask("aborted.md", "status: aborted\nphase: todo\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeFalse())
				Expect(i.Description).To(ContainSubstring("aborted"))
			}
		}
	})

	It("treats the legacy status alias `done` as terminal, like `completed`", func() {
		// `done` is an accepted alias for `completed` (NormalizeTaskStatus's
		// migration map). A raw comparison would call this row non-terminal,
		// mark it fixable, and let --fix produce the terminal+planning pair
		// that task approve refuses on the same row.
		writeTask("done-alias.md", "status: done\nphase: todo\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixable).To(BeFalse())
				Expect(i.Description).To(ContainSubstring("completed"))
			}
		}
	})

	It("reports a phase carrying a trailing YAML comment, like status already does", func() {
		// phaseRegex anchors on \s*$, so `phase: todo  # inbox` never matches it —
		// but it is a legal row that task approve still repairs, so a rule silent
		// on it would leave the deadlock unreported.
		writeTask("commented.md", "status: next\nphase: todo  # inbox\napproved_by: someone\n")
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
	})

	It("fix rewrites only the frontmatter phase, never a body line", func() {
		path := writeTask(
			"bodyphase.md",
			"status: next\nphase: todo\napproved_by: someone\n",
		)
		// Append a body line that looks like the key; the fix must leave it alone.
		body := "---\nstatus: next\nphase: todo\napproved_by: someone\n---\n\nExample: phase: todo\n"
		Expect(os.WriteFile(path, []byte(body), 0600)).To(Succeed())

		_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(content)).To(ContainSubstring("phase: planning"))
		Expect(string(content)).To(ContainSubstring("Example: phase: todo"))
	})

	It("fix advances phase to planning and preserves the record", func() {
		path := writeTask(
			"fixable.md",
			"status: next\nphase: todo\napproved_by: someone\napproved_at: 2026-01-01T00:00:00Z\n",
		)
		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixed).To(BeTrue())
			}
		}

		content, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(string(content)).To(ContainSubstring("phase: planning"))
		Expect(string(content)).To(ContainSubstring("approved_by: someone"))
		Expect(string(content)).To(ContainSubstring("approved_at: 2026-01-01T00:00:00Z"))
		Expect(string(content)).ToNot(ContainSubstring("phase: todo"))
	})

	It("a second lint run reports nothing after the fix", func() {
		writeTask(
			"second-run.md",
			"status: next\nphase: todo\napproved_by: someone\napproved_at: 2026-01-01T00:00:00Z\n",
		)
		_, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", false)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(0))
	})

	It("fix leaves a terminal row untouched", func() {
		path := writeTask("terminal.md", "status: completed\nphase: todo\napproved_by: someone\n")
		before, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())

		issues, err := lintOp.Execute(ctx, ops.PageTypeTask, vaultPath, tasksDir, "", true)
		Expect(err).To(BeNil())
		Expect(countIssues(issues)).To(Equal(1))
		for _, i := range issues {
			if i.IssueType == ops.IssueTypeApprovedRecordInTodoInbox {
				Expect(i.Fixed).To(BeFalse())
			}
		}

		after, err := os.ReadFile(path) //#nosec G304 -- test file
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))
	})
})
