// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw" //nolint:gosec // The test vector of Standard Webhooks.

// The test vector of the Standard Webhooks specification.
func TestSignMatchesStandardWebhooks(t *testing.T) {
	t.Parallel()
	key, err := Key(testSecret)
	if err != nil {
		t.Fatal(err)
	}
	got := Sign(key, "msg_p5jXN8AQM9LWM0D4loKWxJek", 1614265330, []byte(`{"test": 2432232314}`))
	if want := "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="; got != want {
		t.Errorf("Sign = %s, want %s", got, want)
	}
}

func TestAllowed(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		addr          string
		public, extra bool // allowed without and with the private switch
	}{
		{"93.184.216.34", true, true},
		{"2606:4700::1111", true, true},
		{"::ffff:93.184.216.34", true, true},
		{"10.1.2.3", false, true},
		{"172.16.0.1", false, true},
		{"192.168.0.1", false, true},
		{"::ffff:10.0.0.1", false, true},
		{"fd12:3456::1", false, true},
		{"fd00:ec2::254", false, false},
		{"127.0.0.1", false, false},
		{"::1", false, false},
		{"::ffff:127.0.0.1", false, false},
		{"169.254.169.254", false, false},
		{"::ffff:169.254.169.254", false, false},
		{"fe80::1", false, false},
		{"fec0::1", false, false},
		{"0.0.0.0", false, false},
		{"0.1.2.3", false, false},
		{"::", false, false},
		{"100.64.0.1", false, false},
		{"198.18.0.1", false, false},
		{"224.0.0.1", false, false},
		{"ff02::1", false, false},
		{"255.255.255.255", false, false},
		{"64:ff9b::7f00:1", false, false},
		{"2002:7f00:1::", false, false},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", false, false},
		{"2001:db8::1", false, false},
	} {
		addr := netip.MustParseAddr(tt.addr)
		if got := Allowed(addr, false); got != tt.public {
			t.Errorf("Allowed(%s, false) = %v", tt.addr, got)
		}
		if got := Allowed(addr, true); got != tt.extra {
			t.Errorf("Allowed(%s, true) = %v", tt.addr, got)
		}
	}
	if Allowed(netip.Addr{}, true) {
		t.Error("no address is allowed")
	}
}

func anyAddress(netip.Addr) bool { return true }

// serve starts a TLS server and returns a client that trusts it and may call its address.
func serve(t *testing.T, h http.HandlerFunc, timeout time.Duration) (*Client, string) {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return newClient(anyAddress, roots, timeout), s.URL
}

func reason(t *testing.T, err error) (string, bool) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error = %v, want an *Error", err)
	}
	return e.Reason(), e.Retry()
}

func TestSendSignedAndUnsigned(t *testing.T) {
	t.Parallel()
	type call struct {
		header http.Header
		body   string
	}
	calls := make(chan call, 2)
	c, url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls <- call{r.Header, string(b)}
		w.WriteHeader(http.StatusNoContent)
	}, Timeout)
	c.now = func() time.Time { return time.Unix(1700000000, 0) }
	opened := time.Date(2026, 12, 26, 10, 0, 0, 500, time.UTC)

	if err := c.Send(context.Background(), Message{URL: url, Secret: testSecret, Label: "Database password", ID: "msg_1", Opened: opened}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	got := <-calls
	wantBody := `{"type":"secret.opened","timestamp":"2026-12-26T10:00:00Z","data":{"label":"Database password"}}`
	if got.body != wantBody {
		t.Errorf("body = %s", got.body)
	}
	key, _ := Key(testSecret)
	for name, want := range map[string]string{
		"Content-Type": "application/json", "User-Agent": "burnlink", "Webhook-Id": "msg_1",
		"Webhook-Timestamp": strconv.Itoa(1700000000), "Webhook-Signature": Sign(key, "msg_1", 1700000000, []byte(wantBody)),
	} {
		if v := got.header.Get(name); v != want {
			t.Errorf("%s = %q, want %q", name, v, want)
		}
	}

	if err := c.Send(context.Background(), Message{URL: url, ID: "msg_2", Opened: opened}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	got = <-calls
	if got.header.Get("Webhook-Signature") != "" {
		t.Error("an unsigned call has a signature")
	}
	if want := `{"type":"secret.opened","timestamp":"2026-12-26T10:00:00Z","data":{}}`; got.body != want {
		t.Errorf("body = %s", got.body)
	}
}

func TestSendStatus(t *testing.T) {
	t.Parallel()
	for status, retry := range map[int]bool{301: false, 400: false, 404: false, 408: true, 429: true, 500: true, 503: true} {
		c, url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }, Timeout)
		why, again := reason(t, c.Send(context.Background(), Message{URL: url}))
		if why != ReasonStatus || again != retry {
			t.Errorf("%d: %s, retry %v", status, why, again)
		}
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	var followed atomic.Bool
	c, url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/next" {
			followed.Store(true)
			return
		}
		http.Redirect(w, r, "/next", http.StatusTemporaryRedirect)
	}, Timeout)
	if why, _ := reason(t, c.Send(context.Background(), Message{URL: url})); why != ReasonStatus || followed.Load() {
		t.Errorf("reason %s, followed %v", why, followed.Load())
	}
}

func TestASlowReceiverEndsAfterTheTimeout(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	c, url := serve(t, func(http.ResponseWriter, *http.Request) { <-release }, 100*time.Millisecond)
	t.Cleanup(func() { close(release) })
	why, retry := reason(t, c.Send(context.Background(), Message{URL: url}))
	if why != ReasonTimeout || !retry {
		t.Errorf("%s, retry %v", why, retry)
	}
}

func TestANameThatResolvesToARefusedAddressIsNotCalled(t *testing.T) {
	t.Parallel()
	var called atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called.Store(true) }))
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, allowPrivate := range []bool{false, true} {
		c := NewClient(allowPrivate)
		why, retry := reason(t, c.Send(context.Background(), Message{URL: "https://localhost:" + u.Port()}))
		if why != ReasonRefused || retry || called.Load() {
			t.Errorf("allowPrivate %v: %s, retry %v, called %v", allowPrivate, why, retry, called.Load())
		}
	}
}

func TestNoProxyOfTheEnvironment(t *testing.T) {
	var proxied atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { proxied.Store(true) }))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTPS_PROXY", proxy.URL)

	c := NewClient(false)
	why, _ := reason(t, c.Send(context.Background(), Message{URL: "https://receiver.invalid/"}))
	transport, ok := c.http.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil || proxied.Load() || why != ReasonConnection {
		t.Errorf("reason %s, proxied %v", why, proxied.Load())
	}
}
