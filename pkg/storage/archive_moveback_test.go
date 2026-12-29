// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"errors"
	"io/fs"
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
			Expect(store.WriteTask(ctx, vaultPath, task)).To(Succeed())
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
			Expect(store.WriteTask(ctx, vaultPath, task)).To(Succeed())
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

			err = store.WriteTask(ctx, vaultPath, task)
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

			err = store.WriteTask(ctx, vaultPath, task)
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

			Expect(store.WriteTask(ctx, vaultPath, task)).NotTo(Succeed())
			_, statErr := os.Stat(archive)
			Expect(statErr).To(BeNil())
			_, liveErr := os.Stat(live)
			Expect(os.IsNotExist(liveErr)).To(BeTrue())
		})
	})

	Context("Archive write status rule", func() {
		DescribeTable("Archive WriteTask decides move-back from the status being written",
			func(status string, wantArchived bool) {
				root := GinkgoT().TempDir()
				archivePath := filepath.Join(
					root, "Tasks", "archive", "2026", "12", "15", "Arch.md",
				)
				livePath := filepath.Join(root, "Tasks", "Arch.md")
				frontmatter := "---\n"
				if status != "" {
					frontmatter += "status: " + status + "\n"
				}
				frontmatter += "task_identifier: id-arch\n---\n\nold\n"
				writeArchiveMovebackFile(archivePath, frontmatter)
				task, err := store.FindTaskByName(ctx, root, "Arch")
				Expect(err).To(BeNil())
				Expect(task.FilePath).To(Equal(archivePath))
				Expect(task.SetField(ctx, "priority", "1")).To(Succeed())
				Expect(store.WriteTask(ctx, root, task)).To(Succeed())
				_, liveErr := os.Stat(livePath)
				_, archiveErr := os.Stat(archivePath)
				if wantArchived {
					Expect(os.IsNotExist(liveErr)).To(BeTrue())
					Expect(archiveErr).To(BeNil())
					Expect(task.FilePath).To(Equal(archivePath))
					return
				}
				Expect(liveErr).To(BeNil())
				Expect(os.IsNotExist(archiveErr)).To(BeTrue())
				Expect(task.FilePath).To(Equal(livePath))
			},
			Entry("completed stays archived", "completed", true),
			Entry("aborted stays archived", "aborted", true),
			Entry("in_progress moves back", "in_progress", false),
			Entry("next moves back", "next", false),
			Entry("backlog moves back", "backlog", false),
			Entry("hold moves back", "hold", false),
			Entry("missing status moves back", "", false),
			Entry("unknown status moves back", "weird", false),
		)
	})

	Context("Archive rollback safety", func() {
		It("Archive keeps the live copy when the archive copy is removed in between", func() {
			root := GinkgoT().TempDir()
			archivePath := filepath.Join(root, "Tasks", "archive", "2026", "12", "15", "Arch.md")
			livePath := filepath.Join(root, "Tasks", "Arch.md")
			writeArchiveMovebackFile(archivePath, "---\nstatus: completed\n---\n\nold\n")
			task := domain.NewTask(
				map[string]any{"status": "completed"},
				domain.FileMetadata{Name: "Arch", FilePath: archivePath},
				domain.Content(""),
			)
			remove := func(path string) error {
				// A concurrent cleanup removes the archive copy just before our remove.
				_ = os.Remove(path)
				return fs.ErrNotExist
			}

			Expect(WriteArchivedTaskBackForTest(
				ctx, task, livePath, []byte("new content"), remove,
			)).To(Succeed())
			Expect(task.FilePath).To(Equal(livePath))
			content, err := os.ReadFile(livePath)
			Expect(err).To(BeNil())
			Expect(string(content)).To(Equal("new content"))
			_, statErr := os.Stat(archivePath)
			Expect(os.IsNotExist(statErr)).To(BeTrue())
		})

		It(
			"Archive rolls back the live copy only when the archive copy is verified intact",
			func() {
				root := GinkgoT().TempDir()
				archivePath := filepath.Join(
					root,
					"Tasks",
					"archive",
					"2026",
					"12",
					"15",
					"Arch.md",
				)
				livePath := filepath.Join(root, "Tasks", "Arch.md")
				writeArchiveMovebackFile(archivePath, "---\nstatus: completed\n---\n\nold\n")
				task := domain.NewTask(
					map[string]any{"status": "completed"},
					domain.FileMetadata{Name: "Arch", FilePath: archivePath},
					domain.Content(""),
				)
				remove := func(path string) error {
					return &os.PathError{Op: "remove", Path: path, Err: fs.ErrPermission}
				}

				err := WriteArchivedTaskBackForTest(
					ctx,
					task,
					livePath,
					[]byte("new content"),
					remove,
				)
				Expect(err).NotTo(BeNil())
				_, statErr := os.Stat(livePath)
				Expect(os.IsNotExist(statErr)).To(BeTrue())
				got, readErr := os.ReadFile(archivePath)
				Expect(readErr).To(BeNil())
				Expect(string(got)).To(Equal("---\nstatus: completed\n---\n\nold\n"))
			},
		)

		It("Archive keeps the live copy when the archive copy cannot be verified", func() {
			root := GinkgoT().TempDir()
			archivePath := filepath.Join(root, "Tasks", "archive", "2026", "12", "15", "Arch.md")
			livePath := filepath.Join(root, "Tasks", "Arch.md")
			writeArchiveMovebackFile(archivePath, "---\nstatus: completed\n---\n\nold\n")
			task := domain.NewTask(
				map[string]any{"status": "completed"},
				domain.FileMetadata{Name: "Arch", FilePath: archivePath},
				domain.Content(""),
			)
			remove := func(path string) error {
				// The archived copy changed before our remove failed: never delete the
				// live copy because the other copy is not verified to hold the old content.
				_ = os.WriteFile(path, []byte("changed"), 0o600)
				return errors.New("remove failed")
			}

			err := WriteArchivedTaskBackForTest(ctx, task, livePath, []byte("new content"), remove)
			Expect(err).NotTo(BeNil())
			got, readErr := os.ReadFile(livePath)
			Expect(readErr).To(BeNil())
			Expect(string(got)).To(Equal("new content"))
		})
	})

	Context("Archive vault path containing the marker", func() {
		It(
			"Archive WriteTask keeps a live page and moves an archived page in such a vault",
			func() {
				root := GinkgoT().TempDir()
				markerVault := filepath.Join(root, "Tasks", "archive", "vault")
				markerStore := NewTaskStorage(&Config{TasksDir: "Tasks"})
				livePath := filepath.Join(markerVault, "Tasks", "Live.md")
				archivedPath := filepath.Join(
					markerVault, "Tasks", "archive", "2026", "12", "15", "Arch.md",
				)
				nestedPath := filepath.Join(markerVault, "Tasks", "sub", "Nested.md")
				writeArchiveMovebackFile(
					livePath,
					"---\nstatus: next\ntask_identifier: id-live\n---\n\nlive body\n",
				)
				writeArchiveMovebackFile(
					archivedPath,
					"---\nstatus: completed\ntask_identifier: id-arch\n---\n\narchived body\n",
				)
				writeArchiveMovebackFile(
					nestedPath,
					"---\nstatus: next\ntask_identifier: id-nested\n---\n\nnested body\n",
				)

				liveTask, err := markerStore.FindTaskByName(ctx, markerVault, "Live")
				Expect(err).To(BeNil())
				Expect(liveTask.FilePath).To(Equal(livePath))
				Expect(liveTask.SetField(ctx, "status", "in_progress")).To(Succeed())
				Expect(markerStore.WriteTask(ctx, markerVault, liveTask)).To(Succeed())
				liveContent, err := os.ReadFile(livePath)
				Expect(err).To(BeNil())
				Expect(string(liveContent)).To(ContainSubstring("status: in_progress"))
				Expect(archiveMovebackMatches(markerVault, "Live.md")).To(Equal([]string{livePath}))

				archivedTask, err := markerStore.FindTaskByName(ctx, markerVault, "Arch")
				Expect(err).To(BeNil())
				Expect(archivedTask.FilePath).To(Equal(archivedPath))
				Expect(archivedTask.SetField(ctx, "status", "in_progress")).To(Succeed())
				Expect(markerStore.WriteTask(ctx, markerVault, archivedTask)).To(Succeed())
				Expect(
					archivedTask.FilePath,
				).To(Equal(filepath.Join(markerVault, "Tasks", "Arch.md")))
				Expect(archiveMovebackMatches(markerVault, "Arch.md")).To(Equal(
					[]string{filepath.Join(markerVault, "Tasks", "Arch.md")},
				))

				nestedTask := domain.NewTask(
					map[string]any{"status": "next", "task_identifier": "id-nested"},
					domain.FileMetadata{Name: "Nested", FilePath: nestedPath},
					domain.Content(
						"---\nstatus: next\ntask_identifier: id-nested\n---\n\nnested body\n",
					),
				)
				Expect(markerStore.WriteTask(ctx, markerVault, nestedTask)).To(Succeed())
				Expect(nestedTask.FilePath).To(Equal(nestedPath))
				nestedContent, err := os.ReadFile(nestedPath)
				Expect(err).To(BeNil())
				Expect(string(nestedContent)).To(ContainSubstring("nested body"))
			},
		)
	})

	Context("Archive path derivation table", func() {
		DescribeTable("Archive move-back path derivation",
			func(vaultPath, filePath, tasksDir, wantLive string, wantOK bool) {
				livePath, ok, err := archiveMoveBackPath(ctx, vaultPath, filePath, tasksDir)
				Expect(err).To(BeNil())
				Expect(ok).To(Equal(wantOK))
				Expect(livePath).To(Equal(wantLive))
			},
			Entry("Archive live path is untouched",
				"/vault", "/vault/Tasks/Foo.md", "Tasks", "", false),
			Entry("Archive archived path maps to live",
				"/vault", "/vault/Tasks/archive/2026/12/15/Foo.md", "Tasks",
				"/vault/Tasks/Foo.md", true),
			Entry("Archive live task in a vault path containing the marker is untouched",
				"/vault/Tasks/archive/vault", "/vault/Tasks/archive/vault/Tasks/Live.md", "Tasks",
				"", false),
			Entry("Archive archived task in a vault path containing the marker maps to live",
				"/vault/Tasks/archive/vault",
				"/vault/Tasks/archive/vault/Tasks/archive/2026/12/15/Foo.md", "Tasks",
				"/vault/Tasks/archive/vault/Tasks/Foo.md", true),
			Entry("Archive nested live folder is untouched",
				"/vault", "/vault/Tasks/sub/Foo.md", "Tasks", "", false),
			Entry("Archive nested archive folder is untouched",
				"/vault", "/vault/Tasks/archive/2026/12/15/sub/Foo.md", "Tasks", "", false),
			Entry("Archive archive path with a short date is untouched",
				"/vault", "/vault/Tasks/archive/2026/12/Foo.md", "Tasks", "", false),
			Entry("Archive archive path with a non-numeric date is untouched",
				"/vault", "/vault/Tasks/archive/2026/ab/15/Foo.md", "Tasks", "", false),
			Entry("Archive archive path with a non-md name is untouched",
				"/vault", "/vault/Tasks/archive/2026/12/15/Foo.txt", "Tasks", "", false),
			Entry("Archive path outside tasks dir is untouched",
				"/vault", "/vault/Other/archive/2026/12/15/Foo.md", "Tasks", "", false),
			Entry("Archive path outside vault is untouched",
				"/vault", "/elsewhere/Tasks/archive/2026/12/15/Foo.md", "Tasks", "", false),
			Entry("Archive nested tasks dir maps to live",
				"/vault", "/vault/Projects/Tasks/archive/2026/12/15/Foo.md", "Projects/Tasks",
				"/vault/Projects/Tasks/Foo.md", true),
		)
	})
})
