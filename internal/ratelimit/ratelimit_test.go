// SPDX-License-Identifier: Apache-2.0

package ratelimit_test

import (
	"net/http"
	"net/netip"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func TestLimiterAllowsTheBurstThenRefuses(t *testing.T) {
	t.Parallel()

	c := &clock{now: time.Unix(1_000, 0)}
	l := ratelimit.New(3, time.Minute, 0, c.Now)
	for i := range 3 {
		if !l.Allow("a") {
			t.Fatalf("request %d refused inside the burst", i+1)
		}
	}
	if l.Allow("a") {
		t.Error("the fourth request got through")
	}
	if !l.Allow("b") {
		t.Error("another address shares the bucket")
	}
}

func TestLimiterRefillsOverTime(t *testing.T) {
	t.Parallel()

	c := &clock{now: time.Unix(1_000, 0)}
	l := ratelimit.New(4, time.Minute, 0, c.Now)
	for range 4 {
		l.Allow("a")
	}
	if l.Allow("a") {
		t.Fatal("the bucket is not empty")
	}
	c.now = c.now.Add(15 * time.Second) // a quarter of a minute refills one of four tokens
	if !l.Allow("a") {
		t.Error("no token after a quarter of the period")
	}
	if l.Allow("a") {
		t.Error("more than one token after a quarter of the period")
	}
	c.now = c.now.Add(time.Minute)
	for i := range 4 {
		if !l.Allow("a") {
			t.Errorf("request %d refused after a full period", i+1)
		}
	}
}

func TestLimiterForgetsTheOldestAddress(t *testing.T) {
	t.Parallel()

	c := &clock{now: time.Unix(1_000, 0)}
	l := ratelimit.New(1, time.Hour, 3, c.Now)
	for _, key := range []string{"a", "b", "c"} {
		l.Allow(key)
	}
	l.Allow("a") // a is the newest now, b the oldest
	l.Allow("d") // evicts b
	if l.Len() != 3 {
		t.Fatalf("Len = %d, want 3", l.Len())
	}
	if !l.Allow("b") {
		t.Error("b was not forgotten: its empty bucket is still there")
	}
	if l.Allow("a") {
		t.Error("a was forgotten, but it was seen last")
	}
}

func TestLimiterNeverHoldsMoreThanTheMaximum(t *testing.T) {
	t.Parallel()

	l := ratelimit.New(1, time.Hour, 50, nil)
	for i := range 500 {
		l.Allow("addr-" + strconv.Itoa(i))
	}
	if l.Len() != 50 {
		t.Errorf("Len = %d, want 50", l.Len())
	}
}

func request(remote string, forwarded ...string) *http.Request {
	r := &http.Request{RemoteAddr: remote, Header: http.Header{}}
	for _, f := range forwarded {
		r.Header.Add("X-Forwarded-For", f)
	}
	return r
}

func TestResolver(t *testing.T) {
	t.Parallel()

	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	tests := []struct {
		name    string
		trusted []netip.Prefix
		req     *http.Request
		want    string
	}{
		{"no proxy configured ignores the header", nil, request("192.0.2.1:1000", "203.0.113.9"), "192.0.2.1"},
		{"a peer that is not trusted ignores the header", trusted, request("192.0.2.1:1000", "203.0.113.9"), "192.0.2.1"},
		{"a trusted peer names the client", trusted, request("10.1.2.3:1000", "203.0.113.9"), "203.0.113.9"},
		{"the right most entry that is not a proxy wins", trusted, request("10.1.2.3:1000", "198.51.100.5, 203.0.113.9, 10.9.9.9"), "203.0.113.9"},
		{"a forged left entry is not believed", trusted, request("10.1.2.3:1000", "1.1.1.1, 203.0.113.9"), "203.0.113.9"},
		{"two header lines count as one list", trusted, request("10.1.2.3:1000", "1.1.1.1", "203.0.113.9"), "203.0.113.9"},
		{"only proxies falls back to the peer", trusted, request("10.1.2.3:1000", "10.4.4.4"), "10.1.2.3"},
		{"no header falls back to the peer", trusted, request("10.1.2.3:1000"), "10.1.2.3"},
		{"garbage falls back to the peer", trusted, request("10.1.2.3:1000", "not-an-address"), "10.1.2.3"},
		{"ipv6", trusted, request("[fd00::1]:1000", "2001:db8::7"), "2001:db8::/64"},
		{"mapped addresses are unwrapped", trusted, request("[::ffff:10.1.2.3]:1000", "203.0.113.9"), "203.0.113.9"},
		{"a peer without a port", nil, request("192.0.2.1"), "192.0.2.1"},
		{"a peer that is no address", nil, request("pipe"), "pipe"},
		{"an ipv6 peer counts by its /64", nil, request("[2001:db8:0:1:aaaa::1]:1000"), "2001:db8:0:1::/64"},
		{"the last address of a /64 has the same key", nil, request("[2001:db8:0:1:ffff:ffff:ffff:ffff]:1000"), "2001:db8:0:1::/64"},
		{"the next /64 has its own key", nil, request("[2001:db8:0:2::1]:1000"), "2001:db8:0:2::/64"},
		{"a mapped peer counts as ipv4", nil, request("[::ffff:192.0.2.1]:1000"), "192.0.2.1"},
		{"a mapped entry counts as ipv4", trusted, request("[fd00::1]:1000", "::ffff:192.0.2.1"), "192.0.2.1"},
		{"garbage falls back to the /64 of the peer", trusted, request("[fd00::1]:1000", "not-an-address"), "fd00::/64"},
		{"a neighbor of a proxy in its /64 is not trusted", []netip.Prefix{netip.MustParsePrefix("2001:db8::1/128")}, request("[2001:db8::2]:1000", "203.0.113.9"), "2001:db8::/64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ratelimit.NewResolver(tt.trusted).ClientIP(tt.req); got != tt.want {
				t.Errorf("ClientIP = %q, want %q", got, tt.want)
			}
		})
	}
}

// A client is forgotten per after its last request, also when no other request comes.
func TestLimiterForgetsAnIdleClientWithoutAnotherRequest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		l := ratelimit.New(2, time.Minute, 0, nil)
		wantLen := func(after time.Duration, want int) {
			t.Helper()
			time.Sleep(after)
			synctest.Wait()
			if got := l.Len(); got != want {
				t.Fatalf("Len = %d, want %d", got, want)
			}
		}
		l.Allow("a")
		l.Allow("b")
		wantLen(30*time.Second, 2)
		l.Allow("a") // a is due 30 seconds after b
		wantLen(30*time.Second-time.Nanosecond, 2)
		wantLen(time.Nanosecond, 1)
		wantLen(30*time.Second, 0)
		// The next client is forgotten as well.
		l.Allow("c")
		wantLen(time.Minute, 0)
	})
}
