// Copyright (c) 2027 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain

import "strings"

const (
	claudeSessionIDKey   = "claude_session_id"
	claudeSessionHostKey = "claude_session_host"
)

// SessionHost names the machine that created a page's Claude session: the short
// host name of a laptop (`burn`) or `k8s/<cluster>` for a cluster job. The empty
// value means unknown.
//
// It explains where a session ran. It never decides whether the session can be
// resumed: only a transcript present on the local machine does.
type SessionHost string

// String returns the host name.
func (s SessionHost) String() string { return string(s) }

// ParseSessionHost returns the short form of a host name: everything before the
// first dot, because the domain part of a laptop's name changes with its network.
func ParseSessionHost(hostname string) SessionHost {
	short, _, _ := strings.Cut(strings.TrimSpace(hostname), ".")
	return SessionHost(short)
}

// ClaudeSessionHost reads "claude_session_host". Empty means unknown, which is
// the normal state of a page written before the field existed.
func (f FrontmatterMap) ClaudeSessionHost() SessionHost {
	return SessionHost(f.GetString(claudeSessionHostKey))
}

// SetClaudeSessionHost records the machine that created the current
// claude_session_id. Call it after the id is set: changing the id drops the
// recorded host (see Set). An empty host removes the key.
func (f *FrontmatterMap) SetClaudeSessionHost(host SessionHost) {
	if host == "" {
		f.Delete(claudeSessionHostKey)
		return
	}
	f.Set(claudeSessionHostKey, host.String())
}
