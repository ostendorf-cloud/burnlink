// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/store"
)

const requestID = "BBBBBBBBBBBBBBBBBBBBBB"

var (
	ownerHash = bytes.Repeat([]byte{1}, 32)
	wrongHash = bytes.Repeat([]byte{2}, 32)
)

func newRequests(t *testing.T) (*store.Requests, *fake, *time.Time) {
	t.Helper()
	f, now := newFake()
	r := store.NewRequests(f, func() time.Time { return *now })
	mustNil(t, r.Create(context.Background(), requestID, ownerHash, time.Hour))
	return r, f, now
}

func TestARequestTakesOneReply(t *testing.T) {
	t.Parallel()
	r, _, _ := newRequests(t)
	ctx := context.Background()

	var accepted, refused atomic.Int64
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			switch err := r.Reply(ctx, requestID, []byte("reply")); {
			case err == nil:
				accepted.Add(1)
			case errors.Is(err, store.ErrNotFound):
				refused.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 || refused.Load() != 19 {
		t.Errorf("accepted %d, refused %d", accepted.Load(), refused.Load())
	}
}

func TestCheckAndTake(t *testing.T) {
	t.Parallel()
	r, _, _ := newRequests(t)
	ctx := context.Background()

	if ready, err := r.Check(ctx, requestID, ownerHash); ready || err != nil {
		t.Errorf("check of an open request = %v, %v", ready, err)
	}
	mustNil(t, r.Reply(ctx, requestID, []byte("reply")))
	if ready, err := r.Check(ctx, requestID, ownerHash); !ready || err != nil {
		t.Errorf("check with a reply = %v, %v", ready, err)
	}
	if _, err := r.Check(ctx, requestID, wrongHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("check with a wrong token = %v", err)
	}
	if _, err := r.Take(ctx, requestID, wrongHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("take with a wrong token = %v", err)
	}
	got, err := r.Take(ctx, requestID, ownerHash)
	if err != nil || string(got) != "reply" {
		t.Errorf("take = %q, %v", got, err)
	}
	if _, err := r.Take(ctx, requestID, ownerHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second take = %v", err)
	}
}

func TestAReplyEndsWithItsRequest(t *testing.T) {
	t.Parallel()
	r, _, now := newRequests(t)
	ctx := context.Background()

	*now = now.Add(59 * time.Minute)
	mustNil(t, r.Reply(ctx, requestID, []byte("reply")))
	*now = now.Add(time.Minute - time.Millisecond)
	if ready, err := r.Check(ctx, requestID, ownerHash); !ready || err != nil {
		t.Errorf("check just before the expiry = %v, %v", ready, err)
	}
	*now = now.Add(time.Millisecond)
	if _, err := r.Take(ctx, requestID, ownerHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("take at the expiry = %v", err)
	}
}

func TestARequestWithLessThanAMillisecondLeftTakesNoReply(t *testing.T) {
	t.Parallel()
	f, now := newFake()
	// The clock of the service is ahead of the clock of the store.
	ahead := time.Hour - time.Microsecond
	var skew time.Duration
	r := store.NewRequests(f, func() time.Time { return now.Add(skew) })
	ctx := context.Background()
	mustNil(t, r.Create(ctx, requestID, ownerHash, time.Hour))
	skew = ahead
	if err := r.Reply(ctx, requestID, []byte("reply")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Reply = %v, want ErrNotFound", err)
	}
}

func TestABackendFailureOfARequestIsNotNotFound(t *testing.T) {
	t.Parallel()
	r, f, _ := newRequests(t)
	ctx := context.Background()
	f.failWith, f.existsErr = errBoom, errBoom

	_, takeErr := r.Take(ctx, requestID, ownerHash)
	_, checkErr := r.Check(ctx, requestID, ownerHash)
	_, openErr := r.IsOpen(ctx, requestID)
	for name, err := range map[string]error{
		"create": r.Create(ctx, "CCCCCCCCCCCCCCCCCCCCCA", ownerHash, time.Hour),
		"reply":  r.Reply(ctx, requestID, []byte("x")),
		"take":   takeErr,
		"check":  checkErr,
		"open":   openErr,
	} {
		if !errors.Is(err, errBoom) || errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s = %v, want the backend error", name, err)
		}
	}
}
