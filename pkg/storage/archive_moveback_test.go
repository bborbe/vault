// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/domain"
)

func writeArchiveMovebackFile(path, content string) {
	Expect(os.MkdirAll(filepath.Dir(path), 0o750)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
}

func archiveMovebackMatches(root, base string) []string {
	matches := make([]string, 0)
	Expect(filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == base {
			matches = append(matches, path)
		}
		return nil
	})).To(Succeed())
	return matches
}

var _ = Describe("TaskStorage Archive move-back on write", func() {
	var (
		ctx       context.Context
		vaultPath string
		store     TaskStorage
		archive   string
		live      string
	)

	BeforeEach(func() {
		ctx = context.Background()
		vaultPath = GinkgoT().TempDir()
		store = NewTaskStorage(&Config{TasksDir: "Tasks"})
		archive = filepath.Join(vaultPath, "Tasks", "archive", "2026", "12", "15", "Archived.md")
		live = filepath.Join(vaultPath, "Tasks", "Archived.md")
		writeArchiveMovebackFile(
			archive,
			"---\nstatus: completed\ntask_identifier: id-1\n---\n\narchived body\n",
		)
	})

	Context("Archive reopen moves file back", func() {
		It("Archive WriteTask moves the archived task to the live path", func() {
			task, err := store.FindTaskByName(ctx, vaultPath, "Archived")
			Expect(err).To(BeNil())
			Expect(task.FilePath).To(Equal(archive))

			Expect(task.SetField(ctx, "status", "in_progress")).To(Succeed())
			task.Content = domain.Content(
				"---\nstatus: completed\ntask_identifier: id-1\n---\n\nupdated body\n",
			)
			Expect(store.WriteTask(ctx, task)).To(Succeed())
			Expect(task.FilePath).To(Equal(live))

			content, err := os.ReadFile(live)
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("status: in_progress"))
			Expect(string(content)).To(ContainSubstring("updated body"))

			_, err = os.Stat(archive)
			Expect(os.IsNotExist(err)).To(BeTrue())

			matches := archiveMovebackMatches(vaultPath, "Archived.md")
			Expect(matches).To(Equal([]string{live}))
		})
	})

	Context("Archive live task unchanged", func() {
		It("Archive WriteTask leaves a live task at the live path", func() {
			liveTaskPath := filepath.Join(vaultPath, "Tasks", "Live.md")
			writeArchiveMovebackFile(
				liveTaskPath,
				"---\nstatus: next\ntask_identifier: id-live\n---\n\nlive body\n",
			)

			task, err := store.FindTaskByName(ctx, vaultPath, "Live")
			Expect(err).To(BeNil())
			Expect(task.FilePath).To(Equal(liveTaskPath))

			Expect(task.SetField(ctx, "status", "in_progress")).To(Succeed())
			Expect(store.WriteTask(ctx, task)).To(Succeed())
			Expect(task.FilePath).To(Equal(liveTaskPath))

			content, err := os.ReadFile(liveTaskPath)
			Expect(err).To(BeNil())
			Expect(string(content)).To(ContainSubstring("status: in_progress"))
			Expect(archiveMovebackMatches(vaultPath, "Live.md")).To(Equal([]string{liveTaskPath}))
		})
	})

	Context("Archive destination collision", func() {
		It("Archive WriteTask refuses when the live destination already exists", func() {
			task, err := store.FindTaskByName(ctx, vaultPath, "Archived")
			Expect(err).To(BeNil())

			writeArchiveMovebackFile(live, "---\nstatus: next\n---\n\nlive original\n")
			Expect(task.SetField(ctx, "status", "in_progress")).To(Succeed())

			err = store.WriteTask(ctx, task)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("already exists"))

			archivedContent, readErr := os.ReadFile(archive)
			Expect(readErr).To(BeNil())
			Expect(string(archivedContent)).To(ContainSubstring("archived body"))
			liveContent, readErr := os.ReadFile(live)
			Expect(readErr).To(BeNil())
			Expect(string(liveContent)).To(ContainSubstring("live original"))
		})
	})

	Context("Archive destination symlink", func() {
		It("Archive WriteTask refuses a symlink at the live destination", func() {
			task, err := store.FindTaskByName(ctx, vaultPath, "Archived")
			Expect(err).To(BeNil())

			target := filepath.Join(vaultPath, "target.md")
			writeArchiveMovebackFile(target, "target\n")
			Expect(os.Symlink(target, live)).To(Succeed())
			Expect(task.SetField(ctx, "status", "in_progress")).To(Succeed())

			err = store.WriteTask(ctx, task)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("symlink"))

			archivedContent, readErr := os.ReadFile(archive)
			Expect(readErr).To(BeNil())
			Expect(string(archivedContent)).To(ContainSubstring("archived body"))
		})
	})

	Context("Archive write failure", func() {
		It("Archive write failure leaves the archived page untouched", func() {
			if os.Geteuid() == 0 {
				Skip("root ignores directory permissions")
			}
			task, err := store.FindTaskByName(ctx, vaultPath, "Archived")
			Expect(err).To(BeNil())
			Expect(task.SetField(ctx, "status", "in_progress")).To(Succeed())

			tasksDir := filepath.Join(vaultPath, "Tasks")
			Expect(os.Chmod(tasksDir, 0o550)).To(Succeed())
			DeferCleanup(func() { _ = os.Chmod(tasksDir, 0o750) })

			Expect(store.WriteTask(ctx, task)).NotTo(Succeed())
			_, statErr := os.Stat(archive)
			Expect(statErr).To(BeNil())
			_, liveErr := os.Stat(live)
			Expect(os.IsNotExist(liveErr)).To(BeTrue())
		})
	})

	Context("Archive path derivation table", func() {
		DescribeTable("Archive move-back path derivation",
			func(filePath, tasksDir, wantLive string, wantOK, wantErr bool) {
				livePath, ok, err := archiveMoveBackPath(filePath, tasksDir)
				if wantErr {
					Expect(err).NotTo(BeNil())
					return
				}
				Expect(err).To(BeNil())
				Expect(ok).To(Equal(wantOK))
				Expect(livePath).To(Equal(wantLive))
			},
			Entry("Archive live path is untouched",
				"/vault/Tasks/Foo.md", "Tasks", "", false, false),
			Entry("Archive archived path maps to live",
				"/vault/Tasks/archive/2026/12/15/Foo.md", "Tasks",
				"/vault/Tasks/Foo.md", true, false),
			Entry("Archive dot base is rejected",
				"/vault/Tasks/archive/.", "Tasks", "", false, true),
			Entry("Archive dotdot base is rejected",
				"/vault/Tasks/archive/..", "Tasks", "", false, true),
			Entry("Archive trailing separator is rejected",
				"/vault/Tasks/archive/", "Tasks", "", false, true),
			Entry("Archive vault path containing the marker keeps the vault root",
				"/home/Tasks/archive/vault/Tasks/archive/2026/12/15/Foo.md", "Tasks",
				"/home/Tasks/archive/vault/Tasks/Foo.md", true, false),
			Entry("Archive nested tasks dir maps to live",
				"/vault/Projects/Tasks/archive/2026/12/15/Foo.md", "Projects/Tasks",
				"/vault/Projects/Tasks/Foo.md", true, false),
			Entry("Archive path outside tasks dir is untouched",
				"/vault/Other/archive/2026/12/15/Foo.md", "Tasks", "", false, false),
			Entry("Archive dotdot segment is cleaned before matching",
				"/vault/Tasks/archive/x/../Foo.md", "Tasks",
				"/vault/Tasks/Foo.md", true, false),
		)
	})
})
