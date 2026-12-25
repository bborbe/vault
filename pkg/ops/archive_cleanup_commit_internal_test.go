// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Archive move path validation", func() {
	ctx := context.Background()
	validMove := func(name string) ArchiveMove {
		return ArchiveMove{
			Name:       name,
			From:       name + ".md",
			To:         "archive/2026/12/15/" + name + ".md",
			FinishDate: "2026-12-15",
		}
	}

	DescribeTable("Archive validateArchiveMovePaths",
		func(name string, move ArchiveMove, wantErr bool) {
			err := validateArchiveMovePaths(ctx, "Tasks", name, move)
			if wantErr {
				Expect(err).NotTo(BeNil())
				return
			}
			Expect(err).To(BeNil())
		},
		Entry("valid page", "Foo", validMove("Foo"), false),
		Entry("empty name", "", validMove(""), true),
		Entry("dot name", ".", validMove("."), true),
		Entry("dotdot name", "..", validMove(".."), true),
		Entry("slash in name", "a/b", ArchiveMove{
			Name: "a/b", From: "a/b.md", To: "archive/2026/12/15/a/b.md",
		}, true),
		Entry("backslash in name", `a\b`, ArchiveMove{
			Name: `a\b`, From: `a\b.md`, To: "archive/2026/12/15/a\\b.md",
		}, true),
		Entry("tab in name", "a\tb", ArchiveMove{
			Name: "a\tb", From: "a\tb.md", To: "archive/2026/12/15/a\tb.md",
		}, true),
		Entry("newline in name", "a\nb", ArchiveMove{
			Name: "a\nb", From: "a\nb.md", To: "archive/2026/12/15/a\nb.md",
		}, true),
		Entry("carriage return in name", "a\rb", ArchiveMove{
			Name: "a\rb", From: "a\rb.md", To: "archive/2026/12/15/a\rb.md",
		}, true),
		Entry("source mismatch", "Foo", ArchiveMove{
			Name: "Foo", From: "Other.md", To: "archive/2026/12/15/Foo.md",
		}, true),
		Entry("destination wrong prefix", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "other/2026/12/15/Foo.md",
		}, true),
		Entry("destination short path", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/12/Foo.md",
		}, true),
		Entry("destination extra segment", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/12/15/sub/Foo.md",
		}, true),
		Entry("destination filename mismatch", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/12/15/Other.md",
		}, true),
		Entry("destination escaping with dotdot", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/12/15/../Foo.md",
		}, true),
		Entry("destination short year", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/26/12/15/Foo.md",
		}, true),
		Entry("destination invalid month", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/13/15/Foo.md",
		}, true),
		Entry("destination invalid day", "Foo", ArchiveMove{
			Name: "Foo", From: "Foo.md", To: "archive/2026/12/40/Foo.md",
		}, true),
	)
})
