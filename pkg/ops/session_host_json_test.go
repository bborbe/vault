// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("claude_session_host in JSON", func() {
	metadata := domain.FileMetadata{Name: "Alpha", FilePath: "/nonexistent/Alpha.md"}

	list := func(fields map[string]any) string {
		pages := &mocks.PageStorage{}
		pages.ListPagesReturns(
			[]*domain.Page{domain.NewPage(fields, metadata, domain.Content(""))}, nil)
		items, err := ops.NewListOperation(pages).
			Execute(context.Background(), "/vault", "personal", "25 Tasks", nil, true, "", "", false)
		Expect(err).To(BeNil())
		data, err := json.Marshal(items)
		Expect(err).To(BeNil())
		return string(data)
	}
	show := func(fields map[string]any) string {
		tasks := &mocks.TaskStorage{}
		tasks.FindTaskByNameReturns(domain.NewTask(fields, metadata, domain.Content("")), nil)
		detail, err := ops.NewShowOperation(tasks).
			Execute(context.Background(), "/vault", "personal", "Alpha")
		Expect(err).To(BeNil())
		data, err := json.Marshal(detail)
		Expect(err).To(BeNil())
		return string(data)
	}

	DescribeTable("carries the recorded host and omits an unknown one",
		func(read func(map[string]any) string) {
			Expect(read(map[string]any{
				"status":              "in_progress",
				"claude_session_id":   "session-a",
				"claude_session_host": "burn",
			})).To(ContainSubstring(`"claude_session_host":"burn"`))
			Expect(read(map[string]any{
				"status":            "in_progress",
				"claude_session_id": "session-a",
			})).NotTo(ContainSubstring("claude_session_host"))
		},
		Entry("list", list),
		Entry("show", show),
	)
})
