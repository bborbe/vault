// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("OpenPullRequestLister", func() {
	var (
		ctx       context.Context
		lister    ops.OpenPullRequestLister
		prs       []ops.OpenPullRequest
		err       error
		gotArgs   []string
		runnerOut []byte
		runnerErr error
	)

	BeforeEach(func() {
		ctx = context.Background()
		gotArgs = nil
		runnerOut = []byte(`[]`)
		runnerErr = nil
		lister = ops.NewOpenPullRequestListerWithRunner(
			func(ctx context.Context, args []string) ([]byte, error) {
				gotArgs = args
				return runnerOut, runnerErr
			},
		)
	})

	JustBeforeEach(func() {
		prs, err = lister.ListOpenPullRequests(ctx)
	})

	Context("open pull requests present", func() {
		BeforeEach(func() {
			runnerOut = []byte(`[
				{"number":12,"repository":{"nameWithOwner":"bborbe/vault-cli"},"body":"Task: 11111111-1111-4111-8111-111111111111"},
				{"number":7,"repository":{"nameWithOwner":"bborbe/nuke"},"body":"no task line"}
			]`)
		})

		It("queries gh search prs for open bborbe pull requests", func() {
			Expect(gotArgs).To(Equal([]string{
				"gh", "search", "prs",
				"--owner", "bborbe",
				"--state", "open",
				"--limit", "1000",
				"--json", "number,repository,body",
			}))
		})

		It("parses the pull requests", func() {
			Expect(err).To(BeNil())
			Expect(prs).To(HaveLen(2))
			Expect(prs[0].Owner).To(Equal("bborbe"))
			Expect(prs[0].Repo).To(Equal("vault-cli"))
			Expect(prs[0].Number).To(Equal(12))
			Expect(prs[0].Key()).To(Equal("bborbe/vault-cli#12"))
			Expect(prs[0].Body).To(ContainSubstring("Task: 11111111"))
		})
	})

	Context("gh fails", func() {
		BeforeEach(func() {
			runnerErr = errors.New("gh: To get started with GitHub CLI, please run: gh auth login")
		})

		It("returns an error", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("list open pull requests"))
			Expect(prs).To(BeNil())
		})
	})

	Context("gh returns invalid JSON", func() {
		BeforeEach(func() {
			runnerOut = []byte(`not json`)
		})

		It("returns an error", func() {
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("parse gh search prs output"))
		})
	})

	Context("a pull request outside the bborbe owner", func() {
		BeforeEach(func() {
			runnerOut = []byte(
				`[{"number":3,"repository":{"nameWithOwner":"other/repo"},"body":"Task: x"}]`,
			)
		})

		It("is skipped", func() {
			Expect(err).To(BeNil())
			Expect(prs).To(BeEmpty())
		})
	})

	Context("a pull request with a malformed nameWithOwner", func() {
		BeforeEach(func() {
			runnerOut = []byte(
				`[{"number":4,"repository":{"nameWithOwner":"no-slash"},"body":"Task: x"}]`,
			)
		})

		It("is skipped", func() {
			Expect(err).To(BeNil())
			Expect(prs).To(BeEmpty())
		})
	})
})
