// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

// mailed is one message the fake sender received.
type mailed struct {
	from string
	to   string
	msg  string
}

// fakeSender answers each send with the next canned error, the last one for
// every further send, and records what it was given. No network.
type fakeSender struct {
	mu      sync.Mutex
	answers []error
	got     []mailed
}

func (f *fakeSender) Send(_ context.Context, from, to string, msg []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, mailed{from: from, to: to, msg: string(msg)})
	return f.answers[min(len(f.got)-1, len(f.answers)-1)]
}

func (f *fakeSender) sent() []mailed {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mailed(nil), f.got...)
}

// clock is a settable time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

const (
	testFrom = "noreply@burnlink.example"
	testAddr = "anna.schmidt@private-mail.example"
	testID   = "AbCdEfGhIjKlMnOpQrStUv"
)

// testBudgetKey is a fixed key for tests. It is not a secret.
var testBudgetKey = [BudgetKeyBytes]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

// clockStore is a counter store over memstore whose clock is c, so the hour
// of the budget moves with the test's clock.
func clockStore(c *clock) *memstore.Store {
	s := memstore.New()
	s.Now = c.now
	return s
}

func testBudget(t *testing.T, st BudgetStore, perHour int) *MailBudget {
	t.Helper()
	b, err := NewMailBudget(st, testBudgetKey, perHour)
	if err != nil {
		t.Fatalf("NewMailBudget() error = %v", err)
	}
	return b
}

func mailNotifier(t *testing.T, s MailSender, logs *bytes.Buffer, w *waits, c *clock) *Notifier {
	t.Helper()
	return mailNotifierOver(t, s, logs, w, c, clockStore(c), 0)
}

func mailNotifierOver(t *testing.T, s MailSender, logs *bytes.Buffer, w *waits, c *clock, st BudgetStore, perHour int) *Notifier {
	t.Helper()
	return New(Config{
		Logger: newTestLogger(logs),
		Mail:   &Mail{Sender: s, From: testFrom, Site: "burnlink.example", Budget: testBudget(t, st, perHour)},
		Now:    c.now,
		Sleep:  w.sleep,
	})
}

func newClock() *clock { return &clock{t: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)} }

func notifyAndWait(t *testing.T, n *Notifier, to string) {
	t.Helper()
	n.Notify(t.Context(), testID, time.Date(2026, 5, 6, 7, 8, 0, 0, time.UTC), MailTarget(to))
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestMailDelivery(t *testing.T) {
	t.Parallel()

	reply := func(code int) error { return &textproto.Error{Code: code, Msg: "mailbox " + testAddr + " unavailable"} }
	cases := []struct {
		name      string
		answers   []error
		wantSends int
		wantWaits []time.Duration
		wantLog   string
	}{
		{name: "first attempt succeeds", answers: []error{nil}, wantSends: 1},
		{name: "a 4xx reply retries", answers: []error{reply(451), nil}, wantSends: 2, wantWaits: []time.Duration{time.Second}},
		{name: "a dropped connection retries", answers: []error{errors.New("read tcp 10.0.0.1: connection reset"), nil}, wantSends: 2, wantWaits: []time.Duration{time.Second}},
		{name: "gives up after three attempts", answers: []error{reply(450)}, wantSends: 3, wantWaits: []time.Duration{time.Second, 4 * time.Second}, wantLog: "request failed"},
		{name: "a 5xx reply is final", answers: []error{reply(550)}, wantSends: 1, wantLog: "mail refused"},
		{name: "a relay without tls is final", answers: []error{ErrNoTLS}, wantSends: 1, wantLog: "relay offers no tls"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fs := &fakeSender{answers: tc.answers}
			var logs bytes.Buffer
			w := &waits{}
			n := mailNotifier(t, fs, &logs, w, newClock())
			notifyAndWait(t, n, testAddr)

			if got := len(fs.sent()); got != tc.wantSends {
				t.Errorf("sends = %d, want %d", got, tc.wantSends)
			}
			if got := w.list(); fmt.Sprint(got) != fmt.Sprint(tc.wantWaits) {
				t.Errorf("waits = %v, want %v", got, tc.wantWaits)
			}
			if tc.wantLog == "" && logs.Len() != 0 {
				t.Errorf("unexpected log output")
			}
			if tc.wantLog != "" && !strings.Contains(logs.String(), tc.wantLog) {
				t.Errorf("log lacks reason %q", tc.wantLog)
			}
		})
	}
}

func TestMailEnvelopeAndContent(t *testing.T) {
	t.Parallel()

	fs := &fakeSender{answers: []error{nil}}
	n := mailNotifier(t, fs, &bytes.Buffer{}, &waits{}, newClock())
	notifyAndWait(t, n, testAddr)

	got := fs.sent()
	if len(got) != 1 {
		t.Fatalf("sends = %d, want 1", len(got))
	}
	if got[0].from != testFrom || got[0].to != testAddr {
		t.Errorf("envelope = %q to %q", got[0].from, got[0].to)
	}
	for _, want := range []string{"Link id: " + testID, "Opened at: 2026-05-06T07:08:00Z", "Auto-Submitted: auto-generated"} {
		if !strings.Contains(got[0].msg, want) {
			t.Errorf("message lacks %q", want)
		}
	}
}

