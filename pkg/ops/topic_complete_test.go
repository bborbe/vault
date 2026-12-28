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

// completeTopicContent is a closure-complete topic body: every Success Criteria
// and Completion Gate box is ticked.
func completeTopicContent(status string) domain.Content {
	return domain.Content(
		"---\nstatus: " + status + "\n---\n# Success Criteria\n- [x] done\n" +
			"# Completion Gate\n- [x] gated\n",
	)
}

var _ = Describe("TopicCompleteOperation", func() {
	var (
		ctx              context.Context
		err              error
		result           ops.MutationResult
		op               ops.TopicCompleteOperation
		mockTopicStorage *mocks.TopicStorage
		vaultPath        string
		topicName        string
		vaultName        string
		topic            *domain.Topic
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockTopicStorage = &mocks.TopicStorage{}
		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		op = ops.NewTopicCompleteOperation(mockTopicStorage, currentDateTime)
		vaultPath = "/path/to/vault"
		topicName = "my-topic"
		vaultName = "test-vault"

		topic = domain.NewTopic(
			map[string]any{"status": "in_progress"},
			domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
			completeTopicContent("in_progress"),
		)
		mockTopicStorage.FindTopicByNameReturns(topic, nil)
		mockTopicStorage.WriteTopicReturns(nil)
	})

	JustBeforeEach(func() {
		result, err = op.Execute(ctx, vaultPath, topicName, vaultName)
	})

	Context("success", func() {
		It("returns no error", func() {
			Expect(err).To(BeNil())
		})

		It("returns success result naming the topic and vault", func() {
			Expect(result.Success).To(BeTrue())
			Expect(result.Name).To(Equal(topicName))
			Expect(result.Vault).To(Equal(vaultName))
		})

		It("writes the completed status", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal(domain.TopicStatusCompleted))
		})

		It("passes the vault path and topic name to storage", func() {
			Expect(mockTopicStorage.FindTopicByNameCallCount()).To(Equal(1))
			actualCtx, actualVaultPath, actualTopicName := mockTopicStorage.FindTopicByNameArgsForCall(
				0,
			)
			Expect(actualCtx).To(Equal(ctx))
			Expect(actualVaultPath).To(Equal(vaultPath))
			Expect(actualTopicName).To(Equal(topicName))
		})

		It("stamps the completed date in the same write as the status", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("completed")).To(Equal("2026-03-03"))
			Expect(written.GetField("completed_date")).To(Equal(""))
		})
	})

	Context("when the topic carries no status key", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				completeTopicContent(""),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("transitions normally", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal(domain.TopicStatusCompleted))
		})
	})

	Context("when the topic carries a non-canonical prior status", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "whatever"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				completeTopicContent("whatever"),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("still completes the topic", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal(domain.TopicStatusCompleted))
		})
	})

	Context("topic already completed", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": domain.TopicStatusCompleted},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				completeTopicContent(domain.TopicStatusCompleted),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
		})

		It("does not write the topic", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("topic already aborted", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "aborted"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				completeTopicContent("aborted"),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("returns no error", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
		})

		It("does not write the topic", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("open Completion Gate box blocks completion", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(
					"---\nstatus: in_progress\n---\n# Success Criteria\n- [x] done\n"+
						"# Completion Gate\n- [ ] an open gate\n",
				),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("returns an error naming the gate", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("an open gate"))
		})

		It("does not write the topic", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("in_progress member goal does not block completion", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(
					"---\nstatus: in_progress\n---\n# Success Criteria\n- [x] done\n"+
						"# Completion Gate\n- [x] gated\n# Goals\n- [[my-member]]\n",
				),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("completes the topic on its own ticked boxes", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
			_, written := mockTopicStorage.WriteTopicArgsForCall(0)
			Expect(written.GetField("status")).To(Equal(domain.TopicStatusCompleted))
		})
	})

	Context("member goal missing from the vault is not an error", func() {
		BeforeEach(func() {
			topic = domain.NewTopic(
				map[string]any{"status": "in_progress"},
				domain.FileMetadata{Name: topicName, FilePath: "/vault/Topics/my-topic.md"},
				domain.Content(
					"---\nstatus: in_progress\n---\n# Success Criteria\n- [x] done\n"+
						"# Completion Gate\n- [x] gated\n# Goals\n- [[missing-member]]\n",
				),
			)
			mockTopicStorage.FindTopicByNameReturns(topic, nil)
		})

		It("completes the topic", func() {
			Expect(err).To(BeNil())
			Expect(result.Success).To(BeTrue())
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(1))
		})
	})

	Context("topic not found", func() {
		BeforeEach(func() {
			mockTopicStorage.FindTopicByNameReturns(nil, ErrTest)
		})

		It("returns an error wrapped with find topic", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("find topic"))
		})

		It("returns a failed result", func() {
			Expect(result.Success).To(BeFalse())
		})

		It("does not write the topic", func() {
			Expect(mockTopicStorage.WriteTopicCallCount()).To(Equal(0))
		})
	})

	Context("write topic fails", func() {
		BeforeEach(func() {
			mockTopicStorage.WriteTopicReturns(ErrTest)
		})

		It("returns an error wrapped with write topic", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("write topic"))
		})

		It("returns a failed result", func() {
			Expect(result.Success).To(BeFalse())
		})
	})
})

