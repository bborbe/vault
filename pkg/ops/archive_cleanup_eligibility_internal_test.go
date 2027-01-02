// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Archive fallback batch rotation", func() {
	It("Archive rotates the fallback window by cap each hour", func() {
		candidates := make([]string, 0, 70)
		for i := 0; i < 70; i++ {
			candidates = append(candidates, fmt.Sprintf("25 Tasks/page-%02d.md", i))
		}
		start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
		first, deferred := selectArchiveFallbackBatch(candidates, 60, start)
		Expect(first).To(HaveLen(60))
		Expect(deferred).To(Equal(10))
		second, _ := selectArchiveFallbackBatch(candidates, 60, start.Add(time.Hour))
		seen := map[string]bool{}
		for _, page := range first {
			seen[page] = true
		}
		newly := 0
		for _, page := range second {
			if !seen[page] {
				newly++
			}
		}
		Expect(newly).To(Equal(10))
	})

	It("Archive gives pages behind more than cap stuck pages their turn", func() {
		candidates := make([]string, 0, 65)
		for i := 0; i < 65; i++ {
			candidates = append(candidates, fmt.Sprintf("25 Tasks/page-%02d.md", i))
		}
		start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
		turns := map[string]int{}
		for h := 0; h < 200; h++ {
			batch, _ := selectArchiveFallbackBatch(
				candidates,
				60,
				start.Add(time.Duration(h)*time.Hour),
			)
			for _, page := range batch {
				turns[page]++
			}
		}
		for _, page := range candidates {
			Expect(turns[page]).To(BeNumerically(">=", 1), page)
		}
	})
})

// archiveGridBudgetTestRunner scripts the git calls the grid resolver makes:
// one first-parent log with two intervals, a tree diff that reports the first
// page in the newest interval, a range log that dates it, and cat-file
// responses for the status blobs.
type archiveGridBudgetTestRunner struct {
	commits []string
	pageSHA string
	diffRan bool
}

func (r *archiveGridBudgetTestRunner) Run(
	_ context.Context,
	_ string,
	_ []string,
	stdin []byte,
	args ...string,
) ([]byte, []byte, error) {
	if len(args) == 0 {
		return nil, nil, nil
	}
	switch args[0] {
	case "log":
		if hasArchiveArg(args, "--first-parent") {
			var out bytes.Buffer
			for _, line := range r.commits {
				fmt.Fprintf(&out, "%s\n", line)
			}
			return out.Bytes(), nil, nil
		}
		if hasArchiveArg(args, "--raw") {
			content := fmt.Sprintf(
				"commit:1760000000\x00:000000 100644 %s %s M\x0025 Tasks/page-00.md\x00",
				strings.Repeat("0", 40),
				r.pageSHA,
			)
			return []byte(content), nil, nil
		}
	case "diff":
		if r.diffRan {
			return nil, nil, nil
		}
		r.diffRan = true
		return []byte("25 Tasks/page-00.md\x00"), nil, nil
	case "cat-file":
		blob := []byte("---\nstatus: completed\n---\nbody\n")
		var out bytes.Buffer
		for _, line := range strings.Split(strings.TrimSpace(string(stdin)), "\n") {
			if line == "" {
				continue
			}
			fmt.Fprintf(&out, "%s blob %d\n%s\n", line, len(blob), blob)
		}
		return out.Bytes(), nil, nil
	}
	return nil, nil, nil
}

func hasArchiveArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

type archiveStepClock struct {
	now  libtime.DateTime
	step time.Duration
}

func (c *archiveStepClock) Now() libtime.DateTime {
	now := c.now
	c.now = c.now.Add(libtime.Duration(c.step))
	return now
}

func (c *archiveStepClock) SetNow(now libtime.DateTime) {
	c.now = now
}

