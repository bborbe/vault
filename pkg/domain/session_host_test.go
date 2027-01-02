// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/domain"
)

var _ = Describe("SessionHost", func() {
	DescribeTable("ParseSessionHost keeps the short name",
		func(in, want string) {
			Expect(domain.ParseSessionHost(in).String()).To(Equal(want))
		},
		Entry("short name", "burn", "burn"),
		Entry("network domain", "burn.fritz.box", "burn"),
		Entry("surrounding whitespace", " burn.local\n", "burn"),
		Entry("empty", "", ""),
	)

	Describe("on a frontmatter map", func() {
		var fm domain.FrontmatterMap

		BeforeEach(func() {
			fm = domain.NewFrontmatterMap(map[string]any{
				"claude_session_id":   "session-a",
				"claude_session_host": "burn",
				"status":              "in_progress",
			})
		})

		It("reads the recorded host", func() {
			Expect(fm.ClaudeSessionHost()).To(Equal(domain.SessionHost("burn")))
		})

		It("reads an absent host as unknown", func() {
			fm = domain.NewFrontmatterMap(map[string]any{"claude_session_id": "session-a"})
			Expect(fm.ClaudeSessionHost()).To(BeEmpty())
		})

		It("drops the host when the id changes", func() {
			fm.Set("claude_session_id", "session-b")
			Expect(fm.Keys()).To(ConsistOf("claude_session_id", "status"))
		})

		It("drops the host when the id is blanked", func() {
			fm.Set("claude_session_id", "")
			Expect(fm.Keys()).NotTo(ContainElement("claude_session_host"))
		})

		It("drops the host when the id is set to nil", func() {
			fm.Set("claude_session_id", nil)
			Expect(fm.Keys()).To(ConsistOf("status"))
		})

		It("drops the host when the id is deleted", func() {
			fm.Delete("claude_session_id")
			Expect(fm.Keys()).To(ConsistOf("status"))
		})

		It("keeps the host when the same id is written again", func() {
			fm.Set("claude_session_id", "session-a")
			Expect(fm.ClaudeSessionHost()).To(Equal(domain.SessionHost("burn")))
		})

		It("keeps the host when another key changes", func() {
			fm.Set("status", "completed")
			fm.Delete("status")
			Expect(fm.ClaudeSessionHost()).To(Equal(domain.SessionHost("burn")))
		})

		It("removes the key when a generic write blanks the host", func() {
			fm.Set("claude_session_host", "")
			Expect(fm.Keys()).To(ConsistOf("claude_session_id", "status"))
		})

		It("accepts writes on the zero value", func() {
			var zero domain.FrontmatterMap
			zero.Set("claude_session_id", nil)
			Expect(zero.Keys()).To(BeEmpty())
			zero.Set("claude_session_id", "session-a")
			Expect(zero.GetString("claude_session_id")).To(Equal("session-a"))
		})

		It("removes the key when the host is set to empty", func() {
			fm.SetClaudeSessionHost("")
			Expect(fm.Keys()).To(ConsistOf("claude_session_id", "status"))
		})
	})
})
