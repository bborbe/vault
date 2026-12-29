// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package config_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/config"
)

var _ = Describe("Log config", func() {
	var (
		ctx        context.Context
		tempDir    string
		configPath string
	)

	writeConfig := func(data string) config.Loader {
		Expect(os.WriteFile(configPath, []byte(data), 0600)).To(Succeed())
		return config.NewLoader(configPath)
	}

	loadVault := func(data string) config.Vault {
		loader := writeConfig(data)
		cfg, err := loader.Load(ctx)
		Expect(err).To(BeNil())
		vault, ok := cfg.Vaults["main"]
		Expect(ok).To(BeTrue())
		return vault
	}

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		tempDir, err = os.MkdirTemp("", "vault-log-config-test-*")
		Expect(err).To(BeNil())
		configPath = filepath.Join(tempDir, "config.yaml")
	})

	AfterEach(func() {
		_ = os.RemoveAll(tempDir)
	})

	It("loads off when the log block is absent", func() {
		vault := loadVault(`vaults:
  main:
    name: main
    path: /vault/main
`)
		Expect(vault.Log).To(BeNil())
		Expect(vault.GetLogMoveTopics()).To(BeFalse())
		Expect(vault.GetLogMoveGoals()).To(BeFalse())
		Expect(vault.GetLogMoveTasks()).To(BeFalse())
	})

	It("loads off when the log block is empty", func() {
		vault := loadVault(`vaults:
  main:
    name: main
    path: /vault/main
    log:
`)
		Expect(vault.GetLogMoveTopics()).To(BeFalse())
		Expect(vault.GetLogMoveGoals()).To(BeFalse())
		Expect(vault.GetLogMoveTasks()).To(BeFalse())
	})

	It("switches on topics only", func() {
		vault := loadVault(`vaults:
  main:
    name: main
    path: /vault/main
    log:
      move:
        topics: true
`)
		Expect(vault.GetLogMoveTopics()).To(BeTrue())
		Expect(vault.GetLogMoveGoals()).To(BeFalse())
		Expect(vault.GetLogMoveTasks()).To(BeFalse())
	})

	It("switches on goals only", func() {
		vault := loadVault(`vaults:
  main:
    name: main
    path: /vault/main
    log:
      move:
        goals: true
`)
		Expect(vault.GetLogMoveTopics()).To(BeFalse())
		Expect(vault.GetLogMoveGoals()).To(BeTrue())
		Expect(vault.GetLogMoveTasks()).To(BeFalse())
	})

	It("switches on tasks only", func() {
		vault := loadVault(`vaults:
  main:
    name: main
    path: /vault/main
    log:
      move:
        tasks: true
`)
		Expect(vault.GetLogMoveTopics()).To(BeFalse())
		Expect(vault.GetLogMoveGoals()).To(BeFalse())
		Expect(vault.GetLogMoveTasks()).To(BeTrue())
	})
})
