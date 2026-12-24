// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"

	"github.com/bborbe/vault/pkg/attention"
)

// noopStoredAnswerReader returns no stored answer. Used where the resume path is
// irrelevant to the spec under test.
type noopStoredAnswerReader struct{}

func (noopStoredAnswerReader) FindUnconsumed(
	_ context.Context,
	_ string,
) (*attention.StoredAnswer, error) {
	return nil, nil
}

func (noopStoredAnswerReader) FindAnswered(
	_ context.Context,
	_ string,
) ([]attention.AnsweredItem, error) {
	return nil, nil
}

// fakeStoredAnswerReader returns a fixed answer and/or error, recording the
// session id it was asked about.
type fakeStoredAnswerReader struct {
	answer            *attention.StoredAnswer
	err               error
	sessionID         string
	calls             int
	answered          []attention.AnsweredItem
	answeredErr       error
	answeredSessionID string
}

func (f *fakeStoredAnswerReader) FindUnconsumed(
	_ context.Context,
	sessionID string,
) (*attention.StoredAnswer, error) {
	f.calls++
	f.sessionID = sessionID
	return f.answer, f.err
}

func (f *fakeStoredAnswerReader) FindAnswered(
	_ context.Context,
	sessionID string,
) ([]attention.AnsweredItem, error) {
	f.answeredSessionID = sessionID
	return f.answered, f.answeredErr
}
