// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package attention_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/pkg/attention"
)

// testStore serves the exact attention-controller wire shapes. history returns
// the bare JSON array for the given offset; attempt returns a status code and
// body for the given item id.
type testStore struct {
	historyFn       func(offset int) []byte
	attemptFn       func(itemID string) (int, []byte)
	historyRequests []*url.URL
	attemptPaths    []string
}

func newTestStore(
	historyFn func(offset int) []byte,
	attemptFn func(itemID string) (int, []byte),
) (*testStore, *httptest.Server) {
	store := &testStore{historyFn: historyFn, attemptFn: attemptFn}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/1.0/attention/history", func(w http.ResponseWriter, r *http.Request) {
		store.historyRequests = append(store.historyRequests, r.URL)
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(store.historyFn(offset))
	})
	mux.HandleFunc("/api/1.0/attention/", func(w http.ResponseWriter, r *http.Request) {
		store.attemptPaths = append(store.attemptPaths, r.URL.Path)
		itemID := strings.TrimSuffix(
			strings.TrimPrefix(r.URL.Path, "/api/1.0/attention/"),
			"/attempt",
		)
		status, body := store.attemptFn(itemID)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})

	server := httptest.NewServer(mux)
	return store, server
}

func newReader(server *httptest.Server) attention.StoredAnswerReader {
	return attention.NewHTTPStoredAnswerReader(
		server.URL,
		&http.Client{Timeout: time.Second},
	)
}

func historyItem(itemID, producerID, answerJSON string) map[string]any {
	item := map[string]any{
		"item_id":     itemID,
		"producer_id": producerID,
		"state":       "answered",
	}
	if answerJSON != "" {
		var answer map[string]any
		Expect(json.Unmarshal([]byte(answerJSON), &answer)).To(Succeed())
		item["answer"] = answer
	}
	return item
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	Expect(err).To(BeNil())
	return b
}

const (
	sessionID = "session-1"
	neverBody = `{"item_id":"item-1","status":"never_attempted"}`
)

