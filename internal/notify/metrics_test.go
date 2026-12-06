// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"net/http"
	"net/textproto"
	"sync"
	"testing"
	"time"
)

// fakeRecorder keeps what it was told, in order.
type fakeRecorder struct {
	mu  sync.Mutex
	got []string
}

func (f *fakeRecorder) NotificationSent(channel, result string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, channel+"/"+result)
}

func (f *fakeRecorder) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWebhookOutcomeIsCounted(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		answers []func(*http.Request) (*http.Response, error)
		to      string
		want    []string
	}{
		{name: "delivered", answers: []func(*http.Request) (*http.Response, error){status(204)}, to: target, want: []string{"webhook/ok"}},
		{name: "delivered after a retry counts once", answers: []func(*http.Request) (*http.Response, error){status(500), status(200)}, to: target, want: []string{"webhook/ok"}},
		{name: "given up after three attempts", answers: []func(*http.Request) (*http.Response, error){status(503)}, to: target, want: []string{"webhook/error"}},
		{name: "client error answer", answers: []func(*http.Request) (*http.Response, error){status(404)}, to: target, want: []string{"webhook/error"}},
		{name: "invalid target", answers: []func(*http.Request) (*http.Response, error){status(200)}, to: "http://hooks.example.com/x", want: []string{"webhook/error"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := &fakeRecorder{}
			ft := &fakeTransport{answers: tc.answers}
			n := New(Config{Transport: ft, Sleep: (&waits{}).sleep, Metrics: rec})
			n.Notify(t.Context(), "id22", time.Now(), tc.to)
			if err := n.Close(t.Context()); err != nil {
				t.Fatalf("Close() error = %v", err)
			}
			if got := rec.recorded(); !equal(got, tc.want) {
				t.Errorf("recorded = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMailOutcomeIsCounted(t *testing.T) {
	t.Parallel()

	refusal := &textproto.Error{Code: 550, Msg: "no such mailbox"}
	cases := []struct {
		name    string
		answers []error
		// notifications is how many times the same address is notified.
		notifications int
		want          []string
	}{
		{name: "delivered", answers: []error{nil}, notifications: 1, want: []string{"mail/ok"}},
		{name: "relay refuses", answers: []error{refusal}, notifications: 1, want: []string{"mail/error"}},
		{name: "relay offers no tls", answers: []error{ErrNoTLS}, notifications: 1, want: []string{"mail/error"}},
		{
			name: "budget used up", answers: []error{nil}, notifications: perRecipientPerWindow + 1,
			want: []string{"mail/ok", "mail/ok", "mail/ok", "mail/refused"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := &fakeRecorder{}
			c := newClock()
			n := New(Config{
				Logger:  newTestLogger(&bytes.Buffer{}),
				Mail:    &Mail{Sender: &fakeSender{answers: tc.answers}, From: testFrom, Site: "burnlink.example", Budget: testBudget(t, clockStore(c), 0)},
				Now:     c.now,
				Sleep:   (&waits{}).sleep,
				Metrics: rec,
			})
			for range tc.notifications {
				n.Notify(t.Context(), testID, time.Now(), MailTarget(testAddr))
				waitIdle(t, n)
			}
			if got := rec.recorded(); !equal(got, tc.want) {
				t.Errorf("recorded = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDroppedNotificationIsCountedAsAnError(t *testing.T) {
	t.Parallel()

	rec := &fakeRecorder{}
	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(200)}}
	n := New(Config{Transport: ft, WebhookDisabled: true, Metrics: rec})
	n.Notify(t.Context(), "id22", time.Now(), target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got, want := rec.recorded(), []string{"webhook/error"}; !equal(got, want) {
		t.Errorf("recorded = %v, want %v", got, want)
	}
	if got := len(ft.requests()); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}

func TestNoRecorderIsFine(t *testing.T) {
	t.Parallel()

	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(200)}}
	n := New(Config{Transport: ft, Sleep: (&waits{}).sleep})
	n.Notify(t.Context(), "id22", time.Now(), target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
