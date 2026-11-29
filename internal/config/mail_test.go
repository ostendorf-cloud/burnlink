// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
	"testing"
)

// dummyBudgetKey is 32 bytes in hex, 0x01 to 0x20. It is not a real key.
const dummyBudgetKey = "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"

var dummyBudgetKeyBytes = [32]byte{
	1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16,
	17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32,
}

func TestLoadMail(t *testing.T) {
	t.Parallel()

	userFile := writeFile(t, dummyUser+"\n")
	passFile := writeFile(t, dummyPassword+"\n")
	keyFile := writeFile(t, dummyBudgetKey+"\n")

	cases := []struct {
		name        string
		env         map[string]string
		want        Mail
		wantEnabled bool
	}{
		{
			name: "off by default",
			env:  map[string]string{},
			want: Mail{MaxPerHour: 60},
		},
		{
			name:        "relay without a login",
			env:         map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org", "MAIL_BUDGET_KEY": dummyBudgetKey},
			want:        Mail{SMTPAddr: "smtp.example.org:587", From: "noreply@example.org", MaxPerHour: 60, BudgetKey: dummyBudgetKeyBytes},
			wantEnabled: true,
		},
		{
			name: "implicit tls and direct credentials",
			env: map[string]string{
				"MAIL_SMTP_ADDR": "smtp.example.org:465", "MAIL_FROM": "noreply@example.org", "MAIL_SMTP_IMPLICIT_TLS": "true",
				"MAIL_SMTP_USERNAME": dummyUser, "MAIL_SMTP_PASSWORD": dummyPassword, "MAIL_MAX_PER_HOUR": "10",
				"MAIL_BUDGET_KEY": dummyBudgetKey,
			},
			want: Mail{
				SMTPAddr: "smtp.example.org:465", From: "noreply@example.org", ImplicitTLS: true,
				Username: dummyUser, Password: dummyPassword, MaxPerHour: 10, BudgetKey: dummyBudgetKeyBytes,
			},
			wantEnabled: true,
		},
		{
			name: "credentials from files",
			env: map[string]string{
				"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org",
				"MAIL_SMTP_USERNAME_FILE": userFile, "MAIL_SMTP_PASSWORD_FILE": passFile,
				"MAIL_BUDGET_KEY_FILE": keyFile,
			},
			want: Mail{
				SMTPAddr: "smtp.example.org:587", From: "noreply@example.org",
				Username: dummyUser, Password: dummyPassword, MaxPerHour: 60, BudgetKey: dummyBudgetKeyBytes,
			},
			wantEnabled: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(env(withStore(tc.env)))
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if cfg.Mail != tc.want {
				t.Errorf("Mail = %#v, want %#v", cfg.Mail, tc.want)
			}
			if cfg.Mail.Enabled() != tc.wantEnabled {
				t.Errorf("Enabled() = %t, want %t", cfg.Mail.Enabled(), tc.wantEnabled)
			}
		})
	}
}

func TestLoadMailRejects(t *testing.T) {
	t.Parallel()

	passFile := writeFile(t, dummyPassword)
	keyFile := writeFile(t, dummyBudgetKey)
	base := map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org", "MAIL_BUDGET_KEY": dummyBudgetKey}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"sender without a relay", map[string]string{"MAIL_FROM": "noreply@example.org"}, "MAIL_SMTP_ADDR"},
		{"login without a relay", map[string]string{"MAIL_SMTP_USERNAME": dummyUser}, "MAIL_SMTP_ADDR"},
		{"relay without a sender", map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587"}, "MAIL_FROM"},
		{"relay without a port", with(map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org"}), "MAIL_SMTP_ADDR"},
		{"sender with a display name", with(map[string]string{"MAIL_FROM": "Burnlink <noreply@example.org>"}), "MAIL_FROM"},
		{"sender with a line break", with(map[string]string{"MAIL_FROM": "noreply@example.org\r\nBcc: x@example.org"}), "MAIL_FROM"},
		{"username without a password", with(map[string]string{"MAIL_SMTP_USERNAME": dummyUser}), "MAIL_SMTP_PASSWORD"},
		{"password without a username", with(map[string]string{"MAIL_SMTP_PASSWORD": dummyPassword}), "MAIL_SMTP_USERNAME"},
		{"password and its file", with(map[string]string{"MAIL_SMTP_USERNAME": dummyUser, "MAIL_SMTP_PASSWORD": dummyPassword, "MAIL_SMTP_PASSWORD_FILE": passFile}), "MAIL_SMTP_PASSWORD"},
		{"bad tls flag", with(map[string]string{"MAIL_SMTP_IMPLICIT_TLS": "maybe"}), "MAIL_SMTP_IMPLICIT_TLS"},
		{"hourly cap of zero", with(map[string]string{"MAIL_MAX_PER_HOUR": "0"}), "MAIL_MAX_PER_HOUR"},
		{"hourly cap too high", with(map[string]string{"MAIL_MAX_PER_HOUR": "100000"}), "MAIL_MAX_PER_HOUR"},
		{"relay without a budget key", map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org"}, "MAIL_BUDGET_KEY"},
		{"budget key without a relay", map[string]string{"MAIL_BUDGET_KEY": dummyBudgetKey}, "MAIL_SMTP_ADDR"},
		{"budget key too short", with(map[string]string{"MAIL_BUDGET_KEY": dummyBudgetKey[:62]}), "MAIL_BUDGET_KEY"},
		{"budget key too long", with(map[string]string{"MAIL_BUDGET_KEY": dummyBudgetKey + "00"}), "MAIL_BUDGET_KEY"},
		{"budget key not hex", with(map[string]string{"MAIL_BUDGET_KEY": strings.Repeat("zz-not-hex-secret", 4)[:64]}), "MAIL_BUDGET_KEY"},
		{"budget key all zero", with(map[string]string{"MAIL_BUDGET_KEY": strings.Repeat("0", 64)}), "MAIL_BUDGET_KEY"},
		{"budget key and its file", with(map[string]string{"MAIL_BUDGET_KEY_FILE": keyFile}), "MAIL_BUDGET_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(env(withStore(tc.env)))
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Load() error = %q, want it to name %s", err, tc.want)
			}
			for _, leak := range []string{dummyPassword, "Bcc:", dummyBudgetKey, dummyBudgetKey[:62], "zz-not-hex-secret"} {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("Load() error echoes a value: %q", leak)
				}
			}
		})
	}
}

func TestMailNeverPrintsACredential(t *testing.T) {
	t.Parallel()

	cfg, err := Load(env(withStore(map[string]string{
		"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org",
		"MAIL_SMTP_USERNAME": dummyUser, "MAIL_SMTP_PASSWORD": dummyPassword, "MAIL_BUDGET_KEY": dummyBudgetKey,
	})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(format, cfg)
		// The decimal form is how fmt prints a byte array.
		if strings.Contains(out, dummyPassword) || strings.Contains(out, dummyUser) ||
			strings.Contains(out, dummyBudgetKey) || strings.Contains(out, "1 2 3 4 5 6") {
			t.Errorf("Sprintf(%q, cfg) leaks a credential: %s", format, out)
		}
	}
}