var _ = Describe("HTTPStoredAnswerReader", func() {
	var (
		ctx    context.Context
		store  *testStore
		server *httptest.Server
		reader attention.StoredAnswerReader
	)

	BeforeEach(func() {
		ctx = context.Background()
	})

	AfterEach(func() {
		if server != nil {
			server.Close()
		}
	})

	Context("with an undelivered answered item", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem(
							"item-1",
							sessionID,
							`{"kind":"question","value":"Use the blue option"}`,
						),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)
		})

		It("returns the answer", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).NotTo(BeNil())
			Expect(found.ItemID).To(Equal("item-1"))
			Expect(found.Answer).To(Equal("Use the blue option"))
		})

		It("queries history with the session id, limit and offset", func() {
			_, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(store.historyRequests).To(HaveLen(1))
			query := store.historyRequests[0].Query()
			Expect(query.Get("producer_id")).To(Equal(sessionID))
			Expect(query.Get("limit")).To(Equal("1000"))
			Expect(query.Get("offset")).To(Equal("0"))
			Expect(store.historyRequests[0].Path).To(Equal("/api/1.0/attention/history"))
		})

		It("queries the attempt endpoint for the item", func() {
			_, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(store.attemptPaths).To(Equal([]string{"/api/1.0/attention/item-1/attempt"}))
		})
	})

	Context("when the item vanished before the attempt read", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem("item-1", sessionID, `{"value":"still here"}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusNotFound, []byte(`{"error":"not found"}`)
				},
			)
			reader = newReader(server)
		})

		It("treats the answer as undelivered", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).NotTo(BeNil())
			Expect(found.Answer).To(Equal("still here"))
		})
	})

	Context("when the item was removed", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte { return []byte(`[]`) },
				func(_ string) (int, []byte) {
					return http.StatusNotFound, nil
				},
			)
			reader = newReader(server)
		})

		It("returns nothing", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).To(BeNil())
		})
	})

	Context("when the only item belongs to another session", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem("item-9", "other-session", `{"value":"not yours"}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(`{"status":"never_attempted"}`)
				},
			)
			reader = newReader(server)
		})

		It("returns nothing and never reads the attempt", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).To(BeNil())
			Expect(store.attemptPaths).To(BeEmpty())
		})
	})

	Context("when the answer was already delivered", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem("item-1", sessionID, `{"value":"already seen"}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(`{"item_id":"item-1","status":"delivered"}`)
				},
			)
			reader = newReader(server)
		})

		It("returns nothing", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).To(BeNil())
		})
	})

	Context("with a multi-pick answer", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem("item-1", sessionID, `{"value":"","values":["red","blue"]}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)
		})

		It("joins the picked values", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).NotTo(BeNil())
			Expect(found.Answer).To(Equal("red, blue"))
		})
	})

	Context("with a multi-question answer", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{map[string]any{
						"item_id":     "item-1",
						"producer_id": sessionID,
						"state":       "answered",
						"answers": []any{
							map[string]any{"question": "Color?", "value": "blue"},
							map[string]any{"question": "Size?", "values": []string{"s", "m"}},
						},
					}})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)
		})

		It("formats one line per question", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).NotTo(BeNil())
			Expect(found.Answer).To(Equal("Color?: blue\nSize?: s, m"))
		})
	})

	// The status value set is sourced from the attention-controller's
	// pkg/delivery-attempt.go. Only "delivered" means the answer reached the
	// session. When a new status is added there, extend this table.
	DescribeTable("delivery status handling",
		func(status string, wantFound bool) {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{
						historyItem("item-1", sessionID, `{"value":"answer text"}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(
						fmt.Sprintf(`{"item_id":"item-1","status":%q}`, status),
					)
				},
			)
			reader = newReader(server)

			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			if wantFound {
				Expect(found).NotTo(BeNil())
				Expect(found.Answer).To(Equal("answer text"))
			} else {
				Expect(found).To(BeNil())
			}
		},
		Entry("delivered", "delivered", false),
		Entry("failed", "failed", true),
		Entry("held", "held", true),
		Entry("retrying", "retrying", true),
		Entry("never_attempted", "never_attempted", true),
		Entry("pre_trail_unknown", "pre_trail_unknown", true),
	)

	Context("with a two-page history", func() {
		BeforeEach(func() {
			store, server = newTestStore(
				func(offset int) []byte {
					if offset == 0 {
						items := make([]any, 0, 1000)
						for i := 0; i < 1000; i++ {
							items = append(items, historyItem(
								fmt.Sprintf("filler-%d", i), "other-session", `{"value":"x"}`,
							))
						}
						return mustJSON(items)
					}
					return mustJSON([]any{
						historyItem("item-page2", sessionID, `{"value":"page two answer"}`),
					})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(`{"status":"never_attempted"}`)
				},
			)
			reader = newReader(server)
		})

		It("advances offset and finds the item on page two", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(found).NotTo(BeNil())
			Expect(found.ItemID).To(Equal("item-page2"))
			Expect(found.Answer).To(Equal("page two answer"))

			Expect(store.historyRequests).To(HaveLen(2))
			Expect(store.historyRequests[0].Query().Get("offset")).To(Equal("0"))
			Expect(store.historyRequests[1].Query().Get("offset")).To(Equal("1000"))
			Expect(store.historyRequests[1].Query().Get("producer_id")).To(Equal(sessionID))
			Expect(store.historyRequests[1].Query().Get("limit")).To(Equal("1000"))
			Expect(store.attemptPaths).To(Equal([]string{"/api/1.0/attention/item-page2/attempt"}))
		})
	})

	Context("when the history request fails", func() {
		BeforeEach(func() {
			server = httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusInternalServerError)
				}),
			)
			reader = newReader(server)
		})

		It("returns a wrapped error", func() {
			found, err := reader.FindUnconsumed(ctx, sessionID)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("attention history returned status 500"))
			Expect(found).To(BeNil())
		})
	})

	Context("FindAnswered", func() {
		It("decodes status, answered_at and state", func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{map[string]any{
						"item_id":     "item-1",
						"producer_id": sessionID,
						"state":       "awaiting_evidence",
						"answered_at": "2026-03-03T11:55:00Z",
						"answer":      map[string]any{"value": "Use the blue option"},
					}})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(`{"item_id":"item-1","status":"failed"}`)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(HaveLen(1))
			Expect(items[0].ItemID).To(Equal("item-1"))
			Expect(items[0].Answer).To(Equal("Use the blue option"))
			Expect(items[0].Status).To(Equal(attention.DeliveryStatusFailed))
			Expect(items[0].State).To(Equal(attention.ItemStateAwaitingEvidence))
			Expect(items[0].AnsweredAt).NotTo(BeNil())
			Expect(items[0].AnsweredAt.Time()).
				To(Equal(time.Date(2026, 3, 3, 11, 55, 0, 0, time.UTC)))
		})

		It("returns an empty result for an empty history", func() {
			store, server = newTestStore(
				func(_ int) []byte { return []byte(`[]`) },
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(BeEmpty())
			Expect(store.attemptPaths).To(BeEmpty())
		})

		It("skips an answerless item and never reads its attempt", func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{map[string]any{
						"item_id":     "item-1",
						"producer_id": sessionID,
						"state":       "open",
					}})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(BeEmpty())
			Expect(store.attemptPaths).To(BeEmpty())
		})

		It("skips another session's item and never reads its attempt", func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{map[string]any{
						"item_id":     "item-9",
						"producer_id": "other-session",
						"state":       "answered",
						"answer":      map[string]any{"value": "not yours"},
					}})
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(neverBody)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(BeEmpty())
			Expect(store.attemptPaths).To(BeEmpty())
		})

		It("skips an item whose attempt read returns 404", func() {
			store, server = newTestStore(
				func(_ int) []byte {
					return mustJSON([]any{map[string]any{
						"item_id":     "item-1",
						"producer_id": sessionID,
						"state":       "answered",
						"answer":      map[string]any{"value": "gone"},
					}})
				},
				func(_ string) (int, []byte) {
					return http.StatusNotFound, []byte(`{"error":"not found"}`)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(BeEmpty())
			Expect(store.attemptPaths).To(HaveLen(1))
		})

		// The status value set is sourced from the attention-controller's
		// pkg/delivery-attempt.go. When a new status is added there, extend this
		// table — it pins the constants to the strings the store emits.
		DescribeTable(
			"delivery status mapping",
			func(status string, want attention.DeliveryStatus) {
				store, server = newTestStore(
					func(_ int) []byte {
						return mustJSON([]any{map[string]any{
							"item_id":     "item-1",
							"producer_id": sessionID,
							"state":       "answered",
							"answer":      map[string]any{"value": "answer text"},
						}})
					},
					func(_ string) (int, []byte) {
						return http.StatusOK, []byte(
							fmt.Sprintf(`{"item_id":"item-1","status":%q}`, status),
						)
					},
				)
				reader = newReader(server)

				items, err := reader.FindAnswered(ctx, sessionID)
				Expect(err).To(BeNil())
				Expect(items).To(HaveLen(1))
				Expect(items[0].Status).To(Equal(want))
			},
			Entry("delivered", "delivered", attention.DeliveryStatusDelivered),
			Entry("failed", "failed", attention.DeliveryStatusFailed),
			Entry("held", "held", attention.DeliveryStatusHeld),
			Entry("retrying", "retrying", attention.DeliveryStatusRetrying),
			Entry("never_attempted", "never_attempted", attention.DeliveryStatusNeverAttempted),
			Entry(
				"pre_trail_unknown",
				"pre_trail_unknown",
				attention.DeliveryStatusPreTrailUnknown,
			),
		)

		// This table pins the ItemState constants to the strings the store emits.
		// Do not delete it as redundant: the consumer builds State from the
		// constants, so a one-character typo compiles, passes every other test,
		// and silently disables a rule that compares against the wire value.
		DescribeTable("state mapping",
			func(state string, want attention.ItemState) {
				store, server = newTestStore(
					func(_ int) []byte {
						return mustJSON([]any{map[string]any{
							"item_id":     "item-1",
							"producer_id": sessionID,
							"state":       state,
							"answer":      map[string]any{"value": "answer"},
						}})
					},
					func(_ string) (int, []byte) {
						return http.StatusOK, []byte(neverBody)
					},
				)
				reader = newReader(server)

				items, err := reader.FindAnswered(ctx, sessionID)
				Expect(err).To(BeNil())
				Expect(items).To(HaveLen(1))
				Expect(items[0].State).To(Equal(want))
			},
			Entry("open", "open", attention.ItemStateOpen),
			Entry("awaiting_evidence", "awaiting_evidence", attention.ItemStateAwaitingEvidence),
			Entry("answered", "answered", attention.ItemStateAnswered),
			Entry("closed", "closed", attention.ItemStateClosed),
		)

		It("bounds the scan to 20 answered items", func() {
			store, server = newTestStore(
				func(_ int) []byte {
					items := make([]any, 0, 25)
					for i := 0; i < 25; i++ {
						items = append(items, map[string]any{
							"item_id":     fmt.Sprintf("item-%d", i),
							"producer_id": sessionID,
							"state":       "answered",
							"answer":      map[string]any{"value": "answer"},
						})
					}
					return mustJSON(items)
				},
				func(_ string) (int, []byte) {
					return http.StatusOK, []byte(`{"status":"never_attempted"}`)
				},
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(BeNil())
			Expect(items).To(HaveLen(20))
			Expect(items[0].ItemID).To(Equal("item-0"))
			Expect(store.attemptPaths).To(HaveLen(20))
		})

		It("returns a wrapped error when the history request fails", func() {
			server = httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusInternalServerError)
				}),
			)
			reader = newReader(server)

			items, err := reader.FindAnswered(ctx, sessionID)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("attention history returned status 500"))
			Expect(items).To(BeNil())
		})

		It("pins the delivery bound", func() {
			Expect(attention.DeliveryBound).To(Equal(5 * time.Minute))
		})
	})
})
