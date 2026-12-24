// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage_test

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/storage"
)

// legacyFrontmatterRegex is the expression splitFrontmatter replaced. It is kept
// here only as the oracle the byte scan must agree with on every input.
var legacyFrontmatterRegex = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n(.*)$`)

// expectSplitMatchesLegacy asserts that both split forms agree with the legacy
// regexp on content: same ok, same block, same body.
func expectSplitMatchesLegacy(content string) {
	matches := legacyFrontmatterRegex.FindStringSubmatch(content)
	wantOK := matches != nil
	var wantBlock, wantBody string
	if wantOK {
		wantBlock, wantBody = matches[1], matches[2]
	}

	block, body, ok := storage.SplitFrontmatterStringForTest(content)
	Expect(ok).To(Equal(wantOK), "string ok for %q", content)
	Expect(block).To(Equal(wantBlock), "string block for %q", content)
	Expect(body).To(Equal(wantBody), "string body for %q", content)

	blockBytes, bodyBytes, okBytes := storage.SplitFrontmatterForTest([]byte(content))
	Expect(okBytes).To(Equal(wantOK), "bytes ok for %q", content)
	Expect(string(blockBytes)).To(Equal(wantBlock), "bytes block for %q", content)
	Expect(string(bodyBytes)).To(Equal(wantBody), "bytes body for %q", content)
}

var _ = Describe("splitFrontmatter", func() {
	DescribeTable(
		"agrees with the legacy frontmatter regexp",
		func(content string, wantOK bool) {
			_, _, ok := storage.SplitFrontmatterStringForTest(content)
			Expect(ok).To(Equal(wantOK))
			expectSplitMatchesLegacy(content)
		},
		Entry("normal page", "---\nstatus: next\nphase: todo\n---\nTags: [[Task]]\n\nbody\n", true),
		Entry("no frontmatter", "Tags: [[Task]]\n\nbody\n", false),
		Entry("empty content", "", false),
		Entry("empty block, blank line before close", "---\n\n---\nbody\n", true),
		Entry("empty block, close directly after open", "---\n---\nbody\n", false),
		Entry("empty body", "---\nstatus: next\n---\n", true),
		Entry("close without trailing newline", "---\nstatus: next\n---", false),
		Entry("open without close", "---\nstatus: next\nbody\n", false),
		Entry("--- lines inside the body", "---\na: 1\n---\nbody\n---\nmore\n---\nend\n", true),
		Entry("first close wins", "---\na: 1\n---\nb: 2\n---\n", true),
		Entry(
			"close marker with trailing text is not a close",
			"---\na: 1\n---x\nb: 2\n---\nbody\n",
			true,
		),
		Entry("CRLF line endings", "---\r\nstatus: next\r\n---\r\nbody\r\n", false),
		Entry("CRLF inside an LF frame", "---\nstatus: next\r\n---\nbody\r\n", true),
		Entry("leading BOM", "\xef\xbb\xbf---\nstatus: next\n---\nbody\n", false),
		Entry("leading blank line", "\n---\nstatus: next\n---\nbody\n", false),
		Entry("indented open", " ---\nstatus: next\n---\nbody\n", false),
		Entry("four dashes open", "----\nstatus: next\n---\nbody\n", false),
		Entry("invalid UTF-8 in block and body", "---\na: \xff\xfe\n---\nbody \xc3\x28\n", true),
		Entry("NUL bytes in body", "---\na: 1\n---\nbo\x00dy\n", true),
	)

	It("agrees with the legacy frontmatter regexp on generated inputs", func() {
		// Fragments chosen to hit every boundary the two implementations could
		// disagree on: the open and close markers, partial markers, CR, and text.
		fragments := []string{
			"---",
			"\n",
			"---\n",
			"\n---\n",
			"-",
			"\r",
			"\r\n",
			"a",
			"key: v",
			" ",
			"\xff",
		}
		rng := rand.New(
			rand.NewSource(1),
		) // #nosec G404 -- deterministic test input, not security sensitive
		for i := 0; i < 20000; i++ {
			parts := make([]string, rng.Intn(9))
			for j := range parts {
				parts[j] = fragments[rng.Intn(len(fragments))]
			}
			expectSplitMatchesLegacy(strings.Join(parts, ""))
		}
	})
})

// benchmarkPage is a page shaped like a vault task: a short frontmatter block
// followed by a long markdown body, which is where the legacy regexp spent its time.
var benchmarkPage = []byte(
	"---\nstatus: in_progress\nphase: execution\nassignee: bborbe\n---\nTags: [[Task]]\n\n" +
		strings.Repeat("- [ ] a subtask line with some words in it\n", 300),
)

// BenchmarkSplitFrontmatter measures the byte-scan split on benchmarkPage.
func BenchmarkSplitFrontmatter(b *testing.B) {
	b.SetBytes(int64(len(benchmarkPage)))
	for i := 0; i < b.N; i++ {
		storage.SplitFrontmatterForTest(benchmarkPage)
	}
}

// BenchmarkLegacyFrontmatterRegex measures the replaced regexp on the same page,
// as the baseline BenchmarkSplitFrontmatter is compared against.
func BenchmarkLegacyFrontmatterRegex(b *testing.B) {
	b.SetBytes(int64(len(benchmarkPage)))
	for i := 0; i < b.N; i++ {
		legacyFrontmatterRegex.FindSubmatch(benchmarkPage)
	}
}
