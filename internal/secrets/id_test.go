// SPDX-License-Identifier: Apache-2.0

package secrets_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/burnlink/internal/secrets"
)

func TestNewIDIsValidAndUnique(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for range 1000 {
		id, err := secrets.NewID()
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 22 || !secrets.ValidID(id) {
			t.Fatalf("id %q is not valid", id)
		}
		if seen[id] {
			t.Fatalf("id %q came twice", id)
		}
		seen[id] = true
	}
}

func TestValidID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		id   string
		want bool
	}{
		{"AAAAAAAAAAAAAAAAAAAAAA", true},
		{"abcdefghijklmnopqrstuQ", true},
		{"-_-_-_-_-_-_-_-_-_-_-Q", true},
		{"", false},
		{"x", false},
		{"AAAAAAAAAAAAAAAAAAAAA", false},   // 21
		{"AAAAAAAAAAAAAAAAAAAAAAA", false}, // 23
		{"AAAAAAAAAAAAAAAAAAAAAB", false},  // trailing bits set: a second spelling of an id
		{"AAAAAAAAAAAAAAAAAAAAA=", false},  // padding
		{"AAAAAAAAAAAAAAAAAAAAA+", false},  // the standard alphabet
		{"AAAAAAAAAAAAAAAAAAAAA/", false},
		{"AAAAAAAAAAAAAAAAAAAA A", false},
		{"AAAAAAAAAAAAAAAAAAAAA\n", false},
		{"ÄAAAAAAAAAAAAAAAAAAAA", false},
		{strings.Repeat("A", 1000), false},
	}
	for _, tt := range tests {
		if got := secrets.ValidID(tt.id); got != tt.want {
			t.Errorf("ValidID(%q) = %t, want %t", tt.id, got, tt.want)
		}
	}
}

func TestEveryValidIDIsCanonical(t *testing.T) {
	t.Parallel()

	raw := make([]byte, 16)
	for i := range raw {
		raw[i] = byte(i * 17)
	}
	id := base64.RawURLEncoding.EncodeToString(raw)
	if !secrets.ValidID(id) {
		t.Errorf("the canonical encoding %q is refused", id)
	}
}

func FuzzValidID(f *testing.F) {
	for _, seed := range []string{"AAAAAAAAAAAAAAAAAAAAAA", "", "x", "AAAAAAAAAAAAAAAAAAAAAB", "AAAAAAAAAAAAAAAAAAAAA=", "../../etc/passwd", "-_-_-_-_-_-_-_-_-_-_-Q"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, id string) {
		if !secrets.ValidID(id) {
			return
		}
		// Whatever passes the gate is the one canonical spelling of 16 bytes.
		raw, err := base64.RawURLEncoding.Strict().DecodeString(id)
		if err != nil || len(raw) != 16 {
			t.Fatalf("%q passed but decodes to %d bytes, %v", id, len(raw), err)
		}
		if base64.RawURLEncoding.EncodeToString(raw) != id {
			t.Fatalf("%q is not canonical", id)
		}
		if len(id) != 22 || strings.ContainsAny(id, "/+=\n ") {
			t.Fatalf("%q has a shape no id has", id)
		}
	})
}
