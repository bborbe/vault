// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Archive history pathspec", func() {
	It("Archive history pathspec lists the paths literally when there are few", func() {
		pathSet := map[string]struct{}{
			"25 Tasks/b.md":       {},
			"25 Tasks/a [WIP].md": {},
		}
		Expect(archiveHistoryPathspec("25 Tasks", pathSet)).To(Equal([]string{
			":(literal)25 Tasks/a [WIP].md",
			":(literal)25 Tasks/b.md",
		}))
	})

	It("Archive history pathspec falls back to the tasks directory above the limit", func() {
		pathSet := make(map[string]struct{}, archiveHistoryPathspecLimit+1)
		for i := 0; i <= archiveHistoryPathspecLimit; i++ {
			pathSet[fmt.Sprintf("25 Tasks/page-%02d.md", i)] = struct{}{}
		}
		Expect(archiveHistoryPathspec("25 Tasks", pathSet)).To(Equal([]string{
			":(literal)25 Tasks",
		}))
	})

	It("Archive history pathspec lists every path at the limit", func() {
		pathSet := make(map[string]struct{}, archiveHistoryPathspecLimit)
		for i := 0; i < archiveHistoryPathspecLimit; i++ {
			pathSet[fmt.Sprintf("25 Tasks/page-%02d.md", i)] = struct{}{}
		}
		Expect(archiveHistoryPathspec("25 Tasks", pathSet)).To(
			HaveLen(archiveHistoryPathspecLimit),
		)
	})
})

var _ = Describe("Archive run finish resolution", func() {
	It("Archive zeroes the provisional finish of a fallback page outside the limit", func() {
		operation := &archiveCleanupOperation{}
		provisional := time.Date(2026, 12, 16, 11, 59, 59, 0, time.UTC)
		dated := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		eligible := []archiveEligiblePage{
			{Name: "dated", Path: "25 Tasks/dated.md", Finish: dated},
			{Name: "fallback", Path: "25 Tasks/fallback.md", Finish: provisional},
		}
		fallbackSet := map[string]struct{}{"25 Tasks/fallback.md": {}}
		Expect(operation.resolveRunFinishTimes(
			context.Background(), "", nil, "25 Tasks", eligible, 1, fallbackSet,
		)).To(Succeed())
		Expect(eligible[0].Finish).To(Equal(dated))
		Expect(eligible[1].Finish.IsZero()).To(BeTrue())
	})
})
