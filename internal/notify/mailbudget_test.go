// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// recordingStore wraps a BudgetStore and remembers every key it was asked for.
type recordingStore struct {
	BudgetStore

	mu   sync.Mutex
	keys []string
}

func (r *recordingStore) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	r.mu.Lock()
	r.keys = append(r.keys, key)
	r.mu.Unlock()
	return r.BudgetStore.Incr(ctx, key, ttl)
}

func (r *recordingStore) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.keys...)
}

// downStore is a counter store that cannot be reached. Its error names a host
// and an address on purpose, to show that neither reaches a log.
type downStore struct{}

func (downStore) Incr(context.Context, string, time.Duration) (int64, error) {
	return 0, errors.New("dial tcp redis.internal.example:6379: connect: connection refused for anna.schmidt@private-mail.example")
}

// totalDownStore answers every key but the total's, which it cannot reach. The
// address draw succeeds and the total draw fails.
type totalDownStore struct {
	BudgetStore
}

func (s totalDownStore) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	if key == totalBudgetKey {
		return 0, errors.New("dial tcp redis.internal.example:6379: connect: connection refused")
	}
	return s.BudgetStore.Incr(ctx, key, ttl)
}

func TestMailBudget(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("one address gets three mails an hour", func(t *testing.T) {
		t.Parallel()
		b := testBudget(t, clockStore(newClock()), 100)
		for i := range perRecipientPerWindow {
			if ok, err := b.allow(ctx, testAddr); err != nil || !ok {
				t.Fatalf("mail %d = %v, %v, want allowed", i+1, ok, err)
			}
		}
		if ok, err := b.allow(ctx, testAddr); err != nil || ok {
			t.Errorf("fourth mail to one address = %v, %v, want refused", ok, err)
		}
		if ok, err := b.allow(ctx, "other@example.org"); err != nil || !ok {
			t.Errorf("a second address = %v, %v, want allowed", ok, err)
		}
	})

	t.Run("letter case does not buy another mail", func(t *testing.T) {
		t.Parallel()
		b := testBudget(t, clockStore(newClock()), 100)
		for range perRecipientPerWindow {
			_, _ = b.allow(ctx, "Anna@Example.org")
		}
		if ok, _ := b.allow(ctx, "aNNA@example.ORG"); ok {
			t.Error("a differently cased address got a fourth mail")
		}
	})

	t.Run("all addresses share the cap", func(t *testing.T) {
		t.Parallel()
		b := testBudget(t, clockStore(newClock()), 5)
		for i := range 5 {
			if ok, err := b.allow(ctx, fmt.Sprintf("user%d@example.org", i)); err != nil || !ok {
				t.Fatalf("mail %d = %v, %v, want allowed", i+1, ok, err)
			}
		}
		if ok, err := b.allow(ctx, "user99@example.org"); err != nil || ok {
			t.Errorf("mail beyond the cap = %v, %v, want refused", ok, err)
		}
	})

	t.Run("a new hour starts again", func(t *testing.T) {
		t.Parallel()
		c := newClock()
		b := testBudget(t, clockStore(c), 2)
		_, _ = b.allow(ctx, "a@example.org")
		_, _ = b.allow(ctx, "b@example.org")
		if ok, _ := b.allow(ctx, "c@example.org"); ok {
			t.Fatal("mail beyond the cap allowed")
		}
		c.advance(budgetWindow - time.Second)
		if ok, _ := b.allow(ctx, "c@example.org"); ok {
			t.Fatal("mail allowed before the hour ended")
		}
		c.advance(time.Second)
		if ok, err := b.allow(ctx, "c@example.org"); err != nil || !ok {
			t.Errorf("mail after the hour ended = %v, %v, want allowed", ok, err)
		}
	})

	t.Run("a mail refused for its address does not use the total", func(t *testing.T) {
		t.Parallel()
		st := clockStore(newClock())
		b := testBudget(t, st, 100)
		for range perRecipientPerWindow + 5 {
			_, _ = b.allow(ctx, testAddr)
		}
		// This call is the next draw on the total, so the total held 3.
		if used, err := st.Incr(ctx, totalBudgetKey, budgetWindow); err != nil || used != perRecipientPerWindow+1 {
			t.Errorf("total = %d, %v, want %d", used, err, perRecipientPerWindow+1)
		}
	})
}

// TestMailBudgetSharedByPods is the proof for the whole application: two
// budgets over one store, as two pods over one Redis, draw from the same
// counters.
func TestMailBudgetSharedByPods(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("the address count is shared", func(t *testing.T) {
		t.Parallel()
		st := clockStore(newClock())
		podA, podB := testBudget(t, st, 100), testBudget(t, st, 100)

		for i, pod := range []*MailBudget{podA, podB, podA} {
			if ok, err := pod.allow(ctx, testAddr); err != nil || !ok {
				t.Fatalf("mail %d = %v, %v, want allowed", i+1, ok, err)
			}
		}
		for name, pod := range map[string]*MailBudget{"pod A": podA, "pod B": podB} {
			if ok, _ := pod.allow(ctx, testAddr); ok {
				t.Errorf("%s allowed a fourth mail to one address across both pods", name)
			}
		}
	})

	t.Run("the total is shared", func(t *testing.T) {
		t.Parallel()
		st := clockStore(newClock())
		podA, podB := testBudget(t, st, 4), testBudget(t, st, 4)

		for i := range 4 {
			pod := []*MailBudget{podA, podB}[i%2]
			if ok, err := pod.allow(ctx, fmt.Sprintf("user%d@example.org", i)); err != nil || !ok {
				t.Fatalf("mail %d = %v, %v, want allowed", i+1, ok, err)
			}
		}
		for name, pod := range map[string]*MailBudget{"pod A": podA, "pod B": podB} {
			if ok, _ := pod.allow(ctx, "late@example.org"); ok {
				t.Errorf("%s allowed a mail beyond the shared total", name)
			}
		}
	})

	t.Run("a restarted pod keeps the count", func(t *testing.T) {
		t.Parallel()
		st := clockStore(newClock())
		before := testBudget(t, st, 100)
		for range perRecipientPerWindow {
			_, _ = before.allow(ctx, testAddr)
		}
		after := testBudget(t, st, 100)
		if ok, _ := after.allow(ctx, testAddr); ok {
			t.Error("a new budget over the same store started the count again")
		}
	})

	t.Run("another key does not share", func(t *testing.T) {
		t.Parallel()
		st := clockStore(newClock())
		other, err := NewMailBudget(st, [BudgetKeyBytes]byte{9}, 100)
		if err != nil {
			t.Fatalf("NewMailBudget() error = %v", err)
		}
		mine := testBudget(t, st, 100)
		for range perRecipientPerWindow {
			_, _ = mine.allow(ctx, testAddr)
		}
		// Same address, other key: another counter. This is why every pod
		// must get the same key.
		if ok, _ := other.allow(ctx, testAddr); !ok {
			t.Error("a budget with another key shared the count of the first")
		}
	})
}

