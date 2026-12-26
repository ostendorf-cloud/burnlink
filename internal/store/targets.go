// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// targetKeyPrefix keeps the notification targets apart from the secrets. It does not start with
// SecretKeyPrefix, so no id of a secret or of a request names a target.
const targetKeyPrefix = "notify:"

// Targets keeps the notification target of a secret, under a key of its own with the lifetime of
// the secret. It never looks inside a value. As with Secrets, an id is validated by the API layer.
type Targets struct {
	backend Backend
}

// NewTargets returns a Targets over backend.
func NewTargets(backend Backend) *Targets {
	return &Targets{backend: backend}
}

// Put stores the target of the secret id for ttl. It never overwrites one and returns ErrExists
// when the id has a target.
func (t *Targets) Put(ctx context.Context, id string, target []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("store: put target: ttl must be positive")
	}
	ok, err := t.backend.SetNX(ctx, targetKeyPrefix+id, target, ttl)
	if err != nil {
		return fmt.Errorf("store: put target: %w", err)
	}
	if !ok {
		return ErrExists
	}
	return nil
}

// Take returns the target of the secret id and deletes it in one store operation. It reports false
// when there is none.
func (t *Targets) Take(ctx context.Context, id string) ([]byte, bool, error) {
	value, ok, err := t.backend.GetDel(ctx, targetKeyPrefix+id)
	if err != nil {
		return nil, false, fmt.Errorf("store: take target: %w", err)
	}
	return value, ok, nil
}
