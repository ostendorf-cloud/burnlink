// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/logging"

	"github.com/ostendorf-cloud/burnlink/internal/config"
	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
	"github.com/ostendorf-cloud/burnlink/internal/store/redisstore"
)

func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// fixtureOperator is the operator every test deployment names. The values are
// invented. The optional ones are set, so a page test sees every line.
var fixtureOperator = map[string]string{
	"OPERATOR_NAME":        "Fixture Operator GmbH",
	"OPERATOR_STREET":      "Fixture Street 1",
	"OPERATOR_POSTAL_CODE": "12345",
	"OPERATOR_CITY":        "Fixtureville",
	"OPERATOR_EMAIL":       "operator@fixture.test",
	"OPERATOR_COUNTRY":     "Fixtureland",
	"OPERATOR_PHONE":       "+00 123 456789",
	"OPERATOR_VAT_ID":      "XX123456789",
}

// withOperator adds the fixture operator to getenv. A value getenv returns
// for an OPERATOR_ variable wins, so a test about the operator overrides one.
func withOperator(getenv func(string) string) func(string) string {
	return func(key string) string {
		if value := getenv(key); value != "" {
			return value
		}
		return fixtureOperator[key]
	}
}

// testConfig is the configuration a deployment gets with only STORE_ADDR set
// and the fixture operator.
func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(withOperator(func(key string) string {
		if key == "STORE_ADDR" {
			return "store.invalid:6379"
		}
		return ""
	}))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	return cfg
}

// memBackend is the in process store with the probe Secrets needs.
type memBackend struct{ *memstore.Store }

func (memBackend) Ping(context.Context) error { return nil }

// testStore is the secrets API and the budget counter over one in process
// store, as the redisstore client is both in production.
type testStore struct {
	*store.Secrets
	counters *memstore.Store
}

func (s testStore) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	return s.counters.Incr(ctx, key, ttl)
}

func testVault() testStore {
	m := memstore.New()
	return testStore{Secrets: store.NewSecrets(memBackend{m}), counters: m}
}

