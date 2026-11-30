// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNotifier_WebhookEnabled(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{name: "default", cfg: Config{}, want: true},
		{name: "switched off", cfg: Config{WebhookDisabled: true}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(tc.cfg).WebhookEnabled(); got != tc.want {
				t.Errorf("WebhookEnabled() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestNotifier_Validate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		cfg     Config
		raw     string
		wantErr error
	}{
		{name: "enabled accepts a public target", cfg: Config{}, raw: target},
		{name: "enabled refuses a bad target", cfg: Config{}, raw: "http://hooks.example.com/x", wantErr: ErrInvalidTarget},
		{name: "disabled refuses a good target", cfg: Config{WebhookDisabled: true}, raw: target, wantErr: ErrWebhookDisabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := New(tc.cfg).Validate(tc.raw)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Validate() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// TestDisabledWebhookSendsNoRequest is the proof that a switched off webhook
// leaves nothing on the wire: the transport fails the test on any request, and
// the target is a valid one that would be delivered with the switch on.
func TestDisabledWebhookSendsNoRequest(t *testing.T) {
	t.Parallel()

	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(204)}}
	var logs bytes.Buffer
	w := &waits{}
	n := New(Config{Logger: newTestLogger(&logs), Transport: ft, Sleep: w.sleep, WebhookDisabled: true})
	n.Notify(t.Context(), "id22", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := ft.requests(); len(got) != 0 {
		t.Errorf("%d requests left the server, want 0", len(got))
	}
	if got := w.list(); len(got) != 0 {
		t.Errorf("waits = %v, want none: nothing was attempted", got)
	}
	if !strings.Contains(logs.String(), "webhook not enabled") {
		t.Errorf("log lacks the fixed reason, got %q", logs.String())
	}
	for _, leak := range []string{"hooks.example.com", "t0ken", "id22"} {
		if strings.Contains(logs.String(), leak) {
			t.Errorf("log contains %q", leak)
		}
	}
}

// TestEnabledWebhookStillSendsOneRequest keeps the test above honest: the same
// setup with the switch on does deliver, so the empty list is the switch's
// doing.
func TestEnabledWebhookStillSendsOneRequest(t *testing.T) {
	t.Parallel()

	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(204)}}
	n := New(Config{Logger: newTestLogger(&bytes.Buffer{}), Transport: ft, Sleep: (&waits{}).sleep})
	n.Notify(t.Context(), "id22", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := len(ft.requests()); got != 1 {
		t.Errorf("%d requests, want 1", got)
	}
}

func TestDisabledWebhookLeavesTheMailOn(t *testing.T) {
	t.Parallel()

	fs := &fakeSender{answers: []error{nil}}
	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(204)}}
	c := newClock()
	n := New(Config{
		Logger:          newTestLogger(&bytes.Buffer{}),
		Transport:       ft,
		Mail:            &Mail{Sender: fs, From: testFrom, Site: "burnlink.example", Budget: testBudget(t, clockStore(c), 0)},
		Now:             c.now,
		Sleep:           (&waits{}).sleep,
		WebhookDisabled: true,
	})
	notifyAndWait(t, n, testAddr)

	if got := len(fs.sent()); got != 1 {
		t.Errorf("mails = %d, want 1", got)
	}
	if got := len(ft.requests()); got != 0 {
		t.Errorf("%d web requests, want 0", got)
	}
	if err := n.ValidateMail(testAddr); err != nil {
		t.Errorf("ValidateMail() error = %v, want nil", err)
	}
}
