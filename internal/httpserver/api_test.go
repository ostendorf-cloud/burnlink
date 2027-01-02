// SPDX-License-Identifier: Apache-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/httpserver"
	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

const (
	maxBytes = 2048
	dummyID  = "AAAAAAAAAAAAAAAAAAAAAA"
)

// countingStore counts the calls that reach the store and can be made to fail.
type countingStore struct {
	*memstore.Store
	calls   atomic.Int64
	failing atomic.Bool
}

func (c *countingStore) count() error {
	c.calls.Add(1)
	if c.failing.Load() {
		return errors.New("the store is down")
	}
	return nil
}

func (c *countingStore) SetNX(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error) {
	if err := c.count(); err != nil {
		return false, err
	}
	return c.Store.SetNX(ctx, key, value, ttl)
}

func (c *countingStore) Exists(ctx context.Context, key string) (bool, error) {
	if err := c.count(); err != nil {
		return false, err
	}
	return c.Store.Exists(ctx, key)
}

func (c *countingStore) GetDel(ctx context.Context, key string) ([]byte, bool, error) {
	if err := c.count(); err != nil {
		return nil, false, err
	}
	return c.Store.GetDel(ctx, key)
}

func (c *countingStore) Ping(context.Context) error {
	if c.failing.Load() {
		return errors.New("the store is down")
	}
	return nil
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type env struct {
	handler http.Handler
	store   *countingStore
	clock   *clock
	log     *bytes.Buffer
	metrics *metrics.Metrics
	vault   *store.Secrets
	// base is what stands before every path of the API: /api/v1, or /v1 on a host of its own.
	base string
	// notifier is nil when both channels are off.
	notifier *notify.Notifier
}

type options struct {
	burst   int
	proxies []netip.Prefix
	origins []string
	// ownHost gives the API a host of its own.
	ownHost bool
	// notify builds the notifier over the store of the env. Nil means both channels are off.
	notify   func(*countingStore, *metrics.Metrics, *slog.Logger) *notify.Notifier
	logLevel slog.Level
}

// eachHost runs a test for the API on the host of the page and for one with a host of its own.
func eachHost(t *testing.T, test func(t *testing.T, ownHost bool)) {
	t.Helper()
	t.Parallel()
	for name, ownHost := range map[string]bool{"shared host": false, "own host": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, ownHost)
		})
	}
}

func newEnv(t *testing.T, opts options) *env {
	t.Helper()
	if opts.burst == 0 {
		opts.burst = 1000
	}
	c := &clock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	mem := memstore.New()
	mem.Now = c.Now
	cs := &countingStore{Store: mem}
	vault := store.NewSecrets(cs)
	m := metrics.New()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(&syncWriter{w: logs}, &slog.HandlerOptions{Level: opts.logLevel}))
	cfg := secrets.Config{
		Vault:           vault,
		Inbox:           store.NewRequests(cs, c.Now),
		MaxBytes:        maxBytes,
		LifetimeMin:     time.Minute,
		LifetimeMax:     7 * 24 * time.Hour,
		LifetimeDefault: 24 * time.Hour,
		Limiter:         ratelimit.New(opts.burst, time.Minute, 0, c.Now),
		ClientIP:        ratelimit.NewResolver(opts.proxies),
		OwnHost:         opts.ownHost,
		AllowedOrigins:  opts.origins,
		Now:             c.Now,
		Build:           gen.Version{Version: "1.2.3", Commit: "abc", GoVersion: "go1.27.5"},
		Logger:          logger,
		Metrics:         m,
	}
	var notifier *notify.Notifier
	if opts.notify != nil {
		notifier = opts.notify(cs, m, logger)
		cfg.Notifier = notifier
	}
	h, err := secrets.New(cfg)
	if err != nil {
		t.Fatalf("secrets.New: %v", err)
	}
	handler, err := httpserver.New(httpserver.Options{Logger: logger, Metrics: m, Secrets: h, AllowedOrigins: opts.origins})
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	base := "/api/v1"
	if opts.ownHost {
		base = "/v1"
	}
	return &env{handler: handler, store: cs, clock: c, log: logs, metrics: m, vault: vault, base: base, notifier: notifier}
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p) //nolint:wrapcheck // A buffer.
}

type response struct {
	Status int
	Header http.Header
	Body   string
}

func (e *env) do(method, target string, body string, headers map[string]string) response {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, target, reader)
	req.RemoteAddr = "192.0.2.10:4000"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	res := rec.Result()
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return response{Status: res.StatusCode, Header: res.Header, Body: string(b)}
}

var jsonHeaders = map[string]string{"Content-Type": "application/json"}

func ciphertextOf(n int) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, n)) }

func (e *env) create(t *testing.T, ciphertext string, lifetime *int64) string {
	t.Helper()
	body, err := json.Marshal(gen.CreateSecretRequest{Ciphertext: ciphertext, LifetimeSeconds: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	res := e.do("POST", e.base+"/secrets", string(body), jsonHeaders)
	if res.Status != http.StatusCreated {
		t.Fatalf("create answered %d: %s", res.Status, res.Body)
	}
	var out gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out.Id
}

func TestCreateCheckOpenAndASecondOpen(t *testing.T) { eachHost(t, testCreateCheckOpenAndASecondOpen) }

func testCreateCheckOpenAndASecondOpen(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	lifetime := int64(3600)
	body, _ := json.Marshal(gen.CreateSecretRequest{Ciphertext: ciphertextOf(100), LifetimeSeconds: &lifetime})
	res := e.do("POST", e.base+"/secrets", string(body), jsonHeaders)
	if res.Status != http.StatusCreated {
		t.Fatalf("create = %d: %s", res.Status, res.Body)
	}
	var created gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &created); err != nil {
		t.Fatal(err)
	}
	if !secrets.ValidID(created.Id) {
		t.Errorf("id %q is not a valid id", created.Id)
	}
	if want := e.clock.Now().Add(time.Hour); !created.ExpiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v", created.ExpiresAt, want)
	}

	if res := e.do("HEAD", e.base+"/secrets/"+created.Id, "", nil); res.Status != http.StatusOK || res.Body != "" {
		t.Errorf("check = %d %q, want 200 without a body", res.Status, res.Body)
	}
	// Asking does not consume.
	if res := e.do("HEAD", e.base+"/secrets/"+created.Id, "", nil); res.Status != http.StatusOK {
		t.Errorf("second check = %d", res.Status)
	}

	res = e.do("POST", e.base+"/secrets/"+created.Id+"/open", "{}", jsonHeaders)
	if res.Status != http.StatusOK {
		t.Fatalf("open = %d: %s", res.Status, res.Body)
	}
	var opened gen.OpenSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &opened); err != nil {
		t.Fatal(err)
	}
	if opened.Ciphertext != ciphertextOf(100) {
		t.Error("the ciphertext came back changed")
	}

	if res := e.do("POST", e.base+"/secrets/"+created.Id+"/open", "{}", jsonHeaders); res.Status != http.StatusNotFound {
		t.Errorf("second open = %d, want 404", res.Status)
	}
	if res := e.do("HEAD", e.base+"/secrets/"+created.Id, "", nil); res.Status != http.StatusNotFound {
		t.Errorf("check after open = %d, want 404", res.Status)
	}
}

