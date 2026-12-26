// SPDX-License-Identifier: Apache-2.0

package notify_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
)

func signingSecret(n int) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", n)))
}

func hook(url string) notify.Target { return notify.Target{Webhook: &notify.Webhook{URL: url}} }

func withSecret(s string) notify.Target {
	t := hook("https://hooks.example.com/x")
	t.Webhook.Secret = &s
	return t
}

func withLabel(s string) notify.Target {
	t := hook("https://hooks.example.com/x")
	t.Webhook.Label = &s
	return t
}

func mailTo(a string) notify.Target { return notify.Target{Mail: &notify.Mail{Address: a}} }

func TestRules(t *testing.T) {
	t.Parallel()
	all := notify.Rules{Webhook: true, Mail: true}
	private := notify.Rules{Webhook: true, AllowPrivate: true}
	long := "https://hooks.example.com/"

	tests := []struct {
		name   string
		rules  notify.Rules
		target notify.Target
		want   string // empty: accepted
	}{
		{"webhook", all, hook("https://hooks.example.com/x?a=1"), ""},
		{"port 443", all, hook("https://hooks.example.com:443/x"), ""},
		{"upper case scheme", all, hook("HTTPS://hooks.example.com/x"), ""},
		{"public address", all, hook("https://93.184.216.34/x"), ""},
		{"2048 bytes", all, hook(long + strings.Repeat("a", 2048-len(long))), ""},
		{"private with the switch", private, hook("https://10.0.0.1/x"), ""},
		{"signing secret", all, withSecret("whsec_" + signingSecret(24)), ""},
		{"signing secret without prefix", all, withSecret(signingSecret(64)), ""},
		{"label of 64 characters", all, withLabel(strings.Repeat("ü", 64)), ""},
		{"mail", all, mailTo("me+x@sub.example.com"), ""},

		{"none", all, notify.Target{}, "exactly one"},
		{"both", all, notify.Target{Webhook: &notify.Webhook{}, Mail: &notify.Mail{}}, "exactly one"},
		{"webhook off", notify.Rules{Mail: true}, hook("https://hooks.example.com/x"), "not switched on"},
		{"mail off", notify.Rules{Webhook: true}, mailTo("me@example.com"), "not switched on"},

		{"2049 bytes", all, hook(long + strings.Repeat("a", 2049-len(long))), "2048"},
		{"space", all, hook("https://hooks.example.com/a b"), "printable"},
		{"not ASCII", all, hook("https://hööks.example.com/"), "printable"},
		{"control character", all, hook("https://hooks.example.com/\n"), "printable"},
		{"http", all, hook("http://hooks.example.com/x"), "https"},
		{"no host", all, hook("https:///x"), "host"},
		{"opaque", all, hook("https:hooks.example.com"), "host"},
		{"user info", all, hook("https://user:pass@hooks.example.com/"), "user info"},
		{"fragment", all, hook("https://hooks.example.com/#frag"), "fragment"},
		{"empty fragment", all, hook("https://hooks.example.com/#"), "fragment"},
		{"other port", all, hook("https://hooks.example.com:8443/"), "443"},
		{"not a URL", all, hook("https://[::1/x"), "URL"},
		{"loopback", all, hook("https://127.0.0.1/x"), "does not call"},
		{"private", all, hook("https://192.168.1.1/x"), "does not call"},
		{"mapped loopback", all, hook("https://[::ffff:127.0.0.1]/x"), "does not call"},
		{"zone", all, hook("https://[fe80::1%25eth0]/x"), "does not call"},
		{"loopback with the switch", private, hook("https://[::1]/x"), "does not call"},
		{"metadata with the switch", private, hook("https://[fd00:ec2::254]/x"), "does not call"},

		{"short signing secret", all, withSecret(signingSecret(23)), "24 to 64"},
		{"long signing secret", all, withSecret(signingSecret(65)), "24 to 64"},
		{"signing secret not base64", all, withSecret("whsec_!!!!"), "24 to 64"},
		{"signing secret with a newline", all, withSecret(signingSecret(30) + "\n"), "24 to 64"},
		{"empty signing secret", all, withSecret(""), "24 to 64"},

		{"empty label", all, withLabel(""), "1 to 64"},
		{"label of 65 characters", all, withLabel(strings.Repeat("a", 65)), "1 to 64"},
		{"label with a newline", all, withLabel("a\nb"), "control"},

		{"display name", all, mailTo("Me <me@example.com>"), "bare"},
		{"angle brackets", all, mailTo("<me@example.com>"), "bare"},
		{"quoted local part", all, mailTo(`"me"@example.com`), "bare"},
		{"IP literal", all, mailTo("me@[192.0.2.1]"), "bare"},
		{"IP as domain", all, mailTo("me@192.0.2.1"), "bare"},
		{"line break", all, mailTo("me@example.com\r\nBcc: x@example.com"), "bare"},
		{"trailing line break", all, mailTo("me@example.com\n"), "bare"},
		{"two addresses", all, mailTo("a@example.com,b@example.com"), "bare"},
		{"not ASCII address", all, mailTo("mé@example.com"), "bare"},
		{"255 bytes", all, mailTo(strings.Repeat("a", 64) + "@" + strings.Repeat("b.", 95) + "c"), "bare"},
		{"long local part", all, mailTo(strings.Repeat("a", 65) + "@example.com"), "bare"},
		{"empty address", all, mailTo(""), "bare"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.rules.Validate(tt.target)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			for _, input := range inputs(tt.target) {
				// Single words of the rules, such as https, are not a leak.
				if len(input) > 8 && strings.Contains(err.Error(), input) {
					t.Errorf("the error holds the input: %v", err)
				}
			}
		})
	}
}

func inputs(t notify.Target) []string {
	var out []string
	if w := t.Webhook; w != nil {
		out = append(out, w.URL)
		for _, p := range []*string{w.Secret, w.Label} {
			if p != nil {
				out = append(out, *p)
			}
		}
	}
	if t.Mail != nil {
		out = append(out, t.Mail.Address)
	}
	return out
}