var _ = Describe("Archive fallback lookup budget", func() {
	It("Archive defers the chunks not started once the budget is spent", func() {
		now := libtime.NewDateTime(2026, 12, 30, 12, 0, 0, 0, time.UTC)
		start := now.Time()
		clock := &archiveStepClock{now: now, step: 30 * time.Minute}
		commits := make([]string, 0, archiveGridIntervalSize+1)
		for i := 0; i < archiveGridIntervalSize+1; i++ {
			commits = append(commits, fmt.Sprintf("%040d 1760000000", i))
		}
		page00SHA := fmt.Sprintf("%040d", 1)
		runner := &archiveGridBudgetTestRunner{
			commits: commits,
			pageSHA: page00SHA,
		}
		operation := &archiveCleanupOperation{
			currentDateTime: clock,
			git:             runner,
		}
		snapshot := &archiveSnapshot{
			head: "head",
			entries: map[string]archiveTreeEntry{
				"25 Tasks/page-00.md": {Type: "blob", SHA: page00SHA},
				"25 Tasks/page-01.md": {Type: "blob", SHA: fmt.Sprintf("%040d", 2)},
			},
			fallbackFinishes: make(map[string]archiveFinishCacheEntry),
		}
		result, deferred, err := operation.resolveFallbackFinishTimesGrid(
			context.Background(), "", snapshot, "25 Tasks",
			[]string{"25 Tasks/page-00.md", "25 Tasks/page-01.md"}, start,
			archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(deferred).To(Equal(1))
		Expect(result).To(HaveLen(1))
		Expect(result).To(HaveKey("25 Tasks/page-00.md"))
	})
})

var _ = Describe("Archive page meta extraction", func() {
	It("Archive keeps only the eligibility fields from one page blob", func() {
		content := []byte(
			"---\nstatus: completed\nlock_id: abc\nlock_valid_until: \"2027-01-01T00:00:00Z\"\nrecurring: weekly\ngoals:\n  - \"[[Some Goal]]\"\ncompleted_date: \"2026-12-01\"\nother: x\n---\nbody\n",
		)
		meta := archiveParsePageMeta(context.Background(), content, true)
		Expect(meta.ok).To(BeTrue())
		Expect(meta.status).To(Equal("completed"))
		Expect(meta.lockID).To(Equal("abc"))
		Expect(meta.lockValidUntil).NotTo(BeNil())
		Expect(meta.recurring).To(Equal("weekly"))
		Expect(meta.goalNames).To(Equal([]string{"Some Goal"}))
		Expect(meta.completedDate).NotTo(BeNil())
	})
	It("Archive reports an absent or unparseable page blob as not ok", func() {
		Expect(archiveParsePageMeta(context.Background(), nil, false).ok).To(BeFalse())
		Expect(
			archiveParsePageMeta(context.Background(), []byte("no frontmatter"), true).ok,
		).To(BeFalse())
	})
})

type archiveMetaChunkTestRunner struct {
	batches []int
}

func (r *archiveMetaChunkTestRunner) Run(
	_ context.Context,
	_ string,
	_ []string,
	stdin []byte,
	_ ...string,
) ([]byte, []byte, error) {
	lines := strings.Split(strings.TrimSpace(string(stdin)), "\n")
	r.batches = append(r.batches, len(lines))
	var out bytes.Buffer
	for _, sha := range lines {
		fmt.Fprintf(&out, "%s missing\n", sha)
	}
	return out.Bytes(), nil, nil
}

var _ = Describe("Archive page meta chunking", func() {
	It("Archive reads candidate page blobs in batches of at most 512", func() {
		runner := &archiveMetaChunkTestRunner{}
		operation := &archiveCleanupOperation{git: runner}
		shas := make([]string, 0, 1100)
		for i := 0; i < 1100; i++ {
			shas = append(shas, fmt.Sprintf("%040d", i))
		}
		metas, err := operation.readArchivePageMeta(context.Background(), "", shas)
		Expect(err).To(BeNil())
		Expect(metas).To(HaveLen(1100))
		Expect(runner.batches).To(Equal([]int{512, 512, 76}))
	})
})
