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
	"github.com/bborbe/vault/pkg/storage"
)

var _ = Describe("EnsureAllTaskIdentifiersOperation archived pages", func() {
	It("writes an archived task in place without moving it to the live folder", func() {
		ctx := context.Background()
		vaultPath := GinkgoT().TempDir()
		archivePath := filepath.Join(
			vaultPath, "Tasks", "archive", "2026", "12", "15", "Archived.md",
		)
		Expect(os.MkdirAll(filepath.Dir(archivePath), 0o750)).To(Succeed())
		Expect(os.WriteFile(
			archivePath,
			[]byte("---\nstatus: completed\ncompleted_date: 2026-12-15\n---\n# Archived\n"),
			0o600,
		)).To(Succeed())

		store := storage.NewTaskStorage(storage.DefaultConfig())
		op := ops.NewEnsureAllTaskIdentifiersOperation(store)
		result, err := op.Execute(ctx, vaultPath)
		Expect(err).To(Succeed())
		Expect(result.ModifiedFiles).To(Equal([]string{archivePath}))

		_, liveErr := os.Stat(filepath.Join(vaultPath, "Tasks", "Archived.md"))
		Expect(os.IsNotExist(liveErr)).To(BeTrue())
		content, readErr := os.ReadFile(archivePath)
		Expect(readErr).To(Succeed())
		Expect(string(content)).To(ContainSubstring("task_identifier:"))
	})
})
