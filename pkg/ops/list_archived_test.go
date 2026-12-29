// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
)

var _ = Describe("ListOperation Archive listing", func() {
	var (
		ctx          context.Context
		pageStorage  *mocks.PageStorage
		vaultPath    string
		livePage     *domain.Page
		archivedPage *domain.Page
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = "/vault"
		pageStorage = &mocks.PageStorage{}

		livePage = domain.NewPage(
			map[string]any{"status": "next"},
			domain.FileMetadata{Name: "Live", FilePath: "/vault/Tasks/Live.md"},
			domain.Content(""),
		)
		archivedPage = domain.NewPage(
			map[string]any{"status": "completed"},
			domain.FileMetadata{
				Name:     "Name",
				FilePath: "/vault/Tasks/archive/2026/12/15/Name.md",
			},
			domain.Content(""),
		)

		pageStorage.ListPagesReturns([]*domain.Page{livePage}, nil)
		pageStorage.ListArchivedPagesReturns([]*domain.Page{archivedPage}, nil)
	})

	Context("Archive listing with archived=false", func() {
		It("Archive listing calls ListPages and returns only the live page", func() {
			items, err := ops.NewListOperation(pageStorage).Execute(
				ctx, vaultPath, "vault", "Tasks", nil, false, "", "", false,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(pageStorage.ListPagesCallCount()).To(Equal(1))
			Expect(pageStorage.ListArchivedPagesCallCount()).To(Equal(0))
			Expect(items).To(HaveLen(1))
			Expect(items[0].Name).To(Equal("Live"))
			Expect(items[0].ArchivePath).To(BeEmpty())
		})
	})

	Context("Archive listing with archived=true", func() {
		It(
			"Archive listing calls ListArchivedPages and includes the completed archived page",
			func() {
				items, err := ops.NewListOperation(pageStorage).Execute(
					ctx, vaultPath, "vault", "Tasks", nil, false, "", "", true,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(pageStorage.ListArchivedPagesCallCount()).To(Equal(1))
				Expect(pageStorage.ListPagesCallCount()).To(Equal(0))
				Expect(items).To(HaveLen(1))
				Expect(items[0].Name).To(Equal("Name"))
				Expect(items[0].Status).To(Equal("completed"))
				Expect(items[0].ArchivePath).To(Equal("Tasks/archive/2026/12/15/Name.md"))
			},
		)
	})
})
