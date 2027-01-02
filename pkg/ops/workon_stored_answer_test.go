// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	stderrors "errors"

	libtime "github.com/bborbe/time"
	libtimetest "github.com/bborbe/time/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/attention"
	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("WorkOnOperation stored answer surfacing", func() {
	const (
		vaultPath            = "/vault"
		expectedContinuation = `/vault-cli:work-on-task "/vault/tasks/my-task.md"`
	)

	var (
		ctx                  context.Context
		err                  error
		result               ops.MutationResult
		workOnOp             ops.WorkOnOperation
		mockTaskStorage      *mocks.TaskStorage
		mockDailyNoteStorage *mocks.DailyNoteStorage
		mockStarter          *mocks.ClaudeSessionStarter
		mockResumer          *mocks.ClaudeResumer
		reader               attention.StoredAnswerReader
		currentDateTime      libtime.CurrentDateTime
		testVault            config.Vault
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockStarter = &mocks.ClaudeSessionStarter{}
		mockResumer = &mocks.ClaudeResumer{}
		reader = noopStoredAnswerReader{}
		currentDateTime = libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		testVault = config.Vault{
			Path:          vaultPath,
			Name:          "test-vault",
			WorkOnCommand: "/vault-cli:work-on-task",
		}

		task := domain.NewTask(
			map[string]any{"status": "todo"},
			domain.FileMetadata{Name: "my-task", FilePath: vaultPath + "/tasks/my-task.md"},
			domain.Content(""),
		)
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
		mockStarter.StartSessionReturns(nil)
		mockResumer.ResumeSessionReturns(nil)
	})

	JustBeforeEach(func() {
		workOnOp = ops.NewWorkOnOperation(
			mockTaskStorage,
			mockDailyNoteStorage,
			nil,
			currentDateTime,
			func() string { return pinnedSessionID },
			mockStarter,
			mockResumer,
			nil,
			reader,
			"",
		)
		result, err = workOnOp.Execute(
			ctx,
			vaultPath,
			"my-task",
			"user@example.com",
			"test-vault",
			true,
			vaultPath,
			&testVault,
		)
	})

	continuation := func() string {
		Expect(mockResumer.ResumeSessionCallCount()).To(Equal(1))
		_, _, _, prompt := mockResumer.ResumeSessionArgsForCall(0)
		return prompt
	}

	Context("when the reader finds an unconsumed answer", func() {
		var fake *fakeStoredAnswerReader

		BeforeEach(func() {
			fake = &fakeStoredAnswerReader{
				answer: &attention.StoredAnswer{ItemID: "item-1", Answer: "Use the blue option"},
			}
			reader = fake
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("keys the lookup by the resumed session id", func() {
			Expect(fake.sessionID).To(Equal(pinnedSessionID))
		})

		It("still re-invokes the work-on command", func() {
			Expect(continuation()).To(HavePrefix(expectedContinuation))
		})

		It("injects the answer as a quoted block", func() {
			prompt := continuation()
			Expect(prompt).To(ContainSubstring("An answer was stored for this task"))
			Expect(prompt).To(ContainSubstring("> Use the blue option"))
		})

		It("records no warning", func() {
			Expect(result.Warnings).To(BeEmpty())
		})

		Context("with a multi-line answer", func() {
			BeforeEach(func() {
				fake.answer = &attention.StoredAnswer{ItemID: "item-2", Answer: "first\nsecond"}
			})

			It("quotes every line", func() {
				Expect(continuation()).To(ContainSubstring("> first\n> second"))
			})
		})
	})

	Context("when the reader finds nothing", func() {
		BeforeEach(func() {
			reader = &fakeStoredAnswerReader{}
		})

		It("leaves the continuation unchanged", func() {
			Expect(continuation()).To(Equal(expectedContinuation))
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("when the reader is nil", func() {
		BeforeEach(func() {
			reader = nil
		})

		It("leaves the continuation unchanged", func() {
			Expect(continuation()).To(Equal(expectedContinuation))
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
		})
	})

	Context("when the reader returns an error", func() {
		BeforeEach(func() {
			reader = &fakeStoredAnswerReader{err: stderrors.New("store down")}
		})

		It("still resumes the session", func() {
			Expect(mockResumer.ResumeSessionCallCount()).To(Equal(1))
		})

		It("leaves the continuation unchanged", func() {
			Expect(continuation()).To(Equal(expectedContinuation))
		})

		It("does not fail the resume", func() {
			Expect(err).To(BeNil())
		})

		It("records a warning", func() {
			Expect(
				result.Warnings,
			).To(ContainElement(ContainSubstring("failed to read stored answer")))
			Expect(result.Warnings).To(ContainElement(ContainSubstring("store down")))
		})
	})
})
