// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

func writeCheckNameFile(path, content string) {
	Expect(os.MkdirAll(filepath.Dir(path), 0o750)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
}

var _ = Describe("TaskCheckNameOperation Archive collision checks", func() {
	var (
		ctx       context.Context
		vaultPath string
		op        ops.TaskCheckNameOperation
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = GinkgoT().TempDir()
		Expect(os.MkdirAll(filepath.Join(vaultPath, "Tasks"), 0o750)).To(Succeed())
		Expect(os.MkdirAll(
			filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15"),
			0o750,
		)).To(Succeed())
		op = ops.NewTaskCheckNameOperation()
	})

	Context("Archive free name", func() {
		It("Archive free name reports not found", func() {
			result, err := op.Execute(ctx, vaultPath, "Tasks", "Free")
			Expect(err).To(BeNil())
			Expect(result.Name).To(Equal("Free"))
			Expect(result.Found).To(BeFalse())
			Expect(result.ExistingPath).To(BeEmpty())
		})
	})

	Context("Archive live exact name", func() {
		It("Archive live exact name reports the live path", func() {
			livePath := filepath.Join(vaultPath, "Tasks", "Live Task.md")
			writeCheckNameFile(livePath, "---\nstatus: next\n---\n")

			result, err := op.Execute(ctx, vaultPath, "Tasks", "Live Task")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeTrue())
			Expect(result.ExistingPath).To(Equal(livePath))
		})
	})

	Context("Archive archived exact name", func() {
		It("Archive archived exact name reports the archive path", func() {
			archivePath := filepath.Join(
				vaultPath, "Tasks", "archive", "2026", "12", "15", "Archived Task.md",
			)
			writeCheckNameFile(archivePath, "---\nstatus: completed\n---\n")

			result, err := op.Execute(ctx, vaultPath, "Tasks", "Archived Task")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeTrue())
			Expect(result.ExistingPath).To(Equal(archivePath))
		})
	})

	Context("Archive trailing md suffix", func() {
		It("Archive Foo.md and Foo both hit the same page", func() {
			livePath := filepath.Join(vaultPath, "Tasks", "Foo.md")
			writeCheckNameFile(livePath, "---\nstatus: next\n---\n")

			withoutSuffix, err := op.Execute(ctx, vaultPath, "Tasks", "Foo")
			Expect(err).To(BeNil())
			Expect(withoutSuffix.Found).To(BeTrue())
			Expect(withoutSuffix.ExistingPath).To(Equal(livePath))

			withSuffix, err := op.Execute(ctx, vaultPath, "Tasks", "Foo.md")
			Expect(err).To(BeNil())
			Expect(withSuffix.Found).To(BeTrue())
			Expect(withSuffix.ExistingPath).To(Equal(livePath))
		})
	})

	Context("Archive identifier matching live task", func() {
		It("Archive task_identifier matching a live task is found", func() {
			livePath := filepath.Join(vaultPath, "Tasks", "Live Identifier.md")
			writeCheckNameFile(livePath, "---\ntask_identifier: id-live\nstatus: next\n---\n")

			result, err := op.Execute(ctx, vaultPath, "Tasks", "id-live")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeTrue())
			Expect(result.ExistingPath).To(Equal(livePath))
		})
	})

	Context("Archive identifier matching archived task", func() {
		It("Archive task_identifier matching an archived task is found", func() {
			archivePath := filepath.Join(
				vaultPath, "Tasks", "archive", "2026", "12", "15", "Archived Identifier.md",
			)
			writeCheckNameFile(
				archivePath,
				"---\ntask_identifier: id-archived\nstatus: completed\n---\n",
			)

			result, err := op.Execute(ctx, vaultPath, "Tasks", "id-archived")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeTrue())
			Expect(result.ExistingPath).To(Equal(archivePath))
		})
	})

	Context("Archive substring only name", func() {
		It("Archive name that is only a substring is not found", func() {
			writeCheckNameFile(
				filepath.Join(vaultPath, "Tasks", "Foo Bar.md"),
				"---\nstatus: next\n---\n",
			)

			result, err := op.Execute(ctx, vaultPath, "Tasks", "Foo")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeFalse())
			Expect(result.ExistingPath).To(BeEmpty())
		})
	})

	Context("Archive invalid name", func() {
		DescribeTable("Archive invalid names are rejected",
			func(name string) {
				result, err := op.Execute(ctx, vaultPath, "Tasks", name)
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring("invalid task name"))
				Expect(result.Found).To(BeFalse())
			},
			Entry("Archive slash in name", "a/b"),
			Entry("Archive backslash in name", `a\b`),
			Entry("Archive dotdot name", ".."),
			Entry("Archive dot name", "."),
			Entry("Archive empty name", ""),
		)
	})

	Context("Archive missing archive directory", func() {
		It("Archive missing archive directory reports free name", func() {
			emptyVault := GinkgoT().TempDir()
			Expect(os.MkdirAll(filepath.Join(emptyVault, "Tasks"), 0o750)).To(Succeed())

			result, err := op.Execute(ctx, emptyVault, "Tasks", "Free")
			Expect(err).To(BeNil())
			Expect(result.Found).To(BeFalse())
			Expect(result.ExistingPath).To(BeEmpty())
		})
	})
})
