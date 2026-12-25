// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package vault_test

import (
	"os/exec"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// forbiddenDependency matches the heavy stacks the vault library must never
// depend on again: Kafka, CQRS and notification belong to vault-cli and the
// other consumers, not to this library.
var forbiddenDependency = regexp.MustCompile(`(?i)kafka|cqrs|notification`)

var _ = Describe("Dependency graph", func() {
	It("contains no kafka, cqrs or notification package", func() {
		output, err := exec.Command("go", "list", "-deps", "-test", "./...").CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), "go list -deps -test ./... failed:\n%s", output)
		Expect(string(output)).To(
			ContainSubstring("github.com/bborbe/vault/pkg/"),
			"go list -deps -test ./... must run from the module root",
		)

		var offending []string
		for _, pkg := range nonEmptyLines(string(output)) {
			if forbiddenDependency.MatchString(pkg) {
				offending = append(offending, pkg)
			}
		}
		Expect(offending).To(BeEmpty(),
			"the vault library must not depend on kafka, cqrs or notification:\n%s",
			strings.Join(offending, "\n"),
		)
	})
})

func nonEmptyLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
