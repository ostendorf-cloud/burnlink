// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/burnlink/internal/config"
	"github.com/ostendorf-cloud/burnlink/internal/notify/mail"
)

func lookup(env map[string]string) config.Lookup {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

func withStore(env map[string]string) map[string]string {
	out := map[string]string{"STORE_ADDR": "valkey:6379"}
	for k, v := range env {
		out[k] = v
	}
	return out
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	got, err := config.Load(lookup(withStore(nil)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := config.Config{
		Addr:        ":8080",
		MetricsAddr: ":9090",
		LogLevel:    slog.LevelInfo,
		Store:       config.Store{Addr: "valkey:6379"},
		Secrets: config.Secrets{
			MaxBytes:        1 << 20,
			LifetimeMin:     time.Minute,
			LifetimeMax:     7 * 24 * time.Hour,
			LifetimeDefault: 24 * time.Hour,
		},
		RateLimit: config.RateLimit{Burst: 10, Per: time.Minute},
		Notify:    config.Notify{SMTP: config.SMTP{Security: mail.StartTLS}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("config mismatch (-want +got):\n%s", diff)
	}
	if len(got.TrustedProxies) != 0 || len(got.AllowedOrigins) != 0 {
		t.Errorf("trusted proxies and origins must be empty by default, got %v and %v", got.TrustedProxies, got.AllowedOrigins)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Parallel()

	got, err := config.Load(lookup(withStore(map[string]string{
		"ADDR":                    "127.0.0.1:8081",
		"METRICS_ADDR":            "127.0.0.1:9091",
		"LOG_LEVEL":               "debug",
		"TRUSTED_PROXIES":         "10.0.0.0/8, 192.0.2.7",
		"ALLOWED_ORIGINS":         "http://localhost:3000",
		"STORE_TLS":               "true",
		"SECRET_MAX_BYTES":        "2048",
		"SECRET_LIFETIME_MIN":     "30s",
		"SECRET_LIFETIME_MAX":     "2d",
		"SECRET_LIFETIME_DEFAULT": "1h",
		"RATE_LIMIT_BURST":        "3",
		"RATE_LIMIT_PER":          "10s",
	})))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Addr != "127.0.0.1:8081" || got.MetricsAddr != "127.0.0.1:9091" || got.LogLevel != slog.LevelDebug || !got.Store.TLS {
		t.Errorf("unexpected basics: %+v", got)
	}
	wantProxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.7/32")}
	if !slices.Equal(wantProxies, got.TrustedProxies) {
		t.Errorf("proxies = %v, want %v", got.TrustedProxies, wantProxies)
	}
	if diff := cmp.Diff([]string{"http://localhost:3000"}, got.AllowedOrigins); diff != "" {
		t.Errorf("origins mismatch (-want +got):\n%s", diff)
	}
	wantSecrets := config.Secrets{MaxBytes: 2048, LifetimeMin: 30 * time.Second, LifetimeMax: 48 * time.Hour, LifetimeDefault: time.Hour}
	if got.Secrets != wantSecrets {
		t.Errorf("Secrets = %+v, want %+v", got.Secrets, wantSecrets)
	}
	if got.RateLimit != (config.RateLimit{Burst: 3, Per: 10 * time.Second}) {
		t.Errorf("RateLimit = %+v", got.RateLimit)
	}
}

func TestLoadNotify(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("smtp-password\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(lookup(withStore(map[string]string{
		"NOTIFY_WEBHOOK_ENABLED":       "true",
		"NOTIFY_WEBHOOK_ALLOW_PRIVATE": "true",
		"NOTIFY_MAIL_ENABLED":          "true",
		"SMTP_ADDR":                    "mail.example.com:465",
		"SMTP_FROM":                    "burnlink <noreply@example.com>",
		"SMTP_TLS":                     "tls",
		"SMTP_USERNAME":                "burnlink",
		"SMTP_PASSWORD_FILE":           file,
	})))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := config.Notify{Webhook: true, AllowPrivate: true, Mail: true, SMTP: config.SMTP{
		Addr: "mail.example.com:465", From: "burnlink <noreply@example.com>", Security: mail.ImplicitTLS,
		Username: "burnlink", Password: "smtp-password",
	}}
	if got.Notify != want {
		t.Errorf("Notify = %+v, want %+v", got.Notify, want)
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", got, got), "smtp-password") {
		t.Error("the password shows itself")
	}
}

func TestLoadRejections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"no store", map[string]string{"STORE_ADDR": " "}, "STORE_ADDR: is required"},
		{"store without port", map[string]string{"STORE_ADDR": "valkey"}, "STORE_ADDR"},
		{"store port out of range", map[string]string{"STORE_ADDR": "valkey:70000"}, "STORE_ADDR"},
		{"addr without port", map[string]string{"ADDR": "localhost"}, "ADDR: must be host:port"},
		{"same listeners", map[string]string{"ADDR": ":8080", "METRICS_ADDR": ":8080"}, "must differ from ADDR"},
		{"log level", map[string]string{"LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"proxy not an address", map[string]string{"TRUSTED_PROXIES": "proxy.example"}, "TRUSTED_PROXIES"},
		{"origin with a path", map[string]string{"ALLOWED_ORIGINS": "https://a.example/x"}, "ALLOWED_ORIGINS"},
		{"origin with default port", map[string]string{"ALLOWED_ORIGINS": "https://a.example:443"}, "default port"},
		{"bool", map[string]string{"STORE_TLS": "maybe"}, "STORE_TLS"},
		{"size zero", map[string]string{"SECRET_MAX_BYTES": "0"}, "SECRET_MAX_BYTES"},
		{"size not a number", map[string]string{"SECRET_MAX_BYTES": "big"}, "SECRET_MAX_BYTES"},
		{"size above the hard cap", map[string]string{"SECRET_MAX_BYTES": "999999999"}, "SECRET_MAX_BYTES"},
		{"min above max", map[string]string{"SECRET_LIFETIME_MIN": "2h", "SECRET_LIFETIME_MAX": "1h"}, "must not exceed"},
		{"default above max", map[string]string{"SECRET_LIFETIME_MAX": "1h"}, "SECRET_LIFETIME_DEFAULT"},
		{"default below min", map[string]string{"SECRET_LIFETIME_MIN": "48h", "SECRET_LIFETIME_MAX": "72h"}, "SECRET_LIFETIME_DEFAULT"},
		{"lifetime not a duration", map[string]string{"SECRET_LIFETIME_DEFAULT": "soon"}, "SECRET_LIFETIME_DEFAULT"},
		{"lifetime above the hard cap", map[string]string{"SECRET_LIFETIME_MAX": "90d"}, "SECRET_LIFETIME_MAX"},
		{"min with a fraction of a second", map[string]string{"SECRET_LIFETIME_MIN": "1500ms"}, "whole number of seconds"},
		{"max with a fraction of a second", map[string]string{"SECRET_LIFETIME_MAX": "90m500ms"}, "whole number of seconds"},
		{"burst zero", map[string]string{"RATE_LIMIT_BURST": "0"}, "RATE_LIMIT_BURST"},
		{"per zero", map[string]string{"RATE_LIMIT_PER": "0s"}, "RATE_LIMIT_PER"},
		{"webhook switch", map[string]string{"NOTIFY_WEBHOOK_ENABLED": "yes please"}, "NOTIFY_WEBHOOK_ENABLED"},
		{"private switch", map[string]string{"NOTIFY_WEBHOOK_ALLOW_PRIVATE": "2"}, "NOTIFY_WEBHOOK_ALLOW_PRIVATE"},
		{"mail without a server", map[string]string{"NOTIFY_MAIL_ENABLED": "true", "SMTP_FROM": "a@example.com"}, "SMTP_ADDR: is required"},
		{"mail without a sender", map[string]string{"NOTIFY_MAIL_ENABLED": "true", "SMTP_ADDR": "mail:587"}, "SMTP_FROM: is required"},
		{"server without port", map[string]string{"SMTP_ADDR": "mail"}, "SMTP_ADDR: must be host:port"},
		{"two senders", map[string]string{"SMTP_FROM": "a@example.com, b@example.com"}, "SMTP_FROM"},
		{"tls mode", map[string]string{"SMTP_TLS": "ssl"}, "SMTP_TLS: must be"},
		{"user without password", map[string]string{"SMTP_USERNAME": "u"}, "set together"},
		{"password without user", map[string]string{"SMTP_PASSWORD": "p"}, "set together"},
		{"login without tls", map[string]string{"SMTP_TLS": "none", "SMTP_USERNAME": "u", "SMTP_PASSWORD": "p"}, "SMTP_TLS: none sends no login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := config.Load(lookup(withStore(tt.env)))
			if err == nil {
				t.Fatalf("Load succeeded, want an error with %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadAPIURL(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{
		"":                             "",
		"  ":                           "",
		"https://api.example.com":      "https://api.example.com",
		" https://API.example.com/ ":   "https://api.example.com",
		"http://localhost:8080":        "http://localhost:8080",
		"https://api.example.com:8443": "https://api.example.com:8443",
	} {
		got, err := config.Load(lookup(withStore(map[string]string{"API_URL": value})))
		if err != nil || got.APIURL != want {
			t.Errorf("API_URL %q = %q, %v, want %q", value, got.APIURL, err, want)
		}
	}
	// Each value holds the word, and no error repeats it.
	const word = "hunter2"
	for name, value := range map[string]string{
		"path":         "https://api.example.com/" + word,
		"credentials":  "https://user:" + word + "@api.example.com",
		"query":        "https://api.example.com?x=" + word,
		"empty query":  "https://" + word + ".example?",
		"fragment":     "https://api.example.com#" + word,
		"no scheme":    word + ".example.com",
		"other scheme": "ftp://" + word + ".example.com",
		"no host":      "https://:443/" + word,
		"two origins":  "https://a.example,https://" + word + ".example",
		"not a URL":    "https://" + word + ".example:port",
		"default port": "https://" + word + ".example:443",
		"trailing dot": "https://" + word + ".example.",
	} {
		_, err := config.Load(lookup(withStore(map[string]string{"API_URL": value})))
		if err == nil || !strings.Contains(err.Error(), "API_URL: must be one origin like https://api.example.com") {
			t.Errorf("%s: error = %v", name, err)
		} else if strings.Contains(err.Error(), word) {
			t.Errorf("%s: the error repeats the value: %v", name, err)
		}
	}
}

func TestLoadReportsEveryProblemAtOnce(t *testing.T) {
	t.Parallel()

	_, err := config.Load(lookup(map[string]string{"LOG_LEVEL": "loud", "RATE_LIMIT_BURST": "0"}))
	if err == nil {
		t.Fatal("Load succeeded")
	}
	for _, want := range []string{"STORE_ADDR", "LOG_LEVEL", "RATE_LIMIT_BURST"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
}

func TestSecretsFromFiles(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("from-the-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(lookup(withStore(map[string]string{"STORE_PASSWORD_FILE": file, "STORE_USERNAME": "burnlink"})))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Store.Password.Reveal() != "from-the-file" || got.Store.Username.Reveal() != "burnlink" {
		t.Errorf("credentials not read: %+v", got.Store)
	}
}

func TestSecretIsRejectedTwiceAndNeverPrinted(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(lookup(withStore(map[string]string{"STORE_PASSWORD": "a", "STORE_PASSWORD_FILE": file})))
	if err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("error = %v, want one about both being set", err)
	}
	_, err = config.Load(lookup(withStore(map[string]string{"STORE_PASSWORD_FILE": filepath.Join(t.TempDir(), "missing")})))
	if err == nil || !strings.Contains(err.Error(), "cannot read the file") {
		t.Errorf("error = %v, want one about the file", err)
	}

	cfg, err := config.Load(lookup(withStore(map[string]string{"STORE_PASSWORD": "hunter2"})))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, shown := range []string{cfg.Store.Password.String(), cfg.Store.Password.LogValue().String()} {
		if strings.Contains(shown, "hunter2") {
			t.Errorf("the password shows itself: %q", shown)
		}
	}
	text, err := cfg.Store.Password.MarshalText()
	if err != nil || strings.Contains(string(text), "hunter2") {
		t.Errorf("MarshalText = %q, %v", text, err)
	}
}

func TestStoreAddrErrorDoesNotEchoTheValue(t *testing.T) {
	t.Parallel()

	_, err := config.Load(lookup(map[string]string{"STORE_ADDR": "redis://user:topsecret@host"})) //nolint:gosec // A test value.
	if err == nil || strings.Contains(err.Error(), "topsecret") {
		t.Errorf("error = %v, want one without the pasted password", err)
	}
}

func TestLoadMetricsAddr(t *testing.T) {
	t.Parallel()

	got, err := config.LoadMetricsAddr(lookup(nil))
	if err != nil || got != ":9090" {
		t.Errorf("LoadMetricsAddr = %q, %v", got, err)
	}
	if _, err := config.LoadMetricsAddr(lookup(map[string]string{"METRICS_ADDR": "nope"})); err == nil {
		t.Error("an address without a port is accepted")
	}
}

func TestParseDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"90s", 90 * time.Second, false},
		{"7d", 7 * 24 * time.Hour, false},
		{"1h30m", 90 * time.Minute, false},
		{"d", 0, true},
		{"-1d", 0, true},
		{"1.5d", 0, true},
		{"soon", 0, true},
	}
	for _, tt := range tests {
		got, err := config.ParseDuration(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseDuration(%q) = %v, %v", tt.in, got, err)
		}
	}
}

func TestDocumentedSettings(t *testing.T) {
	t.Parallel()
	var names []string
	defaults, err := config.Load(func(name string) (string, bool) {
		names = append(names, name)
		if name == "STORE_ADDR" {
			return "localhost:6379", true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"04.reference/1.server-configuration.md", "de/04.reference/1.server-configuration.md"} {
		data, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		page := string(data)
		for name, value := range map[string]int{
			"SECRET_MAX_BYTES": defaults.Secrets.MaxBytes,
			"RATE_LIMIT_BURST": defaults.RateLimit.Burst,
		} {
			_, row, _ := strings.Cut(page, "| `"+name+"` |")
			row, _, _ = strings.Cut(row, "\n")
			if !strings.Contains(row, fmt.Sprintf("| `%d` |", value)) {
				t.Errorf("%s: wrong default for %s", path, name)
			}
		}
		for _, name := range names {
			marker := "`" + name + "`"
			if !strings.HasSuffix(name, "_FILE") {
				marker = "| " + marker + " |"
			}
			if !strings.Contains(page, marker) {
				t.Errorf("%s: missing %s", path, name)
			}
		}
	}
}

func TestDocumentedLimits(t *testing.T) {
	t.Parallel()
	const (
		mib   = 1 << 20
		size  = 64 * mib
		burst = 100000
		days  = 30
		hours = 24
	)
	for _, limit := range []struct {
		name, min, max, below, above string
	}{
		{"SECRET_MAX_BYTES", "1", fmt.Sprint(size), "0", fmt.Sprint(size + 1)},
		{"RATE_LIMIT_BURST", "1", fmt.Sprint(burst), "0", fmt.Sprint(burst + 1)},
		{"RATE_LIMIT_PER", "1s", fmt.Sprintf("%dh", hours), "999ms", fmt.Sprintf("%dh1ms", hours)},
		{"SECRET_LIFETIME_MIN", "1s", fmt.Sprintf("%dd", days), "0s", fmt.Sprintf("%dh1s", days*24)},
	} {
		t.Run(limit.name, func(t *testing.T) {
			t.Parallel()
			load := func(value string) error {
				env := withStore(map[string]string{limit.name: value})
				if limit.name == "SECRET_LIFETIME_MIN" {
					env["SECRET_LIFETIME_MAX"] = value
					env["SECRET_LIFETIME_DEFAULT"] = value
				}
				_, err := config.Load(lookup(env))
				return err
			}
			for _, value := range []string{limit.min, limit.max} {
				if err := load(value); err != nil {
					t.Errorf("%s rejected %s: %v", limit.name, value, err)
				}
			}
			for _, value := range []string{limit.below, limit.above} {
				if err := load(value); err == nil || !strings.Contains(err.Error(), limit.name) {
					t.Errorf("expected %s to reject %s, got %v", limit.name, value, err)
				}
			}
		})
	}

	defaults, err := config.Load(lookup(withStore(nil)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../payload/format.json")
	if err != nil {
		t.Fatal(err)
	}
	var format struct {
		PadBlock int `json:"padBlock"`
	}
	if err := json.Unmarshal(data, &format); err != nil {
		t.Fatal(err)
	}

	check := func(path string, claims ...string) {
		t.Helper()
		page, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		for _, claim := range claims {
			if !strings.Contains(string(page), claim) {
				t.Errorf("%s: missing %q", path, claim)
			}
		}
	}
	maxSize := fmt.Sprintf(" %d MiB", size/mib)
	check("04.reference/1.server-configuration.md", maxSize,
		fmt.Sprintf("1 second to %d days", days), fmt.Sprintf("1 to %d requests", burst),
		fmt.Sprintf("1 second to %d hours", hours))
	check("de/04.reference/1.server-configuration.md", maxSize,
		fmt.Sprintf("einer Sekunde bis zu %d Tagen", days), fmt.Sprintf("1 bis %d Anfragen", burst),
		fmt.Sprintf("eine Sekunde bis %d Stunden", hours))

	n := defaults.Secrets.MaxBytes
	check("02.guides/2.send-a-file.md", maxSize, fmt.Sprintf(" %d MiB (%d bytes)", n/mib, n),
		fmt.Sprintf("blocks of %d bytes", format.PadBlock))
	check("de/02.guides/2.send-a-file.md", maxSize, fmt.Sprintf(" %d MiB (%d Bytes)", n/mib, n),
		fmt.Sprintf("Blöcke von %d Bytes", format.PadBlock))
}
