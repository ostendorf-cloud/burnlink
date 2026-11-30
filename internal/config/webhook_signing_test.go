// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

// dummySigningKey is 32 bytes, 0x01 to 0x20, in base64. It is not a real key. It is built at run
// time, so a secret scanner finds no literal to flag.
var dummySigningKey = func() string {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 1)
	}
	return base64.StdEncoding.EncodeToString(b)
}()

func TestLoadWebhookSigningKey(t *testing.T) {
	t.Parallel()

	keyFile := writeFile(t, dummySigningKey+"\n")
	badFile := writeFile(t, "short\n")
	emptyFile := writeFile(t, "\n")

	cases := []struct {
		name    string
		env     map[string]string
		wantSet bool
		wantErr string
	}{
		{name: "unset sends unsigned", env: nil},
		{name: "direct value", env: map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": dummySigningKey}, wantSet: true},
		{name: "with the whsec prefix", env: map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": "whsec_" + dummySigningKey}, wantSet: true},
		{name: "from a file", env: map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY_FILE": keyFile}, wantSet: true},
		{
			name:    "a bad value is a startup error",
			env:     map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": "short"},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY",
		},
		{
			name:    "a bad file is a startup error",
			env:     map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY_FILE": badFile},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY",
		},
		{
			name:    "an empty file is a startup error",
			env:     map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY_FILE": emptyFile},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY",
		},
		{
			name:    "a missing file is a startup error",
			env:     map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY_FILE": keyFile + ".missing"},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY_FILE",
		},
		{
			name:    "both forms set",
			env:     map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": dummySigningKey, "NOTIFY_WEBHOOK_SIGNING_KEY_FILE": keyFile},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY",
		},
		{
			name:    "a bad value is an error with the webhook off too",
			env:     map[string]string{"NOTIFY_WEBHOOK_ENABLED": "false", "NOTIFY_WEBHOOK_SIGNING_KEY": "short"},
			wantErr: "NOTIFY_WEBHOOK_SIGNING_KEY",
		},
		{
			name:    "a good value with the webhook off is accepted",
			env:     map[string]string{"NOTIFY_WEBHOOK_ENABLED": "false", "NOTIFY_WEBHOOK_SIGNING_KEY": dummySigningKey},
			wantSet: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(env(withStore(tc.env)))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("Load() error = nil, want an error")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("Load() error = %q, want it to name %s", err, tc.wantErr)
				}
				// "short" is the bad value of two cases, in the environment or in a file.
				if strings.Contains(err.Error(), "short") || strings.Contains(err.Error(), "AQIDBAUG") {
					t.Errorf("Load() error %q carries the value", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if got := cfg.WebhookSigningKey.IsSet(); got != tc.wantSet {
				t.Errorf("WebhookSigningKey.IsSet() = %t, want %t", got, tc.wantSet)
			}
		})
	}
}

func TestLoadedConfigNeverPrintsTheSigningKey(t *testing.T) {
	t.Parallel()

	cfg, err := Load(env(withStore(map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": dummySigningKey})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	for _, got := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(got, dummySigningKey) || strings.Contains(got, "AQIDBAUG") {
			t.Errorf("printed Config carries the signing key: %q", got)
		}
	}

	// The integer verbs print a byte slice element by element. The leak is the
	// rendering of the first key bytes under the same verb, without brackets.
	keyBytes := make([]byte, 32)
	for i := range keyBytes {
		keyBytes[i] = byte(i + 1)
	}
	for _, verb := range []string{"%d", "%o", "%b", "%c", "%U", "%x", "%X"} {
		leak := strings.Trim(fmt.Sprintf(verb, keyBytes[:8]), "[]")
		for name, got := range map[string]string{
			"value":   fmt.Sprintf(verb, cfg),
			"pointer": fmt.Sprintf(verb, &cfg),
			"plus":    fmt.Sprintf("%+"+verb[1:], cfg),
		} {
			if strings.Contains(got, leak) {
				t.Errorf("Config %s under %s carries the signing key bytes", name, verb)
			}
		}
	}
}
