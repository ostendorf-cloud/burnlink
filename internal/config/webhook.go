// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/govue/envconf"
)

// loadSigningKey reads NOTIFY_WEBHOOK_SIGNING_KEY or its _FILE twin and
// returns the problem it found appended to problems. No key is valid: the
// webhook is then sent unsigned, see "Pickup notification" in
// docs/concepts/burnlink.md. A key that does not parse is a startup error,
// whatever NOTIFY_WEBHOOK_ENABLED says, so a typo never leaves the operator
// believing the notifications are signed. The value is never echoed: it is
// the key.
func loadSigningKey(l *envconf.Loader, problems []error) (notify.SigningKey, []error) {
	raw := l.SecretOrFile("NOTIFY_WEBHOOK_SIGNING_KEY")
	if raw == "" {
		return notify.SigningKey{}, problems
	}
	key, err := notify.ParseSigningKey(raw)
	if err != nil {
		return notify.SigningKey{}, append(problems, errors.New(
			"NOTIFY_WEBHOOK_SIGNING_KEY: must be base64 of 24 to 64 random bytes, optionally prefixed whsec_, and not all zero"))
	}
	return key, problems
}
