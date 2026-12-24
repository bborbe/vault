// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain_test

import (
	"context"
	"time"

	errors "github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/bborbe/validation"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/bborbe/vault/pkg/domain"
)

var _ = Describe("GoalFrontmatter", func() {
	var (
		ctx context.Context
		fm  domain.GoalFrontmatter
	)

	BeforeEach(func() {
		ctx = context.Background()
		fm = domain.NewGoalFrontmatter(nil)
	})

	Describe("Status", func() {
		It("returns empty for missing key", func() {
			Expect(fm.Status()).To(Equal(domain.GoalStatus("")))
		})

		It("returns canonical status for known value", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"status": "active"})
			Expect(fm.Status()).To(Equal(domain.GoalStatusActive))
		})
	})

	Describe("SetStatus", func() {
		It("stores valid status", func() {
			Expect(fm.SetStatus(ctx, domain.GoalStatusActive)).To(Succeed())
			Expect(fm.Status()).To(Equal(domain.GoalStatusActive))
		})

		It("returns error for invalid status", func() {
			Expect(fm.SetStatus(ctx, domain.GoalStatus("garbage"))).NotTo(BeNil())
		})
	})

	Describe("SetStatus close-out guard", func() {
		It(
			"rejects aborted without aborted_reason and gate_successor and leaves the frontmatter unchanged",
			func() {
				err := fm.SetStatus(ctx, domain.GoalStatusAborted)
				Expect(err).NotTo(BeNil())
				Expect(errors.Is(err, validation.Error)).To(BeTrue())
				Expect(
					err.Error(),
				).To(ContainSubstring("missing close-out field(s) aborted_reason, gate_successor"))
				Expect(fm.Status()).To(Equal(domain.GoalStatus("")))
			},
		)

		It("accepts completed without close-out fields", func() {
			Expect(fm.SetStatus(ctx, domain.GoalStatusCompleted)).To(Succeed())
			Expect(fm.Status()).To(Equal(domain.GoalStatusCompleted))
			Expect(fm.GetString("aborted_reason")).To(Equal(""))
			Expect(fm.GetString("gate_successor")).To(Equal(""))
		})

		It("accepts aborted when aborted_reason and gate_successor are both present", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"aborted_reason": "no longer needed", "gate_successor": "none"},
			)
			Expect(fm.SetStatus(ctx, domain.GoalStatusAborted)).To(Succeed())
			Expect(fm.Status()).To(Equal(domain.GoalStatusAborted))
		})

		It("accepts completed when aborted_reason and gate_successor are both present", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"aborted_reason": "all criteria met", "gate_successor": "none"},
			)
			Expect(fm.SetStatus(ctx, domain.GoalStatusCompleted)).To(Succeed())
			Expect(fm.Status()).To(Equal(domain.GoalStatusCompleted))
		})

		It("rejects aborted when only aborted_reason is present", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"aborted_reason": "no longer needed"})
			err := fm.SetStatus(ctx, domain.GoalStatusAborted)
			Expect(err).NotTo(BeNil())
			Expect(errors.Is(err, validation.Error)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("missing close-out field(s) gate_successor"))
			Expect(
				err.Error(),
			).NotTo(ContainSubstring("missing close-out field(s) aborted_reason, gate_successor"))
		})

		It("rejects aborted when only gate_successor is present", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"gate_successor": "none"})
			err := fm.SetStatus(ctx, domain.GoalStatusAborted)
			Expect(err).NotTo(BeNil())
			Expect(errors.Is(err, validation.Error)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("missing close-out field(s) aborted_reason"))
		})

		It("treats whitespace-only close-out fields as missing", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"aborted_reason": "   ", "gate_successor": "none"},
			)
			err := fm.SetStatus(ctx, domain.GoalStatusAborted)
			Expect(err).NotTo(BeNil())
			Expect(errors.Is(err, validation.Error)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("aborted_reason"))
		})

		It("does not require close-out fields for non-close-out statuses", func() {
			for _, status := range []domain.GoalStatus{
				domain.GoalStatusNext,
				domain.GoalStatusInProgress,
				domain.GoalStatusBacklog,
				domain.GoalStatusHold,
			} {
				fm = domain.NewGoalFrontmatter(nil)
				Expect(fm.SetStatus(ctx, status)).To(Succeed())
				Expect(fm.Status()).To(Equal(status))
			}
		})
	})

	Describe("Running", func() {
		DescribeTable("coerces the stored value",
			func(stored any, expected bool) {
				fm = domain.NewGoalFrontmatter(map[string]any{"running": stored})
				Expect(fm.Running()).To(Equal(expected))
			},
			Entry("bool true", true, true),
			Entry("bool false", false, false),
			Entry("string yes", "yes", true),
			Entry("string no", "no", false),
			Entry("unparseable string", "banana", false),
			Entry("nil value", nil, false),
		)

		It("stores a real YAML bool and clears it", func() {
			Expect(fm.SetRunning(ctx, true)).To(Succeed())
			Expect(fm.Get("running")).To(Equal(true))
			fm.ClearRunning()
			Expect(fm.Get("running")).To(BeNil())
		})

		It("renders through GetField and is empty when absent", func() {
			Expect(fm.GetField("running")).To(Equal(""))
			Expect(fm.SetRunning(ctx, true)).To(Succeed())
			Expect(fm.GetField("running")).To(Equal("true"))
		})
	})

	Describe("SetField running", func() {
		It("sets from 'yes' and clears on empty", func() {
			Expect(fm.SetField(ctx, "running", "yes")).To(Succeed())
			Expect(fm.Running()).To(BeTrue())
			Expect(fm.SetField(ctx, "running", "")).To(Succeed())
			Expect(fm.Get("running")).To(BeNil())
		})

		It("rejects an invalid value", func() {
			err := fm.SetField(ctx, "running", "banana")
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, validation.Error)).To(BeTrue())
		})
	})

	Describe("SetStatus clears running", func() {
		It("clears running on completed", func() {
			Expect(fm.SetRunning(ctx, true)).To(Succeed())
			Expect(fm.SetStatus(ctx, domain.GoalStatusCompleted)).To(Succeed())
			Expect(fm.Running()).To(BeFalse())
		})

		It("clears running on aborted", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"aborted_reason": "no longer needed", "gate_successor": "none"},
			)
			Expect(fm.SetRunning(ctx, true)).To(Succeed())
			Expect(fm.SetStatus(ctx, domain.GoalStatusAborted)).To(Succeed())
			Expect(fm.Running()).To(BeFalse())
		})

		It("leaves running untouched on a non-terminal status", func() {
			Expect(fm.SetRunning(ctx, true)).To(Succeed())
			Expect(fm.SetStatus(ctx, domain.GoalStatusInProgress)).To(Succeed())
			Expect(fm.Running()).To(BeTrue())
		})
	})

	Describe("SetField / GetField - unknown field round-trip", func() {
		It("stores and retrieves unknown fields without error", func() {
			Expect(fm.SetField(ctx, "custom_note", "hello")).To(Succeed())
			Expect(fm.GetField("custom_note")).To(Equal("hello"))
		})

		It("does not error on set of unknown field", func() {
			Expect(fm.SetField(ctx, "unknown_key", "value")).To(Succeed())
		})

		It("returns empty string for unset unknown field", func() {
			Expect(fm.GetField("unknown_key")).To(Equal(""))
		})
	})

	Describe("SetField status", func() {
		It("sets status to active via SetField", func() {
			Expect(fm.SetField(ctx, "status", "active")).To(Succeed())
			Expect(fm.Status()).To(Equal(domain.GoalStatusActive))
		})

		It("returns error for invalid status via SetField", func() {
			Expect(fm.SetField(ctx, "status", "invalid")).NotTo(BeNil())
		})
	})

	Describe("Tags", func() {
		It("returns nil for missing tags", func() {
			Expect(fm.Tags()).To(BeNil())
		})

		It("returns tags as string slice", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"tags": []any{"urgent", "q1"}})
			Expect(fm.Tags()).To(Equal([]string{"urgent", "q1"}))
		})

		It("SetField joins tags with comma from SetField and splits on GetField", func() {
			Expect(fm.SetField(ctx, "tags", "urgent,q1")).To(Succeed())
			Expect(fm.GetField("tags")).To(Equal("urgent,q1"))
			Expect(fm.Tags()).To(Equal([]string{"urgent", "q1"}))
		})
	})

	Describe("BlockedBy", func() {
		DescribeTable("reads a list and rejects scalars",
			func(stored any, expected []string) {
				fm = domain.NewGoalFrontmatter(map[string]any{"blocked_by": stored})
				Expect(fm.BlockedBy()).To(Equal(expected))
			},
			Entry("plain names", []any{"A", "B"}, []string{"A", "B"}),
			Entry("wikilink names", []any{"[[A]]", "[[B]]"}, []string{"[[A]]", "[[B]]"}),
			Entry("empty list", []any{}, []string{}),
			Entry("nil value", nil, nil),
			Entry("scalar string is malformed", "A", nil),
		)

		It("returns an empty list for a missing key", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"status": "active"})
			Expect(fm.BlockedBy()).To(BeEmpty())
		})
	})

	Describe("StartDate", func() {
		It("returns nil for missing start_date", func() {
			Expect(fm.StartDate()).To(BeNil())
		})

		It("parses a YAML date literal", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"start_date": time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)},
			)
			result := fm.StartDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2025-01-15"))
		})

		It("parses a string value (hand-authored date)", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"start_date": "2025-01-15"})
			result := fm.StartDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2025-01-15"))
		})

		It("parses an RFC3339 string value", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"start_date": "2025-01-15T14:30:00+01:00"},
			)
			result := fm.StartDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Format(time.RFC3339)).To(Equal("2025-01-15T14:30:00+01:00"))
		})
	})

	Describe("SetStartDate", func() {
		It("returns nil after SetStartDate(nil)", func() {
			d := libtime.DateOrDateTime(time.Date(2026, 3, 17, 0, 0, 0, 0, time.UTC))
			fm.SetStartDate(&d)
			fm.SetStartDate(nil)
			Expect(fm.StartDate()).To(BeNil())
		})

		It("round-trips a date-only value as YYYY-MM-DD", func() {
			d := libtime.DateOrDateTime(time.Date(2026, 3, 17, 0, 0, 0, 0, time.UTC))
			fm.SetStartDate(&d)
			result := fm.StartDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2026-03-17"))
			Expect(fm.GetField("start_date")).To(Equal("2026-03-17"))
		})
	})

	Describe("SetField / GetField - start_date", func() {
		It("round-trips a date-only value via SetField/GetField", func() {
			Expect(fm.SetField(ctx, "start_date", "2025-01-15")).To(Succeed())
			Expect(fm.GetField("start_date")).To(Equal("2025-01-15"))
		})

		It("returns error for invalid date format", func() {
			Expect(fm.SetField(ctx, "start_date", "not-a-date")).NotTo(Succeed())
		})

		It("clears start_date on empty value", func() {
			Expect(fm.SetField(ctx, "start_date", "2025-01-15")).To(Succeed())
			Expect(fm.SetField(ctx, "start_date", "")).To(Succeed())
			Expect(fm.GetField("start_date")).To(Equal(""))
		})
	})

	Describe("TargetDate", func() {
		It("returns nil for missing target_date", func() {
			Expect(fm.TargetDate()).To(BeNil())
		})

		It("parses a YAML date literal", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"target_date": time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)},
			)
			result := fm.TargetDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2025-12-31"))
		})

		It("parses a string value (hand-authored date)", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"target_date": "2025-12-31"})
			result := fm.TargetDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2025-12-31"))
		})

		It("parses an RFC3339 string value", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"target_date": "2025-12-31T23:59:59+05:30"},
			)
			result := fm.TargetDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Format(time.RFC3339)).To(Equal("2025-12-31T23:59:59+05:30"))
		})
	})

	Describe("SetTargetDate", func() {
		It("returns nil after SetTargetDate(nil)", func() {
			d := libtime.DateOrDateTime(time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC))
			fm.SetTargetDate(&d)
			fm.SetTargetDate(nil)
			Expect(fm.TargetDate()).To(BeNil())
		})

		It("round-trips a date-only value as YYYY-MM-DD", func() {
			d := libtime.DateOrDateTime(time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC))
			fm.SetTargetDate(&d)
			result := fm.TargetDate()
			Expect(result).NotTo(BeNil())
			Expect(result.Time().UTC().Format("2006-01-02")).To(Equal("2025-12-31"))
			Expect(fm.GetField("target_date")).To(Equal("2025-12-31"))
		})
	})

	Describe("SetField / GetField - target_date", func() {
		It("round-trips a date-only value via SetField/GetField", func() {
			Expect(fm.SetField(ctx, "target_date", "2025-12-31")).To(Succeed())
			Expect(fm.GetField("target_date")).To(Equal("2025-12-31"))
		})

		It("returns error for invalid date format", func() {
			Expect(fm.SetField(ctx, "target_date", "not-a-date")).NotTo(Succeed())
		})

		It("clears target_date on empty value", func() {
			Expect(fm.SetField(ctx, "target_date", "2025-12-31")).To(Succeed())
			Expect(fm.SetField(ctx, "target_date", "")).To(Succeed())
			Expect(fm.GetField("target_date")).To(Equal(""))
		})
	})

	Describe("Priority validation", func() {
		It("rejects negative priority via SetPriority", func() {
			Expect(fm.SetPriority(ctx, domain.Priority(-1))).NotTo(BeNil())
		})

		It("accepts zero priority", func() {
			Expect(fm.SetPriority(ctx, domain.Priority(0))).To(Succeed())
		})

		It("accepts positive priority", func() {
			Expect(fm.SetPriority(ctx, domain.Priority(3))).To(Succeed())
			Expect(fm.Priority()).To(Equal(domain.Priority(3)))
		})
	})

	Describe("ClearField", func() {
		It("clears an existing field", func() {
			Expect(fm.SetField(ctx, "status", "active")).To(Succeed())
			fm.ClearField("status")
			Expect(fm.GetField("status")).To(Equal(""))
		})

		It("does not error on clearing unknown field", func() {
			Expect(func() { fm.ClearField("nonexistent") }).NotTo(Panic())
			Expect(fm.GetField("nonexistent")).To(Equal(""))
		})
	})

	Describe("ClaudeSessionID", func() {
		It("returns empty for missing key", func() {
			Expect(fm.ClaudeSessionID()).To(Equal(""))
		})

		It("returns value when set", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"claude_session_id": "sess-abc"})
			Expect(fm.ClaudeSessionID()).To(Equal("sess-abc"))
		})
	})

	Describe("SetClaudeSessionID", func() {
		It("stores the value", func() {
			fm.SetClaudeSessionID("sess-xyz")
			Expect(fm.ClaudeSessionID()).To(Equal("sess-xyz"))
		})
	})

	Describe("ClearClaudeSessionID", func() {
		It("removes the key", func() {
			fm.SetClaudeSessionID("sess-abc")
			fm.ClearClaudeSessionID()
			Expect(fm.Get("claude_session_id")).To(BeNil())
		})
	})

	Describe("SetField / GetField - claude_session_id", func() {
		It("round-trips via SetField and GetField", func() {
			Expect(fm.SetField(ctx, "claude_session_id", "sess-abc")).To(Succeed())
			Expect(fm.GetField("claude_session_id")).To(Equal("sess-abc"))
			Expect(fm.ClaudeSessionID()).To(Equal("sess-abc"))
		})

		It("preserves unknown field alongside session id", func() {
			Expect(fm.SetField(ctx, "custom_note", "hello")).To(Succeed())
			Expect(fm.SetField(ctx, "claude_session_id", "sess-abc")).To(Succeed())
			Expect(fm.GetField("custom_note")).To(Equal("hello"))
			Expect(fm.GetField("claude_session_id")).To(Equal("sess-abc"))
		})
	})

	Describe("Phase", func() {
		It("returns nil for missing key", func() {
			Expect(domain.NewGoalFrontmatter(nil).Phase()).To(BeNil())
		})

		It("returns pointer for canonical value", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"phase": "execution"})
			Expect(fm.Phase()).NotTo(BeNil())
			Expect(*fm.Phase()).To(Equal(domain.GoalPhaseExecution))
		})

		It("returns pointer for legacy hand-typed value without validation", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"phase": "in_progress"})
			Expect(fm.Phase()).NotTo(BeNil())
			Expect(*fm.Phase()).To(Equal(domain.GoalPhase("in_progress")))
		})
	})

	Describe("SetPhase", func() {
		It("stores the phase string via pointer", func() {
			fm := domain.NewGoalFrontmatter(nil)
			fm.SetPhase(domain.GoalPhaseDone.Ptr())
			Expect(fm.GetField("phase")).To(Equal("done"))
		})

		It("nil pointer deletes the key", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"phase": "todo"})
			fm.SetPhase(nil)
			Expect(fm.GetField("phase")).To(Equal(""))
			Expect(fm.Keys()).NotTo(ContainElement("phase"))
		})
	})

	Describe("SetField phase", func() {
		DescribeTable("accepts canonical values",
			func(value string) {
				fm := domain.NewGoalFrontmatter(nil)
				Expect(fm.SetField(ctx, "phase", value)).To(Succeed())
				Expect(fm.GetField("phase")).To(Equal(value))
			},
			Entry("todo", "todo"),
			Entry("planning", "planning"),
			Entry("execution", "execution"),
			Entry("ai_review", "ai_review"),
			Entry("human_review", "human_review"),
			Entry("done", "done"),
		)

		It("rejects invalid value with named error", func() {
			fm := domain.NewGoalFrontmatter(nil)
			err := fm.SetField(ctx, "phase", "bogus")
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("unknown goal phase"))
			Expect(err.Error()).To(ContainSubstring("bogus"))
			Expect(fm.GetField("phase")).To(Equal(""))
		})

		It("rejects legacy alias on explicit re-set", func() {
			fm := domain.NewGoalFrontmatter(nil)
			err := fm.SetField(ctx, "phase", "in_progress")
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("unknown goal phase"))
		})

		It("clears phase on empty value", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"phase": "execution"})
			Expect(fm.SetField(ctx, "phase", "")).To(Succeed())
			Expect(fm.GetField("phase")).To(Equal(""))
		})
	})

	Describe("GetField phase", func() {
		It("returns value when present", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"phase": "planning"})
			Expect(fm.GetField("phase")).To(Equal("planning"))
		})

		It("returns empty when absent", func() {
			Expect(domain.NewGoalFrontmatter(nil).GetField("phase")).To(Equal(""))
		})
	})

	Describe("legacy goal round-trip", func() {
		It("does not inject phase on unrelated mutation", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"status": "active", "theme": "x"})
			Expect(fm.GetField("phase")).To(Equal(""))
			Expect(fm.SetField(ctx, "theme", "y")).To(Succeed())
			Expect(fm.GetField("phase")).To(Equal(""))
			Expect(fm.Keys()).NotTo(ContainElement("phase"))
		})
	})

	Describe("DeferDate", func() {
		It("returns nil for missing key", func() {
			Expect(fm.DeferDate()).To(BeNil())
		})

		It("parses string value", func() {
			fm = domain.NewGoalFrontmatter(map[string]any{"defer_date": "2026-04-13"})
			d := fm.DeferDate()
			Expect(d).NotTo(BeNil())
			Expect(d.Time().UTC().Format("2006-01-02")).To(Equal("2026-04-13"))
		})

		It("handles time.Time value (YAML-parsed path)", func() {
			fm = domain.NewGoalFrontmatter(
				map[string]any{"defer_date": time.Date(2026, 4, 13, 0, 0, 0, 0, time.UTC)},
			)
			d := fm.DeferDate()
			Expect(d).NotTo(BeNil())
			Expect(d.Time().UTC().Format("2006-01-02")).To(Equal("2026-04-13"))
		})
	})
})

