// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/domain"
)

type writeTaskArgsCaller interface {
	WriteTaskArgsForCall(int) (context.Context, string, *domain.Task)
}

// expectWriteTaskVaultPath asserts the vaultPath argument passed to WriteTask.
func expectWriteTaskVaultPath(caller writeTaskArgsCaller, call int, want string) {
	_, got, _ := caller.WriteTaskArgsForCall(call)
	ExpectWithOffset(1, got).To(Equal(want))
}