func TestDefaultLifetimeApplies(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	e.create(t, ciphertextOf(10), nil)
	res := e.do("POST", "/api/v1/secrets", fmt.Sprintf(`{"ciphertext":%q}`, ciphertextOf(10)), jsonHeaders)
	var created gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &created); err != nil {
		t.Fatal(err)
	}
	if want := e.clock.Now().Add(24 * time.Hour); !created.ExpiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v", created.ExpiresAt, want)
	}
}

// refusal is what the one 404 looks like, without the request id header.
func refusal(r response) string {
	h := r.Header.Clone()
	h.Del("X-Request-Id")
	var keys []string
	for k := range h {
		keys = append(keys, k)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d\n", r.Status)
	for _, k := range sortedStrings(keys) {
		fmt.Fprintf(&b, "%s: %s\n", k, strings.Join(h[k], ","))
	}
	b.WriteString(r.Body)
	return b.String()
}

func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestEveryUnavailableSecretGetsTheSameAnswer(t *testing.T) {
	eachHost(t, testEveryUnavailableSecretGetsTheSameAnswer)
}

func testEveryUnavailableSecretGetsTheSameAnswer(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	opened := e.create(t, ciphertextOf(10), nil)
	e.do("POST", e.base+"/secrets/"+opened+"/open", "{}", jsonHeaders)
	lifetime := int64(60)
	expired := e.create(t, ciphertextOf(10), &lifetime)
	e.clock.Advance(2 * time.Minute)

	cases := []struct {
		name, method, target string
		headers              map[string]string
	}{
		{"unknown id, open", "POST", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", jsonHeaders},
		{"unknown id, check", "HEAD", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil},
		{"opened id, open", "POST", e.base + "/secrets/" + opened + "/open", jsonHeaders},
		{"opened id, check", "HEAD", e.base + "/secrets/" + opened, nil},
		{"expired id, open", "POST", e.base + "/secrets/" + expired + "/open", jsonHeaders},
		{"expired id, check", "HEAD", e.base + "/secrets/" + expired, nil},
		{"short id, open", "POST", e.base + "/secrets/x/open", jsonHeaders},
		{"short id, check", "HEAD", e.base + "/secrets/x", nil},
		{"long id, open", "POST", e.base + "/secrets/" + strings.Repeat("A", 200) + "/open", jsonHeaders},
		{"non canonical id, open", "POST", e.base + "/secrets/AAAAAAAAAAAAAAAAAAAAAB/open", jsonHeaders},
		{"padded id, check", "HEAD", e.base + "/secrets/AAAAAAAAAAAAAAAAAAAAA=", nil},
		{"the dummy id itself, open", "POST", e.base + "/secrets/" + dummyID + "/open", jsonHeaders},
		{"get of an id", "GET", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil},
		{"delete of an id", "DELETE", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil},
		{"get of the open path", "GET", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", nil},
		{"unknown path below", "GET", e.base + "/secrets/a/b/c", nil},
		{"trailing slash", "POST", e.base + "/secrets/", jsonHeaders},
		{"get of the collection", "GET", e.base + "/secrets", nil},
		{"delete of the collection", "DELETE", e.base + "/secrets", nil},
		{"empty segment before the id, get", "GET", e.base + "/secrets//BBBBBBBBBBBBBBBBBBBBBB", nil},
		{"empty segment before the id, check", "HEAD", e.base + "/secrets//BBBBBBBBBBBBBBBBBBBBBB", nil},
		{"empty segment before open", "POST", e.base + "/secrets/BBBBBBBBBBBBBBBBBBBBBB//open", jsonHeaders},
		{"dot segment below", "GET", e.base + "/secrets/./x", nil},
		{"dot as the id", "GET", e.base + "/secrets/.", nil},
		{"dot segments out of the secrets", "GET", e.base + "/secrets/../config", nil},
		{"dot segments into the secrets", "GET", e.base + "/config/../secrets/x", nil},
		{"double slash in front", "GET", "/" + e.base + "/secrets/x", nil},
		{"double slash before the version", "POST", strings.Replace(e.base, "/v1", "//v1/secrets", 1), jsonHeaders},
		{"encoded letter and empty segment", "GET", e.base + "/%73ecrets//x", nil},
		{"encoded dot segment", "GET", e.base + "/secrets/%2e%2e/config", nil},
	}
	var want string
	for i, tc := range cases {
		body := ""
		if tc.method == "POST" {
			body = "{}"
		}
		res := e.do(tc.method, tc.target, body, tc.headers)
		if res.Status != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", tc.name, res.Status)
			continue
		}
		if tc.method == "HEAD" {
			continue
		}
		got := refusal(res)
		if i == 0 {
			want = got
		}
		if got != want {
			t.Errorf("%s: the answer differs from the first one:\n%s\n---\n%s", tc.name, got, want)
		}
	}

	// The HEAD answers are the same among themselves.
	var first string
	for _, tc := range cases {
		if tc.method != "HEAD" {
			continue
		}
		got := refusal(e.do(tc.method, tc.target, "", nil))
		if first == "" {
			first = got
		}
		if got != first {
			t.Errorf("%s: the HEAD answer differs:\n%s\n---\n%s", tc.name, got, first)
		}
	}
	const body = `{"type":"about:blank","title":"The secret is not available","status":404,"code":"not_found"}` + "\n"
	if !strings.HasSuffix(want, "\n"+body) {
		t.Errorf("the body of the refusal changed:\n%s", want)
	}
	if !strings.Contains(want, "Cache-Control: no-store") {
		t.Errorf("the refusal lacks no-store:\n%s", want)
	}
}

func TestAMalformedIDStillCostsOneStoreCall(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	for _, tc := range []struct{ method, target, body string }{
		{"HEAD", "/api/v1/secrets/x", ""},
		{"POST", "/api/v1/secrets/x/open", "{}"},
		{"HEAD", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", ""},
		{"POST", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", "{}"},
	} {
		before := e.store.calls.Load()
		e.do(tc.method, tc.target, tc.body, jsonHeaders)
		if got := e.store.calls.Load() - before; got != 1 {
			t.Errorf("%s %s made %d store calls, want 1", tc.method, tc.target, got)
		}
	}
}

func TestACiphertextAtTheLimitFitsAndOneByteMoreDoesNot(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	e.create(t, ciphertextOf(maxBytes), nil)
	res := e.do("POST", "/api/v1/secrets", fmt.Sprintf(`{"ciphertext":%q}`, ciphertextOf(maxBytes+1)), jsonHeaders)
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413: %s", res.Status, res.Body)
	}
}

func TestABodyBeyondTheEnvelopeIsStoppedWhileItIsRead(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	huge := `{"ciphertext":"` + strings.Repeat("A", 1<<20) + `"}`
	res := e.do("POST", "/api/v1/secrets", huge, jsonHeaders)
	if res.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", res.Status)
	}
	if e.store.calls.Load() != 0 {
		t.Error("the store was called for a body that was too large")
	}
}

// The size limit counts bytes, not what they are decoded into. So the first field the contract
// does not name ends the request, before the rest of the body is read or kept.
func TestABodyOfManyUnknownFieldsIsRefusedWithoutBeingReadToTheEnd(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	var body strings.Builder
	body.WriteString(`{"0":0`)
	// Stops short of the limit of the body, which would answer 413.
	for i := 1; body.Len() < base64.StdEncoding.EncodedLen(maxBytes); i++ {
		fmt.Fprintf(&body, `,"%d":0`, i)
	}
	body.WriteString(`}`)
	reader := strings.NewReader(body.String())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/secrets", reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
	}
	if read := body.Len() - reader.Len(); read > body.Len()/2 {
		t.Errorf("read %d of %d bytes of the body", read, body.Len())
	}
}

func TestInvalidRequestsGet400(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	tests := []struct{ name, body string }{
		{"lifetime below the minimum", `{"ciphertext":"AAAA","lifetimeSeconds":59}`},
		{"lifetime above the maximum", `{"ciphertext":"AAAA","lifetimeSeconds":604801}`},
		{"lifetime zero", `{"ciphertext":"AAAA","lifetimeSeconds":0}`},
		{"lifetime negative", `{"ciphertext":"AAAA","lifetimeSeconds":-5}`},
		{"lifetime that overflows a duration", `{"ciphertext":"AAAA","lifetimeSeconds":9223372036854775807}`},
		{"lifetime as a string", `{"ciphertext":"AAAA","lifetimeSeconds":"60"}`},
		{"lifetime as a fraction", `{"ciphertext":"AAAA","lifetimeSeconds":60.5}`},
		{"not base64", `{"ciphertext":"!!!!"}`},
		{"base64 without padding", `{"ciphertext":"AAA"}`},
		{"base64url", `{"ciphertext":"__-_"}`},
		{"base64 with a newline", `{"ciphertext":"AA\nAA"}`},
		{"base64 with trailing bits", `{"ciphertext":"AAB="}`},
		{"empty ciphertext", `{"ciphertext":""}`},
		{"no ciphertext", `{}`},
		{"unknown field", `{"ciphertext":"AAAA","notifyUrl":"https://example.org/hook"}`},
		{"not an object", `[]`},
		{"not json", `ciphertext`},
		{"two objects", `{"ciphertext":"AAAA"}{"ciphertext":"AAAA"}`},
		{"trailing garbage", `{"ciphertext":"AAAA"} x`},
		{"lifetime null", `{"ciphertext":"AAAA","lifetimeSeconds":null}`},
		{"lifetime null with spaces", `{"ciphertext":"AAAA","lifetimeSeconds": null }`},
		{"ciphertext null", `{"ciphertext":null}`},
		{"ciphertext with a capital", `{"Ciphertext":"AAAA"}`},
		{"lifetime without its capital", `{"ciphertext":"AAAA","lifetimeseconds":3600}`},
		{"body null", `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			before := e.store.calls.Load()
			res := e.do("POST", "/api/v1/secrets", tt.body, jsonHeaders)
			if res.Status != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", res.Status, res.Body)
			}
			if !strings.Contains(res.Header.Get("Content-Type"), "application/problem+json") {
				t.Errorf("Content-Type = %q", res.Header.Get("Content-Type"))
			}
			_ = before
		})
	}
}

func TestTheSchemaOfCreateRefusesWhatTheServerRefuses(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	schema := spec.Components.Schemas["CreateSecretRequest"].Value

	tests := []struct {
		name, body string
		valid      bool
	}{
		{"with a lifetime", `{"ciphertext":"AAAA","lifetimeSeconds":3600}`, true},
		{"without a lifetime", `{"ciphertext":"AAAA"}`, true},
		{"a null lifetime", `{"ciphertext":"AAAA","lifetimeSeconds":null}`, false},
		{"another capital", `{"ciphertext":"AAAA","LifetimeSeconds":3600}`, false},
		{"an unknown field", `{"ciphertext":"AAAA","notifyUrl":"x"}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var value any
			if err := json.Unmarshal([]byte(tt.body), &value); err != nil {
				t.Fatal(err)
			}
			if err := schema.VisitJSON(value); (err == nil) != tt.valid {
				t.Errorf("schema: %v, want valid %v", err, tt.valid)
			}
			want := http.StatusBadRequest
			if tt.valid {
				want = http.StatusCreated
			}
			if res := e.do("POST", "/api/v1/secrets", tt.body, jsonHeaders); res.Status != want {
				t.Errorf("server = %d, want %d: %s", res.Status, want, res.Body)
			}
		})
	}
}

