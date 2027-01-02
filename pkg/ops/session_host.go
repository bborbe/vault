// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"github.com/google/uuid"

	"github.com/bborbe/vault/pkg/domain"
)

// stampSessionHost records host on the map after a write of key moved
// claude_session_id away from previous. Re-writing the same id stamps nothing:
// that write did not create the session, so its host stays as recorded.
//
// Replacing a display name with a uuid stamps nothing either. vault-ui resolves a
// name to the real id of the same session, which may have been created on another
// machine, and that rewrite cannot be told apart from a take-over. Unknown is the
// honest answer; the local host would be a guess.
//
// An empty host leaves the page without one, which reads as unknown.
func stampSessionHost(
	frontmatter *domain.FrontmatterMap,
	key, previous string,
	host domain.SessionHost,
) {
	if key != "claude_session_id" || host == "" {
		return
	}
	if current := frontmatter.GetString(key); current == "" || current == previous {
		return
	}
	if previous != "" {
		if _, err := uuid.Parse(previous); err != nil {
			return
		}
	}
	frontmatter.SetClaudeSessionHost(host)
}
