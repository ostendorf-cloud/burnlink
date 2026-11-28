// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"strings"
	"sync"
	"time"
)

const (
	// budgetWindow is the length of one budget period.
	budgetWindow = time.Hour
	// perRecipientPerWindow is the most mails one address gets in a period. It
	// keeps the service from being a way to flood one person.
	perRecipientPerWindow = 3
	// DefaultMailsPerHour is the default cap on all mails of one pod in a
	// period. It keeps the service from being a way to send mail in bulk.
	DefaultMailsPerHour = 60
)

// mailBudget bounds the mail one pod sends. It is a fixed window: the first
// mail starts a period, and when it ends every count starts again.
//
// It never holds an address. A recipient is counted under an HMAC of the lower
// case address with a key made at start, so the counts say nothing about who
// was mailed and are gone on a restart. Only a mail that passed adds an
// entry, so the map holds at most perHour entries.
type mailBudget struct {
	mu      sync.Mutex
	now     func() time.Time
	key     [32]byte
	perHour int

	start time.Time
	total int
	seen  map[[sha256.Size]byte]int
}

func newMailBudget(perHour int, now func() time.Time) *mailBudget {
	b := &mailBudget{now: now, perHour: perHour, seen: map[[sha256.Size]byte]int{}}
	// Since Go 1.24 Read never returns an error and always fills the slice.
	_, _ = rand.Read(b.key[:])
	return b
}

// allow reports whether a mail to addr fits the budget, and counts it when it
// does.
func (b *mailBudget) allow(addr string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if b.start.IsZero() || !now.Before(b.start.Add(budgetWindow)) {
		b.start = now
		b.total = 0
		clear(b.seen)
	}
	mac := hmac.New(sha256.New, b.key[:])
	mac.Write([]byte(strings.ToLower(addr)))
	var k [sha256.Size]byte
	copy(k[:], mac.Sum(nil))

	if b.total >= b.perHour || b.seen[k] >= perRecipientPerWindow {
		return false
	}
	b.total++
	b.seen[k]++
	return true
}
