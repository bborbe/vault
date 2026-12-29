// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/ops"
)

func archiveInstallFakeGit(script string) {
	dir := GinkgoT().TempDir()
	path := filepath.Join(dir, "git")
	Expect(os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755)).To(Succeed())
	prev, had := os.LookupEnv("PATH")
	Expect(os.Setenv("PATH", dir+":"+prev)).To(Succeed())
	DeferCleanup(func() {
		if had {
			_ = os.Setenv("PATH", prev)
		} else {
			_ = os.Unsetenv("PATH")
		}
	})
}

var _ = Describe("ExecArchiveGitRunner", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("sanitizes URL user info in returned stderr",
		func(args []string, rawStderr, wantStderr string) {
			quoted := "'" + strings.ReplaceAll(rawStderr, "'", `'\''`) + "'"
			archiveInstallFakeGit("printf '%s' " + quoted + " >&2\nexit 128")
			runner := ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime())
			_, stderr, err := runner.Run(ctx, GinkgoT().TempDir(), nil, nil, args...)
			Expect(err).NotTo(BeNil())
			Expect(string(stderr)).To(Equal(wantStderr))
			Expect(string(stderr)).NotTo(ContainSubstring("secret"))
			Expect(string(stderr)).NotTo(ContainSubstring("p/ass"))
		},
		Entry("failing fetch with slash password",
			[]string{"fetch", "origin", "main"},
			"fatal: Authentication failed for https://user:p/ass@host/repo.git",
			"fatal: Authentication failed for https://host/repo.git",
		),
		Entry("failing config read with at password",
			[]string{"config", "--get", "remote.origin.url"},
			"fatal: unable to read https://user:p@ss@host/repo.git",
			"fatal: unable to read https://host/repo.git",
		),
		Entry("clone with token",
			[]string{"clone", "https://token@host/repo.git"},
			"fatal: repository 'https://user:secret@host/repo.git' not found",
			"fatal: repository 'https://host/repo.git' not found",
		),
	)

	It("strips ambient GIT_* override variables from the environment", func() {
		archiveInstallFakeGit(
			`for k in GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES; do
  if [ -n "$(printenv "$k")" ]; then
    echo "leaked $k" >&2
    exit 9
  fi
done
exit 0`,
		)
		for _, key := range []string{
			"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		} {
			prev, had := os.LookupEnv(key)
			Expect(os.Setenv(key, "/tmp/bogus-"+key)).To(Succeed())
			DeferCleanup(func() {
				if had {
					_ = os.Setenv(key, prev)
				} else {
					_ = os.Unsetenv(key)
				}
			})
		}
		runner := ops.NewExecArchiveGitRunner(libtime.NewCurrentDateTime())
		_, stderr, err := runner.Run(ctx, GinkgoT().TempDir(), nil, nil, "status")
		Expect(err).To(BeNil())
		Expect(string(stderr)).To(BeEmpty())
	})
})
