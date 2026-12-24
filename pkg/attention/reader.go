// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package attention reads stored answers from the attention-controller store.
//
// The store keeps one card per question a worker asked, plus a delivery report
// per card. A card whose answer exists but was never delivered is an answer the
// worker never saw; re-surfacing it on the next resume is what lets the task
// continue instead of asking the same question again.
package attention

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
)

// pageLimit is the history page size requested from the store. A full page
// triggers an offset walk; a short page ends it.
const pageLimit = 1000

// deliveredStatus is the only delivery-report status that marks an answer as
// consumed. Every other status — including never_attempted and the unknown
// pre-trail state — is treated as undelivered. See the attention-controller's
// pkg/delivery-attempt.go for the authoritative value set.
const deliveredStatus = "delivered"

const (
	// DeliveryBound is how long after an answer was stored a delivery arm is still
	// expected to reach the session. It mirrors attention-controller's
	// AttentionDeliveryBound (itself an alias of AttentionDeliveryRetryBackoff);
	// past it, a never_attempted or held answer is treated as one no arm will reach.
	// Pinned by a test so cross-repo drift is caught.
	DeliveryBound = 5 * time.Minute

	// answeredScanLimit caps how many of a session's most recent answered items the
	// status-aware read inspects. Each answered item costs one GET /attempt and
	// there is no batch endpoint, so the walk is bounded rather than exhaustive.
	answeredScanLimit = 20
)

// DeliveryStatus is the derived delivery status of an attention item's attempt,
// as returned by GET /api/1.0/attention/{item_id}/attempt.
type DeliveryStatus string

const (
	// DeliveryStatusDelivered means an arm carried the answer to the session.
	DeliveryStatusDelivered DeliveryStatus = deliveredStatus
	// DeliveryStatusFailed means an arm ran and gave up: the operator's cue that
	// the answer did not arrive.
	DeliveryStatusFailed DeliveryStatus = "failed"
	// DeliveryStatusHeld means an arm saw the gate and deliberately declined.
	DeliveryStatusHeld DeliveryStatus = "held"
	// DeliveryStatusRetrying means an arm ran and could not reach the session yet
	// but is still trying; it is not a failure.
	DeliveryStatusRetrying DeliveryStatus = "retrying"
	// DeliveryStatusNeverAttempted means no arm ever looked at the item.
	DeliveryStatusNeverAttempted DeliveryStatus = "never_attempted"
	// DeliveryStatusPreTrailUnknown means the item predates the delivery trail, so
	// its fate is unknown — not known lost.
	DeliveryStatusPreTrailUnknown DeliveryStatus = "pre_trail_unknown"
)

// ItemState is the attention item's lifecycle state, as carried by the history wire.
type ItemState string

const (
	// ItemStateOpen is a card awaiting an answer.
	ItemStateOpen ItemState = "open"
	// ItemStateAwaitingEvidence is a card whose answer is still being completed.
	ItemStateAwaitingEvidence ItemState = "awaiting_evidence"
	// ItemStateAnswered is a card carrying an answer.
	ItemStateAnswered ItemState = "answered"
	// ItemStateClosed is a card that was closed.
	ItemStateClosed ItemState = "closed"
)

// StoredAnswer is an answer that was stored against a task's session but never
// delivered to that session.
type StoredAnswer struct {
	// ItemID identifies the attention item the answer belongs to.
	ItemID string
	// Answer is the answer text, already formatted for display.
	Answer string
}

// AnsweredItem is one answered attention item for a session, with the delivery
// status and timing the caller needs to decide whether any delivery arm will
// reach the session that asked.
type AnsweredItem struct {
	// ItemID identifies the attention item.
	ItemID string
	// Answer is the answer text, already formatted for display. It is used to
	// skip answerless cards; callers need not print it.
	Answer string
	// Status is the delivery status the store derives for the item.
	Status DeliveryStatus
	// AnsweredAt is when the answer was recorded. Nil when the store carries no
	// answered_at.
	AnsweredAt *libtime.DateTime
	// State is the item's card state.
	State ItemState
}

