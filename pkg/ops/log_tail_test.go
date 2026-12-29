// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/ops"
)

type countingLogFile struct {
	*os.File
	read int64
}

func (c *countingLogFile) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.File.ReadAt(p, off)
	c.read += int64(n)
	return n, err
}

func (c *countingLogFile) Read(p []byte) (int, error) {
	n, err := c.File.Read(p)
	c.read += int64(n)
	return n, err
}

func countingLogOpener(counting **countingLogFile) ops.LogFileOpenFunc {
	return func(path string) (ops.LogFile, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		*counting = &countingLogFile{File: f}
		return *counting, nil
	}
}

func logTailVault(vaultPath string) *config.Vault {
	return &config.Vault{Path: vaultPath}
}

var _ = Describe("Log tail", func() {
	var (
		ctx       context.Context
		vaultPath string
		vault     *config.Vault
		logPath   string
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = GinkgoT().TempDir()
		vault = logTailVault(vaultPath)
		path, err := ops.LogPath(ctx, vaultPath, ops.PageTypeTopic, "My Topic")
		Expect(err).To(BeNil())
		logPath = path
	})

	writeLog := func(content string) {
		Expect(logWriteFile(logPath, content)).To(BeNil())
	}

	It("reads only the end of a 50 MB log and returns the newest 20 entries", func() {
		Expect(os.MkdirAll(filepath.Dir(logPath), 0750)).To(BeNil())
		f, err := os.Create(logPath)
		Expect(err).To(BeNil())
		w := bufio.NewWriterSize(f, 1<<20)
		const targetSize = 50 * 1024 * 1024
		padding := strings.Repeat("x", 1024)
		written := 0
		last20 := make([]string, 0, 20)
		for i := 0; written < targetSize; i++ {
			entry := fmt.Sprintf("- 2026-01-01 — entry %06d %s", i, padding)
			_, err := fmt.Fprintln(w, entry)
			Expect(err).To(BeNil())
			written += len(entry) + 1
			if len(last20) == 20 {
				last20 = last20[1:]
			}
			last20 = append(last20, entry)
		}
		Expect(w.Flush()).To(BeNil())
		Expect(f.Close()).To(BeNil())

		var counting *countingLogFile
		op := ops.NewLogTailOperationWithOpen(countingLogOpener(&counting))
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 20)
		Expect(err).To(BeNil())
		Expect(entries).To(Equal(last20))
		Expect(counting.read).To(BeNumerically("<=", 262144))
	})

	It("drops a partial entry cut at the window start", func() {
		Expect(os.MkdirAll(filepath.Dir(logPath), 0750)).To(BeNil())
		f, err := os.Create(logPath)
		Expect(err).To(BeNil())
		w := bufio.NewWriterSize(f, 1<<20)

		generated := make(map[string]struct{})
		writeEntry := func(entry string) {
			_, err := fmt.Fprintln(w, entry)
			Expect(err).To(BeNil())
			generated[entry] = struct{}{}
		}

		// Fill the beginning so the long straddling entry starts well inside the file.
		for i := 0; i < 4000; i++ {
			writeEntry(fmt.Sprintf("- 2026-01-01 — prefix %06d", i))
		}
		longEntry := "- 2026-01-01 — " + strings.Repeat("L", 1000)
		writeEntry(longEntry)

		// Trailing entries are ~1000 bytes each so fewer than 1000 entries fit in
		// the window and the tail must spend its whole byte budget. Their total
		// length puts the window start in the middle of longEntry.
		trailingTarget := 262140 - len(longEntry)/2
		trailingWritten := 0
		for i := 0; trailingWritten < trailingTarget; i++ {
			text := fmt.Sprintf("trailing %04d ", i) + strings.Repeat("t", 900)
			entry := "- 2026-01-01 — " + text
			writeEntry(entry)
			trailingWritten += len(entry) + 1
		}
		Expect(w.Flush()).To(BeNil())
		Expect(f.Close()).To(BeNil())

		var counting *countingLogFile
		op := ops.NewLogTailOperationWithOpen(countingLogOpener(&counting))
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 1000)
		Expect(err).To(BeNil())
		Expect(entries).NotTo(BeEmpty())
		for _, entry := range entries {
			Expect(entry).To(MatchRegexp(`^- \d{4}-\d{2}-\d{2} — `))
			_, ok := generated[entry]
			Expect(ok).To(BeTrue(), "unexpected entry %q", entry)
		}
		Expect(counting.read).To(BeNumerically("<=", 262144))
	})

	It("returns an empty list for a missing log file", func() {
		op := ops.NewLogTailOperation()
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 5)
		Expect(err).To(BeNil())
		Expect(entries).NotTo(BeNil())
		Expect(entries).To(BeEmpty())
	})

	It("returns the entries found when the window holds fewer than n", func() {
		writeLog("- 2026-01-01 — first\n- 2026-01-02 — second\n- 2026-01-03 — third\n")
		op := ops.NewLogTailOperation()
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 10)
		Expect(err).To(BeNil())
		Expect(entries).To(Equal([]string{
			"- 2026-01-01 — first",
			"- 2026-01-02 — second",
			"- 2026-01-03 — third",
		}))
	})

	It("returns entries oldest to newest", func() {
		writeLog("- 2026-01-01 — first\n- 2026-01-02 — second\n- 2026-01-03 — third\n")
		op := ops.NewLogTailOperation()
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 2)
		Expect(err).To(BeNil())
		Expect(entries).To(Equal([]string{
			"- 2026-01-02 — second",
			"- 2026-01-03 — third",
		}))
	})

	It("recognises dated heading entries as well as dated bullets", func() {
		writeLog("- 2026-01-02 — bullet entry\n## 2026-01-03 — heading entry\n")
		op := ops.NewLogTailOperation()
		entries, err := op.Tail(ctx, vault, ops.PageTypeTopic, "My Topic", 10)
		Expect(err).To(BeNil())
		Expect(entries).To(Equal([]string{
			"- 2026-01-02 — bullet entry",
			"## 2026-01-03 — heading entry",
		}))
	})
})