func TestALifetimeOutsideTheBoundsIsNeverClamped(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	res := e.do("POST", "/api/v1/secrets", `{"ciphertext":"AAAA","lifetimeSeconds":604801}`, jsonHeaders)
	if res.Status != http.StatusBadRequest {
		t.Fatalf("status = %d", res.Status)
	}
	if e.store.calls.Load() != 0 {
		t.Error("a secret was stored with a clamped lifetime")
	}
	// The bounds themselves are fine.
	for _, s := range []int64{60, 604800} {
		e.create(t, "AAAA", &s)
	}
}

func TestPostNeedsJSON(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data", "application/jsonx", "json"} {
		headers := map[string]string{}
		if ct != "" {
			headers["Content-Type"] = ct
		}
		if res := e.do("POST", "/api/v1/secrets", `{"ciphertext":"AAAA"}`, headers); res.Status != http.StatusUnsupportedMediaType {
			t.Errorf("create with %q = %d, want 415", ct, res.Status)
		}
		if res := e.do("POST", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", "{}", headers); res.Status != http.StatusUnsupportedMediaType {
			t.Errorf("open with %q = %d, want 415", ct, res.Status)
		}
		if res := e.do("POST", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", "", headers); res.Status != http.StatusUnsupportedMediaType {
			t.Errorf("open without a body with %q = %d, want 415", ct, res.Status)
		}
	}
	for _, ct := range []string{"application/json", "application/json; charset=utf-8", "Application/JSON"} {
		if res := e.do("POST", "/api/v1/secrets", `{"ciphertext":"AAAA"}`, map[string]string{"Content-Type": ct}); res.Status != http.StatusCreated {
			t.Errorf("create with %q = %d, want 201", ct, res.Status)
		}
	}
}

