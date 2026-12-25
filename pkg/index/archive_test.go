// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package index_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/index"
	"github.com/bborbe/vault/pkg/storage"
)

// Compile-time check: PageIndex satisfies storage.PageStorage, including
// ListArchivedPages.
var _ storage.PageStorage = index.PageIndex(nil)

var _ = Describe("PageIndex Archive listing", func() {
	It("Archive ListArchivedPages returns the archived page", func() {
		ctx := context.Background()
		vaultDir := GinkgoT().TempDir()
		archiveDir := filepath.Join(vaultDir, equivalenceFolder, "archive", "2026", "12", "15")
		Expect(os.MkdirAll(archiveDir, 0o750)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(archiveDir, "Archived.md"),
			[]byte("---\nstatus: completed\n---\n# Archived\n"),
			0o600,
		)).To(Succeed())

		pages, err := newEquivalenceIndex().ListArchivedPages(ctx, vaultDir, equivalenceFolder)
		Expect(err).NotTo(HaveOccurred())
		Expect(pages).To(HaveLen(1))
		Expect(pages[0].Name).To(Equal("Archived"))
	})
})
