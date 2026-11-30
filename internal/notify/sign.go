// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
)

// The signature follows the symmetric scheme of Standard Webhooks, see
// "Pickup notification" in docs/concepts/burnlink.md. A receiver can verify it
// with any library of that specification. Change both together.
const (
	// Header names of the three values of one signed request.
	headerID        = "Webhook-Id"
	headerTimestamp = "Webhook-Timestamp"
	headerSignature = "Webhook-Signature"

	// signatureVersion starts every signature in the signature header.
	signatureVersion = "v1,"

	// keyPrefix is the optional prefix of the key's text form.
	keyPrefix = "whsec_"

	// SigningKeyMinBytes and SigningKeyMaxBytes bound the decoded key, the
	// range the specification names for a symmetric secret.
	SigningKeyMinBytes = 24
	SigningKeyMaxBytes = 64
)

// ErrInvalidSigningKey is returned by ParseSigningKey. It never carries any
// part of the value: the value is the key.
var ErrInvalidSigningKey = errors.New("notify: invalid webhook signing key")

// SigningKey is the one operator key that signs every webhook notification.
// The zero value is no key, and a notification is then sent unsigned. The key
// never appears in an error, in a log line or in the output of any fmt verb,
// also inside a struct that holds it in an exported field. fmt cannot call a
// method on an unexported field and prints its bytes, so such a struct is never
// printed.
type SigningKey struct {
	key []byte
}

// ParseSigningKey reads the text form of a key: standard base64 with padding
// of 24 to 64 random bytes, with an optional whsec_ prefix. An all zero key is
// refused, it is no key. The error is always ErrInvalidSigningKey.
func ParseSigningKey(raw string) (SigningKey, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(raw, keyPrefix))
	if err != nil || len(key) < SigningKeyMinBytes || len(key) > SigningKeyMaxBytes {
		return SigningKey{}, ErrInvalidSigningKey
	}
	var zero byte
	for _, b := range key {
		zero |= b
	}
	if zero == 0 {
		return SigningKey{}, ErrInvalidSigningKey
	}
	return SigningKey{key: key}, nil
}

// IsSet reports whether k holds a key.
func (k SigningKey) IsSet() bool { return len(k.key) > 0 }

// String keeps the key out of %v, %+v and %s.
func (k SigningKey) String() string {
	if !k.IsSet() {
		return "notify.SigningKey{unset}"
	}
	return "notify.SigningKey{set}"
}

// Format writes String under every verb. String alone does not cover the
// integer verbs %d, %o, %b, %c and %U, which print the bytes of the key, also
// inside a struct that holds it. Format takes precedence over String and
// GoString, so %#v prints the same marker.
func (k SigningKey) Format(f fmt.State, _ rune) {
	// A failed write to the print state has no caller to report to, fmt
	// itself ignores it.
	_, _ = io.WriteString(f, k.String())
}

// GoString keeps the key out of %#v.
func (k SigningKey) GoString() string { return k.String() }

// LogValue keeps the key out of a structured log line.
func (k SigningKey) LogValue() slog.Value { return slog.StringValue(k.String()) }

// sign returns the value of the signature header for one request: the
// version, a comma and the base64 of HMAC-SHA256 over the id, the Unix time in
// seconds and the body, joined by full stops. The time is part of the signed
// text, so a receiver that checks it against its own clock can refuse a replay.
func (k SigningKey) sign(id string, unix int64, body []byte) string {
	mac := hmac.New(sha256.New, k.key)
	mac.Write([]byte(id))
	mac.Write([]byte{'.'})
	mac.Write([]byte(strconv.FormatInt(unix, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return signatureVersion + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