// TestBuildHandlerAppliesTheConfiguration pins the wiring in buildHandler: the
// configured burst, size limit and trusted proxy ranges reach the limiter, the
// size check and the access log, not some default.
func TestBuildHandlerAppliesTheConfiguration(t *testing.T) {
	cfg, err := config.Load(withOperator(func(key string) string {
		return map[string]string{
			"STORE_ADDR":       "store.invalid:6379",
			"SECRET_MAX_BYTES": "16",
			"RATE_LIMIT_BURST": "1",
			"RATE_LIMIT_PER":   "1h",
			"TRUSTED_PROXIES":  "10.0.0.0/8",
		}[key]
	}))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	var logs bytes.Buffer
	handler, err := buildHandler(logging.New(&logs, slog.LevelInfo), cfg, testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	// Every request arrives from the proxy, 10.1.2.3, and names its client.
	post := func(client string, ciphertext []byte) int {
		body := `{"ciphertext":"` + base64.StdEncoding.EncodeToString(ciphertext) + `"}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/secrets", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", client)
		req.RemoteAddr = "10.1.2.3:4000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := post("198.51.100.1", bytes.Repeat([]byte{'x'}, 16)); got != http.StatusCreated {
		t.Errorf("a ciphertext of exactly the configured limit = %d, want 201", got)
	}
	if got := post("198.51.100.1", []byte("x")); got != http.StatusTooManyRequests {
		t.Errorf("the second request of one client = %d, want 429 from the configured burst of 1", got)
	}
	if got := post("198.51.100.2", []byte("x")); got != http.StatusCreated {
		t.Errorf("another client behind the same proxy = %d, want 201: the trusted proxy resolver feeds the limiter", got)
	}
	if got := post("198.51.100.3", bytes.Repeat([]byte{'x'}, 17)); got != http.StatusRequestEntityTooLarge {
		t.Errorf("one byte over the configured limit = %d, want 413", got)
	}

	if !strings.Contains(logs.String(), `"client":"198.51.100.1"`) {
		t.Errorf("the access log does not carry the resolved client address:\n%s", logs.String())
	}
	if strings.Contains(logs.String(), `"client":"10.1.2.3"`) {
		t.Errorf("the access log carries the proxy address as the client:\n%s", logs.String())
	}
}

// TestBuildHandlerWiresTheNotifier proves the production notifier reaches the
// secret endpoint: a public https target is accepted and a loopback one is
// refused. Nothing is opened, so nothing is delivered.
func TestBuildHandlerWiresTheNotifier(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}
	post := func(target string) int {
		body := `{"ciphertext":"c2VjcmV0","notifyUrl":"` + target + `"}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/secrets", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.9:4000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := post("https://hooks.example.com/burnlink"); got != http.StatusCreated {
		t.Errorf("a public https target = %d, want 201", got)
	}
	if got := post("https://127.0.0.1/burnlink"); got != http.StatusBadRequest {
		t.Errorf("a loopback target = %d, want 400", got)
	}
	if got := post("http://hooks.example.com/burnlink"); got != http.StatusBadRequest {
		t.Errorf("a plain http target = %d, want 400", got)
	}
}

// TestBuildHandlerWiresTheWebhookSwitch proves NOTIFY_WEBHOOK_ENABLED reaches
// the secret endpoint: with it false a public https target is refused and the
// config response tells the page. Nothing is opened, so nothing is delivered.
func TestBuildHandlerWiresTheWebhookSwitch(t *testing.T) {
	load := func(enabled string) config.Config {
		cfg, err := config.Load(withOperator(func(key string) string {
			switch key {
			case "STORE_ADDR":
				return "store.invalid:6379"
			case "NOTIFY_WEBHOOK_ENABLED":
				return enabled
			}
			return ""
		}))
		if err != nil {
			t.Fatalf("config.Load() error = %v", err)
		}
		return cfg
	}
	cases := []struct {
		name       string
		cfg        config.Config
		wantStatus int
		wantConfig string
	}{
		{name: "default", cfg: load(""), wantStatus: http.StatusCreated, wantConfig: `"notifyWebhook":true`},
		{name: "switched off", cfg: load("false"), wantStatus: http.StatusBadRequest, wantConfig: `"notifyWebhook":false`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := buildHandler(testLogger(), tc.cfg, testVault())
			if err != nil {
				t.Fatalf("buildHandler() error = %v", err)
			}
			serve := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.RemoteAddr = "198.51.100.9:4000"
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				return rec
			}
			rec := serve(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"c2VjcmV0","notifyUrl":"https://hooks.example.com/burnlink"}`)
			if rec.Code != tc.wantStatus {
				t.Errorf("a webhook target = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := serve(http.MethodGet, "/api/v1/config", "").Body.String(); !strings.Contains(got, tc.wantConfig) {
				t.Errorf("config = %s, want it to hold %s", got, tc.wantConfig)
			}
		})
	}
}

// TestNewNotifierSaysWhetherTheWebhookIsSigned pins the start up line of each
// case: signed, unsigned because no key is set, and none when the webhook is
// off. The line never holds the key.
func TestNewNotifierSaysWhetherTheWebhookIsSigned(t *testing.T) {
	// Not a secret: a fixed test value, 32 bytes of 0x01 to 0x20, built at run time so a secret
	// scanner finds no literal to flag.
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	key := base64.StdEncoding.EncodeToString(raw)
	cases := []struct {
		name    string
		env     map[string]string
		want    string
		wantNot string
	}{
		{name: "signed", env: map[string]string{"NOTIFY_WEBHOOK_SIGNING_KEY": key}, want: "pickup notification by webhook is signed", wantNot: "unsigned"},
		{name: "unsigned", env: nil, want: "level=WARN msg=\"pickup notification by webhook is unsigned, NOTIFY_WEBHOOK_SIGNING_KEY is not set\""},
		{name: "off", env: map[string]string{"NOTIFY_WEBHOOK_ENABLED": "false"}, want: "pickup notification by webhook is off", wantNot: "signed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Load(withOperator(func(k string) string {
				if k == "STORE_ADDR" {
					return "store.invalid:6379"
				}
				return tc.env[k]
			}))
			if err != nil {
				t.Fatalf("config.Load() error = %v", err)
			}
			var logs bytes.Buffer
			if _, err := newNotifier(slog.New(slog.NewTextHandler(&logs, nil)), cfg, testVault(), nil); err != nil {
				t.Fatalf("newNotifier() error = %v", err)
			}
			if !strings.Contains(logs.String(), tc.want) {
				t.Errorf("log = %q, want it to hold %q", logs.String(), tc.want)
			}
			if tc.wantNot != "" && strings.Contains(logs.String(), tc.wantNot) {
				t.Errorf("log = %q, want it without %q", logs.String(), tc.wantNot)
			}
			if strings.Contains(logs.String(), key) || strings.Contains(logs.String(), "AQIDBAUG") {
				t.Errorf("log %q holds the key", logs.String())
			}
		})
	}
}

// TestBuildHandlerWiresTheMail proves the mail target follows the operator's
// settings: refused with no relay, accepted with one. Nothing is opened, so
// no connection to the relay is made.
func TestBuildHandlerWiresTheMail(t *testing.T) {
	relay := func(key string) string {
		switch key {
		case "STORE_ADDR":
			return "store.invalid:6379"
		case "MAIL_SMTP_ADDR":
			return "smtp.invalid:587"
		case "MAIL_FROM":
			return "noreply@burnlink.example"
		case "MAIL_BUDGET_KEY":
			// Not a secret: a fixed test value.
			return "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
		}
		return ""
	}
	withRelay, err := config.Load(withOperator(relay))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	cases := []struct {
		name       string
		cfg        config.Config
		wantStatus int
		wantConfig string
	}{
		{name: "no relay", cfg: testConfig(t), wantStatus: http.StatusBadRequest, wantConfig: `"notifyMail":false`},
		{name: "relay", cfg: withRelay, wantStatus: http.StatusCreated, wantConfig: `"notifyMail":true`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := buildHandler(testLogger(), tc.cfg, testVault())
			if err != nil {
				t.Fatalf("buildHandler() error = %v", err)
			}
			serve := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.RemoteAddr = "198.51.100.9:4000"
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				return rec
			}
			rec := serve(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"c2VjcmV0","notifyMail":"anna@private-mail.example"}`)
			if rec.Code != tc.wantStatus {
				t.Errorf("a mail target = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := serve(http.MethodGet, "/api/v1/config", "").Body.String(); !strings.Contains(got, tc.wantConfig) {
				t.Errorf("config = %s, want it to hold %s", got, tc.wantConfig)
			}
		})
	}
}