func TestMailLogsNameNothing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		answer error
		to     string
	}{
		{name: "relay error names the recipient", answer: &textproto.Error{Code: 550, Msg: "no such user " + testAddr}, to: testAddr},
		{name: "transport error names the host", answer: errors.New("dial tcp smtp.relay-host.example:587: refused for " + testAddr), to: testAddr},
		{name: "invalid stored address", answer: nil, to: "anna@private-mail.example\r\nBcc: x@evil.example"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fs := &fakeSender{answers: []error{tc.answer}}
			var logs bytes.Buffer
			n := mailNotifier(t, fs, &logs, &waits{}, newClock())
			notifyAndWait(t, n, tc.to)

			for _, secret := range []string{"anna", "private-mail", "relay-host", testID, "evil.example"} {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("log contains %q", secret)
				}
			}
		})
	}
}

func TestMailRefusedWithoutRelay(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	n := New(Config{Logger: newTestLogger(&logs), Sleep: (&waits{}).sleep})
	if n.MailEnabled() {
		t.Fatal("MailEnabled() = true without a relay")
	}
	if err := n.ValidateMail(testAddr); !errors.Is(err, ErrMailDisabled) {
		t.Errorf("ValidateMail() error = %v, want ErrMailDisabled", err)
	}
	notifyAndWait(t, n, testAddr)
	if !strings.Contains(logs.String(), "mail not enabled") {
		t.Error("a mail target without a relay was not dropped with a reason")
	}
}

func TestNotifierValidateMail(t *testing.T) {
	t.Parallel()

	n := mailNotifier(t, &fakeSender{answers: []error{nil}}, &bytes.Buffer{}, &waits{}, newClock())
	if !n.MailEnabled() {
		t.Fatal("MailEnabled() = false with a relay")
	}
	if err := n.ValidateMail(testAddr); err != nil {
		t.Errorf("ValidateMail(valid) error = %v", err)
	}
	if err := n.ValidateMail("not an address"); !errors.Is(err, ErrInvalidMail) {
		t.Errorf("ValidateMail(invalid) error = %v, want ErrInvalidMail", err)
	}
}

func TestMailBudgetStopsASender(t *testing.T) {
	t.Parallel()

	fs := &fakeSender{answers: []error{nil}}
	var logs bytes.Buffer
	n := mailNotifier(t, fs, &logs, &waits{}, newClock())
	for range perRecipientPerWindow + 2 {
		n.Notify(t.Context(), testID, time.Now(), MailTarget(testAddr))
		// Drain after each call so the in flight cap never decides.
		waitIdle(t, n)
	}
	if got := len(fs.sent()); got != perRecipientPerWindow {
		t.Errorf("sends = %d, want %d", got, perRecipientPerWindow)
	}
	if !strings.Contains(logs.String(), "mail budget used up") {
		t.Error("a refused mail left no reason in the log")
	}
}

// waitIdle waits until no delivery runs.
func waitIdle(t *testing.T, n *Notifier) {
	t.Helper()
	n.wg.Wait()
}

func TestMailCapFromConfig(t *testing.T) {
	t.Parallel()

	fs := &fakeSender{answers: []error{nil}}
	c := newClock()
	n := mailNotifierOver(t, fs, &bytes.Buffer{}, &waits{}, c, clockStore(c), 1)
	for _, to := range []string{"one@example.org", "two@example.org"} {
		n.Notify(t.Context(), testID, time.Now(), MailTarget(to))
		waitIdle(t, n)
	}
	if got := len(fs.sent()); got != 1 {
		t.Errorf("sends = %d, want 1", got)
	}
}

func TestMailRetryDoesNotDrawBudgetAgain(t *testing.T) {
	t.Parallel()

	fs := &fakeSender{answers: []error{&textproto.Error{Code: 451, Msg: "later"}, &textproto.Error{Code: 451, Msg: "later"}, nil}}
	c := newClock()
	st := clockStore(c)
	n := mailNotifierOver(t, fs, &bytes.Buffer{}, &waits{}, c, st, 0)
	notifyAndWait(t, n, testAddr)
	if got := len(fs.sent()); got != 3 {
		t.Fatalf("sends = %d, want 3", got)
	}
	// This call is the second draw on the total, so one mail was counted.
	if used, err := st.Incr(t.Context(), totalBudgetKey, budgetWindow); err != nil || used != 2 {
		t.Errorf("total after the retries = %d, %v, want 2, nil", used, err)
	}
}

func TestWebhookTargetStillWorksWithMailOn(t *testing.T) {
	t.Parallel()

	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(204)}}
	fs := &fakeSender{answers: []error{nil}}
	n := New(Config{
		Transport: ft,
		Sleep:     (&waits{}).sleep,
		Mail:      &Mail{Sender: fs, From: testFrom, Site: "burnlink.example"},
	})
	n.Notify(t.Context(), testID, time.Now(), target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if len(ft.requests()) != 1 || len(fs.sent()) != 0 {
		t.Errorf("webhook requests = %d, mails = %d, want 1 and 0", len(ft.requests()), len(fs.sent()))
	}
}
