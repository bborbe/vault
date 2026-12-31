// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"time"

	liberrors "github.com/bborbe/errors"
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

func restoreEnv(key, value string, existed bool) {
	if existed {
		Expect(os.Setenv(key, value)).To(Succeed())
		return
	}
	Expect(os.Unsetenv(key)).To(Succeed())
}

var _ = Describe("TaskApproveOperation", func() {
	var (
		ctx         context.Context
		mockStorage *mocks.Storage
		pinned      libtime.CurrentDateTime
		approveOp   ops.TaskApproveOperation

		prevClaudeSessionID, prevClaudeCode string
		hadClaudeSessionID, hadClaudeCode   bool
	)

	// seedTask replaces the task the storage returns, so a spec can control the
	// phase and the pre-existing frontmatter the approve guards inspect.
	seedTask := func(fields map[string]any) {
		mockStorage.FindTaskByNameReturns(
			domain.NewTask(fields, domain.FileMetadata{Name: "Alpha"}, domain.Content("")),
			nil,
		)
	}

	// seedTaskWithBody seeds the task with a markdown body after a minimal
	// frontmatter block, so specs can exercise the # Check section.
	seedTaskWithBody := func(fields map[string]any, body string) {
		content := domain.Content("---\nstatus: next\n---\n" + body)
		mockStorage.FindTaskByNameReturns(
			domain.NewTask(fields, domain.FileMetadata{Name: "Alpha"}, content),
			nil,
		)
	}

	BeforeEach(func() {
		ctx = context.Background()
		mockStorage = &mocks.Storage{}
		mockStorage.WriteTaskReturns(nil)

		prevClaudeSessionID, hadClaudeSessionID = os.LookupEnv("CLAUDE_CODE_SESSION_ID")
		prevClaudeCode, hadClaudeCode = os.LookupEnv("CLAUDECODE")
		Expect(os.Unsetenv("CLAUDE_CODE_SESSION_ID")).To(Succeed())
		Expect(os.Unsetenv("CLAUDECODE")).To(Succeed())

		pinned = libtime.NewCurrentDateTime()
		pinned.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		approveOp = ops.NewTaskApproveOperation(mockStorage, pinned)

		seedTask(map[string]any{"status": "next", "phase": "todo", "assignee": "someone"})
	})

	AfterEach(func() {
		restoreEnv("CLAUDE_CODE_SESSION_ID", prevClaudeSessionID, hadClaudeSessionID)
		restoreEnv("CLAUDECODE", prevClaudeCode, hadClaudeCode)
	})

	It("writes all three approval keys in exactly one write", func() {
		result, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(result.Name).To(Equal("Alpha"))
		Expect(result.Vault).To(Equal("vault-a"))

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Status()).To(Equal(domain.TaskStatusNext))
		Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
		Expect(written.GetString("approved_by")).To(Equal("operator"))
		Expect(written.Get("approved_at")).NotTo(BeNil())
	})

	It("preserves an in_progress status across the approval", func() {
		seedTask(map[string]any{"status": "in_progress", "phase": "todo", "assignee": "someone"})

		result, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Status()).To(Equal(domain.TaskStatusInProgress))
		Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
	})

	It("records the injected instant as a bare time.Time", func() {
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		raw, ok := written.Get("approved_at").(time.Time)
		Expect(ok).To(BeTrue())
		Expect(raw.Equal(pinned.Now().Time())).To(BeTrue())
	})

	It("serializes approved_at unquoted and round-trips it as a time.Time", func() {
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		out, marshalErr := yaml.Marshal(written.RawMap())
		Expect(marshalErr).NotTo(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("approved_at: 2026-03-03T12:00:00Z"))
		Expect(string(out)).NotTo(ContainSubstring(`approved_at: "2026-03-03T12:00:00Z"`))

		var roundTripped map[string]any
		Expect(yaml.Unmarshal(out, &roundTripped)).To(Succeed())
		rt, ok := roundTripped["approved_at"].(time.Time)
		Expect(ok).To(BeTrue())
		Expect(rt.Equal(pinned.Now().Time())).To(BeTrue())
	})

	It("writes the approver named on the call", func() {
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "Manager Layer", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.GetString("approved_by")).To(Equal("Manager Layer"))
	})

	It("preserves every other frontmatter key", func() {
		seedTask(map[string]any{
			"status":          "next",
			"phase":           "todo",
			"assignee":        "someone",
			"priority":        1,
			"page_type":       "task",
			"task_identifier": "22222222-2222-2222-2222-222222222222",
			"custom_key":      "keep",
		})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Assignee()).To(Equal("someone"))
		Expect(written.Priority()).To(Equal(domain.Priority(1)))
		Expect(written.PageType()).To(Equal("task"))
		Expect(written.TaskIdentifier()).To(Equal("22222222-2222-2222-2222-222222222222"))
		Expect(written.Get("custom_key")).To(Equal("keep"))
	})

	// The ownership rule: approval is the one moment an owner is fixed. The
	// precedence is flag, then the task's own assignee, then the configured
	// current user — and a task that resolves to no owner is refused unwritten.

	It("AC1: fills an empty assignee from the configured current user", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo"})

		result, execErr := approveOp.Execute(
			ctx,
			"/vault",
			"Alpha",
			"vault-a",
			"operator",
			"",
			"bborbe",
		)
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Assignee()).To(Equal("bborbe"))
	})

	It("AC2: keeps an existing assignee over the configured current user", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "assignee": "someone-else"})

		result, execErr := approveOp.Execute(
			ctx,
			"/vault",
			"Alpha",
			"vault-a",
			"operator",
			"",
			"bborbe",
		)
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Assignee()).To(Equal("someone-else"))
	})

	It("AC3: the flag overrides an empty assignee", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo"})

		result, execErr := approveOp.Execute(
			ctx,
			"/vault",
			"Alpha",
			"vault-a",
			"operator",
			"X",
			"bborbe",
		)
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Assignee()).To(Equal("X"))
	})

	It("AC3: the flag overrides an existing assignee", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "assignee": "someone-else"})

		result, execErr := approveOp.Execute(
			ctx,
			"/vault",
			"Alpha",
			"vault-a",
			"operator",
			"X",
			"bborbe",
		)
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Assignee()).To(Equal("X"))
	})

	It("AC4: refuses to approve an unowned task with zero writes", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo"})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("assignee"))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		Expect(mockStorage.FindTaskByNameCallCount()).To(Equal(1))
	})

	It("refuses an empty approver before reading the task", func() {
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("approved_by"))
		Expect(mockStorage.FindTaskByNameCallCount()).To(Equal(0))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	It("refuses a zero clock with zero writes", func() {
		zero := libtime.NewCurrentDateTime()
		zero.SetNow(libtime.DateTime(time.Time{}))
		zeroOp := ops.NewTaskApproveOperation(mockStorage, zero)

		_, execErr := zeroOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("approved_at"))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	DescribeTable(
		"refuses a task that is not waiting in the inbox",
		func(fields map[string]any, expectedPhase string) {
			seedTask(fields)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring(expectedPhase))
			Expect(execErr.Error()).To(ContainSubstring("todo"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		},
		Entry("planning", map[string]any{"status": "next", "phase": "planning"}, "planning"),
		Entry("execution", map[string]any{"status": "next", "phase": "execution"}, "execution"),
		Entry("ai_review", map[string]any{"status": "next", "phase": "ai_review"}, "ai_review"),
		Entry(
			"human_review",
			map[string]any{"status": "next", "phase": "human_review"},
			"human_review",
		),
		Entry("done", map[string]any{"status": "next", "phase": "done"}, "done"),
	)

	// A row with no phase key has never been approved, and the board shows it in
	// its Todo column. Refusing it as "(none)" left it stuck there: approve is the
	// only command that advances a task's phase.
	It("approves an open task that carries no phase key", func() {
		seedTask(map[string]any{"status": "in_progress", "assignee": "someone"})

		result, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
		Expect(written.Status()).To(Equal(domain.TaskStatusInProgress))
		Expect(written.GetString("approved_by")).To(Equal("operator"))
	})

	// The other half: a finished row is not an inbox row, so an absent phase must
	// not become a way to pair a terminal status with a planning phase.
	DescribeTable("refuses a finished task that carries no phase key",
		func(status domain.TaskStatus) {
			seedTask(map[string]any{"status": string(status), "assignee": "someone"})

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("(none)"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		},
		Entry("completed", domain.TaskStatusCompleted),
		Entry("aborted", domain.TaskStatusAborted),
	)

	DescribeTable("advances a todo task that already carries an approval record",
		func(fields map[string]any) {
			seedTask(fields)
			// Snapshot the seeded record BEFORE Execute. domain.NewTask stores the
			// caller's map by reference, so reading fields[...] after the call would
			// compare the written map against itself and the assertion could never
			// fail — a tautology, not a preservation check.
			seededBy := fields["approved_by"]
			seededAt := fields["approved_at"]

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"someone",
				"current",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal("Alpha"))
			Expect(result.Vault).To(Equal("vault-a"))

			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, written := mockStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockStorage, 0, "/vault")
			Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
			// Byte-identical preservation: the written value is the seeded value,
			// including nil for a key that was never there.
			// Gomega's Equal refuses a nil-to-nil comparison, so the absent-key
			// case is asserted explicitly with BeNil.
			expectSameValue := func(actual, expected any) {
				if expected == nil {
					Expect(actual).To(BeNil())
					return
				}
				Expect(actual).To(Equal(expected))
			}
			expectSameValue(written.Get("approved_by"), seededBy)
			expectSameValue(written.Get("approved_at"), seededAt)
			// The repair is not an approval: no owner is resolved or written even
			// though --assignee and current_user are both non-empty here.
			Expect(written.Get("assignee")).To(BeNil())
		},
		Entry("both keys", map[string]any{
			"status": "next", "phase": "todo",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		}),
		Entry("only approved_by", map[string]any{
			"status": "next", "phase": "todo", "approved_by": "someone",
		}),
		Entry("only approved_at", map[string]any{
			"status": "next", "phase": "todo", "approved_at": "2026-01-01T00:00:00Z",
		}),
		Entry("an empty approved_by value counts as present", map[string]any{
			"status": "next", "phase": "todo", "approved_by": "",
		}),
		// The absent-phase row is newly reachable on this branch: without an
		// entry here, a regression that sent it down the first-approval path
		// would overwrite the record and no test would notice.
		Entry("no phase key", map[string]any{
			"status": "next", "approved_by": "someone",
		}),
	)

	It("records reapproved_at as a bare time.Time on the re-approval branch", func() {
		seedTask(map[string]any{
			"status": "next", "phase": "todo",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
		raw, ok := written.Get("reapproved_at").(time.Time)
		Expect(ok).To(BeTrue())
		Expect(raw.Equal(pinned.Now().Time())).To(BeTrue())
		// The approval record itself is preserved byte-for-byte.
		Expect(written.Get("approved_by")).To(Equal("someone"))
		Expect(written.Get("approved_at")).To(Equal("2026-01-01T00:00:00Z"))
	})

	It("serializes reapproved_at unquoted and round-trips it as a time.Time", func() {
		seedTask(map[string]any{
			"status": "next", "phase": "todo",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		out, marshalErr := yaml.Marshal(written.RawMap())
		Expect(marshalErr).NotTo(HaveOccurred())
		Expect(string(out)).To(ContainSubstring("reapproved_at: 2026-03-03T12:00:00Z"))
		Expect(string(out)).NotTo(ContainSubstring(`reapproved_at: "2026-03-03T12:00:00Z"`))

		var roundTripped map[string]any
		Expect(yaml.Unmarshal(out, &roundTripped)).To(Succeed())
		rt, ok := roundTripped["reapproved_at"].(time.Time)
		Expect(ok).To(BeTrue())
		Expect(rt.Equal(pinned.Now().Time())).To(BeTrue())
	})

	It("writes no reapproved_at on a first approval", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "assignee": "someone"})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Get("reapproved_at")).To(BeNil())
		Expect(written.Get("approved_at")).NotTo(BeNil())
	})

	DescribeTable("writes reapproved_at for any presence-only approval record",
		func(fields map[string]any) {
			seedTask(fields)
			// Snapshot before Execute: domain.NewTask stores the caller's map by
			// reference, so reading fields[...] afterwards would compare the
			// written map against itself.
			seededBy := fields["approved_by"]
			seededAt := fields["approved_at"]

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(BeNil())

			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
			_, _, written := mockStorage.WriteTaskArgsForCall(0)
			expectWriteTaskVaultPath(mockStorage, 0, "/vault")
			raw, ok := written.Get("reapproved_at").(time.Time)
			Expect(ok).To(BeTrue())
			Expect(raw.Equal(pinned.Now().Time())).To(BeTrue())
			expectSameValue := func(actual, expected any) {
				if expected == nil {
					Expect(actual).To(BeNil())
					return
				}
				Expect(actual).To(Equal(expected))
			}
			expectSameValue(written.Get("approved_by"), seededBy)
			expectSameValue(written.Get("approved_at"), seededAt)
		},
		Entry("only approved_by", map[string]any{
			"status": "next", "phase": "todo", "approved_by": "someone",
		}),
		Entry("only approved_at", map[string]any{
			"status": "next", "phase": "todo", "approved_at": "2026-01-01T00:00:00Z",
		}),
		Entry("an empty approved_by value counts as present", map[string]any{
			"status": "next", "phase": "todo", "approved_by": "",
		}),
		Entry("a present-but-null approved_by", map[string]any{
			"status": "next", "phase": "todo", "approved_by": nil,
		}),
		Entry("an unparseable approved_at", map[string]any{
			"status": "next", "phase": "todo", "approved_at": "not-a-date",
		}),
	)

	It("refreshes reapproved_at on a second re-approval", func() {
		seedTask(map[string]any{
			"status": "next", "phase": "todo",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())
		_, _, firstWritten := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		firstRaw, ok := firstWritten.Get("reapproved_at").(time.Time)
		Expect(ok).To(BeTrue())
		Expect(firstRaw.Equal(pinned.Now().Time())).To(BeTrue())

		// A fresh map literal, not the first one: domain.NewTask stores the map by
		// reference, so a reused map would already read phase: planning and the
		// second call would be refused by the inbox guard.
		seedTask(map[string]any{
			"status": "next", "phase": "todo",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		})
		pinned.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:05Z"))

		_, execErr = approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(2))
		_, _, secondWritten := mockStorage.WriteTaskArgsForCall(1)
		expectWriteTaskVaultPath(mockStorage, 1, "/vault")
		secondRaw, ok := secondWritten.Get("reapproved_at").(time.Time)
		Expect(ok).To(BeTrue())
		Expect(secondRaw.Equal(pinned.Now().Time())).To(BeTrue())
		Expect(secondRaw.Equal(firstRaw)).To(BeFalse())
	})

	It("refuses a zero clock on the re-approval branch with zero writes", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "approved_by": "someone"})
		zero := libtime.NewCurrentDateTime()
		zero.SetNow(libtime.DateTime(time.Time{}))
		zeroOp := ops.NewTaskApproveOperation(mockStorage, zero)

		_, execErr := zeroOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("approved_at"))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	It("still refuses an approved row that is past the inbox", func() {
		seedTask(map[string]any{
			"status": "in_progress", "phase": "execution",
			"approved_by": "someone", "approved_at": "2026-01-01T00:00:00Z",
		})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring(`not "todo"`))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	It("refuses an empty approver even on an already-approved row", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "approved_by": "someone"})

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("approved_by"))
		Expect(mockStorage.FindTaskByNameCallCount()).To(Equal(0))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	It("wraps a write failure on the repair path", func() {
		seedTask(map[string]any{"status": "next", "phase": "todo", "approved_by": "someone"})
		mockStorage.WriteTaskReturns(liberrors.New(ctx, "boom"))

		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("write task"))
	})

	DescribeTable("refuses a terminal row that is still at phase todo, with zero writes",
		func(status string) {
			seedTask(map[string]any{"status": status, "phase": "todo", "approved_by": "someone"})

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			// The refusal names the terminal status and says the row is not
			// re-opened by an approval, so the operator knows this is a deliberate
			// decision rather than a missing verb.
			Expect(execErr.Error()).To(ContainSubstring(status))
			Expect(execErr.Error()).To(ContainSubstring("not re-opened by an approval"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		},
		Entry("completed", "completed"),
		Entry("aborted", "aborted"),
	)

	It("treats a present-but-null approval key as a record", func() {
		// YAML `approved_by:` with nothing after the colon parses to nil, so
		// task.Get returns nil exactly as for an absent key. The lint rule's
		// line-anchored matcher counts that shape as a record, so approve must
		// too or the two verbs disagree and the deadlock survives for it.
		seedTask(map[string]any{"status": "in_progress", "phase": "todo", "approved_by": nil})

		result, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(BeNil())
		Expect(result.Success).To(BeTrue())

		Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		_, _, written := mockStorage.WriteTaskArgsForCall(0)
		expectWriteTaskVaultPath(mockStorage, 0, "/vault")
		Expect(written.Phase()).To(Equal(domain.TaskPhasePlanning.Ptr()))
		// No approval is fabricated onto the null key.
		Expect(written.Get("approved_by")).To(BeNil())
		Expect(written.Get("approved_at")).To(BeNil())
	})

	It("wraps a find failure", func() {
		mockStorage.FindTaskByNameReturns(nil, liberrors.New(ctx, "boom"))
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("find task"))
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	It("wraps a write failure", func() {
		mockStorage.WriteTaskReturns(liberrors.New(ctx, "boom"))
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(execErr.Error()).To(ContainSubstring("write task"))
	})

	It("preserves the not-found class", func() {
		mockStorage.FindTaskByNameReturns(nil, storage.ErrNotFound)
		_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
		Expect(execErr).To(HaveOccurred())
		Expect(stderrors.Is(execErr, storage.ErrNotFound)).To(BeTrue())
		Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
	})

	Describe("unbounded approval", func() {
		// The approved-row count gate was removed: approval is unbounded, and
		// what opens a task is governed by flag provenance in the supervisor's
		// --flagged selector, not by a count. These tests pin the removal so a
		// future change cannot reintroduce a count gate unnoticed.

		approvedRow := func(name string) *domain.Task {
			return domain.NewTask(
				map[string]any{
					"status":      "in_progress",
					"phase":       "planning",
					"approved_at": "2026-01-01T00:00:00Z",
				},
				domain.FileMetadata{Name: name},
				domain.Content(""),
			)
		}

		approvedRows := func(n int) []*domain.Task {
			rows := make([]*domain.Task, 0, n)
			for i := 0; i < n; i++ {
				rows = append(rows, approvedRow(fmt.Sprintf("Approved Row %d", i)))
			}
			return rows
		}

		It(
			"approves an unflagged row while the approved-row count is above the old limit of 110",
			func() {
				// The vault holds far more approved rows than the old cap of 110. The
				// approval must succeed, and the operation must not consult the count
				// at all: the list scan went with the cap.
				seedTask(map[string]any{"status": "next", "phase": "todo", "assignee": "someone"})
				mockStorage.ListTasksStrictReturns(approvedRows(200), nil)

				result, execErr := approveOp.Execute(
					ctx,
					"/vault",
					"Alpha",
					"vault-a",
					"operator",
					"",
					"",
				)
				Expect(execErr).To(BeNil())
				Expect(result.Success).To(BeTrue())
				Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
				_, _, written := mockStorage.WriteTaskArgsForCall(0)
				expectWriteTaskVaultPath(mockStorage, 0, "/vault")
				Expect(written.Get("approved_at")).NotTo(BeNil())
				// The count is never read: the list scan went with the cap.
				Expect(mockStorage.ListTasksStrictCallCount()).To(Equal(0))
			},
		)

		It("approves a row carrying an agent-set flag just as any other row", func() {
			// The flag no longer gates approval at all. It still governs what
			// auto-open selects, in the supervisor's --flagged provenance gate —
			// which is unchanged and tested there.
			seedTask(map[string]any{
				"status": "next", "phase": "todo", "assignee": "someone",
				"flag": true, "flag_set_by": "agent-x",
			})
			mockStorage.ListTasksStrictReturns(approvedRows(200), nil)

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.ListTasksStrictCallCount()).To(Equal(0))
		})
	})

	Describe("Claude session approval check", func() {
		baseFields := func() map[string]any {
			return map[string]any{"status": "next", "phase": "todo", "assignee": "someone"}
		}

		const validPremiseCommand = "- 2026-03-01 — premise: the parser rejects blank input — command: `go test ./pkg/ops` — output: PASS"
		const validPremiseSource = "- 2026-03-01 — premise: the parser rejects blank input — source: `pkg/ops/task_approve.go:42`"
		const validDuplicateNone = "- 2026-03-01 — duplicate search: blank input — hits: none"

		checkBody := func(premise, duplicate string) string {
			return "# Check\n\n" + premise + "\n" + duplicate + "\n"
		}

		taskNamed := func(name string, fields map[string]any) *domain.Task {
			return domain.NewTask(fields, domain.FileMetadata{Name: name}, domain.Content(""))
		}

		DescribeTable("refuses a task with no # Check section",
			func(envKey string) {
				Expect(os.Setenv(envKey, "1")).To(Succeed())
				seedTaskWithBody(baseFields(), "# Tasks\n- [ ] one\n")

				result, execErr := approveOp.Execute(
					ctx,
					"/vault",
					"Alpha",
					"vault-a",
					"operator",
					"",
					"",
				)
				Expect(execErr).To(HaveOccurred())
				Expect(execErr.Error()).To(ContainSubstring("no premise record"))
				Expect(result.Success).To(BeFalse())
				Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
			},
			Entry("CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_SESSION_ID"),
			Entry("CLAUDECODE", "CLAUDECODE"),
		)

		It("refuses a premise record without evidence", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					"- 2026-03-01 — premise: the parser rejects blank input",
					validDuplicateNone,
				),
			)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("carries no evidence"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("refuses a task with a premise record but no duplicate-search record", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(validPremiseCommand, ""),
			)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("no duplicate-search record"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("approves a task with command+output premise and hits: none", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(validPremiseCommand, validDuplicateNone),
			)

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("approves a task with source path:line premise and hits: none", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(validPremiseSource, validDuplicateNone),
			)

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("refuses when the hits name an open task", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: [[Beta]]",
				),
			)
			mockStorage.ListTasksReturns([]*domain.Task{
				taskNamed("Beta", map[string]any{"status": "in_progress"}),
			}, nil)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("[[Beta]]"))
			Expect(execErr.Error()).To(ContainSubstring("open task"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("refuses when the hits name a task completed within the last 30 days", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: [[Beta]]",
				),
			)
			mockStorage.ListTasksReturns([]*domain.Task{
				taskNamed("Beta", map[string]any{
					"status":         "completed",
					"completed_date": "2026-02-20T12:00:00Z",
				}),
			}, nil)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("[[Beta]]"))
			Expect(execErr.Error()).To(ContainSubstring("finished"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("approves when the hits name a task completed more than 30 days ago", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: [[Beta]]",
				),
			)
			mockStorage.ListTasksReturns([]*domain.Task{
				taskNamed("Beta", map[string]any{
					"status":         "completed",
					"completed_date": "2026-01-01T00:00:00Z",
				}),
			}, nil)

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("refuses when the hits value is malformed", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: Beta",
				),
			)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("hits are neither none"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("refuses when the hits name a task aborted within the last 30 days", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: [[Beta]]",
				),
			)
			mockStorage.ListTasksReturns([]*domain.Task{
				taskNamed("Beta", map[string]any{
					"status":         "aborted",
					"completed_date": "2026-02-20T12:00:00Z",
				}),
			}, nil)

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(execErr.Error()).To(ContainSubstring("[[Beta]]"))
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("skips a hit naming the task being approved itself", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(
				baseFields(),
				checkBody(
					validPremiseCommand,
					"- 2026-03-01 — duplicate search: blank input — hits: [[Alpha]]",
				),
			)
			mockStorage.ListTasksReturns([]*domain.Task{
				taskNamed("Alpha", map[string]any{"status": "in_progress"}),
			}, nil)

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		})

		It("refuses the approval for --by operator too", func() {
			Expect(os.Setenv("CLAUDE_CODE_SESSION_ID", "1")).To(Succeed())
			seedTaskWithBody(baseFields(), "# Tasks\n- [ ] one\n")

			_, execErr := approveOp.Execute(ctx, "/vault", "Alpha", "vault-a", "operator", "", "")
			Expect(execErr).To(HaveOccurred())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(0))
		})

		It("approves a task with no # Check section outside a Claude session", func() {
			seedTaskWithBody(baseFields(), "# Tasks\n- [ ] one\n")

			result, execErr := approveOp.Execute(
				ctx,
				"/vault",
				"Alpha",
				"vault-a",
				"operator",
				"",
				"",
			)
			Expect(execErr).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockStorage.WriteTaskCallCount()).To(Equal(1))
		})
	})
})