// TestPublicHandlerMarksAPIRedirectsNoStore proves the outer middleware is in
// the chain: the mux's redirect of an unclean API path is no-store too.
func TestPublicHandlerMarksAPIRedirectsNoStore(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api//v1/config", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code < 300 || rec.Code > 399 {
		t.Fatalf("status = %d, want a redirect", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// TestPublicHandlerServesTheSecretAPI proves the five endpoints are routed in
// the real handler, behind the security headers, and that the API answers
// before the file server could.
func TestPublicHandlerServesTheSecretAPI(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	for _, path := range []string{"/api/v1/config", "/api/v1/version"} {
		rec := do(http.MethodGet, path, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s = %d, Cache-Control %q", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("X-Content-Type-Options") == "" {
			t.Errorf("GET %s lost the security headers", path)
		}
	}

	created := do(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"c2VjcmV0"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/secrets = %d, body %s", created.Code, created.Body)
	}
	var out struct{ ID string }
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil || out.ID == "" {
		t.Fatalf("created body %s: %v", created.Body, err)
	}
	if rec := do(http.MethodHead, "/api/v1/secrets/"+out.ID, ""); rec.Code != http.StatusOK {
		t.Errorf("HEAD = %d, want 200", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/v1/secrets/"+out.ID+"/open", "{}"); rec.Code != http.StatusOK {
		t.Errorf("open = %d, want 200", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/v1/secrets/"+out.ID+"/open", "{}"); rec.Code != http.StatusNotFound {
		t.Errorf("second open = %d, want 404", rec.Code)
	}
}

// TestEmbeddedDistBuildsAWorkingHandler proves the embedded dist filesystem is
// shaped the way buildHandler expects, without starting a server or binding a
// port: a build with an empty or mis-shaped frontend build fails here instead
// of at a request.
func TestEmbeddedDistBuildsAWorkingHandler(t *testing.T) {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		t.Fatalf("fs.Sub(distFS, \"dist\") error = %v", err)
	}

	if _, err := buildHandler(testLogger(), testConfig(t), testVault()); err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	if _, err := fs.Stat(dist, "index.html"); err != nil {
		t.Fatalf("embedded dist has no index.html: %v", err)
	}
}

// TestPublicHandlerServesIndexHTML proves a request to the public handler's
// root path actually answers with the built SPA's index.html, not just that
// the embedded filesystem contains one.
func TestPublicHandlerServesIndexHTML(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("GET / body does not look like index.html: %q", rec.Body.String())
	}
}

// TestPublicHandlerServesIndexHTMLOnSecurityPath proves the security page's
// path answers with the SPA instead of a 404.
func TestPublicHandlerServesIndexHTMLOnSecurityPath(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/security", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /security status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("GET /security body does not look like index.html: %q", rec.Body.String())
	}
}

// TestPublicHandlerSecretLinkPageIsNotStoredOrIndexed proves /s/<id> answers
// with no-store and noindex, on GET and HEAD, and that the other SPA pages
// do not inherit them.
func TestPublicHandlerSecretLinkPageIsNotStoredOrIndexed(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, path := range []string{"/s/abc123", "/s/abc123?x=1"} {
			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s status = %d, want %d", method, path, rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s %s Cache-Control = %q, want no-store", method, path, got)
			}
			if got := rec.Header().Get("X-Robots-Tag"); got != "noindex" {
				t.Errorf("%s %s X-Robots-Tag = %q, want noindex", method, path, got)
			}
			if rec.Header().Get("Content-Security-Policy") == "" {
				t.Errorf("%s %s lost its Content-Security-Policy header", method, path)
			}
		}
	}

	// The 404s carry neither header: they are not the page.
	for _, path := range []string{"/s/", "/s/a/b", "/s/abc123/"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "" {
			t.Errorf("GET %s X-Robots-Tag = %q, want none", path, got)
		}
	}

	// /security keeps its own headers.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/security", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /security status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got == "no-store" {
		t.Errorf("GET /security Cache-Control = %q, want the page's own value", got)
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "" {
		t.Errorf("GET /security X-Robots-Tag = %q, want none", got)
	}
}

