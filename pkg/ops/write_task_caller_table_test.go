// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

func writeArchivedCallerPage(
	vaultPath, name, status, phase, body string,
) string {
	archivePath := filepath.Join(
		vaultPath, "Tasks", "archive", "2026", "12", "15", name+".md",
	)
	Expect(os.MkdirAll(filepath.Dir(archivePath), 0o750)).To(Succeed())
	content := "---\nstatus: " + status + "\nphase: " + phase +
		"\ntask_identifier: 11111111-1111-4111-8111-111111111111\n---\n" + body
	Expect(os.WriteFile(archivePath, []byte(content), 0o600)).To(Succeed())
	return archivePath
}

var _ = Describe("WriteTask archived status rule across callers", func() {
	var (
		ctx       context.Context
		vaultPath string
		store     storage.Storage

		prevClaudeSessionID, prevClaudeCode string
		hadClaudeSessionID, hadClaudeCode   bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		prevClaudeSessionID, hadClaudeSessionID = os.LookupEnv("CLAUDE_CODE_SESSION_ID")
		prevClaudeCode, hadClaudeCode = os.LookupEnv("CLAUDECODE")
		Expect(os.Unsetenv("CLAUDE_CODE_SESSION_ID")).To(Succeed())
		Expect(os.Unsetenv("CLAUDECODE")).To(Succeed())
		vaultPath = GinkgoT().TempDir()
		store = storage.NewStorage(&storage.Config{
			TasksDir:  "Tasks",
			GoalsDir:  "Goals",
			DailyDir:  "Daily Notes",
			TopicsDir: "23 Topics",
		})
	})

	AfterEach(func() {
		restoreEnv("CLAUDE_CODE_SESSION_ID", prevClaudeSessionID, hadClaudeSessionID)
		restoreEnv("CLAUDECODE", prevClaudeCode, hadClaudeCode)
	})

	expectLocation := func(name string, archived bool) {
		livePath := filepath.Join(vaultPath, "Tasks", name+".md")
		archivePath := filepath.Join(
			vaultPath, "Tasks", "archive", "2026", "12", "15", name+".md",
		)
		_, liveErr := os.Stat(livePath)
		_, archiveErr := os.Stat(archivePath)
		if archived {
			Expect(os.IsNotExist(liveErr)).To(BeTrue(), "expected page to stay archived")
			Expect(archiveErr).To(BeNil(), "expected archive copy")
			return
		}
		Expect(liveErr).To(BeNil(), "expected page at live path")
		Expect(os.IsNotExist(archiveErr)).To(BeTrue(), "expected archive copy gone")
	}

	DescribeTable("caller action against an archived page",
		func(name, status, phase, body string, wantArchived bool, run func() error) {
			writeArchivedCallerPage(vaultPath, name, status, phase, body)
			_ = run()
			expectLocation(name, wantArchived)
		},
		Entry("update keeps completed when all boxes are checked",
			"Archived", "completed", "done", "# Tasks\n- [x] one\n", true,
			func() error {
				op := ops.NewUpdateOperation(
					store, store, &mocks.OpenPullRequestLister{},
				)
				_, err := op.Execute(ctx, vaultPath, "Archived", "vault-a")
				return err
			},
		),
		Entry("update moves back when progress makes the status in_progress",
			"Archived", "completed", "done", "# Tasks\n- [x] one\n- [ ] two\n", false,
			func() error {
				op := ops.NewUpdateOperation(
					store, store, &mocks.OpenPullRequestLister{},
				)
				_, err := op.Execute(ctx, vaultPath, "Archived", "vault-a")
				return err
			},
		),
		Entry("complete moves an in-progress archived page to completed in place",
			"Archived", "in_progress", "execution", "# Tasks\n- [x] one\n", true,
			func() error {
				op := ops.NewCompleteOperation(
					store, store, libtime.NewCurrentDateTime(),
					&mocks.InteractionCounter{}, &mocks.GoalCompleteOperation{},
					&mocks.OpenPullRequestLister{},
				)
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "vault-a", true, "", "",
				)
				return err
			},
		),
		Entry("defer keeps completed when the status stays completed",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				op := ops.NewDeferOperation(store, store, libtime.NewCurrentDateTime())
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "2099-12-30", "vault-a",
				)
				return err
			},
		),
		Entry("defer moves back when it promotes next to in_progress",
			"Archived", "next", "planning", "body\n", false,
			func() error {
				op := ops.NewDeferOperation(store, store, libtime.NewCurrentDateTime())
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "2099-12-30", "vault-a",
				)
				return err
			},
		),
		Entry("work-on moves back when it sets in_progress",
			"Archived", "next", "planning", "body\n", false,
			func() error {
				starter := &mocks.ClaudeSessionStarter{}
				starter.StartSessionReturns(errors.New("no session"))
				op := ops.NewWorkOnOperation(
					store, store, store, libtime.NewCurrentDateTime(),
					func() string { return "123e4567-e89b-12d3-a456-426614174000" },
					starter, &mocks.ClaudeResumer{}, nil, nil,
				)
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "bborbe", "vault-a", false,
					GinkgoT().TempDir(), &config.Vault{Name: "vault-a"},
				)
				return err
			},
		),
		Entry("approve moves back when it keeps the status non-terminal",
			"Archived", "next", "todo", "body\n", false,
			func() error {
				op := ops.NewTaskApproveOperation(store, libtime.NewCurrentDateTime())
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "vault-a", "operator", "bborbe", "bborbe",
				)
				return err
			},
		),
		Entry("frontmatter set keeps completed when only a field changes",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				op := ops.NewFrontmatterSetOperation(
					store, libtime.NewCurrentDateTime(), &mocks.EscalationPublisher{},
					"vault-a", "Tasks", &mocks.OpenPullRequestLister{},
				)
				return op.Execute(
					ctx, vaultPath, "Archived", "priority", "1", "", "", "", false,
				)
			},
		),
		Entry("frontmatter set moves back when the status becomes non-terminal",
			"Archived", "completed", "done", "body\n", false,
			func() error {
				op := ops.NewFrontmatterSetOperation(
					store, libtime.NewCurrentDateTime(), &mocks.EscalationPublisher{},
					"vault-a", "Tasks", &mocks.OpenPullRequestLister{},
				)
				return op.Execute(
					ctx, vaultPath, "Archived", "status", "in_progress", "", "", "", false,
				)
			},
		),
		Entry("frontmatter clear keeps completed when a field is cleared",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				op := ops.NewFrontmatterClearOperation(
					store, &mocks.EscalationPublisher{}, "vault-a", "Tasks",
				)
				return op.Execute(ctx, vaultPath, "Archived", "priority")
			},
		),
		Entry("frontmatter clear moves back when clearing status leaves it missing",
			"Archived", "completed", "done", "body\n", false,
			func() error {
				op := ops.NewFrontmatterClearOperation(
					store, &mocks.EscalationPublisher{}, "vault-a", "Tasks",
				)
				return op.Execute(ctx, vaultPath, "Archived", "status")
			},
		),
		Entry("metrics append keeps completed when the status stays completed",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				op := ops.NewAppendMetricsSessionOperation(
					store, libtime.NewCurrentDateTime(),
				)
				return op.Execute(
					ctx, vaultPath, "Archived", "123e4567-e89b-12d3-a456-426614174000",
				)
			},
		),
		Entry("metrics remove keeps completed when the status stays completed",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				appendOp := ops.NewAppendMetricsSessionOperation(
					store, libtime.NewCurrentDateTime(),
				)
				if err := appendOp.Execute(
					ctx, vaultPath, "Archived", "123e4567-e89b-12d3-a456-426614174000",
				); err != nil {
					return err
				}
				op := ops.NewRemoveMetricsSessionOperation(store)
				return op.Execute(
					ctx, vaultPath, "Archived", "123e4567-e89b-12d3-a456-426614174000",
				)
			},
		),
		Entry("answer keeps completed when the status stays completed",
			"Archived", "completed", "done", "# Open Questions\n\n- Which one?\n", true,
			func() error {
				op := ops.NewTaskAnswerOperation(store)
				_, err := op.Execute(
					ctx, vaultPath, "Archived", "vault-a",
					[]domain.OpenAnswer{{Index: 1, Answer: "A"}},
				)
				return err
			},
		),
		Entry("request-review keeps completed when the status stays completed",
			"Archived", "completed", "execution", "body\n", true,
			func() error {
				op := ops.NewTaskRequestReviewOperation(store)
				_, err := op.Execute(ctx, vaultPath, "Archived", "vault-a")
				return err
			},
		),
		Entry("request-review moves back when the status is non-terminal",
			"Archived", "in_progress", "execution", "body\n", false,
			func() error {
				op := ops.NewTaskRequestReviewOperation(store)
				_, err := op.Execute(ctx, vaultPath, "Archived", "vault-a")
				return err
			},
		),
		Entry("backfill keeps completed in place and adds the identifier",
			"Archived", "completed", "done", "body\n", true,
			func() error {
				op := ops.NewEnsureAllTaskIdentifiersOperation(store)
				_, err := op.Execute(ctx, vaultPath)
				return err
			},
		),
	)
})