// StoredAnswerReader finds an unconsumed stored answer for a session.
//
// It returns (nil, nil) when the session has no undelivered answered item.
type StoredAnswerReader interface {
	FindUnconsumed(ctx context.Context, sessionID string) (*StoredAnswer, error)

	// FindAnswered returns the session's most recent answered items (up to
	// answeredScanLimit), each with its delivery status, answer time and card state.
	//
	// It is deliberately not FindUnconsumed: that read answers "is there an answer to
	// inject", which must stay untouched, while this one answers "will any delivery
	// arm reach this answer". Items that carry no answer text are skipped, matching
	// FindUnconsumed.
	FindAnswered(ctx context.Context, sessionID string) ([]AnsweredItem, error)
}

// NewHTTPStoredAnswerReader creates a reader backed by the attention store at
// baseURL. The caller owns client and must supply one with a timeout — a
// blackholed store must never block a resume forever.
func NewHTTPStoredAnswerReader(baseURL string, client *http.Client) StoredAnswerReader {
	return &httpStoredAnswerReader{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

type httpStoredAnswerReader struct {
	baseURL string
	client  *http.Client
}

// answer is the wire shape of one answer in the attention store. Only the
// fields this reader needs are decoded.
type answer struct {
	Kind     string   `json:"kind"`
	Question string   `json:"question"`
	Value    string   `json:"value"`
	Values   []string `json:"values"`
}

// item is the wire shape of one attention history element. Only the fields this
// reader needs are decoded.
type item struct {
	ItemID     string            `json:"item_id"`
	ProducerID string            `json:"producer_id"`
	Answer     answer            `json:"answer"`
	Answers    []answer          `json:"answers"`
	State      ItemState         `json:"state"`
	AnsweredAt *libtime.DateTime `json:"answered_at,omitempty"`
}

// deliveryReport is the wire shape of the per-item delivery attempt endpoint.
type deliveryReport struct {
	ItemID string `json:"item_id"`
	Status string `json:"status"`
}

// FindUnconsumed walks the store's history for sessionID and returns the first
// answered, not-yet-delivered item.
func (r *httpStoredAnswerReader) FindUnconsumed(
	ctx context.Context,
	sessionID string,
) (*StoredAnswer, error) {
	offset := 0
	for {
		select {
		case <-ctx.Done():
			return nil, errors.Wrap(ctx, ctx.Err(), "context cancelled reading attention history")
		default:
		}

		page, err := r.fetchHistory(ctx, sessionID, offset)
		if err != nil {
			return nil, err
		}
		found, err := r.firstUnconsumed(ctx, page, sessionID)
		if err != nil {
			return nil, err
		}
		if found != nil {
			return found, nil
		}

		// producer_id narrows server-side before limit/offset, so a healthy store
		// answers in one short page. The walk is only a fallback.
		if len(page) < pageLimit {
			return nil, nil
		}
		offset += len(page)
	}
}

// firstUnconsumed returns the first item in page that belongs to sessionID,
// carries answer text, and has not been delivered.
func (r *httpStoredAnswerReader) firstUnconsumed(
	ctx context.Context,
	page []item,
	sessionID string,
) (*StoredAnswer, error) {
	for _, it := range page {
		select {
		case <-ctx.Done():
			return nil, errors.Wrap(ctx, ctx.Err(), "context cancelled reading attention history")
		default:
		}

		if it.ProducerID != sessionID {
			continue
		}
		text := it.answerText()
		if text == "" {
			continue
		}
		delivered, err := r.isDelivered(ctx, it.ItemID)
		if err != nil {
			return nil, err
		}
		if delivered {
			continue
		}
		return &StoredAnswer{ItemID: it.ItemID, Answer: text}, nil
	}
	return nil, nil
}

// FindAnswered walks the store's history for sessionID and returns the most
// recent answered items, each with its delivery status, answer time and card
// state.
func (r *httpStoredAnswerReader) FindAnswered(
	ctx context.Context,
	sessionID string,
) ([]AnsweredItem, error) {
	offset := 0
	var result []AnsweredItem
	for {
		select {
		case <-ctx.Done():
			return nil, errors.Wrap(ctx, ctx.Err(), "context cancelled reading attention history")
		default:
		}

		page, err := r.fetchHistory(ctx, sessionID, offset)
		if err != nil {
			return nil, err
		}

		var done bool
		result, done, err = r.collectAnswered(ctx, page, sessionID, result)
		if err != nil {
			return nil, err
		}
		if done || len(page) < pageLimit {
			return result, nil
		}
		offset += len(page)
	}
}

// collectAnswered appends answered items from page to result, reading each
// item's delivery status. It reports done once the scan limit is reached.
func (r *httpStoredAnswerReader) collectAnswered(
	ctx context.Context,
	page []item,
	sessionID string,
	result []AnsweredItem,
) ([]AnsweredItem, bool, error) {
	for _, it := range page {
		select {
		case <-ctx.Done():
			return nil, false, errors.Wrap(
				ctx,
				ctx.Err(),
				"context cancelled reading attention history",
			)
		default:
		}

		if it.ProducerID != sessionID {
			continue
		}
		text := it.answerText()
		if text == "" {
			continue
		}
		status, found, err := r.deliveryStatusOf(ctx, it.ItemID)
		if err != nil {
			return nil, false, err
		}
		if !found {
			continue
		}
		result = append(result, AnsweredItem{
			ItemID:     it.ItemID,
			Answer:     text,
			Status:     status,
			AnsweredAt: it.AnsweredAt,
			State:      it.State,
		})
		if len(result) >= answeredScanLimit {
			return result, true, nil
		}
	}
	return result, false, nil
}

// fetchHistory GETs one page of the store's history.
func (r *httpStoredAnswerReader) fetchHistory(
	ctx context.Context,
	sessionID string,
	offset int,
) ([]item, error) {
	historyURL := r.baseURL + "/api/1.0/attention/history"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, historyURL, nil)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "create attention history request")
	}
	query := req.URL.Query()
	query.Set("producer_id", sessionID)
	query.Set("limit", strconv.Itoa(pageLimit))
	query.Set("offset", strconv.Itoa(offset))
	req.URL.RawQuery = query.Encode()

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "get attention history")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.Errorf(
			ctx,
			"attention history returned status %d",
			resp.StatusCode,
		)
	}

	var page []item
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, errors.Wrap(ctx, err, "decode attention history")
	}
	return page, nil
}

