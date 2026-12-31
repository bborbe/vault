// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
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

type archiveBudgetTestRunner struct {
	calls int
}

func (r *archiveBudgetTestRunner) Run(
	ctx context.Context,
	_ string,
	_ []string,
	_ []byte,
	_ ...string,
) ([]byte, []byte, error) {
	r.calls++
	return nil, nil, nil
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
		clock := &archiveStepClock{now: now, step: 15 * time.Minute}
		runner := &archiveBudgetTestRunner{}
		operation := &archiveCleanupOperation{
			currentDateTime: clock,
			git:             runner,
		}
		snapshot := &archiveSnapshot{
			entries: map[string]archiveTreeEntry{},
		}
		paths := make([]string, 0, 41)
		for i := 0; i < 41; i++ {
			pagePath := fmt.Sprintf("25 Tasks/page-%02d.md", i)
			paths = append(paths, pagePath)
			snapshot.entries[pagePath] = archiveTreeEntry{
				Type: "blob", SHA: fmt.Sprintf("%040d", i),
			}
		}
		_, deferred, err := operation.resolveFallbackFinishTimes(
			context.Background(), "", snapshot, "25 Tasks", paths, start,
			archiveFallbackLookupBudget,
		)
		Expect(err).To(BeNil())
		Expect(runner.calls).To(Equal(2))
		Expect(deferred).To(Equal(1))
	})
})
