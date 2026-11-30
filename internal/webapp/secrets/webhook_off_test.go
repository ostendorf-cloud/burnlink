// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package secrets

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
)

func TestConfigReportsTheWebhook(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		opt  func(*Config)
		want string
	}{
		{name: "no notifier", opt: func(*Config) {}, want: `"notifyWebhook":false`},
		{name: "webhook on", opt: withNotifier(&fakeNotifier{}), want: `"notifyWebhook":true`},
		{name: "webhook switched off", opt: withNotifier(&fakeNotifier{noWebhook: true}), want: `"notifyWebhook":false`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := newHarness(t, tc.opt).do(http.MethodGet, "/api/v1/config", "")
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("config body = %s, want it to hold %s", rec.Body, tc.want)
			}
		})
	}
}

func TestStoreRefusesANotifyURLWhenTheWebhookIsOff(t *testing.T) {
	t.Parallel()

	n := &fakeNotifier{noWebhook: true}
	hn := newHarness(t, withNotifier(n))
	// The URL is one that passes every check with the switch on.
	rec := hn.do(http.MethodPost, "/api/v1/secrets", notifyBody(hook))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
	if got := errorCode(t, rec); got != "invalid_argument" {
		t.Errorf("error code = %q, want invalid_argument", got)
	}
	if strings.Contains(rec.Body.String(), "hooks.example.com") {
		t.Errorf("body %s repeats the address", rec.Body)
	}
	if hn.puts.Load() != 0 {
		t.Errorf("a refused request stored %d keys, want 0", hn.puts.Load())
	}
}

func TestStoreStillTakesAMailWhenTheWebhookIsOff(t *testing.T) {
	t.Parallel()

	hn := newHarness(t, withNotifier(&fakeNotifier{noWebhook: true}))
	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body %s", rec.Code, rec.Body)
	}
}

// countingTransport fails the test on any request: with the webhook off, no
// notification may leave the server.
type countingTransport struct {
	t    *testing.T
	seen atomic.Int32
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.seen.Add(1)
	c.t.Errorf("a request left the server: %s", r.Method)
	return nil, context.Canceled
}

// TestOpenSendsNoRequestWhenTheWebhookIsOff runs the real notifier. The target
// was stored before the switch was turned off, so the store call is not the
// guard here: redeeming must drop it without a request and still answer 200.
func TestOpenSendsNoRequestWhenTheWebhookIsOff(t *testing.T) {
	t.Parallel()

	var buf lockedBuffer
	ct := &countingTransport{t: t}
	n := notify.New(notify.Config{
		Logger:          newTestLogger(&buf),
		Transport:       ct,
		Sleep:           func(context.Context, time.Duration) error { return nil },
		WebhookDisabled: true,
	})
	hn := newHarness(t, withNotifier(n))
	id := hn.put(`{"ciphertext":"` + b64 + `"}`)
	if err := hn.vault.PutTarget(t.Context(), id, hook, time.Minute); err != nil {
		t.Fatalf("PutTarget() error = %v", err)
	}

	rec := hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("open = %d, want 200, body %s", rec.Code, rec.Body)
	}
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := ct.seen.Load(); got != 0 {
		t.Errorf("%d requests left the server, want 0", got)
	}
	// The stale target is gone with the secret.
	if target, err := hn.vault.TakeTarget(t.Context(), id); err != nil || target != "" {
		t.Errorf("TakeTarget() after open = %q, %v, want it gone", target, err)
	}
	if !strings.Contains(buf.String(), "webhook not enabled") {
		t.Errorf("the drop was not logged:\n%s", buf.String())
	}
	for _, leak := range []string{"hooks.example.com", "t0ken", id} {
		if strings.Contains(buf.String(), leak) {
			t.Errorf("the log contains %q:\n%s", leak, buf.String())
		}
	}
}