func TestACrossSiteRequestGets403(t *testing.T) { eachHost(t, testACrossSiteRequestGets403) }

func testACrossSiteRequestGets403(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost, origins: []string{"http://localhost:3000"}})

	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"sec-fetch-site cross-site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"another origin with the same host name and another port", map[string]string{"Origin": "https://example.com:8443"}, http.StatusForbidden},
		{"origin null", map[string]string{"Origin": "null"}, http.StatusForbidden},
		{"cross-site but an allowed origin", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "http://localhost:3000"}, http.StatusForbidden},
		{"same origin", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://example.com"}, http.StatusCreated},
		{"same origin, host in capitals", map[string]string{"Origin": "http://EXAMPLE.com"}, http.StatusCreated},
		{"same site and an allowed origin", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://localhost:3000"}, http.StatusCreated},
		{"no browser headers", nil, http.StatusCreated},
		{"navigation", map[string]string{"Sec-Fetch-Site": "none"}, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			headers := map[string]string{"Content-Type": "application/json"}
			for k, v := range tt.headers {
				headers[k] = v
			}
			req := httptest.NewRequestWithContext(context.Background(), "POST", "http://example.com"+e.base+"/secrets", strings.NewReader(`{"ciphertext":"AAAA"}`))
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			e.handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
	// The open endpoint is guarded the same way.
	req := httptest.NewRequestWithContext(context.Background(), "POST", "http://example.com"+e.base+"/secrets/BBBBBBBBBBBBBBBBBBBBBB/open", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("a cross site open = %d, want 403", rec.Code)
	}
}

func TestTheRateLimitCountsAcrossTheThreeEndpoints(t *testing.T) {
	eachHost(t, testTheRateLimitCountsAcrossTheThreeEndpoints)
}

func testTheRateLimitCountsAcrossTheThreeEndpoints(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost, burst: 3})

	id := e.create(t, ciphertextOf(10), nil)                                              // 1
	if res := e.do("HEAD", e.base+"/secrets/"+id, "", nil); res.Status != http.StatusOK { // 2
		t.Fatalf("check = %d", res.Status)
	}
	if res := e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders); res.Status != http.StatusOK { // 3
		t.Fatalf("open = %d", res.Status)
	}
	for _, tc := range []struct{ method, target, body string }{
		{"POST", e.base + "/secrets", `{"ciphertext":"AAAA"}`},
		{"HEAD", e.base + "/secrets/" + id, ""},
		{"POST", e.base + "/secrets/" + id + "/open", "{}"},
	} {
		res := e.do(tc.method, tc.target, tc.body, jsonHeaders)
		if res.Status != http.StatusTooManyRequests {
			t.Errorf("%s %s = %d, want 429", tc.method, tc.target, res.Status)
		}
		if res.Header.Get("Retry-After") == "" {
			t.Errorf("%s %s has no Retry-After", tc.method, tc.target)
		}
	}
	// The config does not count.
	if res := e.do("GET", e.base+"/config", "", nil); res.Status != http.StatusOK {
		t.Errorf("config = %d", res.Status)
	}
	// The budget comes back with time.
	e.clock.Advance(time.Minute)
	if res := e.do("HEAD", e.base+"/secrets/"+id, "", nil); res.Status == http.StatusTooManyRequests {
		t.Error("the budget did not refill")
	}
}

