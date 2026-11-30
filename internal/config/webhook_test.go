// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"testing"
)

func TestLoadWebhook(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		env         map[string]string
		wantEnabled bool
		wantErr     bool
	}{
		{name: "unset keeps the webhook on", env: nil, wantEnabled: true},
		{name: "empty keeps the webhook on", env: map[string]string{"NOTIFY_WEBHOOK_ENABLED": ""}, wantEnabled: true},
		{name: "true", env: map[string]string{"NOTIFY_WEBHOOK_ENABLED": "true"}, wantEnabled: true},
		{name: "false turns it off", env: map[string]string{"NOTIFY_WEBHOOK_ENABLED": "false"}, wantEnabled: false},
		{name: "a typo is a startup error", env: map[string]string{"NOTIFY_WEBHOOK_ENABLED": "off"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(env(withStore(tc.env)))
			if tc.wantErr {
				if err == nil {
					t.Fatal("Load() error = nil, want an error")
				}
				if !strings.Contains(err.Error(), "NOTIFY_WEBHOOK_ENABLED") {
					t.Errorf("Load() error = %q, want it to name NOTIFY_WEBHOOK_ENABLED", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if cfg.WebhookEnabled != tc.wantEnabled {
				t.Errorf("WebhookEnabled = %t, want %t", cfg.WebhookEnabled, tc.wantEnabled)
			}
		})
	}
}
