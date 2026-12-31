// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/domain"
)

type listFieldAccessor struct {
	key string
	get func(map[string]any) []string
	set func(map[string]any, []string)
}

var _ = Describe("List field accessors", func() {
	accessors := []struct {
		name     string
		accessor listFieldAccessor
	}{
		{
			name: "TaskFrontmatter themes",
			accessor: listFieldAccessor{
				key: "themes",
				get: func(m map[string]any) []string {
					return domain.NewTaskFrontmatter(m).Themes()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewTaskFrontmatter(m)
					fm.SetThemes(v)
				},
			},
		},
		{
			name: "TaskFrontmatter objectives",
			accessor: listFieldAccessor{
				key: "objectives",
				get: func(m map[string]any) []string {
					return domain.NewTaskFrontmatter(m).Objectives()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewTaskFrontmatter(m)
					fm.SetObjectives(v)
				},
			},
		},
		{
			name: "TaskFrontmatter topics",
			accessor: listFieldAccessor{
				key: "topics",
				get: func(m map[string]any) []string {
					return domain.NewTaskFrontmatter(m).Topics()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewTaskFrontmatter(m)
					fm.SetTopics(v)
				},
			},
		},
		{
			name: "GoalFrontmatter themes",
			accessor: listFieldAccessor{
				key: "themes",
				get: func(m map[string]any) []string {
					return domain.NewGoalFrontmatter(m).Themes()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewGoalFrontmatter(m)
					fm.SetThemes(v)
				},
			},
		},
		{
			name: "GoalFrontmatter objectives",
			accessor: listFieldAccessor{
				key: "objectives",
				get: func(m map[string]any) []string {
					return domain.NewGoalFrontmatter(m).Objectives()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewGoalFrontmatter(m)
					fm.SetObjectives(v)
				},
			},
		},
		{
			name: "TopicFrontmatter themes",
			accessor: listFieldAccessor{
				key: "themes",
				get: func(m map[string]any) []string {
					return domain.NewTopicFrontmatter(m).Themes()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewTopicFrontmatter(m)
					fm.SetThemes(v)
				},
			},
		},
		{
			name: "ObjectiveFrontmatter themes",
			accessor: listFieldAccessor{
				key: "themes",
				get: func(m map[string]any) []string {
					return domain.NewObjectiveFrontmatter(m).Themes()
				},
				set: func(m map[string]any, v []string) {
					fm := domain.NewObjectiveFrontmatter(m)
					fm.SetThemes(v)
				},
			},
		},
	}

	for _, tc := range accessors {
		tc := tc
		Describe(tc.name, func() {
			It("reads a []any list", func() {
				m := map[string]any{tc.accessor.key: []any{"a", "b"}}
				Expect(tc.accessor.get(m)).To(Equal([]string{"a", "b"}))
			})

			It("reads a plain scalar as a one-entry list", func() {
				m := map[string]any{tc.accessor.key: "A"}
				Expect(tc.accessor.get(m)).To(Equal([]string{"A"}))
			})

			It("reads an absent key as empty", func() {
				Expect(tc.accessor.get(map[string]any{})).To(BeEmpty())
			})

			It("reads an empty string as empty", func() {
				m := map[string]any{tc.accessor.key: ""}
				Expect(tc.accessor.get(m)).To(BeEmpty())
			})

			It("writes a []any list", func() {
				m := map[string]any{}
				tc.accessor.set(m, []string{"x", "y"})
				Expect(m[tc.accessor.key]).To(Equal([]any{"x", "y"}))
			})

			It("deletes the key for a nil slice", func() {
				m := map[string]any{tc.accessor.key: []any{"x"}}
				tc.accessor.set(m, nil)
				Expect(m).NotTo(HaveKey(tc.accessor.key))
			})

			It("deletes the key for an empty slice", func() {
				m := map[string]any{tc.accessor.key: []any{"x"}}
				tc.accessor.set(m, []string{})
				Expect(m).NotTo(HaveKey(tc.accessor.key))
			})
		})
	}
})