// isDelivered reports whether the item's delivery report says the answer
// reached the session. A 404 means the item vanished between the two reads; it
// is treated as undelivered rather than as an error.
func (r *httpStoredAnswerReader) isDelivered(ctx context.Context, itemID string) (bool, error) {
	status, found, err := r.deliveryStatusOf(ctx, itemID)
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}
	return status == DeliveryStatusDelivered, nil
}

// deliveryStatusOf reads one item's derived delivery status. The second return is
// false when the item vanished (404); that is not an error.
func (r *httpStoredAnswerReader) deliveryStatusOf(
	ctx context.Context,
	itemID string,
) (DeliveryStatus, bool, error) {
	attemptURL := r.baseURL + "/api/1.0/attention/" + url.PathEscape(itemID) + "/attempt"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, attemptURL, nil)
	if err != nil {
		return "", false, errors.Wrap(ctx, err, "create attention attempt request")
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return "", false, errors.Wrap(ctx, err, "get attention delivery attempt")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, errors.Errorf(
			ctx,
			"attention attempt returned status %d",
			resp.StatusCode,
		)
	}

	var report deliveryReport
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		return "", false, errors.Wrap(ctx, err, "decode attention delivery attempt")
	}
	return DeliveryStatus(report.Status), true, nil
}

// answerText returns the display text for an item, or "" when it carries no
// answer. A multi-question item yields one line per question.
func (it item) answerText() string {
	if len(it.Answers) > 0 {
		lines := make([]string, 0, len(it.Answers))
		for _, a := range it.Answers {
			text := a.text()
			if text == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("%s: %s", a.label(), text))
		}
		if len(lines) > 0 {
			return strings.Join(lines, "\n")
		}
	}
	return it.Answer.text()
}

// text returns the answer value, preferring the single value over a multi-pick
// list.
func (a answer) text() string {
	if a.Value != "" {
		return a.Value
	}
	if len(a.Values) > 0 {
		return strings.Join(a.Values, ", ")
	}
	return ""
}

// label names the question an answer belongs to. The question text is used when
// the store carries it; otherwise the answer kind is the best available label.
func (a answer) label() string {
	if a.Question != "" {
		return a.Question
	}
	return a.Kind
}
