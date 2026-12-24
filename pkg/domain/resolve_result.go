// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package domain

// ResolveCandidate names one entity kind a name matched, for the ambiguous case.
type ResolveCandidate struct {
	// Type is "task", "goal" or "topic".
	Type string `json:"type"`
	// Name echoes the input name that was resolved.
	Name string `json:"name"`
}

// ResolveResult is the outcome of resolving a name to a task, a goal, a topic, or neither.
// It is the JSON contract consumed by slash commands to auto-detect entity type.
type ResolveResult struct {
	// Type is "task", "goal", "topic", "ambiguous", or "" (empty string when not found).
	Type string `json:"type"`
	// Name echoes the input name that was resolved.
	Name string `json:"name"`
	// Found reports whether the name matched a task, a goal or a topic.
	Found bool `json:"found"`
	// Candidates lists every kind the name matched when Type is "ambiguous".
	// It is absent for an unambiguous match and for a not-found result.
	Candidates []ResolveCandidate `json:"candidates,omitempty"`
}
