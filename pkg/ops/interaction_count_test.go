// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("InteractionCounter", func() {
	var (
		ctx         context.Context
		projectsDir string
		sessionDir  string
		encodedDir  string
		counter     ops.InteractionCounter
	)

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		projectsDir, err = os.MkdirTemp("", "interaction-counter-*")
		Expect(err).To(BeNil())
		sessionDir = "/home/node/vault-cli"
		encodedDir = "-home-node-vault-cli"
		counter = ops.NewInteractionCounter(projectsDir, sessionDir)
	})

	AfterEach(func() {
		if projectsDir != "" {
			_ = os.RemoveAll(projectsDir)
		}
	})

	// writeFixture writes a session log named <id>.jsonl under the encoded project
	// dir. The dir is created lazily so the missing-file case has no fixtures at all.
	writeFixture := func(id string, lines ...string) {
		dir := filepath.Join(projectsDir, encodedDir)
		Expect(os.MkdirAll(dir, 0750)).To(Succeed())
		content := strings.Join(lines, "\n")
		if content != "" {
			content += "\n"
		}
		Expect(os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(content), 0600)).To(Succeed())
	}

	userLine := `{"type":"user","message":{"role":"user","content":"hi"}}`

	It("Sum across sessions", func() {
		writeFixture("s1", userLine, userLine, userLine)
		writeFixture("s2", userLine, userLine)
		Expect(counter.Count(ctx, []string{"s1", "s2"})).To(Equal(5))
	})

	It("Missing file contributes 0", func() {
		Expect(counter.Count(ctx, []string{"missing"})).To(Equal(0))
	})

	It("Malformed lines skipped", func() {
		writeFixture("s1", userLine, "not json at all {", "garbage!!!")
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(1))
	})

	It("Non-user types ignored", func() {
		writeFixture("s1",
			`{"type":"assistant","message":{"role":"assistant","content":"x"}}`,
			`{"type":"system","message":{"role":"system","content":"x"}}`,
			`{"type":"summary","summary":"x"}`,
			userLine,
		)
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(1))
	})

	It("Unsafe session ids rejected", func() {
		for _, id := range []string{"../x", "a/b", `a\b`, "..", ""} {
			Expect(counter.Count(ctx, []string{id})).To(Equal(0))
		}
		// The guard never builds a path for an unsafe id, so nothing is ever read
		// outside the encoded project directory.
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(0))
	})

	It("Large line", func() {
		big := `{"type":"user","message":{"content":"` + strings.Repeat("a", 200*1024) + `"}}`
		writeFixture("s1", big)
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(1))
	})

	It("Duplicate session ids counted once", func() {
		writeFixture("s1", userLine, userLine, userLine)
		// Adjacent duplicate (AC1): the shared session's 3 user turns count once.
		Expect(counter.Count(ctx, []string{"s1", "s1"})).To(Equal(3))
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(3))
		// Repeated N times (Desired Behavior 2): never more than once.
		Expect(counter.Count(ctx, []string{"s1", "s1", "s1"})).To(Equal(3))
	})

	It("Interleaved duplicate session ids counted once", func() {
		writeFixture("s1", userLine, userLine, userLine)
		writeFixture("s2", userLine, userLine)
		// AC2: each distinct session once, order-independent.
		Expect(counter.Count(ctx, []string{"s1", "s2", "s1"})).To(Equal(5))
		Expect(counter.Count(ctx, []string{"s2", "s1", "s2"})).To(Equal(5))
	})

	It("Duplicated missing file contributes 0", func() {
		// Failure Mode 4: a missing file contributes 0 whether duplicated or not (AC3).
		Expect(counter.Count(ctx, []string{"missing", "missing"})).To(Equal(0))
		// Failure Mode 3: every unsafe id still contributes 0 when duplicated, and the
		// dedup never panics on a malformed/empty id (AC3, unchanged guard table).
		for _, id := range []string{"../x", "a/b", `a\b`, "..", ""} {
			Expect(counter.Count(ctx, []string{id, id})).To(Equal(0))
		}
	})

	It("Counts only operator prompts while the interaction count counts every user turn", func() {
		operatorPromptFixture := []string{
			// counted — 6 lines
			`{"type":"user","message":{"role":"user","content":"fix the flaky test"},"promptSource":"typed"}`,
			`{"type":"user","message":{"role":"user","content":"also update the docs"},"promptSource":"queued"}`,
			`{"type":"user","message":{"role":"user","content":"run make test"},"promptSource":"suggestion_accepted"}`,
			`{"type":"user","message":{"role":"user","content":"check the log"},"turnOrigin":"human"}`,
			`{"type":"user","message":{"role":"user","content":"legacy typed prompt"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-message>vault-cli:work-on-task</command-message>"}}`,
			// excluded — 21 type:"user" lines
			// excluded — housekeeping /compact command (legacy shape, 1 line)
			`{"type":"user","message":{"role":"user","content":"<command-name>/compact</command-name>"}}`,
			`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"output"}]}}`,
			`{"type":"user","toolUseResult":{"stdout":"x"},"message":{"role":"user","content":[{"type":"text","text":"tool output"}]}}`,
			`{"type":"user","isMeta":true,"message":{"role":"user","content":"injected system prompt"}}`,
			`{"type":"user","turnOrigin":"scheduled","message":{"role":"user","content":"scheduled wakeup"}}`,
			`{"type":"user","turnOrigin":"task_notification","message":{"role":"user","content":"background task finished"}}`,
			`{"type":"user","turnOrigin":"peer","message":{"role":"user","content":"peer message"}}`,
			`{"type":"user","promptSource":"system","message":{"role":"user","content":"<task-notification>done</task-notification>"}}`,
			`{"type":"user","message":{"role":"user","content":"<local-command-stdout>Compacted</local-command-stdout>"}}`,
			`{"type":"user","message":{"role":"user","content":"<local-command-caveat>caveat</local-command-caveat>"}}`,
			`{"type":"user","message":{"role":"user","content":"Caveat: The messages below were generated by the user"}}`,
			`{"type":"user","message":{"role":"user","content":"This session is being continued from a previous conversation"}}`,
			`{"type":"user","message":{"role":"user","content":"[Request interrupted by user]"}}`,
			`{"type":"user","message":{"role":"user","content":"<task-notification>done</task-notification>"}}`,
			`{"type":"user","message":{"role":"user","content":"Another Claude session sent a message: hi"}}`,
			// excluded — attention-board answers, both shapes (2 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"Operator answer, via attention board: approve: /x"}}`,
			`{"type":"user","message":{"role":"user","content":"Operator answer, via attention board: approve: /x"}}`,
			// excluded — ! shell input, both shapes (2 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<bash-input>ls</bash-input>"}}`,
			`{"type":"user","message":{"role":"user","content":"<bash-input>ls</bash-input>"}}`,
			// excluded — rendered prompt echo, both shapes (2 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"\u276f /reload-plugins\n  \u23bf  Reloaded: 12 plugins"}}`,
			`{"type":"user","message":{"role":"user","content":"\u276f /reload-plugins\n  \u23bf  Reloaded: 12 plugins"}}`,
			// excluded — not a user turn
			`{"type":"assistant","message":{"role":"assistant","content":"x"}}`,
			`not json at all {`,
		}
		writeFixture("s1", operatorPromptFixture...)

		// Only the six operator-typed prompts count.
		Expect(counter.CountOperatorPrompts(ctx, []string{"s1"})).To(Equal(6))
		// The interaction count is unchanged: every type:"user" line counts (6 + 21).
		Expect(counter.Count(ctx, []string{"s1"})).To(Equal(27))

		// The same guards apply: a missing file and an unsafe id contribute 0.
		Expect(counter.CountOperatorPrompts(ctx, []string{"missing"})).To(Equal(0))
		Expect(counter.CountOperatorPrompts(ctx, []string{"../x"})).To(Equal(0))
	})

	// One row per message kind: machine-delivered messages are not counted and
	// operator-typed prompts are. Removing the machine-message filter makes this
	// spec fail because the excluded rows start counting.
	It("Excludes machine-delivered messages and counts operator-typed prompts", func() {
		fixture := []string{
			// counted — operator-typed prompts (5 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"fix the failing test"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"queued","message":{"role":"user","content":"and update the docs"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"legacy typed prompt"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-name>/vault-cli:work-on-task</command-name>\n<command-args>Some Task</command-args>"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-name>/supervisor:goal-loop</command-name>\n<command-args>\"Some Goal\" --interval 15m</command-args>"}}`,
			// excluded — housekeeping /reload-plugins command (1 line)
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-name>/reload-plugins</command-name>\n<command-message>reload-plugins</command-message>"}}`,
			// excluded — machine-delivered wake and attention messages (7 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"Fleet wake: you are idle at the prompt with open work."}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"attention gate: 0123456789abcdef (Some Task Title)"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"queued","message":{"role":"user","content":"attention cleared: 0123456789abcdef"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"PARK NOW\n\n<pasted_content id=\"abc\">you have sat idle</pasted_content>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"Parked gate wake: a permission gate is parked for a worker you spawned."}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"[manager-first] manager-live:fleet: Session abcd1234 finished its work."}}`,
			// excluded — supervisor round commands typed into a manager's pane (5 lines)
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-message>supervisor:goal-drive</command-message>\n<command-name>/supervisor:goal-drive</command-name>\n<command-args>\"Some Goal\" --interval 15m</command-args>"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-message>supervisor:topic-drive</command-message>\n<command-name>/supervisor:topic-drive</command-name>\n<command-args>\"Some Topic\" --interval 15m</command-args>"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-message>supervisor:fleet-drive</command-message>\n<command-name>/supervisor:fleet-drive</command-name>\n<command-args>--interval 15m</command-args>"}}`,
			`{"type":"user","turnOrigin":"human","message":{"role":"user","content":"<command-message>supervisor:worker-drive</command-message>\n<command-name>/supervisor:worker-drive</command-name>"}}`,
			`{"type":"user","turnOrigin":"scheduled","message":{"role":"user","content":"<command-message>supervisor:topic-drive</command-message>\n<command-name>/supervisor:topic-drive</command-name>\n<command-args>\"Some Topic\" --interval 15m</command-args>"}}`,
			// excluded — legacy transcript noise (2 lines)
			`{"type":"user","message":{"role":"user","content":"[Request interrupted by user for tool use]"}}`,
			`{"type":"user","message":{"role":"user","content":"<bash-stdout>(Bash completed with no output)</bash-stdout>"}}`,
			// excluded — compact summary injected into the session (1 line)
			`{"type":"user","turnOrigin":"human","isCompactSummary":true,"message":{"role":"user","content":"This session is being continued from a previous conversation."}}`,
		}
		writeFixture("s1", fixture...)

		// Only the five operator-typed prompts count.
		Expect(counter.CountOperatorPrompts(ctx, []string{"s1"})).To(Equal(5))
	})

	// One row per excluded housekeeping command in both transcript shapes (with and
	// without turnOrigin) and as bare legacy text, plus controls that must still
	// count: other commands the operator types and plain sentences. Removing the
	// exclusion makes this spec fail because the twelve excluded rows start counting.
	It("Excludes the compaction trio and reload-plugins in both transcript shapes", func() {
		fixture := []string{
			// counted — other operator commands and plain sentences (6 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-name>/unblock</command-name>\n<command-message>unblock</command-message>"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-name>/ask</command-name>\n<command-message>ask</command-message>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-name>/effort</command-name>\n<command-message>effort</command-message>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-name>/vault-cli:work-on-task</command-name>\n<command-args>Some Task</command-args>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"why does the reload-plugins row count twice?"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"/compact the logs please"}}`,
			// excluded — the four housekeeping commands in both shapes (8 lines)
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-message>vault-cli:prepare-compact</command-message>\n<command-name>/vault-cli:prepare-compact</command-name>"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-message>vault-cli:prepare-compact</command-message>\n<command-name>/vault-cli:prepare-compact</command-name>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-name>/compact</command-name>\n<command-message>compact</command-message>\n<command-args></command-args>"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-name>/compact</command-name>\n<command-message>compact</command-message>\n<command-args></command-args>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-message>vault-cli:post-compact</command-message>\n<command-name>/vault-cli:post-compact</command-name>"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-message>vault-cli:post-compact</command-message>\n<command-name>/vault-cli:post-compact</command-name>"}}`,
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<command-name>/reload-plugins</command-name>\n<command-message>reload-plugins</command-message>\n<command-args></command-args>"}}`,
			`{"type":"user","message":{"role":"user","content":"<command-name>/reload-plugins</command-name>\n<command-message>reload-plugins</command-message>\n<command-args></command-args>"}}`,
			// excluded — the four housekeeping commands as bare legacy text (4 lines)
			`{"type":"user","message":{"role":"user","content":"/vault-cli:prepare-compact"}}`,
			`{"type":"user","message":{"role":"user","content":"/compact"}}`,
			`{"type":"user","message":{"role":"user","content":"/vault-cli:post-compact"}}`,
			`{"type":"user","message":{"role":"user","content":"/reload-plugins"}}`,
		}
		writeFixture("s1", fixture...)

		// Only the six control rows count.
		Expect(counter.CountOperatorPrompts(ctx, []string{"s1"})).To(Equal(6))
	})

	// This spec locks the deliberate split between the two prefix lists: a legacy
	// noise prefix must not be blanket-widened onto modern rows.
	It("Counts a modern row carrying a legacy-only noise prefix", func() {
		writeFixture(
			"s1",
			`{"type":"user","turnOrigin":"human","promptSource":"typed","message":{"role":"user","content":"<local-command-stdout>Compacted</local-command-stdout>"}}`,
		)
		Expect(counter.CountOperatorPrompts(ctx, []string{"s1"})).To(Equal(1))
	})
})
