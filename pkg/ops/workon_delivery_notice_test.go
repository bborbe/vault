// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	stderrors "errors"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/attention"
	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("WorkOnOperation delivery notice", func() {
	const vaultPath = "/vault"

	now := time.Date(2026, 3, 3, 12, 0, 0, 0, time.UTC)

	var (
		ctx                  context.Context
		mockTaskStorage      *mocks.TaskStorage
		mockDailyNoteStorage *mocks.DailyNoteStorage
		mockStarter          *mocks.ClaudeSessionStarter
		mockResumer          *mocks.ClaudeResumer
		currentDateTime      libtime.CurrentDateTime
		testVault            config.Vault
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockStarter = &mocks.ClaudeSessionStarter{}
		mockResumer = &mocks.ClaudeResumer{}
		currentDateTime = libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtime.DateTime(now))
		testVault = config.Vault{
			Path:          vaultPath,
			Name:          "test-vault",
			WorkOnCommand: "/vault-cli:work-on-task",
		}

		task := domain.NewTask(
			map[string]any{"status": "in_progress"},
			domain.FileMetadata{Name: "my-task", FilePath: vaultPath + "/tasks/my-task.md"},
			domain.Content(""),
		)
		mockTaskStorage.FindTaskByNameReturns(task, nil)
		mockTaskStorage.WriteTaskReturns(nil)
		mockStarter.StartSessionReturns(nil)
		mockResumer.ResumeSessionReturns(nil)
	})

	executeWorkOn := func(reader attention.StoredAnswerReader) (ops.MutationResult, error) {
		workOnOp := ops.NewWorkOnOperation(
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
		return workOnOp.Execute(
			ctx,
			vaultPath,
			"my-task",
			"user@example.com",
			"test-vault",
			false,
			vaultPath,
			&testVault,
		)
	}

	itemAt := func(
		id string,
		status attention.DeliveryStatus,
		state attention.ItemState,
		offset time.Duration,
	) attention.AnsweredItem {
		return attention.AnsweredItem{
			ItemID:     id,
			Status:     status,
			State:      state,
			AnsweredAt: libtime.DateTime(now.Add(offset)).Ptr(),
		}
	}

	itemNoTime := func(
		id string,
		status attention.DeliveryStatus,
		state attention.ItemState,
	) attention.AnsweredItem {
		return attention.AnsweredItem{ItemID: id, Status: status, State: state, AnsweredAt: nil}
	}

	DescribeTable("delivery notice decision",
		func(items []attention.AnsweredItem, want, unwanted []string) {
			result, err := executeWorkOn(&fakeStoredAnswerReader{answered: items})
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			joined := strings.Join(result.Warnings, "\n")
			for _, substring := range want {
				Expect(joined).To(ContainSubstring(substring))
			}
			for _, substring := range unwanted {
				Expect(joined).NotTo(ContainSubstring(substring))
			}
		},
		Entry("failed is reported",
			[]attention.AnsweredItem{
				itemAt(
					"item-failed",
					attention.DeliveryStatusFailed,
					attention.ItemStateAnswered,
					-time.Minute,
				),
			},
			[]string{"was not delivered", "item-failed"},
			nil,
		),
		Entry("never_attempted past the bound is reported",
			[]attention.AnsweredItem{
				itemAt(
					"item-never-past",
					attention.DeliveryStatusNeverAttempted,
					attention.ItemStateAnswered,
					-10*time.Minute,
				),
			},
			[]string{"item-never-past"},
			nil,
		),
		Entry("never_attempted inside the bound is silent",
			[]attention.AnsweredItem{
				itemAt(
					"item-never-inside",
					attention.DeliveryStatusNeverAttempted,
					attention.ItemStateAnswered,
					-time.Minute,
				),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("never_attempted with no answered_at is silent",
			[]attention.AnsweredItem{
				itemNoTime(
					"item-never-notime",
					attention.DeliveryStatusNeverAttempted,
					attention.ItemStateAnswered,
				),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("pre_trail_unknown is silent",
			[]attention.AnsweredItem{
				itemAt(
					"item-pretrail",
					attention.DeliveryStatusPreTrailUnknown,
					attention.ItemStateAnswered,
					-100*24*time.Hour,
				),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("retrying is silent",
			[]attention.AnsweredItem{
				itemAt(
					"item-retrying",
					attention.DeliveryStatusRetrying,
					attention.ItemStateAnswered,
					-time.Minute,
				),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("delivered is silent",
			[]attention.AnsweredItem{
				itemAt(
					"item-delivered",
					attention.DeliveryStatusDelivered,
					attention.ItemStateAnswered,
					-time.Minute,
				),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("held open and unanswered is silent",
			[]attention.AnsweredItem{
				itemNoTime("item-held-open", attention.DeliveryStatusHeld, attention.ItemStateOpen),
			},
			nil,
			[]string{"was not delivered"},
		),
		Entry("held closed inside the bound is reported",
			[]attention.AnsweredItem{
				itemAt(
					"item-held-closed",
					attention.DeliveryStatusHeld,
					attention.ItemStateClosed,
					-time.Minute,
				),
			},
			[]string{"item-held-closed"},
			nil,
		),
		Entry("held open past the bound is reported",
			[]attention.AnsweredItem{
				itemAt(
					"item-held-past",
					attention.DeliveryStatusHeld,
					attention.ItemStateOpen,
					-10*time.Minute,
				),
			},
			[]string{"item-held-past"},
			nil,
		),
		Entry("a recent retrying item does not mask an older failed one",
			[]attention.AnsweredItem{
				itemAt(
					"item-retrying",
					attention.DeliveryStatusRetrying,
					attention.ItemStateAnswered,
					-time.Minute,
				),
				itemAt(
					"item-failed",
					attention.DeliveryStatusFailed,
					attention.ItemStateAnswered,
					-30*time.Minute,
				),
			},
			[]string{"item-failed"},
			[]string{"item-retrying"},
		),
	)

	It("with a reader error", func() {
		result, err := executeWorkOn(&fakeStoredAnswerReader{
			answeredErr: stderrors.New("store down"),
		})
		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		joined := strings.Join(result.Warnings, "\n")
		Expect(joined).To(ContainSubstring("failed to read stored answer"))
		Expect(joined).To(ContainSubstring("store down"))
		Expect(joined).NotTo(ContainSubstring("was not delivered"))
	})

	It("with a nil reader", func() {
		result, err := executeWorkOn(nil)
		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(result.Warnings).To(BeEmpty())
	})

	It("keys the read by the session id", func() {
		fake := &fakeStoredAnswerReader{
			answered: []attention.AnsweredItem{
				itemAt(
					"item-1",
					attention.DeliveryStatusFailed,
					attention.ItemStateAnswered,
					-time.Minute,
				),
			},
		}
		_, err := executeWorkOn(fake)
		Expect(err).To(BeNil())
		Expect(fake.answeredSessionID).To(Equal(pinnedSessionID))
	})
})
