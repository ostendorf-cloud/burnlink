// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidateMail(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 64)
	cases := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{name: "plain address", addr: "anna.schmidt@example.org"},
		{name: "plus tag", addr: "anna+burn@example.org"},
		{name: "hyphen in domain", addr: "anna@mail-host.example.org"},
		{name: "upper case", addr: "Anna@Example.ORG"},
		{name: "longest local part", addr: long + "@example.org"},
		{name: "empty", addr: "", wantErr: true},
		{name: "no at sign", addr: "anna.example.org", wantErr: true},
		{name: "two at signs", addr: "a@b@example.org", wantErr: true},
		{name: "empty local part", addr: "@example.org", wantErr: true},
		{name: "empty domain", addr: "anna@", wantErr: true},
		{name: "single label domain", addr: "anna@localhost", wantErr: true},
		{name: "local part too long", addr: long + "a@example.org", wantErr: true},
		{name: "whole address too long", addr: "a@" + strings.Repeat("b", 60) + "." + strings.Repeat("c", 60) + "." + strings.Repeat("d", 60) + "." + strings.Repeat("e", 60) + "." + strings.Repeat("f", 20) + ".org", wantErr: true},
		{name: "leading dot", addr: ".anna@example.org", wantErr: true},
		{name: "trailing dot", addr: "anna.@example.org", wantErr: true},
		{name: "double dot", addr: "an..na@example.org", wantErr: true},
		{name: "leading hyphen label", addr: "anna@-example.org", wantErr: true},
		{name: "trailing hyphen label", addr: "anna@example-.org", wantErr: true},
		{name: "empty label", addr: "anna@example..org", wantErr: true},
		{name: "trailing dot domain", addr: "anna@example.org.", wantErr: true},
		{name: "space", addr: "anna smith@example.org", wantErr: true},
		{name: "display name", addr: "Anna <anna@example.org>", wantErr: true},
		{name: "angle brackets", addr: "<anna@example.org>", wantErr: true},
		{name: "comment", addr: "anna(x)@example.org", wantErr: true},
		{name: "quoted local part", addr: `"anna smith"@example.org`, wantErr: true},
		{name: "comma list", addr: "a@example.org,b@example.org", wantErr: true},
		{name: "semicolon", addr: "a;b@example.org", wantErr: true},
		{name: "ip literal", addr: "anna@[192.0.2.1]", wantErr: true},
		{name: "numeric top label", addr: "anna@192.0.2.1", wantErr: true},
		{name: "unicode local part", addr: "änna@example.org", wantErr: true},
		{name: "unicode domain", addr: "anna@bücher.example", wantErr: true},
		{name: "line feed", addr: "anna@example.org\nBcc: x@example.org", wantErr: true},
		{name: "carriage return", addr: "anna@example.org\r\nBcc: x@example.org", wantErr: true},
		{name: "line feed in local part", addr: "an\nna@example.org", wantErr: true},
		{name: "null byte", addr: "anna\x00@example.org", wantErr: true},
		{name: "tab", addr: "anna\t@example.org", wantErr: true},
		{name: "backslash", addr: `an\na@example.org`, wantErr: true},
		{name: "percent route", addr: "anna%other.org@example.org", wantErr: true},
		{name: "bang path", addr: "other!anna@example.org", wantErr: true},
		{name: "pipe", addr: "anna|cat@example.org", wantErr: true},
		{name: "apostrophe", addr: "o'brien@example.org", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateMail(tc.addr)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidMail) {
					t.Fatalf("ValidateMail() error = %v, want ErrInvalidMail", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateMail() error = %v, want nil", err)
			}
		})
	}
}

func TestValidateMailErrorNamesNothing(t *testing.T) {
	t.Parallel()

	const addr = "secret.person@private-host.example"
	err := ValidateMail(addr + "\n")
	if !errors.Is(err, ErrInvalidMail) {
		t.Fatalf("ValidateMail() error = %v, want ErrInvalidMail", err)
	}
	for _, part := range []string{"secret.person", "private-host"} {
		if strings.Contains(err.Error(), part) {
			t.Errorf("error text names a part of the address")
		}
	}
}

func TestMailTargetIsNeverAWebhook(t *testing.T) {
	t.Parallel()

	// A stored mail target must not pass the webhook check, so a mail address
	// can never be dialled as a URL.
	if err := Validate(MailTarget("anna@example.org")); err == nil {
		t.Fatal("Validate() accepted a mail target as a webhook URL")
	}
}

func TestBuildMessage(t *testing.T) {
	t.Parallel()

	redeemed := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 3600))
	now := time.Date(2026, 3, 4, 5, 6, 9, 0, time.UTC)
	msg := string(buildMessage("noreply@burnlink.example", "anna@example.org", "burnlink.example", "AbCdEfGhIjKlMnOpQrStUv", redeemed, now))

	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatal("message has no blank line between header and body")
	}
	if strings.Contains(strings.ReplaceAll(msg, "\r\n", ""), "\n") {
		t.Error("message holds a bare line feed")
	}

	t.Run("headers", func(t *testing.T) {
		t.Parallel()
		for _, want := range []string{
			"From: burnlink <noreply@burnlink.example>",
			"To: <anna@example.org>",
			"Subject: A burnlink was opened",
			"Auto-Submitted: auto-generated",
			"Content-Type: text/plain; charset=us-ascii",
			"Date: Wed, 04 Mar 2026 05:06:09 +0000",
		} {
			if !strings.Contains(head, want) {
				t.Errorf("header lacks %q", want)
			}
		}
		if !strings.Contains(head, "@burnlink.example>") {
			t.Error("Message-ID does not use the sender domain")
		}
	})

	t.Run("body names the id and the time in UTC", func(t *testing.T) {
		t.Parallel()
		for _, want := range []string{"Link id: AbCdEfGhIjKlMnOpQrStUv", "Opened at: 2026-03-04T04:06:07Z", "burnlink.example"} {
			if !strings.Contains(body, want) {
				t.Errorf("body lacks %q", want)
			}
		}
	})

	t.Run("body holds no link and no reader", func(t *testing.T) {
		t.Parallel()
		for _, bad := range []string{"http://", "https://", "/s/", "#", "IP", "Mozilla"} {
			if strings.Contains(body, bad) {
				t.Errorf("body contains %q", bad)
			}
		}
	})

	t.Run("all text is ASCII", func(t *testing.T) {
		t.Parallel()
		for i := range len(msg) {
			if msg[i] > 0x7e {
				t.Fatalf("byte %#x at %d is not ASCII", msg[i], i)
			}
		}
	})
}

func TestBuildMessageIDsDiffer(t *testing.T) {
	t.Parallel()

	now := time.Now()
	a := string(buildMessage("noreply@example.org", "a@example.org", "x.example", "id", now, now))
	b := string(buildMessage("noreply@example.org", "a@example.org", "x.example", "id", now, now))
	if a == b {
		t.Fatal("two messages are identical, the Message-ID is not random")
	}
}
