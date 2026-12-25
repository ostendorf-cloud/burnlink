// SPDX-License-Identifier: Apache-2.0

// Package ratelimit holds the per client budget of the secret endpoints and the resolution of
// the client address behind a trusted proxy. A client is an IPv4 address or an IPv6 /64.
package ratelimit

import (
	"container/list"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// MaxAddresses is how many clients, IPv4 addresses or IPv6 /64 prefixes, a Limiter remembers.
// When it is full the one that has not been seen for the longest time is forgotten.
const MaxAddresses = 100_000

// Limiter is a token bucket per client, which the caller names by a key. A bucket holds burst
// tokens and is refilled completely every per. It forgets a client per after its last request and
// keeps at most MaxAddresses buckets in memory.
type Limiter struct {
	limit rate.Limit
	burst int
	per   time.Duration
	max   int
	now   func() time.Time

	mu      sync.Mutex
	buckets map[string]*list.Element
	order   *list.List // front is the most recently seen client
	armed   bool       // a timer is waiting to call forget
}

type bucket struct {
	key     string
	limiter *rate.Limiter
	seen    time.Time
}

// New returns a Limiter. A nil now means time.Now. A capacity below 1 means MaxAddresses.
func New(burst int, per time.Duration, capacity int, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	if capacity < 1 {
		capacity = MaxAddresses
	}
	return &Limiter{
		limit:   rate.Every(per / time.Duration(burst)),
		burst:   burst,
		per:     per,
		max:     capacity,
		now:     now,
		buckets: make(map[string]*list.Element),
		order:   list.New(),
	}
}

// Allow takes one token of the bucket of key and reports whether there was one.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if el, ok := l.buckets[key]; ok {
		l.order.MoveToFront(el)
		b, _ := el.Value.(*bucket)
		b.seen = now
		return b.limiter.AllowN(now, 1)
	}
	b := &bucket{key: key, limiter: rate.NewLimiter(l.limit, l.burst), seen: now}
	l.buckets[key] = l.order.PushFront(b)
	for l.order.Len() > l.max {
		l.dropOldest()
	}
	if !l.armed {
		l.armed = true
		time.AfterFunc(l.per, l.forget)
	}
	return b.limiter.AllowN(now, 1)
}

// dropOldest removes the client that has not been seen for the longest time.
func (l *Limiter) dropOldest() {
	b, _ := l.order.Remove(l.order.Back()).(*bucket)
	delete(l.buckets, b.key)
}

// forget drops every client whose last request is at least per ago. Its bucket is full again, so
// it says nothing a new one would not. The list is ordered by the last request, so forget stops
// at the first client that stays, and waits until that one is due.
func (l *Limiter) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	for l.order.Len() > 0 {
		b, _ := l.order.Back().Value.(*bucket)
		if wait := l.per - now.Sub(b.seen); wait > 0 {
			time.AfterFunc(wait, l.forget)
			return
		}
		l.dropOldest()
	}
	l.armed = false
}

// Len is the number of clients the limiter remembers.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.order.Len()
}

// Resolver names the client of a request, an IPv4 address or an IPv6 /64. It reads X-Forwarded-For only when the TCP
// peer is one of the trusted proxies.
type Resolver struct {
	trusted []netip.Prefix
}

// NewResolver returns a Resolver for the trusted proxy ranges. With none, every request counts
// as coming from its TCP peer.
func NewResolver(trusted []netip.Prefix) *Resolver { return &Resolver{trusted: trusted} }

func (r *Resolver) isTrusted(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, p := range r.trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// clientKey is the key of an unmapped address: an IPv4 address as it is, an IPv6 address as its
// /64, because one client holds all addresses of its prefix.
func clientKey(addr netip.Addr) string {
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// ClientIP returns the key the rate limit counts for the request: the IPv4 address of the client
// or the /64 of its IPv6 address. It is never empty.
//
// The entries of X-Forwarded-For are read from the right. The first one that no trusted proxy
// wrote is the client. When every entry is a trusted proxy, or one is not an address, the TCP
// peer counts.
func (r *Resolver) ClientIP(req *http.Request) string {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	if !r.isTrusted(peer) {
		return clientKey(peer)
	}
	var entries []string
	for _, line := range req.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(line, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			return clientKey(peer)
		}
		addr = addr.Unmap()
		if !r.isTrusted(addr) {
			return clientKey(addr)
		}
	}
	return clientKey(peer)
}
