// SPDX-License-Identifier: Apache-2.0

// Package store defines the contract the HTTP handlers use to talk to the
// Valkey store: a value is written once with SET NX PX, consumed exactly once
// with GETDEL, or read without being taken at all.
package store

import (
	"context"
	"time"
)

// Store is the minimal key/value contract a handler needs.
//
// SetNX and GetDel are the two primitives the design rests on: a write that
// never overwrites an existing value, and a read that takes the value with it
// so two readers cannot both win. Get is the check that asks whether a value
// is still there without taking it.
type Store interface {
	// SetNX stores value under key with the given time to live, only if key
	// does not already hold a value. It reports whether the write happened.
	// ttl must be positive; a store is free to reject anything else, the
	// same way Redis's PX option does.
	SetNX(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error)
	// Get returns the value stored under key without removing it, and
	// reports whether key held one.
	Get(ctx context.Context, key string) ([]byte, bool, error)
	// GetDel atomically returns and removes the value stored under key, and
	// reports whether key held one. A second call for the same key reports
	// false.
	GetDel(ctx context.Context, key string) ([]byte, bool, error)
}
