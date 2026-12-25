// SPDX-License-Identifier: Apache-2.0

package memstore

import (
	"context"
	"testing"
	"time"
)

func TestSetNXWritesOnlyWhenTheKeyIsAbsent(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()

	ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute)
	if err != nil || !ok {
		t.Fatalf("first SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	ok, err = s.SetNX(ctx, "k", []byte("b"), time.Minute)
	if err != nil || ok {
		t.Fatalf("second SetNX = (%v, %v), want (false, nil)", ok, err)
	}

	value, found, err := s.GetDel(ctx, "k")
	if err != nil || !found || string(value) != "a" {
		t.Fatalf("GetDel = (%q, %v, %v), want (\"a\", true, nil): the second write must not have won", value, found, err)
	}
}

func TestSetNXRejectsANonPositiveTTL(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()

	for _, ttl := range []time.Duration{0, -time.Second} {
		if ok, err := s.SetNX(ctx, "k", []byte("a"), ttl); err == nil || ok {
			t.Errorf("SetNX(ttl=%v) = (%v, %v), want an error", ttl, ok, err)
		}
	}
}

func TestSetNXCanWriteAgainOnceTheOldValueHasExpired(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	s := New()
	s.Now = func() time.Time { return now }
	ctx := context.Background()

	if ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute); err != nil || !ok {
		t.Fatalf("first SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	now = now.Add(time.Minute)
	ok, err := s.SetNX(ctx, "k", []byte("b"), time.Minute)
	if err != nil || !ok {
		t.Fatalf("SetNX after expiry = (%v, %v), want (true, nil)", ok, err)
	}

	value, found, err := s.GetDel(ctx, "k")
	if err != nil || !found || string(value) != "b" {
		t.Fatalf("GetDel = (%q, %v, %v), want (\"b\", true, nil)", value, found, err)
	}
}

func TestExistsReportsFalseForAnUnknownKey(t *testing.T) {
	t.Parallel()

	s := New()
	found, err := s.Exists(context.Background(), "missing")
	if err != nil || found {
		t.Fatalf("Exists(missing) = (%v, %v), want (false, nil)", found, err)
	}
}

func TestExistsReportsFalseOnceTheValueHasExpired(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	s := New()
	s.Now = func() time.Time { return now }
	ctx := context.Background()

	if ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute); err != nil || !ok {
		t.Fatalf("SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	now = now.Add(time.Minute)
	found, err := s.Exists(ctx, "k")
	if err != nil || found {
		t.Fatalf("Exists after expiry = (%v, %v), want (false, nil)", found, err)
	}
}

func TestExistsDoesNotRemoveTheValue(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()
	if ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute); err != nil || !ok {
		t.Fatalf("SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	for i := range 3 {
		found, err := s.Exists(ctx, "k")
		if err != nil || !found {
			t.Fatalf("Exists call %d = (%v, %v), want (true, nil)", i, found, err)
		}
	}
	value, found, err := s.GetDel(ctx, "k")
	if err != nil || !found || string(value) != "a" {
		t.Fatalf("GetDel = (%q, %v, %v), want (\"a\", true, nil)", value, found, err)
	}
}

func TestGetDelRemovesTheValueOnTheFirstCallOnly(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()
	if ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute); err != nil || !ok {
		t.Fatalf("SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	value, found, err := s.GetDel(ctx, "k")
	if err != nil || !found || string(value) != "a" {
		t.Fatalf("first GetDel = (%q, %v, %v), want (\"a\", true, nil)", value, found, err)
	}

	value, found, err = s.GetDel(ctx, "k")
	if err != nil || found || value != nil {
		t.Fatalf("second GetDel = (%v, %v, %v), want (nil, false, nil)", value, found, err)
	}
}

func TestGetDelReportsFalseForAnExpiredValueAndStillRemovesIt(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	s := New()
	s.Now = func() time.Time { return now }
	ctx := context.Background()
	if ok, err := s.SetNX(ctx, "k", []byte("a"), time.Minute); err != nil || !ok {
		t.Fatalf("SetNX = (%v, %v), want (true, nil)", ok, err)
	}

	now = now.Add(time.Minute)
	value, found, err := s.GetDel(ctx, "k")
	if err != nil || found || value != nil {
		t.Fatalf("GetDel after expiry = (%v, %v, %v), want (nil, false, nil)", value, found, err)
	}

	if found, _ := s.Exists(ctx, "k"); found {
		t.Fatalf("Exists after GetDel = found, want the expired entry gone")
	}
}

func TestStoredValuesAreIndependentOfTheCallersSlice(t *testing.T) {
	t.Parallel()

	s := New()
	ctx := context.Background()
	original := []byte("a")
	if ok, err := s.SetNX(ctx, "k", original, time.Minute); err != nil || !ok {
		t.Fatalf("SetNX = (%v, %v), want (true, nil)", ok, err)
	}
	original[0] = 'z'

	value, _, err := s.GetDel(ctx, "k")
	if err != nil || string(value) != "a" {
		t.Fatalf("GetDel = (%q, %v), want (\"a\", nil): mutating the caller's slice must not reach the store", value, err)
	}
}