// TestPublicHandlerSecurityPathStaysNarrow proves the /security route does
// not widen what the server answers: a trailing slash, an unknown path and
// a non-GET method keep their previous status.
func TestPublicHandlerSecurityPathStaysNarrow(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{"trailing slash", http.MethodGet, "/security/", http.StatusNotFound},
		{"unknown path", http.MethodGet, "/no-such-page", http.StatusNotFound},
		// The catch-all file server owns every method but GET on this path,
		// exactly as before /security had a route of its own.
		{"post", http.MethodPost, "/security", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("%s %s status = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
			}
		})
	}
}

// TestPublicHandlerSPAFallback proves exactly the paths App.vue knows answer
// with index.html, with the security headers still applied, and that every
// other path, the API's included, keeps answering 404.
func TestPublicHandlerSPAFallback(t *testing.T) {
	handler, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}

	tests := []struct {
		name     string
		method   string
		path     string
		want     int
		wantHTML bool
	}{
		{"request link", http.MethodGet, "/r/abc123", http.StatusOK, true},
		{"request link with query", http.MethodGet, "/r/abc123?x=1", http.StatusOK, true},
		{"request link head", http.MethodHead, "/r/abc123", http.StatusOK, false},
		{"request link odd characters", http.MethodGet, "/r/a-b_c.d~e", http.StatusOK, true},
		{"request link escaped slash", http.MethodGet, "/r/a%2Fb", http.StatusOK, true},
		{"request link trailing slash", http.MethodGet, "/r/abc123/", http.StatusNotFound, false},
		{"request link empty id", http.MethodGet, "/r/", http.StatusNotFound, false},
		{"request link bare prefix", http.MethodGet, "/r", http.StatusNotFound, false},
		{"request link nested", http.MethodGet, "/r/a/b", http.StatusNotFound, false},
		{"request link post", http.MethodPost, "/r/abc123", http.StatusNotFound, false},
		{"secret link", http.MethodGet, "/s/abc123", http.StatusOK, true},
		{"secret link with query", http.MethodGet, "/s/abc123?x=1", http.StatusOK, true},
		{"secret link head", http.MethodHead, "/s/abc123", http.StatusOK, false},
		{"secret link escaped slash", http.MethodGet, "/s/a%2Fb", http.StatusOK, true},
		{"secret link trailing slash", http.MethodGet, "/s/abc123/", http.StatusNotFound, false},
		{"secret link empty id", http.MethodGet, "/s/", http.StatusNotFound, false},
		{"secret link bare prefix", http.MethodGet, "/s", http.StatusNotFound, false},
		{"secret link nested", http.MethodGet, "/s/a/b", http.StatusNotFound, false},
		{"secret link post", http.MethodPost, "/s/abc123", http.StatusNotFound, false},
		{"api under s", http.MethodGet, "/s/api/v1/x", http.StatusNotFound, false},
		{"unknown path", http.MethodGet, "/no-such-page", http.StatusNotFound, false},
		{"api unknown", http.MethodGet, "/api/v1/nothing", http.StatusNotFound, false},
		{"api request link path", http.MethodGet, "/api/v1/request-links/abc123", http.StatusNotFound, false},
		{"api under r", http.MethodGet, "/r/api/v1/x", http.StatusNotFound, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Fatalf("%s %s status = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
			}
			if tt.want != http.StatusOK {
				if strings.Contains(rec.Body.String(), "<html") {
					t.Fatalf("%s %s answered with HTML on a status %d", tt.method, tt.path, rec.Code)
				}
				return
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Errorf("%s %s Content-Type = %q, want text/html", tt.method, tt.path, got)
			}
			if rec.Header().Get("Content-Security-Policy") == "" {
				t.Errorf("%s %s lost its Content-Security-Policy header", tt.method, tt.path)
			}
			if rec.Header().Get("X-Content-Type-Options") == "" {
				t.Errorf("%s %s lost its X-Content-Type-Options header", tt.method, tt.path)
			}
			hasHTML := strings.Contains(rec.Body.String(), "<html")
			if hasHTML != tt.wantHTML {
				t.Errorf("%s %s body has html = %t, want %t", tt.method, tt.path, hasHTML, tt.wantHTML)
			}
		})
	}
}

