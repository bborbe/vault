// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

// An operator flag also sets running: true, in the same write as the flag, for
// tasks, goals and topics alike.
var _ = Describe("flag and running", func() {
	type page struct {
		set        func(key, value, actor string) error
		clear      func(key string) error
		seed       func(key string, value any)
		writeCount func() int
		written    func() map[string]any
	}

	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	newData := func() map[string]any {
		return map[string]any{"status": "in_progress"}
	}
	meta := domain.FileMetadata{Name: "Alpha"}
	values := func(get func(string) any) map[string]any {
		return map[string]any{"flag": get("flag"), "running": get("running")}
	}

	taskPage := func() page {
		store := &mocks.TaskStorage{}
		task := domain.NewTask(newData(), meta, domain.Content(""))
		store.FindTaskByNameReturns(task, nil)
		publisher := &mocks.EscalationPublisher{}
		setOp := ops.NewFrontmatterSetOperation(
			store,
			libtime.NewCurrentDateTime(),
			publisher,
			"personal",
			"25 Tasks",
			&mocks.OpenPullRequestLister{},
			"",
		)
		clearOp := ops.NewFrontmatterClearOperation(store, publisher, "personal", "25 Tasks")
		return page{
			set: func(key, value, actor string) error {
				return setOp.Execute(ctx, "/vault", "Alpha", key, value, "", "", actor, false)
			},
			clear:      func(key string) error { return clearOp.Execute(ctx, "/vault", "Alpha", key) },
			seed:       task.Set,
			writeCount: store.WriteTaskCallCount,
			written: func() map[string]any {
				_, _, w := store.WriteTaskArgsForCall(store.WriteTaskCallCount() - 1)
				expectWriteTaskVaultPath(store, store.WriteTaskCallCount()-1, "/vault")
				return values(w.Get)
			},
		}
	}

	goalPage := func() page {
		store := &mocks.GoalStorage{}
		goal := domain.NewGoal(newData(), meta, domain.Content(""))
		store.FindGoalByNameReturns(goal, nil)
		setOp := ops.NewGoalSetOperation(store, libtime.NewCurrentDateTime(), "")
		clearOp := ops.NewGoalClearOperation(store)
		return page{
			set: func(key, value, actor string) error {
				return setOp.Execute(ctx, "/vault", "Alpha", key, value, "", "", actor)
			},
			clear:      func(key string) error { return clearOp.Execute(ctx, "/vault", "Alpha", key) },
			seed:       goal.Set,
			writeCount: store.WriteGoalCallCount,
			written: func() map[string]any {
				_, w := store.WriteGoalArgsForCall(store.WriteGoalCallCount() - 1)
				return values(w.Get)
			},
		}
	}

	topicPage := func() page {
		store := &mocks.TopicStorage{}
		topic := domain.NewTopic(newData(), meta, domain.Content(""))
		store.FindTopicByNameReturns(topic, nil)
		setOp := ops.NewTopicSetOperation(store, libtime.NewCurrentDateTime(), "")
		clearOp := ops.NewTopicClearOperation(store)
		return page{
			set: func(key, value, actor string) error {
				return setOp.Execute(ctx, "/vault", "Alpha", key, value, "", "", actor)
			},
			clear:      func(key string) error { return clearOp.Execute(ctx, "/vault", "Alpha", key) },
			seed:       topic.Set,
			writeCount: store.WriteTopicCallCount,
			written: func() map[string]any {
				_, w := store.WriteTopicArgsForCall(store.WriteTopicCallCount() - 1)
				return values(w.Get)
			},
		}
	}

	for kind, newPage := range map[string]func() page{
		"task":  taskPage,
		"goal":  goalPage,
		"topic": topicPage,
	} {
		Context(kind, func() {
			var p page

			BeforeEach(func() {
				p = newPage()
			})

			DescribeTable("sets running in the flag's single write for an operator actor",
				func(value, actor string) {
					p.seed("running", false)

					Expect(p.set("flag", value, actor)).To(Succeed())

					Expect(p.writeCount()).To(Equal(1))
					Expect(p.written()).To(Equal(map[string]any{"flag": true, "running": true}))
				},
				Entry("operator", "true", "operator"),
				Entry("legacy", "true", "legacy"),
				Entry("yes spelling", " Yes ", "operator"),
			)

			DescribeTable("writes only the flag on a finished page",
				func(status string) {
					p.seed("status", status)

					Expect(p.set("flag", "true", "operator")).To(Succeed())

					Expect(p.writeCount()).To(Equal(1))
					Expect(p.written()).To(Equal(map[string]any{"flag": true, "running": nil}))
				},
				Entry("completed", "completed"),
				Entry("aborted", "aborted"),
				Entry("legacy done", "done"),
			)

			It("sets running on a held page", func() {
				p.seed("status", "hold")

				Expect(p.set("flag", "true", "operator")).To(Succeed())

				Expect(p.written()).To(Equal(map[string]any{"flag": true, "running": true}))
			})

			DescribeTable("leaves running untouched for any other actor",
				func(actor string) {
					Expect(p.set("flag", "true", actor)).To(Succeed())
					Expect(p.written()["running"]).To(BeNil())

					p.seed("running", false)
					Expect(p.set("flag", "true", actor)).To(Succeed())
					Expect(p.written()["running"]).To(BeFalse())
				},
				Entry("an agent", "agent-x"),
				Entry("the default", "unknown"),
				Entry("a differently cased operator", "Operator"),
			)

			DescribeTable(
				"leaves running untouched when the flag is removed",
				func(remove func(page) error) {
					p.seed("flag", true)
					p.seed("flag_set_by", "operator")
					p.seed("running", true)

					Expect(remove(p)).To(Succeed())

					Expect(p.writeCount()).To(Equal(1))
					Expect(p.written()["running"]).To(BeTrue())
				},
				Entry(
					"flag false",
					func(p page) error { return p.set("flag", "false", "operator") },
				),
				Entry("flag empty", func(p page) error { return p.set("flag", "", "operator") }),
				Entry("clear flag", func(p page) error { return p.clear("flag") }),
			)
		})
	}
})
