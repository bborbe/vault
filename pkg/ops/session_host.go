// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import "github.com/bborbe/vault/pkg/domain"

// stampSessionHost records host on the map after a write of key moved
// claude_session_id away from previous. Re-writing the same id stamps nothing:
// that write did not create the session, so its host stays as recorded.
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
	frontmatter.SetClaudeSessionHost(host)
}
