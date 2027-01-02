// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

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

var _ = Describe("WorkOnOperation stored answer surfacing with the real reader", func() {
	const vaultPath = "/vault"

	var (
		ctx                  context.Context
		err                  error
		result               ops.MutationResult
		workOnOp             ops.WorkOnOperation
		mockTaskStorage      *mocks.TaskStorage
		mockDailyNoteStorage *mocks.DailyNoteStorage
		mockStarter          *mocks.ClaudeSessionStarter
		mockResumer          *mocks.ClaudeResumer
		currentDateTime      libtime.CurrentDateTime
		testVault            config.Vault
	)

	startStore := func(attemptStatus string) *httptest.Server {
		mux := http.NewServeMux()
		mux.HandleFunc("/api/1.0/attention/history", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(
				w,
				`[{"item_id":"item-1","producer_id":%q,"state":"answered","answered_at":"2026-03-03T11:59:00Z","answer":{"kind":"question","value":"Use the blue option"}}]`,
				pinnedSessionID,
			)
		})
		mux.HandleFunc(
			"/api/1.0/attention/item-1/attempt",
			func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"item_id":"item-1","status":%q}`, attemptStatus)
			},
		)
		server := httptest.NewServer(mux)
		DeferCleanup(server.Close)
		return server
	}

	BeforeEach(func() {
		ctx = context.Background()
		mockTaskStorage = &mocks.TaskStorage{}
		mockDailyNoteStorage = &mocks.DailyNoteStorage{}
		mockStarter = &mocks.ClaudeSessionStarter{}
		mockResumer = &mocks.ClaudeResumer{}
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

	execute := func(reader attention.StoredAnswerReader) {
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
	}

	continuation := func() string {
		Expect(mockResumer.ResumeSessionCallCount()).To(Equal(1))
		_, _, _, prompt := mockResumer.ResumeSessionArgsForCall(0)
		return prompt
	}

	Context("with a never_attempted item", func() {
		BeforeEach(func() {
			server := startStore("never_attempted")
			execute(
				attention.NewHTTPStoredAnswerReader(server.URL, &http.Client{Timeout: time.Second}),
			)
		})

		It("still injects the stored answer", func() {
			prompt := continuation()
			Expect(prompt).To(ContainSubstring("An answer was stored for this task"))
			Expect(prompt).To(ContainSubstring("> Use the blue option"))
		})

		It("returns no error and records no warning", func() {
			Expect(err).To(BeNil())
			Expect(result.Warnings).To(BeEmpty())
		})
	})

	Context("with a retrying item", func() {
		BeforeEach(func() {
			server := startStore("retrying")
			execute(
				attention.NewHTTPStoredAnswerReader(server.URL, &http.Client{Timeout: time.Second}),
			)
		})

		It("still injects the stored answer", func() {
			prompt := continuation()
			Expect(prompt).To(ContainSubstring("An answer was stored for this task"))
			Expect(prompt).To(ContainSubstring("> Use the blue option"))
		})

		It("returns no error and records no warning", func() {
			Expect(err).To(BeNil())
			Expect(result.Warnings).To(BeEmpty())
		})
	})
})
