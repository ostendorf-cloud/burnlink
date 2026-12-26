// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

func TestTargetsAreTakenOnceAndExpire(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	mem := memstore.New()
	mem.Now = func() time.Time { return now }
	targets := store.NewTargets(&fake{Store: mem})
	secrets := store.NewSecrets(&fake{Store: mem})

	if err := targets.Put(ctx, "an-id", []byte("target"), time.Minute); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := targets.Put(ctx, "an-id", []byte("other"), time.Minute); !errors.Is(err, store.ErrExists) {
		t.Errorf("second Put = %v, want ErrExists", err)
	}
	// The key of the target is not the key of the secret.
	if ok, err := secrets.Exists(ctx, "an-id"); err != nil || ok {
		t.Errorf("a target shows as a secret: %v, %v", ok, err)
	}
	if err := secrets.Put(ctx, "an-id", []byte("secret"), time.Minute); err != nil {
		t.Errorf("a target blocks the secret: %v", err)
	}
	value, ok, err := targets.Take(ctx, "an-id")
	if err != nil || !ok || string(value) != "target" {
		t.Errorf("Take = %q, %v, %v", value, ok, err)
	}
	if _, ok, err := targets.Take(ctx, "an-id"); err != nil || ok {
		t.Errorf("second Take = %v, %v", ok, err)
	}

	if err := targets.Put(ctx, "short", []byte("target"), time.Minute); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	if _, ok, _ := targets.Take(ctx, "short"); ok {
		t.Error("an expired target is still there")
	}
}

func TestTargetsRefuseAndReportErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	targets := store.NewTargets(&fake{Store: memstore.New(), failWith: errBoom})

	if err := targets.Put(ctx, "an-id", []byte("x"), 0); err == nil {
		t.Error("a target without a lifetime is stored")
	}
	if err := targets.Put(ctx, "an-id", []byte("x"), time.Minute); !errors.Is(err, errBoom) {
		t.Errorf("Put = %v", err)
	}
	if _, _, err := targets.Take(ctx, "an-id"); !errors.Is(err, errBoom) {
		t.Errorf("Take = %v", err)
	}
}
