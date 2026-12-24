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

var _ = Describe("Archive config", func() {
	var (
		ctx        context.Context
		tempDir    string
		configPath string
	)

	writeConfig := func(data string) config.Loader {
		Expect(os.WriteFile(configPath, []byte(data), 0600)).To(Succeed())
		return config.NewLoader(configPath)
	}

	BeforeEach(func() {
		ctx = context.Background()
		var err error
		tempDir, err = os.MkdirTemp("", "vault-archive-config-test-*")
		Expect(err).To(BeNil())
		configPath = filepath.Join(tempDir, "config.yaml")
	})

	AfterEach(func() {
		_ = os.RemoveAll(tempDir)
	})

	Context("Archive absent block", func() {
		It("Archive loads off when the block is absent", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
`)
			cfg, err := loader.Load(ctx)
			Expect(err).To(BeNil())
			Expect(cfg.Vaults["main"].Archive).To(BeNil())
		})
	})

	Context("Archive disabled", func() {
		It("Archive loads off with no after_days", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
    archive:
      enabled: false
`)
			cfg, err := loader.Load(ctx)
			Expect(err).To(BeNil())
			Expect(cfg.Vaults["main"].Archive).NotTo(BeNil())
			Expect(cfg.Vaults["main"].Archive.Enabled).To(BeFalse())
		})
	})

	Context("Archive enabled valid", func() {
		It("Archive loads enabled with after_days", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
    archive:
      enabled: true
      after_days: 7
`)
			cfg, err := loader.Load(ctx)
			Expect(err).To(BeNil())
			Expect(cfg.Vaults["main"].Archive).NotTo(BeNil())
			Expect(cfg.Vaults["main"].Archive.Enabled).To(BeTrue())
			Expect(cfg.Vaults["main"].Archive.AfterDays).To(Equal(7))
		})
	})

	Context("Archive enabled invalid", func() {
		It("Archive rejects enabled without after_days", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
    archive:
      enabled: true
`)
			_, err := loader.Load(ctx)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("after_days"))
		})

		It("Archive rejects enabled with after_days zero", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
    archive:
      enabled: true
      after_days: 0
`)
			_, err := loader.Load(ctx)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("after_days"))
		})

		It("Archive rejects enabled with negative after_days", func() {
			loader := writeConfig(`vaults:
  main:
    name: main
    path: /vault/main
    archive:
      enabled: true
      after_days: -1
`)
			_, err := loader.Load(ctx)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("after_days"))
		})
	})
})
