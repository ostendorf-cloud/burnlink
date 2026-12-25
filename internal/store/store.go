// SPDX-License-Identifier: Apache-2.0

// Package store defines the contract the HTTP handlers use to talk to the
// Valkey store: a value is written once with SET NX PX, consumed at most once
// with GETDEL, and asked about with EXISTS without being read.
package store

import (
	"context"
	"time"
)

// Store is the minimal key/value contract a handler needs.
//
// SetNX and GetDel are the two primitives the design rests on: a write that
// never overwrites an existing value, and a read that takes the value with it
// so two readers cannot both win. Exists is the check that asks whether a value
// is still there without reading or taking it.
type Store interface {
	// SetNX stores value under key with the given time to live, only if key
	// does not already hold a value. It reports whether the write happened.
	// ttl must be positive; a store is free to reject anything else, the
	// same way Redis's PX option does.
	SetNX(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error)
	// Exists reports whether key holds a value. It neither returns nor
	// removes the value.
	Exists(ctx context.Context, key string) (bool, error)
	// GetDel atomically returns and removes the value stored under key, and
	// reports whether key held one. A second call for the same key reports
	// false.
	GetDel(ctx context.Context, key string) ([]byte, bool, error)
}
