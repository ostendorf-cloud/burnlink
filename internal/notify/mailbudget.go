// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const (
	// budgetWindow is the length of one budget period.
	budgetWindow = time.Hour
	// perRecipientPerWindow is the most mails one address gets in a period. It
	// keeps the service from being a way to flood one person.
	perRecipientPerWindow = 3
	// DefaultMailsPerHour is the default cap on all mails of the application in
	// a period. It keeps the service from being a way to send mail in bulk.
	DefaultMailsPerHour = 60

	// BudgetKeyBytes is the length of the HMAC key of the budget.
	BudgetKeyBytes = 32

	// budgetKeyPrefix starts every key the budget writes. The per address key
	// is the prefix, "addr:" and the hex of the HMAC. The total has one key.
	budgetKeyPrefix = "mailbudget:"
	totalBudgetKey  = budgetKeyPrefix + "total"
)

// BudgetStore is the counter store behind the mail budget. Every pod of the
// application uses the same one, so the counts are shared.
type BudgetStore interface {
	// Incr adds one to the counter under key and returns the new value. A
	// counter that did not exist, or had expired, starts at zero and gets ttl.
	// The write and the lifetime are one atomic step, and a counter that
	// already has a lifetime keeps it, so the period runs from the first mail.
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
}

// MailBudget bounds the mail the whole application sends. It is a fixed
// window per counter: the first mail of an address starts that address's hour,
// and the first mail of all starts the total's hour.
//
// It never holds an address. A recipient is counted under an HMAC of the lower
// case address with a key every pod shares, so the same address maps to the
// same counter on every pod and the store says nothing about who was mailed.
// The counters live in the store, one hour each, and survive a restart.
//
// When the store cannot be reached the budget cannot be checked, so no mail is
// sent. A budget that is unavailable never counts as an open one.
type MailBudget struct {
	store   BudgetStore
	key     [BudgetKeyBytes]byte
	perHour int
}

// NewMailBudget returns the budget over store. key is the shared HMAC key and
// must not be all zero. perHour is the cap on all mails in an hour, and zero
// or less means DefaultMailsPerHour.
func NewMailBudget(store BudgetStore, key [BudgetKeyBytes]byte, perHour int) (*MailBudget, error) {
	if store == nil {
		return nil, errors.New("notify: mail budget needs a counter store")
	}
	if key == [BudgetKeyBytes]byte{} {
		return nil, errors.New("notify: mail budget key is not set")
	}
	if perHour <= 0 {
		perHour = DefaultMailsPerHour
	}
	return &MailBudget{store: store, key: key, perHour: perHour}, nil
}

// String keeps the key out of %v, %+v and %s. The value receiver covers a
// MailBudget and a pointer to one.
func (MailBudget) String() string { return "notify.MailBudget" }

// GoString keeps the key out of %#v.
func (MailBudget) GoString() string { return "notify.MailBudget" }

// recipientKey is the store key of addr: the hex of the HMAC of the lower case
// address, never the address.
func (b *MailBudget) recipientKey(addr string) string {
	mac := hmac.New(sha256.New, b.key[:])
	mac.Write([]byte(strings.ToLower(addr)))
	return budgetKeyPrefix + "addr:" + hex.EncodeToString(mac.Sum(nil))
}

// allow reports whether a mail to addr fits the budget, and counts it when it
// does. The address counter is drawn first, so a flood to one address stops
// there and does not use up the total. A mail that the total then refuses has
// still drawn from its address, which can only make the address wait longer.
//
// A store failure returns errBudgetUnavailable and no cause: the cause could
// carry a key, and the key holds the address hash.
func (b *MailBudget) allow(ctx context.Context, addr string) (bool, error) {
	if b == nil || b.store == nil {
		return false, errBudgetUnavailable
	}
	n, err := b.store.Incr(ctx, b.recipientKey(addr), budgetWindow)
	if err != nil {
		return false, errBudgetUnavailable
	}
	if n > perRecipientPerWindow {
		return false, nil
	}
	n, err = b.store.Incr(ctx, totalBudgetKey, budgetWindow)
	if err != nil {
		return false, errBudgetUnavailable
	}
	return n <= int64(b.perHour), nil
}