func TestEachClientAddressHasItsOwnBudget(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{burst: 1})

	do := func(remote string) int {
		req := httptest.NewRequestWithContext(context.Background(), "HEAD", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if do("192.0.2.1:1") != http.StatusNotFound || do("192.0.2.1:2") != http.StatusTooManyRequests {
		t.Error("the first client does not run out of its budget")
	}
	if do("192.0.2.2:1") != http.StatusNotFound {
		t.Error("the second client shares the budget of the first")
	}
}

func TestAnIPv6PrefixOf64BitsHasOneBudget(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{burst: 1})

	do := func(remote string) int {
		req := httptest.NewRequestWithContext(context.Background(), "HEAD", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := do("[2001:db8:0:1::1]:1"); got != http.StatusNotFound {
		t.Errorf("first address = %d, want 404", got)
	}
	if got := do("[2001:db8:0:1:ffff::2]:1"); got != http.StatusTooManyRequests {
		t.Errorf("second address of the same /64 = %d, want 429", got)
	}
	if got := do("[2001:db8:0:2::1]:1"); got != http.StatusNotFound {
		t.Errorf("address of another /64 = %d, want 404", got)
	}
}

func TestTheForwardedAddressCountsOnlyBehindATrustedProxy(t *testing.T) {
	t.Parallel()
	proxy := netip.MustParsePrefix("10.0.0.0/8")
	e := newEnv(t, options{burst: 1, proxies: []netip.Prefix{proxy}})

	do := func(remote, forwarded string) int {
		req := httptest.NewRequestWithContext(context.Background(), "HEAD", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	// Through the proxy two clients have two budgets.
	if do("10.0.0.1:1", "203.0.113.1") != http.StatusNotFound || do("10.0.0.1:1", "203.0.113.2") != http.StatusNotFound {
		t.Error("two clients behind the proxy share a budget")
	}
	if do("10.0.0.1:1", "203.0.113.1") != http.StatusTooManyRequests {
		t.Error("the first client is not limited")
	}
	// From a peer that is not a proxy the header changes nothing: a client cannot pick its address.
	if do("192.0.2.9:1", "203.0.113.50") != http.StatusNotFound || do("192.0.2.9:1", "203.0.113.51") != http.StatusTooManyRequests {
		t.Error("a client got a new budget by writing the header")
	}
}

func TestEveryAnswerHasTheHeaders(t *testing.T) { eachHost(t, testEveryAnswerHasTheHeaders) }

func testEveryAnswerHasTheHeaders(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	id := e.create(t, ciphertextOf(10), nil)

	unclean := strings.Replace(e.base, "/v1", "//v1/config", 1)
	requests := []struct{ method, target, body string }{
		{"POST", e.base + "/secrets", `{"ciphertext":"AAAA"}`},
		{"POST", e.base + "/secrets", `{`},
		{"HEAD", e.base + "/secrets/" + id, ""},
		{"POST", e.base + "/secrets/" + id + "/open", "{}"},
		{"POST", e.base + "/secrets/" + id + "/open", "{}"},
		{"GET", e.base + "/config", ""},
		{"GET", e.base + "/version", ""},
		{"POST", e.base + "/config", "{}"},
		{"GET", e.base + "/nothing", ""},
		{"GET", "/api/", ""},
		{"GET", e.base + "/secrets/x", ""},
		{"GET", "/", ""},
		{"GET", "/anything", ""},
		// Unclean paths: the mux redirects the two outside the secrets, the two below them get the
		// refusal.
		{"GET", unclean, ""},
		{"GET", e.base + "/../v1/config", ""},
		{"GET", e.base + "/secrets//BBBBBBBBBBBBBBBBBBBBBB", ""},
		{"POST", e.base + "/secrets/./x", "{}"},
	}
	for _, rq := range requests {
		res := e.do(rq.method, rq.target, rq.body, jsonHeaders)
		if got := res.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s (%d): Cache-Control = %q", rq.method, rq.target, res.Status, got)
		}
		if got := res.Header.Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s %s (%d): Referrer-Policy = %q", rq.method, rq.target, res.Status, got)
		}
		if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s %s (%d): X-Content-Type-Options = %q", rq.method, rq.target, res.Status, got)
		}
		if res.Header.Get("X-Request-Id") == "" {
			t.Errorf("%s %s (%d): no request id", rq.method, rq.target, res.Status)
		}
	}
	// The redirect is among them.
	if res := e.do("GET", unclean, "", nil); res.Status < 300 || res.Status > 399 {
		t.Errorf("the unclean path answered %d, the test no longer covers the redirect", res.Status)
	}
}

func TestEveryRequestGetsItsOwnRequestID(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	a := e.do("GET", "/api/v1/config", "", map[string]string{"X-Request-ID": "mine"}).Header.Get("X-Request-Id")
	b := e.do("GET", "/api/v1/config", "", nil).Header.Get("X-Request-Id")
	if a == "" || a == b || a == "mine" {
		t.Errorf("request ids %q and %q", a, b)
	}
}

func TestOpenInParallelServesExactlyOne(t *testing.T) {
	eachHost(t, testOpenInParallelServesExactlyOne)
}

func testOpenInParallelServesExactlyOne(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	id := e.create(t, ciphertextOf(10), nil)

	const readers = 50
	var served, refused atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range readers {
		wg.Go(func() {
			<-start
			switch e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders).Status {
			case http.StatusOK:
				served.Add(1)
			case http.StatusNotFound:
				refused.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if served.Load() != 1 || refused.Load() != readers-1 {
		t.Errorf("served %d, refused %d, want 1 and %d", served.Load(), refused.Load(), readers-1)
	}
}

func TestTheAccessLogHoldsNoID(t *testing.T) { eachHost(t, testTheAccessLogHoldsNoID) }

func testTheAccessLogHoldsNoID(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	id := e.create(t, ciphertextOf(10), nil)
	e.do("HEAD", e.base+"/secrets/"+id, "", nil)
	e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders)
	e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders)
	e.do("GET", e.base+"/secrets/"+id+"/extra/path?token=hunter2", "", nil)
	e.do("GET", "/some/other/path/secret-looking-thing", "", nil)

	// A host of its own belongs to the API as a whole, so its last route takes every path.
	unmatched := `"route":"unmatched"`
	if ownHost {
		unmatched = `"route":"/"`
	}
	out := e.log.String()
	for _, forbidden := range []string{id, "hunter2", "secret-looking-thing", "192.0.2.10", ciphertextOf(10), "/extra/"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("the log holds %q:\n%s", forbidden, out)
		}
	}
	for _, want := range []string{`"route":"` + e.base + `/secrets/{id}"`, `"route":"` + e.base + `/secrets/{id}/open"`, `"route":"` + e.base + `/secrets"`, unmatched, `"method":"HEAD"`} {
		if !strings.Contains(out, want) {
			t.Errorf("the log lacks %s:\n%s", want, out)
		}
	}
}

func TestAnUncleanPathOfTheSecretsCountsAndHasTheRouteOfTheRefusal(t *testing.T) {
	eachHost(t, testAnUncleanPathOfTheSecretsCountsAndHasTheRouteOfTheRefusal)
}

func testAnUncleanPathOfTheSecretsCountsAndHasTheRouteOfTheRefusal(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost, burst: 1})

	for _, want := range []int{http.StatusNotFound, http.StatusTooManyRequests} {
		if res := e.do("GET", e.base+"/secrets//x", "", nil); res.Status != want {
			t.Errorf("status = %d, want %d", res.Status, want)
		}
	}
	out := e.log.String()
	if got := strings.Count(out, `"route":"`+e.base+`/secrets/"`); got != 2 {
		t.Errorf("%d log lines have the route of the refusal, want 2:\n%s", got, out)
	}
}

