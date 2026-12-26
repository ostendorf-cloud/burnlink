// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// The keys of a request and of its reply. The colon after "request" and
// "reply" keeps them apart from the keys of secrets.
const (
	requestKeyPrefix = SecretKeyPrefix + "request:"
	replyKeyPrefix   = SecretKeyPrefix + "reply:"
)

const (
	tokenHashBytes = 32
	expiryBytes    = 8
)

// Requests keeps the inbox of a request link: a request that takes one reply,
// and the reply, which is handed out once. It uses the same primitives as
// Secrets.
//
// A request holds the SHA-256 of the token of its owner and its expiry in Unix
// milliseconds. A reply is stored under the id and that hash, so a caller with
// another token finds nothing and takes nothing.
//
// As with Secrets, an id is validated by the API layer, and a backend error
// does not say whether the command ran.
type Requests struct {
	backend Backend
	now     func() time.Time
}

// NewRequests returns a Requests over backend. A nil now means time.Now.
func NewRequests(backend Backend, now func() time.Time) *Requests {
	if now == nil {
		now = time.Now
	}
	return &Requests{backend: backend, now: now}
}

func replyKey(id string, tokenHash []byte) string {
	return replyKeyPrefix + id + ":" + base64.RawURLEncoding.EncodeToString(tokenHash)
}

// Create opens a request for ttl. It returns ErrExists when the id is taken.
func (r *Requests) Create(ctx context.Context, id string, tokenHash []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("store: create request: ttl must be positive")
	}
	if len(tokenHash) != tokenHashBytes {
		return errors.New("store: create request: not a token hash")
	}
	value := make([]byte, tokenHashBytes+expiryBytes)
	copy(value, tokenHash)
	binary.BigEndian.PutUint64(value[tokenHashBytes:], uint64(r.now().Add(ttl).UnixMilli())) //nolint:gosec // A time after 1970.
	ok, err := r.backend.SetNX(ctx, requestKeyPrefix+id, value, ttl)
	if err != nil {
		return fmt.Errorf("store: create request: %w", err)
	}
	if !ok {
		return ErrExists
	}
	return nil
}

// IsOpen reports whether the request still accepts a reply.
func (r *Requests) IsOpen(ctx context.Context, id string) (bool, error) {
	ok, err := r.backend.Exists(ctx, requestKeyPrefix+id)
	if err != nil {
		return false, fmt.Errorf("store: request exists: %w", err)
	}
	return ok, nil
}

// Reply takes the request, which makes this reply the only one, and stores it
// until the request would have expired. It returns ErrNotFound when the
// request is not open, or has less than a millisecond left. When the write
// after the take fails, the request is used up without a reply.
func (r *Requests) Reply(ctx context.Context, id string, reply []byte) error {
	value, ok, err := r.backend.GetDel(ctx, requestKeyPrefix+id)
	if err != nil {
		return fmt.Errorf("store: take request: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	if len(value) != tokenHashBytes+expiryBytes {
		return errors.New("store: take request: the stored request is malformed")
	}
	expires := time.UnixMilli(int64(binary.BigEndian.Uint64(value[tokenHashBytes:]))) //nolint:gosec // Written by Create.
	// The store holds a lifetime in milliseconds.
	ttl := expires.Sub(r.now()).Truncate(time.Millisecond)
	if ttl < time.Millisecond {
		return ErrNotFound
	}
	written, err := r.backend.SetNX(ctx, replyKey(id, value[:tokenHashBytes]), reply, ttl)
	if err != nil {
		return fmt.Errorf("store: put reply: %w", err)
	}
	if !written {
		return ErrExists
	}
	return nil
}

// Check reports whether the reply is there. It returns false while the request
// is open, whatever the token hash, and ErrNotFound when there is neither an
// open request nor a reply for the hash. It takes nothing.
func (r *Requests) Check(ctx context.Context, id string, tokenHash []byte) (bool, error) {
	// The request first: Reply removes it before it writes the reply, so the
	// other order can report a fresh reply as gone.
	open, err := r.IsOpen(ctx, id)
	if err != nil || open {
		return false, err
	}
	ready, err := r.backend.Exists(ctx, replyKey(id, tokenHash))
	if err != nil {
		return false, fmt.Errorf("store: reply exists: %w", err)
	}
	if !ready {
		return false, ErrNotFound
	}
	return true, nil
}

// Take returns the reply and deletes it in one store operation. It returns
// ErrNotFound when there is nothing for the id and the token hash.
func (r *Requests) Take(ctx context.Context, id string, tokenHash []byte) ([]byte, error) {
	value, ok, err := r.backend.GetDel(ctx, replyKey(id, tokenHash))
	if err != nil {
		return nil, fmt.Errorf("store: take reply: %w", err)
	}
	if !ok {
		return nil, ErrNotFound
	}
	return value, nil
}