var _ = Describe("Closure gate: topic closes on its own criteria", func() {
	var (
		ctx       context.Context
		vaultPath string
		op        ops.TopicCompleteOperation
	)

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		vaultPath, err = os.MkdirTemp("", "vault-topic-closure-*")
		Expect(err).To(BeNil())
		DeferCleanup(func() { _ = os.RemoveAll(vaultPath) })

		Expect(os.MkdirAll(filepath.Join(vaultPath, "Topics"), 0750)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Goals"), 0750)).To(Succeed())

		currentDateTime := libtime.NewCurrentDateTime()
		currentDateTime.SetNow(libtimetest.ParseDateTime("2026-03-03T12:00:00Z"))
		op = ops.NewTopicCompleteOperation(storage.NewTopicStorage(&storage.Config{
			TopicsDir: "Topics",
			GoalsDir:  "Goals",
		}), currentDateTime)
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

	It("closes the topic while its member goal stays byte-identical", func() {
		topicPath := writeFile(
			filepath.Join("Topics", "my-topic.md"),
			"---\nstatus: in_progress\n---\n# Topic\n## Goals\n- [[Member Goal]]\n"+
				"# Success Criteria\n- [x] done\n# Completion Gate\n- [x] gated\n",
		)
		memberPath := writeFile(
			filepath.Join("Goals", "Member Goal.md"),
			"---\nstatus: in_progress\n---\n# Member Goal\n",
		)
		memberBefore := readFile(memberPath)

		result, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(string(readFile(topicPath))).To(ContainSubstring("status: completed"))
		Expect(readFile(memberPath)).To(Equal(memberBefore))
	})

	It("writes the completed date to disk as a bare quoted date", func() {
		topicPath := writeFile(
			filepath.Join("Topics", "my-topic.md"),
			"---\nstatus: in_progress\n---\n# Success Criteria\n- [x] done\n"+
				"# Completion Gate\n- [x] gated\n",
		)

		_, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

		Expect(err).To(BeNil())
		Expect(string(readFile(topicPath))).To(ContainSubstring("completed: \"2026-03-03\"\n"))
	})

	It("keeps the date of an already completed topic", func() {
		topicPath := writeFile(
			filepath.Join("Topics", "my-topic.md"),
			"---\nstatus: completed\ncompleted: \"2026-01-02\"\n---\n# Success Criteria\n"+
				"- [x] done\n# Completion Gate\n- [x] gated\n",
		)
		before := readFile(topicPath)

		result, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(readFile(topicPath)).To(Equal(before))
	})

	It(
		"refuses an open Completion Gate box and leaves the topic and member goal untouched",
		func() {
			topicPath := writeFile(
				filepath.Join("Topics", "my-topic.md"),
				"---\nstatus: in_progress\n---\n# Topic\n## Goals\n- [[Member Goal]]\n"+
					"# Success Criteria\n- [x] done\n# Completion Gate\n- [ ] an open gate\n",
			)
			memberPath := writeFile(
				filepath.Join("Goals", "Member Goal.md"),
				"---\nstatus: in_progress\n---\n# Member Goal\n",
			)
			memberBefore := readFile(memberPath)

			result, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("an open gate"))
			Expect(result.Success).To(BeFalse())
			Expect(string(readFile(topicPath))).To(ContainSubstring("status: in_progress"))
			Expect(readFile(memberPath)).To(Equal(memberBefore))
		},
	)

	It("refuses a non-checkbox list item in Completion Gate", func() {
		topicPath := writeFile(
			filepath.Join("Topics", "my-topic.md"),
			"---\nstatus: in_progress\n---\n# Topic\n## Goals\n- [[Member Goal]]\n"+
				"# Success Criteria\n- [x] done\n# Completion Gate\n- [x] gated\n"+
				"- a plain list item\n",
		)
		memberPath := writeFile(
			filepath.Join("Goals", "Member Goal.md"),
			"---\nstatus: in_progress\n---\n# Member Goal\n",
		)
		memberBefore := readFile(memberPath)

		result, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("a plain list item"))
		Expect(result.Success).To(BeFalse())
		Expect(string(readFile(topicPath))).To(ContainSubstring("status: in_progress"))
		Expect(readFile(memberPath)).To(Equal(memberBefore))
	})

	It("treats a missing member goal file as not an error", func() {
		topicPath := writeFile(
			filepath.Join("Topics", "my-topic.md"),
			"---\nstatus: in_progress\n---\n# Topic\n## Goals\n- [[Missing Goal]]\n"+
				"# Success Criteria\n- [x] done\n# Completion Gate\n- [x] gated\n",
		)

		result, err := op.Execute(ctx, vaultPath, "my-topic", "test-vault")

		Expect(err).To(BeNil())
		Expect(result.Success).To(BeTrue())
		Expect(string(readFile(topicPath))).To(ContainSubstring("status: completed"))
	})
})
