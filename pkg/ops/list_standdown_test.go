// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

// The list drops a row whose page says its session is not running. `running` is a
// boolean with no instant, so the old stop-vs-flag ordering no longer applies: the
// operator's explicit `running: false` is the state, and the tick sets `running`
// again when the row is flagged. An ABSENT `running` keeps the row listed — the
// cutover writes the field, so a pre-cutover page must behave exactly as before.
var _ = Describe("task list omits a task whose page is not running", func() {
	stopAt := time.Date(2026, 11, 24, 18, 5, 33, 0, time.UTC)
	flagBefore := time.Date(2026, 11, 24, 17, 10, 0, 0, time.UTC)
	flagAt := time.Date(2026, 11, 24, 19, 36, 58, 408271000, time.UTC)

	cases := []struct {
		name        string
		frontmatter map[string]any
		listed      bool
	}{
		{"running-false-bool", map[string]any{"status": "in_progress", "running": false}, false},
		{
			"running-false-string",
			map[string]any{"status": "in_progress", "running": "false"},
			false,
		},
		{"running-no-string", map[string]any{"status": "in_progress", "running": "no"}, false},
		{"running-zero-int", map[string]any{"status": "in_progress", "running": 0}, false},
		{
			"running-false-despite-newer-flag",
			map[string]any{"status": "in_progress", "running": false, "flag_set_at": flagAt},
			false,
		},
		{"running-true", map[string]any{"status": "in_progress", "running": true}, true},
		{"running-true-string", map[string]any{"status": "in_progress", "running": "true"}, true},
		{"running-absent", map[string]any{"status": "in_progress"}, true},
		{
			"running-absent-with-flag",
			map[string]any{"status": "in_progress", "flag_set_at": flagAt},
			true,
		},
		// The legacy `stopped` field is no longer read: only `running` is.
		{
			"legacy-stopped-after-flag",
			map[string]any{
				"status":      "in_progress",
				"stopped":     "true",
				"stop_date":   stopAt,
				"flag_set_at": flagBefore,
			},
			true,
		},
		{
			"legacy-stopped-with-running-true",
			map[string]any{"status": "in_progress", "stopped": true, "running": true},
			true,
		},
		{
			"legacy-stopped-with-running-absent",
			map[string]any{"status": "in_progress", "stopped": true},
			true,
		},
		{
			"legacy-not-stopped",
			map[string]any{"status": "in_progress", "flag_set_at": flagAt},
			true,
		},
		{
			"legacy-stopped-false",
			map[string]any{"status": "in_progress", "stopped": false, "flag_set_at": flagAt},
			true,
		},
	}

	It("omits a task whose page is not running", func() {
		ctx := context.Background()
		for _, c := range cases {
			pageStorage := &mocks.PageStorage{}
			page := domain.NewPage(
				c.frontmatter,
				domain.FileMetadata{Name: "T"},
				domain.Content(""),
			)
			pageStorage.ListPagesReturns([]*domain.Page{page}, nil)

			items, err := ops.NewListOperation(pageStorage).Execute(
				ctx, "/vault", "vault", "25 Tasks", nil, false, "", "", false,
			)
			Expect(err).NotTo(HaveOccurred())

			listed := len(items) == 1
			GinkgoWriter.Printf("case=%s listed=%t\n", c.name, listed)
			Expect(listed).To(Equal(c.listed), "case=%s", c.name)
		}
	})
})
