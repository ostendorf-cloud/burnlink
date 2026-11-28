// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestLoadMail(t *testing.T) {
	t.Parallel()

	userFile := writeFile(t, dummyUser+"\n")
	passFile := writeFile(t, dummyPassword+"\n")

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
			env:         map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org"},
			want:        Mail{SMTPAddr: "smtp.example.org:587", From: "noreply@example.org", MaxPerHour: 60},
			wantEnabled: true,
		},
		{
			name: "implicit tls and direct credentials",
			env: map[string]string{
				"MAIL_SMTP_ADDR": "smtp.example.org:465", "MAIL_FROM": "noreply@example.org", "MAIL_SMTP_IMPLICIT_TLS": "true",
				"MAIL_SMTP_USERNAME": dummyUser, "MAIL_SMTP_PASSWORD": dummyPassword, "MAIL_MAX_PER_HOUR": "10",
			},
			want: Mail{
				SMTPAddr: "smtp.example.org:465", From: "noreply@example.org", ImplicitTLS: true,
				Username: dummyUser, Password: dummyPassword, MaxPerHour: 10,
			},
			wantEnabled: true,
		},
		{
			name: "credentials from files",
			env: map[string]string{
				"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org",
				"MAIL_SMTP_USERNAME_FILE": userFile, "MAIL_SMTP_PASSWORD_FILE": passFile,
			},
			want: Mail{
				SMTPAddr: "smtp.example.org:587", From: "noreply@example.org",
				Username: dummyUser, Password: dummyPassword, MaxPerHour: 60,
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
	base := map[string]string{"MAIL_SMTP_ADDR": "smtp.example.org:587", "MAIL_FROM": "noreply@example.org"}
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
			for _, leak := range []string{dummyPassword, "Bcc:"} {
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
		"MAIL_SMTP_USERNAME": dummyUser, "MAIL_SMTP_PASSWORD": dummyPassword,
	})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(format, cfg)
		if strings.Contains(out, dummyPassword) || strings.Contains(out, dummyUser) {
			t.Errorf("Sprintf(%q, cfg) leaks a credential: %s", format, out)
		}
	}
}