func TestMetricsCountByRoutePatternAndResult(t *testing.T) {
	eachHost(t, testMetricsCountByRoutePatternAndResult)
}

func testMetricsCountByRoutePatternAndResult(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	id := e.create(t, ciphertextOf(10), nil)
	e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders)
	e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders)
	e.do("POST", e.base+"/secrets/x/open", "{}", jsonHeaders)

	rec := httptest.NewRecorder()
	e.metrics.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{
		"burnlink_secrets_created_total 1",
		`burnlink_secrets_opened_total{result="served"} 1`,
		`burnlink_secrets_opened_total{result="unavailable"} 2`,
		`burnlink_http_requests_total{method="POST",route="` + e.base + `/secrets/{id}/open",status="200"} 1`,
		`burnlink_http_requests_total{method="POST",route="` + e.base + `/secrets/{id}/open",status="404"} 2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the metrics lack %q", want)
		}
	}
	if strings.Contains(out, id) {
		t.Error("an id is a label value")
	}
}

func TestAStoreFailureIs500WithoutDetails(t *testing.T) {
	eachHost(t, testAStoreFailureIs500WithoutDetails)
}

func testAStoreFailureIs500WithoutDetails(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	id := e.create(t, ciphertextOf(10), nil)
	e.store.failing.Store(true)

	for _, rq := range []struct{ method, target, body string }{
		{"POST", e.base + "/secrets", `{"ciphertext":"AAAA"}`},
		{"HEAD", e.base + "/secrets/" + id, ""},
		{"POST", e.base + "/secrets/" + id + "/open", "{}"},
	} {
		res := e.do(rq.method, rq.target, rq.body, jsonHeaders)
		if res.Status != http.StatusInternalServerError {
			t.Errorf("%s %s = %d, want 500", rq.method, rq.target, res.Status)
		}
		if strings.Contains(res.Body, "store is down") {
			t.Errorf("the cause is in the body: %s", res.Body)
		}
	}
	if !strings.Contains(e.log.String(), "the store is down") {
		t.Error("the cause is not in the log")
	}
	if strings.Contains(e.log.String(), id) {
		t.Error("the id is in the log")
	}
	// A failed open is not counted as served or unavailable.
	rec := httptest.NewRecorder()
	e.metrics.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/metrics", nil))
	if !strings.Contains(rec.Body.String(), `burnlink_secrets_opened_total{result="served"} 0`) {
		t.Error("a failed open counts as served")
	}
}

func TestConfigAndVersion(t *testing.T) { eachHost(t, testConfigAndVersion) }

func testConfigAndVersion(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	res := e.do("GET", e.base+"/config", "", nil)
	var cfg gen.Config
	if err := json.Unmarshal([]byte(res.Body), &cfg); err != nil || res.Status != 200 {
		t.Fatalf("config = %d %s %v", res.Status, res.Body, err)
	}
	want := gen.Config{MaxCiphertextBytes: maxBytes, Lifetime: gen.Lifetime{MinSeconds: 60, MaxSeconds: 604800, DefaultSeconds: 86400}}
	// The server always sends the channels, both off without a notifier.
	if cfg.Notify == nil || *cfg.Notify != (gen.NotifyChannels{}) {
		t.Errorf("notify = %+v, want both off", cfg.Notify)
	}
	cfg.Notify = nil
	if cfg != want {
		t.Errorf("config mismatch:\n%s", res.Body)
	}
	res = e.do("GET", e.base+"/version", "", nil)
	var v gen.Version
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil || v.Version != "1.2.3" || v.Commit != "abc" || v.GoVersion != "go1.27.5" {
		t.Errorf("version = %s %v", res.Body, err)
	}
}

func TestCORSOnlyForAllowedOrigins(t *testing.T) { eachHost(t, testCORSOnlyForAllowedOrigins) }

func testCORSOnlyForAllowedOrigins(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost, origins: []string{"http://localhost:3000"}})

	res := e.do("OPTIONS", e.base+"/secrets", "", map[string]string{
		"Origin": "http://localhost:3000", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type",
	})
	if res.Status != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Errorf("preflight = %d %v", res.Status, res.Header)
	}
	if res.Header.Get("Access-Control-Allow-Credentials") != "" {
		t.Error("credentials are allowed")
	}
	for _, family := range []string{"secrets", "requests"} {
		t.Run(family, func(t *testing.T) {
			res := e.do("OPTIONS", e.base+"/"+family+"/unknown/path", "", map[string]string{
				"Origin": "http://localhost:3000", "Access-Control-Request-Method": "POST",
			})
			if res.Status != http.StatusNoContent {
				t.Errorf("preflight on unknown path = %d, want 204", res.Status)
			}
		})
	}
	res = e.do("GET", e.base+"/config", "", map[string]string{"Origin": "http://localhost:3000"})
	if res.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" || !strings.Contains(res.Header.Get("Vary"), "Origin") {
		t.Errorf("simple request headers = %v", res.Header)
	}
	res = e.do("GET", e.base+"/config", "", map[string]string{"Origin": "https://evil.example"})
	if res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("another origin is allowed")
	}
	res = e.do("OPTIONS", e.base+"/secrets", "", map[string]string{"Origin": "https://evil.example", "Access-Control-Request-Method": "POST"})
	if res.Status == http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight of another origin = %d %v", res.Status, res.Header)
	}
}

// The page and the API on two hosts of one site, as the chart sets them up with api.host.
func TestThePageOnAnotherHostOfTheSite(t *testing.T) {
	t.Parallel()
	const page = "https://example.com"
	e := newEnv(t, options{ownHost: true, origins: []string{page}})
	call := func(method, path, body string, headers map[string]string) response {
		all := map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-site", "Origin": page}
		for k, v := range headers {
			all[k] = v
		}
		return e.do(method, "https://api.example.com"+path, body, all)
	}
	readable := func(name string, res response) {
		t.Helper()
		h := res.Header
		if h.Get("Access-Control-Allow-Origin") != page || !slices.Contains(h.Values("Vary"), "Origin") || h.Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("%s: headers = %v, want the exact origin, Vary and no credentials", name, h)
		}
	}

	for _, path := range []string{"/v1/secrets", "/v1/requests", "/v1/secrets/" + otherID + "/open", "/api/v1/secrets"} {
		res := call("OPTIONS", path, "", map[string]string{"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type"})
		readable("preflight of "+path, res)
		if res.Status != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Headers") != "Content-Type" {
			t.Errorf("preflight of %s = %d %v", path, res.Status, res.Header)
		}
	}
	for _, path := range []string{"/v1/config", "/v1/version"} {
		res := call("GET", path, "", nil)
		readable(path, res)
		if res.Status != http.StatusOK {
			t.Errorf("%s = %d", path, res.Status)
		}
	}
	for name, headers := range map[string]map[string]string{
		"another site":               {"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"},
		"another host of the site":   {"Origin": "https://other.example.com"},
		"the page from a cross site": {"Sec-Fetch-Site": "cross-site"},
	} {
		res := call("POST", "/v1/secrets", `{"ciphertext":"AAAA"}`, headers)
		if res.Status != http.StatusForbidden {
			t.Errorf("%s: a write = %d, want 403", name, res.Status)
		}
		if origin := headers["Origin"]; origin != "" {
			preflight := call("OPTIONS", "/v1/secrets", "", map[string]string{"Origin": origin, "Access-Control-Request-Method": "POST"})
			for _, res := range []response{res, preflight, call("GET", "/v1/config", "", headers)} {
				if res.Header.Get("Access-Control-Allow-Origin") != "" {
					t.Errorf("%s may read an answer: %v", name, res.Header)
				}
			}
		}
	}

	created := call("POST", "/v1/secrets", `{"ciphertext":"AAAA"}`, nil)
	readable("create", created)
	var secret gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(created.Body), &secret); err != nil || created.Status != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Status, created.Body)
	}
	for _, want := range []int{http.StatusOK, http.StatusNotFound} {
		res := call("POST", "/v1/secrets/"+secret.Id+"/open", "{}", nil)
		readable("open", res)
		if res.Status != want {
			t.Errorf("open = %d, want %d", res.Status, want)
		}
	}
}

// A server answers below one base. A call to the other one finds nothing and takes nothing.
func TestTheOtherBaseServesNothing(t *testing.T) { eachHost(t, testTheOtherBaseServesNothing) }

func testTheOtherBaseServesNothing(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	other := "/v1"
	if ownHost {
		other = "/api/v1"
	}
	id := e.create(t, ciphertextOf(10), nil)
	req := e.openRequest(t, `{}`)
	calls := e.store.calls.Load()
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/config", ""},
		{"GET", "/version", ""},
		{"POST", "/secrets", `{"ciphertext":"AAAA"}`},
		{"HEAD", "/secrets/" + id, ""},
		{"POST", "/secrets/" + id + "/open", "{}"},
		{"POST", "/requests", "{}"},
		{"HEAD", "/requests/" + req.Id, ""},
		{"POST", "/requests/" + req.Id + "/reply", `{"ciphertext":"AAAA"}`},
		{"POST", "/requests/" + req.Id + "/reply/check", `{"token":"` + req.Token + `"}`},
		{"POST", "/requests/" + req.Id + "/reply/open", `{"token":"` + req.Token + `"}`},
	} {
		if res := e.do(tc.method, other+tc.path, tc.body, jsonHeaders); res.Status != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", tc.method, other+tc.path, res.Status)
		}
	}
	if got := e.store.calls.Load(); got != calls {
		t.Errorf("%d calls of the store, want none", got-calls)
	}
	if res := e.do("POST", e.base+"/secrets/"+id+"/open", "{}", jsonHeaders); res.Status != http.StatusOK {
		t.Errorf("open afterwards = %d", res.Status)
	}
	rec := httptest.NewRecorder()
	e.metrics.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/metrics", nil))
	for _, secret := range []string{id, req.Id, req.Token} {
		if strings.Contains(e.log.String(), secret) || strings.Contains(rec.Body.String(), secret) {
			t.Errorf("the log or the metrics hold %q", secret)
		}
	}
}

func TestNoCORSWithoutAllowedOrigins(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	res := e.do("GET", "/api/v1/config", "", map[string]string{"Origin": "http://localhost:3000"})
	if res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS is on by default")
	}
}

func TestAPanicIs500(t *testing.T) {
	t.Parallel()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	m := metrics.New()
	h, err := secrets.New(secrets.Config{
		Vault: panicVault{}, Inbox: store.NewRequests(&countingStore{Store: memstore.New()}, nil), MaxBytes: 10, LifetimeMin: time.Second, LifetimeMax: time.Hour, LifetimeDefault: time.Minute,
		Limiter: ratelimit.New(10, time.Minute, 0, nil), ClientIP: ratelimit.NewResolver(nil), Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := httpserver.New(httpserver.Options{Logger: logger, Metrics: m, Secrets: h})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), "HEAD", "/api/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("status %d, headers %v", rec.Code, rec.Header())
	}
	if strings.Contains(logs.String(), "BBBBBBBBBBBBBBBBBBBBBB") {
		t.Error("the id is in the log")
	}
}

type panicVault struct{}

func (panicVault) Put(context.Context, string, []byte, time.Duration) error { panic("boom") }
func (panicVault) Take(context.Context, string) ([]byte, error)             { panic("boom") }
func (panicVault) Exists(context.Context, string) (bool, error)             { panic("boom") }

func TestTheRoutesOfTheContractAreTheRoutesOfTheRouter(t *testing.T) {
	eachHost(t, testTheRoutesOfTheContractAreTheRoutesOfTheRouter)
}

func testTheRoutesOfTheContractAreTheRoutesOfTheRouter(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	prefix := strings.TrimSuffix(e.base, "/v1")
	// What only the handler of the operation answers.
	want := map[string]struct {
		status int
		body   string
	}{
		"POST /v1/secrets":           {http.StatusCreated, `"expiresAt"`},
		"HEAD /v1/secrets/{id}":      {http.StatusOK, ""},
		"POST /v1/secrets/{id}/open": {http.StatusOK, `"ciphertext"`},
		"GET /v1/config":             {http.StatusOK, `"maxCiphertextBytes"`},
		"GET /v1/version":            {http.StatusOK, `"goVersion"`},
		"POST /v1/requests":          {http.StatusCreated, `"token"`},
		// The id of this test names a secret and no request, so the handlers of a request answer
		// with the refusal. The log of the call names the route.
		"HEAD /v1/requests/{id}":             {http.StatusNotFound, ""},
		"POST /v1/requests/{id}/reply":       {http.StatusNotFound, `"not_found"`},
		"POST /v1/requests/{id}/reply/check": {http.StatusNotFound, `"not_found"`},
		"POST /v1/requests/{id}/reply/open":  {http.StatusNotFound, `"not_found"`},
	}
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for path, item := range spec.Paths.Map() {
		for method := range item.Operations() {
			operation := method + " " + path
			w, ok := want[operation]
			if !ok {
				t.Errorf("%s is in the contract but not in this test", operation)
				continue
			}
			delete(want, operation)
			id := uniqueID(t)
			if err := e.vault.Put(t.Context(), id, []byte{7}, time.Minute); err != nil {
				t.Fatal(err)
			}
			body := ""
			switch {
			case path == "/v1/requests":
				body = `{}`
			case strings.HasSuffix(path, "/reply/check"), strings.HasSuffix(path, "/reply/open"):
				body = `{"token":"BBBBBBBBBBBBBBBBBBBBBB"}`
			case method == http.MethodPost:
				body = `{"ciphertext":"AAAA"}`
			}
			res := e.do(method, prefix+strings.ReplaceAll(path, "{id}", id), body, jsonHeaders)
			if res.Status != w.status || !strings.Contains(res.Body, w.body) {
				t.Errorf("%s = %d %q, want %d with %s", operation, res.Status, res.Body, w.status, w.body)
			}
			if logged := `"route":"` + prefix + path + `"`; !strings.Contains(e.log.String(), logged) {
				t.Errorf("%s: the log lacks %s", operation, logged)
			}
		}
	}
	for operation := range want {
		t.Errorf("%s is not in the contract", operation)
	}
}

func uniqueID(t *testing.T) string {
	t.Helper()
	id, err := secrets.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOperationsServer(t *testing.T) {
	t.Parallel()
	cs := &countingStore{Store: memstore.New()}
	lc := httpserver.NewLifecycle()
	m := metrics.New()
	srv := httpserver.NewOperationsServer(":0", m, cs, lc)

	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", target, nil))
		return rec
	}
	if rec := get("/healthz"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Errorf("healthz = %d %s", rec.Code, rec.Body.String())
	}
	if rec := get("/readyz"); rec.Code != 200 {
		t.Errorf("readyz = %d", rec.Code)
	}
	if rec := get("/metrics"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "burnlink_secrets_created_total") {
		t.Errorf("metrics = %d", rec.Code)
	}
	cs.failing.Store(true)
	if rec := get("/readyz"); rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "down") {
		t.Errorf("readyz with a dead store = %d %s", rec.Code, rec.Body.String())
	}
	if rec := get("/healthz"); rec.Code != 200 {
		t.Errorf("healthz with a dead store = %d: the process lives", rec.Code)
	}
	cs.failing.Store(false)
	lc.Begin()
	if rec := get("/readyz"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz while shutting down = %d", rec.Code)
	}
}

func TestRunStopsCleanlyOnCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	srv := httpserver.NewServer("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	svc, err := httpserver.Listen(ctx, srv)
	if err != nil {
		t.Fatal(err)
	}
	lc := httpserver.NewLifecycle()
	done := make(chan error, 1)
	go func() { done <- httpserver.Run(ctx, slog.New(slog.DiscardHandler), 2*time.Second, lc, svc) }()

	url := "http://" + svc.Listener.Addr().String()
	var resp *http.Response
	for range 50 {
		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		if resp, err = http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("the server does not answer: %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	select {
	case <-lc.Done():
	default:
		t.Error("the shutdown did not begin")
	}
}

func TestHealthcheck(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	if err := httpserver.Healthcheck(t.Context(), addr); err != nil {
		t.Errorf("Healthcheck = %v", err)
	}
	srv.Close()
	if err := httpserver.Healthcheck(t.Context(), addr); err == nil {
		t.Error("Healthcheck of a closed server succeeded")
	}
	if err := httpserver.Healthcheck(t.Context(), "nonsense"); err == nil {
		t.Error("Healthcheck of a bad address succeeded")
	}
	_ = strconv.Itoa
}

func TestAHeadAnswerOfARealServerHasNoBody(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	srv := httptest.NewServer(e.handler)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+"/v1/secrets/BBBBBBBBBBBBBBBBBBBBBB", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusNotFound || len(body) != 0 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("HEAD = %d, %d body bytes, Cache-Control %q", resp.StatusCode, len(body), resp.Header.Get("Cache-Control"))
	}
}
