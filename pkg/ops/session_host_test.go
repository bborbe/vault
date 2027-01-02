// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

// These specs read the page back from disk: the contract is what a reader on
// another machine finds in the file, not what the in-memory entity holds.
var _ = Describe("claude_session_host on disk", func() {
	const (
		sessionA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		sessionB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		host     = domain.SessionHost("burn")
	)

	var (
		ctx       context.Context
		vaultPath string
		cfg       *storage.Config
		clock     libtime.CurrentDateTime
	)

	BeforeEach(func() {
		ctx = context.Background()
		clock = libtime.NewCurrentDateTime()
		vaultPath = GinkgoT().TempDir()
		cfg = &storage.Config{
			TasksDir:  "25 Tasks",
			GoalsDir:  "24 Goals",
			TopicsDir: "23 Topics",
		}
		for _, dir := range []string{cfg.TasksDir, cfg.GoalsDir, cfg.TopicsDir} {
			Expect(os.MkdirAll(filepath.Join(vaultPath, dir), 0750)).To(Succeed())
		}
	})

	writePage := func(dir, frontmatter string) string {
		path := filepath.Join(vaultPath, dir, "Alpha.md")
		content := "---\nstatus: in_progress\n" + frontmatter + "---\nbody\n"
		Expect(os.WriteFile(path, []byte(content), 0600)).To(Succeed())
		return path
	}
	readPage := func(path string) string {
		raw, err := os.ReadFile(path) // #nosec G304 -- path is inside the spec's temp dir
		Expect(err).To(BeNil())
		return string(raw)
	}

	set := func(dir string, sessionHost domain.SessionHost, value string) error {
		const key = "claude_session_id"
		switch dir {
		case "24 Goals":
			return ops.NewGoalSetOperation(storage.NewGoalStorage(cfg), clock, sessionHost).
				Execute(ctx, vaultPath, "Alpha", key, value, "", "", "")
		case "23 Topics":
			return ops.NewTopicSetOperation(storage.NewTopicStorage(cfg), clock, sessionHost).
				Execute(ctx, vaultPath, "Alpha", key, value, "", "", "")
		default:
			return ops.NewFrontmatterSetOperation(
				storage.NewTaskStorage(cfg), clock, &mocks.EscalationPublisher{},
				"personal", cfg.TasksDir, &mocks.OpenPullRequestLister{}, sessionHost,
			).Execute(ctx, vaultPath, "Alpha", key, value, "", "", "", false)
		}
	}
	clearID := func(dir string) error {
		const key = "claude_session_id"
		switch dir {
		case "24 Goals":
			return ops.NewGoalClearOperation(storage.NewGoalStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", key)
		case "23 Topics":
			return ops.NewTopicClearOperation(storage.NewTopicStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", key)
		default:
			return ops.NewFrontmatterClearOperation(
				storage.NewTaskStorage(cfg), &mocks.EscalationPublisher{}, "personal", cfg.TasksDir,
			).Execute(ctx, vaultPath, "Alpha", key)
		}
	}

	DescribeTableSubtree("set and clear",
		func(dir string) {
			It("records the host with a first bind", func() {
				path := writePage(dir, "")
				Expect(set(dir, host, sessionA)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionA+"\n"),
					ContainSubstring("claude_session_host: burn\n"),
				))
			})

			It("replaces the host with the id", func() {
				path := writePage(dir,
					"claude_session_id: "+sessionA+"\nclaude_session_host: k8s/nukeprod\n")
				Expect(set(dir, host, sessionB)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_host: burn\n"),
					Not(ContainSubstring("k8s/nukeprod")),
				))
			})

			It("removes the old host when the writer does not know its own", func() {
				path := writePage(dir,
					"claude_session_id: "+sessionA+"\nclaude_session_host: k8s/nukeprod\n")
				Expect(set(dir, "", sessionB)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionB+"\n"),
					Not(ContainSubstring("claude_session_host")),
				))
			})

			It("keeps another machine's host when the same id is written again", func() {
				path := writePage(dir,
					"claude_session_id: "+sessionA+"\nclaude_session_host: k8s/nukeprod\n")
				Expect(set(dir, host, sessionA)).To(Succeed())
				Expect(readPage(path)).To(ContainSubstring("claude_session_host: k8s/nukeprod\n"))
			})

			It("records no host when a display name becomes a uuid", func() {
				path := writePage(dir,
					"claude_session_id: laptop session\nclaude_session_host: burn\n")
				Expect(set(dir, "k8s/nukeprod", sessionB)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionB+"\n"),
					Not(ContainSubstring("claude_session_host")),
				))
			})

			It("claims no host for an existing id that has none", func() {
				path := writePage(dir, "claude_session_id: "+sessionA+"\n")
				Expect(set(dir, host, sessionA)).To(Succeed())
				Expect(readPage(path)).NotTo(ContainSubstring("claude_session_host"))
			})

			It("removes the host when the id is set to empty", func() {
				path := writePage(dir,
					"claude_session_id: "+sessionA+"\nclaude_session_host: burn\n")
				Expect(set(dir, host, "")).To(Succeed())
				Expect(readPage(path)).NotTo(ContainSubstring("claude_session_host"))
			})

			It("removes both keys on clear", func() {
				path := writePage(dir,
					"claude_session_id: "+sessionA+"\nclaude_session_host: burn\n")
				Expect(clearID(dir)).To(Succeed())
				Expect(readPage(path)).NotTo(ContainSubstring("claude_session"))
			})
		},
		Entry("task", "25 Tasks"),
		Entry("goal", "24 Goals"),
		Entry("topic", "23 Topics"),
	)

	Describe("work-on", func() {
		var starter *mocks.ClaudeSessionStarter

		BeforeEach(func() {
			starter = &mocks.ClaudeSessionStarter{}
		})

		workOn := func(dir string) error {
			newID := func() string { return sessionB }
			var err error
			switch dir {
			case "24 Goals":
				_, err = ops.NewGoalWorkOnOperation(
					storage.NewGoalStorage(cfg), clock, newID, starter, nil, host,
				).Execute(ctx, vaultPath, "Alpha", "me", "personal", false, vaultPath, &config.Vault{})
			case "23 Topics":
				_, err = ops.NewTopicWorkOnOperation(
					storage.NewTopicStorage(cfg), clock, newID, starter, nil, host,
				).Execute(ctx, vaultPath, "Alpha", "me", "personal", false, vaultPath, &config.Vault{})
			default:
				_, err = ops.NewWorkOnOperation(
					storage.NewTaskStorage(cfg), &mocks.DailyNoteStorage{},
					storage.NewGoalStorage(cfg), clock, newID, starter, nil, nil, nil, host,
				).Execute(ctx, vaultPath, "Alpha", "me", "personal", false, vaultPath, &config.Vault{})
			}
			return err
		}

		DescribeTable("records the host of a session it starts",
			func(dir string) {
				path := writePage(dir, "phase: planning\n")
				Expect(workOn(dir)).To(Succeed())
				Expect(starter.StartSessionCallCount()).To(Equal(1))
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionB+"\n"),
					ContainSubstring("claude_session_host: burn\n"),
				))
			},
			Entry("task", "25 Tasks"),
			Entry("goal", "24 Goals"),
			Entry("topic", "23 Topics"),
		)

		DescribeTable("leaves another machine's session as recorded",
			func(dir string) {
				path := writePage(dir, "phase: planning\nclaude_session_id: "+sessionA+
					"\nclaude_session_host: k8s/nukeprod\n")
				Expect(workOn(dir)).To(Succeed())
				Expect(starter.StartSessionCallCount()).To(Equal(0))
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionA+"\n"),
					ContainSubstring("claude_session_host: k8s/nukeprod\n"),
				))
			},
			Entry("task", "25 Tasks"),
			Entry("goal", "24 Goals"),
			Entry("topic", "23 Topics"),
		)

		DescribeTable("keeps the host of a session that claims the page during the turn",
			func(dir string) {
				path := writePage(dir, "phase: planning\n")
				starter.StartSessionStub = func(
					context.Context, string, string, string, string, bool,
				) error {
					writePage(dir, "phase: planning\nclaude_session_id: "+sessionA+
						"\nclaude_session_host: k8s/nukeprod\n")
					return nil
				}
				Expect(workOn(dir)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionA+"\n"),
					ContainSubstring("claude_session_host: k8s/nukeprod\n"),
				))
			},
			Entry("goal", "24 Goals"),
			Entry("topic", "23 Topics"),
		)

		DescribeTable("records the host when the child wrote the session id without one",
			func(dir string) {
				path := writePage(dir, "phase: planning\n")
				starter.StartSessionStub = func(
					context.Context, string, string, string, string, bool,
				) error {
					writePage(dir, "phase: planning\nclaude_session_id: "+sessionB+"\n")
					return nil
				}
				Expect(workOn(dir)).To(Succeed())
				Expect(readPage(path)).To(And(
					ContainSubstring("claude_session_id: "+sessionB+"\n"),
					ContainSubstring("claude_session_host: burn\n"),
				))
			},
			Entry("goal", "24 Goals"),
			Entry("topic", "23 Topics"),
		)

		It("leaves no host behind when the task session fails to start", func() {
			path := writePage("25 Tasks", "phase: planning\n")
			starter.StartSessionReturns(errors.New(ctx, "spawn failed"))
			Expect(workOn("25 Tasks")).NotTo(Succeed())
			Expect(readPage(path)).NotTo(ContainSubstring("claude_session"))
		})
	})
})
