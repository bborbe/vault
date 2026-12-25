// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"encoding/json"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

// The list drops a row whose page says it is not running, so `Stopped` on a listed
// item is false by construction — the stand-down is expressed by the row's absence,
// not by a field on a present one. The output carries no stop-date field.
var _ = Describe("Stopped field in TaskListItem", func() {
	stopAt := time.Date(2026, 11, 24, 18, 5, 33, 0, time.UTC)
	flagAfter := time.Date(2026, 11, 24, 19, 36, 58, 0, time.UTC)

	list := func(fm map[string]any) []ops.TaskListItem {
		pageStorage := &mocks.PageStorage{}
		pageStorage.ListPagesReturns([]*domain.Page{
			domain.NewPage(fm, domain.FileMetadata{Name: "T"}, domain.Content("")),
		}, nil)
		items, err := ops.NewListOperation(pageStorage).Execute(
			context.Background(), "/vault", "vault", "25 Tasks", nil, true, "", "", false,
		)
		Expect(err).NotTo(HaveOccurred())
		return items
	}

	marshal := func(item ops.TaskListItem) string {
		data, err := json.Marshal(item)
		Expect(err).NotTo(HaveOccurred())
		return string(data)
	}

	It("omits a row whose running is false", func() {
		for _, v := range []any{false, "false", "FALSE", " no ", "0", 0} {
			items := list(map[string]any{"status": "in_progress", "running": v})
			Expect(items).To(BeEmpty(), "value %#v", v)
		}
	})

	// The legacy `stopped` field is no longer read: only `running` is.
	It("lists a row carrying legacy stopped: true alongside running: true", func() {
		items := list(map[string]any{
			"status": "in_progress", "stopped": true, "running": true,
		})
		Expect(items).To(HaveLen(1))
		Expect(items[0].Stopped).To(BeFalse())
	})

	It("lists a row carrying legacy stopped: true with running absent", func() {
		items := list(map[string]any{
			"status": "in_progress", "stopped": true, "stop_date": stopAt,
			"flag_set_at": flagAfter,
		})
		Expect(items).To(HaveLen(1))
		Expect(items[0].Stopped).To(BeFalse())
	})

	It("lists a row whose running is true, with Stopped false", func() {
		items := list(map[string]any{"status": "in_progress", "running": true})
		Expect(items).To(HaveLen(1))
		Expect(items[0].Stopped).To(BeFalse())
		Expect(marshal(items[0])).NotTo(ContainSubstring(`"stopped"`))
	})

	It("lists a row with no running field at all", func() {
		// Absent is NOT a stand-down: the cutover writes the field, so a pre-cutover
		// page must keep listing exactly as before.
		items := list(map[string]any{"status": "in_progress"})
		Expect(items).To(HaveLen(1))
		Expect(items[0].Stopped).To(BeFalse())
	})

	It("carries no stop_date field in the output", func() {
		items := list(map[string]any{
			"status": "in_progress", "running": true, "stop_date": stopAt,
		})
		Expect(items).To(HaveLen(1))
		Expect(marshal(items[0])).NotTo(ContainSubstring("stop_date"))
	})
})