func TestMailBudgetKeysHoldNoAddress(t *testing.T) {
	t.Parallel()

	rec := &recordingStore{BudgetStore: clockStore(newClock())}
	b := testBudget(t, rec, 100)
	addrs := []string{testAddr, strings.ToUpper(testAddr), "user1@example.org"}
	for _, a := range addrs {
		_, _ = b.allow(context.Background(), a)
	}

	keys := rec.seen()
	if len(keys) != 2*len(addrs) {
		t.Fatalf("store keys = %d, want %d", len(keys), 2*len(addrs))
	}
	if keys[0] != keys[2] {
		t.Error("the same address in another letter case got another key")
	}
	for _, k := range keys {
		for _, leak := range []string{"anna", "schmidt", "private-mail", "example.org", "@"} {
			if strings.Contains(strings.ToLower(k), leak) {
				t.Errorf("key %q holds %q", k, leak)
			}
		}
		if !strings.HasPrefix(k, "mailbudget:") {
			t.Errorf("key %q lacks the budget prefix", k)
		}
	}
	// "mailbudget:addr:" and 64 hex characters of HMAC-SHA-256.
	if got := len(keys[0]); got != len("mailbudget:addr:")+64 {
		t.Errorf("address key length = %d, want a prefix and 64 hex characters", got)
	}
	if keys[1] != totalBudgetKey {
		t.Errorf("second key = %q, want the total", keys[1])
	}
}

func TestNewMailBudgetRefuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		store BudgetStore
		key   [BudgetKeyBytes]byte
	}{
		{name: "no store", store: nil, key: testBudgetKey},
		{name: "zero key", store: clockStore(newClock()), key: [BudgetKeyBytes]byte{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewMailBudget(tc.store, tc.key, 10); err == nil {
				t.Error("NewMailBudget() error = nil, want an error")
			}
		})
	}
}

// TestMailBudgetPrintsNoKey pins that no print verb shows the HMAC key, for the
// budget and for a pointer to it.
func TestMailBudgetPrintsNoKey(t *testing.T) {
	t.Parallel()

	b := testBudget(t, clockStore(newClock()), 100)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		for name, arg := range map[string]any{"value": *b, "pointer": b} {
			t.Run(verb+" of a "+name, func(t *testing.T) {
				t.Parallel()
				got := fmt.Sprintf(verb, arg)
				// The key starts 1, 2, 3, 4 and is printed that way by %v or
				// as 01020304 by %x.
				for _, leak := range []string{"1 2 3 4", "1, 2, 3, 4", "01020304", "0x1, 0x2"} {
					if strings.Contains(got, leak) {
						t.Errorf("Sprintf(%q) = %q, holds the key as %q", verb, got, leak)
					}
				}
			})
		}
	}
}

// TestMailBudgetUnavailableSendsNoMail names the behaviour when the counter
// store is down: the mail is not sent, and the log says why without naming
// the address, the key or the store host.
func TestMailBudgetUnavailableSendsNoMail(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		budget *MailBudget
	}{
		{name: "the store is down", budget: testBudget(t, downStore{}, 100)},
		{name: "only the total draw fails", budget: testBudget(t, totalDownStore{BudgetStore: clockStore(newClock())}, 100)},
		{name: "no budget is set", budget: nil},
		{name: "a budget built without its constructor", budget: &MailBudget{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fs := &fakeSender{answers: []error{nil}}
			var logs bytes.Buffer
			w := &waits{}
			n := New(Config{
				Logger: newTestLogger(&logs),
				Mail:   &Mail{Sender: fs, From: testFrom, Site: "burnlink.example", Budget: tc.budget},
				Now:    newClock().now,
				Sleep:  w.sleep,
			})
			notifyAndWait(t, n, testAddr)

			if got := len(fs.sent()); got != 0 {
				t.Errorf("sends = %d, want 0: an unavailable budget is not an open one", got)
			}
			if got := w.list(); len(got) != 0 {
				t.Errorf("waits = %v, want none: an unavailable budget is not retried", got)
			}
			if !strings.Contains(logs.String(), "mail budget unavailable") {
				t.Error("the log lacks the reason")
			}
			for _, leak := range []string{"anna", "private-mail", "redis.internal", "6379", testID, "mailbudget"} {
				if strings.Contains(logs.String(), leak) {
					t.Errorf("log contains %q", leak)
				}
			}
		})
	}
}
