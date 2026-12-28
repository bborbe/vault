// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"fmt"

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
