// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage_test

import (
	"bytes"
	"context"
	stderrors "errors"
	"log/slog"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/storage"
)

var _ = Describe("pageStorage.ListArchivedPages Archive behavior", func() {
	var (
		ctx       context.Context
		vaultPath string
		store     storage.PageStorage
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = GinkgoT().TempDir()
		store = storage.NewPageStorage(storage.DefaultConfig())
	})

	Context("Archive missing directory", func() {
		It("Archive missing archive directory returns empty list and no error", func() {
			pages, err := store.ListArchivedPages(ctx, vaultPath, "Tasks")
			Expect(err).To(BeNil())
			Expect(pages).To(BeEmpty())
		})
	})

	Context("Archive two pages", func() {
		It("Archive lists both archived pages with their stems", func() {
			dir := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15")
			Expect(os.MkdirAll(dir, 0o750)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived A.md"),
				[]byte("---\nstatus: completed\n---\n# Archived A\n"),
				0o600,
			)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived B.md"),
				[]byte("---\nstatus: completed\n---\n# Archived B\n"),
				0o600,
			)).To(Succeed())

			pages, err := store.ListArchivedPages(ctx, vaultPath, "Tasks")
			Expect(err).To(BeNil())
			Expect(pages).To(HaveLen(2))
			names := []string{pages[0].Name, pages[1].Name}
			Expect(names).To(ConsistOf("Archived A", "Archived B"))
			paths := []string{pages[0].FilePath, pages[1].FilePath}
			Expect(paths).To(ConsistOf(
				filepath.Join(dir, "Archived A.md"),
				filepath.Join(dir, "Archived B.md"),
			))
		})
	})

	Context("Archive malformed page", func() {
		It("Archive skips an unreadable archived page with a warning", func() {
			logBuf := &bytes.Buffer{}
			prevLogger := slog.Default()
			slog.SetDefault(
				slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelWarn})),
			)
			defer slog.SetDefault(prevLogger)

			dir := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15")
			Expect(os.MkdirAll(dir, 0o750)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived Healthy.md"),
				[]byte("---\nstatus: completed\n---\n# Archived Healthy\n"),
				0o600,
			)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived Broken.md"),
				[]byte(duplicateKeyPage(2)),
				0o600,
			)).To(Succeed())

			pages, err := store.ListArchivedPages(ctx, vaultPath, "Tasks")
			Expect(err).To(BeNil())
			Expect(pages).To(HaveLen(1))
			Expect(pages[0].Name).To(Equal("Archived Healthy"))
			Expect(logBuf.String()).To(ContainSubstring("skipping unreadable page"))
			Expect(logBuf.String()).To(ContainSubstring("Archived Broken.md"))
		})
	})

	Context("Archive unreadable subdirectory", func() {
		It("Archive returns an error when an archive subdirectory cannot be read", func() {
			if os.Geteuid() == 0 {
				Skip("root ignores directory permissions")
			}
			dir := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15")
			Expect(os.MkdirAll(dir, 0o750)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived.md"),
				[]byte("---\nstatus: completed\n---\n# Archived\n"),
				0o600,
			)).To(Succeed())
			Expect(os.Chmod(dir, 0o000)).To(Succeed())
			DeferCleanup(func() { _ = os.Chmod(dir, 0o750) })

			_, err := store.ListArchivedPages(ctx, vaultPath, "Tasks")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("walk archive directory"))
		})
	})

	Context("Archive cancelled context", func() {
		It("Archive cancelled context returns the context error", func() {
			dir := filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15")
			Expect(os.MkdirAll(dir, 0o750)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "Archived.md"),
				[]byte("---\nstatus: completed\n---\n# Archived\n"),
				0o600,
			)).To(Succeed())

			cancelled, cancel := context.WithCancel(ctx)
			cancel()
			_, err := store.ListArchivedPages(cancelled, vaultPath, "Tasks")
			Expect(err).To(HaveOccurred())
			Expect(stderrors.Is(err, context.Canceled)).To(BeTrue())
		})
	})

	Context("Archive ListPages excludes archive", func() {
		It("Archive ListPages returns only the live top-level pages", func() {
			Expect(
				os.MkdirAll(
					filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15"),
					0o750,
				),
			).
				To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(vaultPath, "Tasks", "Live.md"),
				[]byte("---\nstatus: next\n---\n# Live\n"),
				0o600,
			)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15", "Archived.md"),
				[]byte("---\nstatus: completed\n---\n# Archived\n"),
				0o600,
			)).To(Succeed())

			pages, err := store.ListPages(ctx, vaultPath, "Tasks")
			Expect(err).To(BeNil())
			Expect(pages).To(HaveLen(1))
			Expect(pages[0].Name).To(Equal("Live"))
		})
	})
})