// TestMetricsHandlerAnswersHealthAndReady proves the metrics handler wires
// govue's health registry onto /healthz and /readyz, both answering 200 for
// a registry with no checks registered and not draining.
func TestMetricsHandlerAnswersHealthAndReady(t *testing.T) {
	registry := health.New()
	handler := buildMetricsHandler(testLogger(), registry, newInstruments().scrape)

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}
}

// switchPinger is a store whose reachability a test flips.
type switchPinger struct{ down atomic.Bool }

func (p *switchPinger) Ping(context.Context) error {
	if p.down.Load() {
		return errors.New("store unreachable")
	}
	return nil
}

// TestReadinessFollowsTheStore proves readiness reports unready while the
// store is unreachable, ready again when it returns, and that liveness never
// depends on it.
func TestReadinessFollowsTheStore(t *testing.T) {
	registry := health.New()
	p := &switchPinger{}
	addStoreCheck(registry, p)
	handler := buildMetricsHandler(testLogger(), registry, newInstruments().scrape)

	status := func(path string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	cases := []struct {
		name      string
		down      bool
		wantReady int
	}{
		{"store up", false, http.StatusOK},
		{"store down", true, http.StatusServiceUnavailable},
		{"store back", false, http.StatusOK},
	}
	for _, tc := range cases {
		p.down.Store(tc.down)
		if got := status("/readyz"); got != tc.wantReady {
			t.Errorf("%s: GET /readyz status = %d, want %d", tc.name, got, tc.wantReady)
		}
		if got := status("/healthz"); got != http.StatusOK {
			t.Errorf("%s: GET /healthz status = %d, want %d", tc.name, got, http.StatusOK)
		}
	}
}

// TestReadinessWithTheRealClientAgainstAClosedPort wires the production
// client, not a fake, to an address nothing listens on. It needs no server.
func TestReadinessWithTheRealClientAgainstAClosedPort(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	client, err := redisstore.New(redisstore.Options{Addr: addr})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	registry := health.New()
	addStoreCheck(registry, store.NewSecrets(client))
	handler := buildMetricsHandler(testLogger(), registry, newInstruments().scrape)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

// TestMetricsHandlerAnswersMetrics proves the metrics handler serves a
// Prometheus scrape at /metrics.
func TestMetricsHandlerAnswersMetrics(t *testing.T) {
	handler := buildMetricsHandler(testLogger(), health.New(), newInstruments().scrape)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want %d", rec.Code, http.StatusOK)
	}
}
