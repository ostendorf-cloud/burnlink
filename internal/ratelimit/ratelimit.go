// SPDX-License-Identifier: Apache-2.0

// Package ratelimit holds the per client address budget of the secret endpoints and the
// resolution of the client address behind a trusted proxy.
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

// MaxAddresses is how many client addresses a Limiter remembers. When it is full the address
// that has not been seen for the longest time is forgotten.
const MaxAddresses = 100_000

// Limiter is a token bucket per client address. A bucket holds burst tokens and is refilled
// completely every per. It keeps at most MaxAddresses buckets in memory.
type Limiter struct {
	limit rate.Limit
	burst int
	max   int
	now   func() time.Time

	mu      sync.Mutex
	buckets map[string]*list.Element
	order   *list.List // front is the most recently seen address
}

type bucket struct {
	key     string
	limiter *rate.Limiter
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

	if el, ok := l.buckets[key]; ok {
		l.order.MoveToFront(el)
		b, _ := el.Value.(*bucket)
		return b.limiter.AllowN(l.now(), 1)
	}
	b := &bucket{key: key, limiter: rate.NewLimiter(l.limit, l.burst)}
	l.buckets[key] = l.order.PushFront(b)
	for l.order.Len() > l.max {
		oldest := l.order.Back()
		l.order.Remove(oldest)
		old, _ := oldest.Value.(*bucket)
		delete(l.buckets, old.key)
	}
	return b.limiter.AllowN(l.now(), 1)
}

// Len is the number of addresses the limiter remembers.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.order.Len()
}

// Resolver names the client address of a request. It reads X-Forwarded-For only when the TCP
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

// ClientIP returns the address the rate limit counts for the request. It is never empty.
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
		return peer.String()
	}
	var entries []string
	for _, line := range req.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(line, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			return peer.String()
		}
		addr = addr.Unmap()
		if !r.isTrusted(addr) {
			return addr.String()
		}
	}
	return peer.String()
}