var _ = Describe("GoalFrontmatter SetBlockedBy", func() {
	DescribeTable(
		"stores a list and deletes the key when emptied",
		func(input []string, expected []string, keyPresent bool) {
			fm := domain.NewGoalFrontmatter(map[string]any{"status": "next"})
			fm.SetBlockedBy(input)
			if len(expected) == 0 {
				Expect(fm.BlockedBy()).To(BeEmpty())
			} else {
				Expect(fm.BlockedBy()).To(Equal(expected))
			}
			Expect(fm.Get("blocked_by") != nil).To(Equal(keyPresent))
		},
		Entry("one entry", []string{"[[A]]"}, []string{"[[A]]"}, true),
		Entry(
			"two entries keep order",
			[]string{"[[A]]", "[[B]]"},
			[]string{"[[A]]", "[[B]]"},
			true,
		),
		Entry("empty slice deletes the key", []string{}, nil, false),
		Entry("nil deletes the key", nil, nil, false),
	)

	It("round-trips the list through YAML marshal and unmarshal", func() {
		fm := domain.NewGoalFrontmatter(map[string]any{"status": "next"})
		fm.SetBlockedBy([]string{"[[Blocker Task]]", "Plain Blocker"})

		data, err := yaml.Marshal(fm.RawMap())
		Expect(err).NotTo(HaveOccurred())

		var raw map[string]any
		Expect(yaml.Unmarshal(data, &raw)).To(Succeed())
		Expect(
			domain.NewGoalFrontmatter(raw).BlockedBy(),
		).To(Equal([]string{"[[Blocker Task]]", "Plain Blocker"}))
	})

	Describe("Launcher", func() {
		It("returns empty for missing key", func() {
			fm := domain.NewGoalFrontmatter(nil)
			Expect(fm.Launcher()).To(Equal(""))
		})

		It("reads the launcher from parsed frontmatter text", func() {
			const frontmatterText = `page_type: goal
status: in_progress
theme: "[[Trading]]"
launcher: cc-private-claude
`
			var raw map[string]any
			Expect(yaml.Unmarshal([]byte(frontmatterText), &raw)).To(Succeed())

			Expect(domain.NewGoalFrontmatter(raw).Launcher()).To(Equal("cc-private-claude"))
		})
	})

	Describe("Completed", func() {
		It("parses a date-only string", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"completed": "2026-12-15"})
			d := fm.Completed()
			Expect(d).NotTo(BeNil())
			Expect(d.Format("2006-01-02")).To(Equal("2026-12-15"))
		})

		It("parses a zone-less ISO datetime string", func() {
			fm := domain.NewGoalFrontmatter(map[string]any{"completed": "2026-12-15T07:00:00"})
			d := fm.Completed()
			Expect(d).NotTo(BeNil())
			Expect(d.Format("2006-01-02")).To(Equal("2026-12-15"))
		})

		It("accepts a zone-less ISO datetime via SetField", func() {
			fm := domain.NewGoalFrontmatter(nil)
			Expect(
				fm.SetField(context.Background(), "completed", "2026-12-15T07:00:00"),
			).To(Succeed())
			Expect(fm.GetField("completed")).To(Equal("2026-12-15"))
		})
	})
})
