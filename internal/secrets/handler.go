// SPDX-License-Identifier: Apache-2.0

// Package secrets serves the endpoints of a one-time secret link: store a ciphertext, ask whether
// it is still there, open and delete it in one step, report the limits the page has to enforce
// and report the running build. It also serves the request links: a request takes one reply,
// which its owner opens once.
//
// The server handles opaque bytes. It never sees a key and never looks inside a ciphertext.
// Every link it will not serve, whether unknown, expired, already opened or malformed, gets one
// answer, see refuse.
package secrets

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
	"github.com/ostendorf-cloud/burnlink/internal/problem"
	"github.com/ostendorf-cloud/burnlink/internal/store"
)

// The routes of the contract. Config.OwnHost decides whether sharedPrefix stands before them.
const (
	pathSecrets  = "/v1/secrets" //nolint:gosec // A URL path, not a credential.
	pathRequests = "/v1/requests"
	pathConfig   = "/v1/config"
	pathVersion  = "/v1/version"
)

// sharedPrefix is where the API answers on the host of the page: the proxy in front forwards /api
// to it with the path unchanged.
const sharedPrefix = "/api"

// jsonOverhead is the room the JSON envelope around the base64 ciphertext needs on top of the
// base64 text itself. It is sized for compact JSON as JSON.stringify writes it, with the largest
// notify next to the ciphertext: a URL of 2048 bytes, doubled when every byte is escaped, a label
// of 64 characters and a signing secret.
const jsonOverhead = 8 << 10

// bodyTimeout is how long a request has to send its body.
const bodyTimeout = 30 * time.Second

// Vault is what the handlers need from the secret store. *store.Secrets is the production
// implementation.
type Vault interface {
	Put(ctx context.Context, id string, ciphertext []byte, ttl time.Duration) error
	Take(ctx context.Context, id string) ([]byte, error)
	Exists(ctx context.Context, id string) (bool, error)
}

var _ Vault = (*store.Secrets)(nil)

// Limiter is the per client address budget shared by the secret and the request endpoints.
type Limiter interface {
	Allow(key string) bool
}

// ClientIP names the address a request counts for.
type ClientIP interface {
	ClientIP(r *http.Request) string
}

// Notifier tells a sender that a secret was opened. *notify.Notifier is the production
// implementation.
type Notifier interface {
	Channels() (webhook, mail bool)
	Validate(t notify.Target) error
	Keep(ctx context.Context, id string, t notify.Target, ttl time.Duration) error
	Forget(ctx context.Context, id string)
	Opened(id string)
}

var _ Notifier = (*notify.Notifier)(nil)

// Recorder counts the stored and the opened secrets.
type Recorder interface {
	SecretCreated()
	SecretOpened(result string)
}

var _ Recorder = (*metrics.Metrics)(nil)

// Config is everything New needs. Every field except Now, Build, Logger, Metrics and Notifier is
// required.
type Config struct {
	Vault Vault
	Inbox Inbox
	// MaxBytes is the largest ciphertext accepted, decoded.
	MaxBytes int
	// LifetimeMin, LifetimeMax and LifetimeDefault bound the lifetime a sender may ask for and
	// name the one used when none is asked for.
	LifetimeMin     time.Duration
	LifetimeMax     time.Duration
	LifetimeDefault time.Duration
	// Limiter and ClientIP count the requests per client address.
	Limiter  Limiter
	ClientIP ClientIP
	// RetryAfter is the number of seconds a refused client is told to wait.
	RetryAfter time.Duration
	// OwnHost is set when the API has a host of its own. It then serves /v1, else /api/v1. Never both.
	OwnHost bool
	// AllowedOrigins are the origins of a web app on another host that may call the API.
	AllowedOrigins []string
	// Now returns the current time. Defaults to time.Now.
	Now func() time.Time
	// Build is the running build.
	Build gen.Version
	// Logger logs what went wrong inside. Defaults to slog.Default.
	Logger *slog.Logger
	// Metrics counts the stored and the opened secrets. Optional.
	Metrics Recorder
	// Notifier sends the notifications. Nil means both channels are off.
	Notifier Notifier
}

// Handler answers the secret and the request endpoints. Build it with New.
type Handler struct {
	cfg     Config
	allowed map[string]bool
	// prefix stands before every route: sharedPrefix, or nothing on a host of its own.
	prefix string
}

// New validates cfg and returns a Handler.
func New(cfg Config) (*Handler, error) {
	switch {
	case cfg.Vault == nil || cfg.Inbox == nil:
		return nil, errors.New("secrets: vault and inbox are required")
	case cfg.Limiter == nil || cfg.ClientIP == nil:
		return nil, errors.New("secrets: limiter and client address resolver are required")
	case cfg.MaxBytes < 1:
		return nil, errors.New("secrets: max bytes must be positive")
	case cfg.LifetimeMin < time.Second || cfg.LifetimeMin > cfg.LifetimeMax ||
		cfg.LifetimeDefault < cfg.LifetimeMin || cfg.LifetimeDefault > cfg.LifetimeMax:
		return nil, errors.New("secrets: lifetimes must satisfy 1s <= min <= default <= max")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.RetryAfter < time.Second {
		cfg.RetryAfter = time.Second
	}
	allowed := make(map[string]bool, len(cfg.AllowedOrigins))
	for _, o := range cfg.AllowedOrigins {
		allowed[o] = true
	}
	prefix := sharedPrefix
	if cfg.OwnHost {
		prefix = ""
	}
	return &Handler{cfg: cfg, allowed: allowed, prefix: prefix}, nil
}

// Register wires every endpoint onto mux, each below the prefix of the server:
//
//	POST /v1/secrets               store a ciphertext, answers 201 with the id
//	HEAD /v1/secrets/{id}          is it still there, 200 or the refusal, never consumes
//	POST /v1/secrets/{id}/open     read and delete in one step
//	GET  /v1/config                the limits the page enforces
//	GET  /v1/version               the running build
//
//	POST /v1/requests                        open a request, answers 201 with id and token
//	HEAD /v1/requests/{id}                   is a reply accepted, 200 or the refusal
//	POST /v1/requests/{id}/reply             store the one reply
//	POST /v1/requests/{id}/reply/check       is the reply there, never consumes
//	POST /v1/requests/{id}/reply/open        read and delete the reply in one step
//
// Every other request below the secrets and the requests gets the refusal, whatever the method and
// the path, so a malformed id has no route of its own to give it away. Anything else below the
// prefix gets a 404 problem. On a host of its own that is every other path.
func (h *Handler) Register(mux *http.ServeMux) {
	secrets := h.prefix + pathSecrets
	mux.Handle("POST "+secrets, h.limited(h.unsafe(http.HandlerFunc(h.create))))
	mux.Handle("POST "+secrets+"/{id}/open", h.limited(h.unsafe(http.HandlerFunc(h.open))))
	mux.Handle("HEAD "+secrets+"/{id}", h.limited(http.HandlerFunc(h.check)))
	h.registerRequests(mux)
	// Without its own pattern the bare collection path would be redirected by the mux to the
	// subtree below.
	for _, collection := range h.collections() {
		mux.Handle(collection, h.Refusal())
		mux.Handle(collection+"/", h.Refusal())
	}
	mux.Handle("GET "+h.prefix+pathConfig, http.HandlerFunc(h.config))
	mux.Handle("GET "+h.prefix+pathVersion, http.HandlerFunc(h.version))
	mux.Handle(h.prefix+"/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.ErrNotFound)
	}))
}

// collections are the routes that answer everything they do not serve with the refusal.
func (h *Handler) collections() []string {
	return []string{h.prefix + pathSecrets, h.prefix + pathRequests}
}

// limited counts the request for the client address and refuses it with 429 when the budget is
// spent.
func (h *Handler) limited(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.cfg.Limiter.Allow(h.cfg.ClientIP.ClientIP(r)) {
			e := *problem.ErrRateLimited
			e.Header = http.Header{"Retry-After": {strconv.Itoa(int(h.cfg.RetryAfter / time.Second))}}
			problem.Write(w, &e)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// unsafe guards a request that changes state: it must not come from another site and must say it
// is JSON. A request a browser can send without a preflight, such as a form post, carries none of
// the JSON types.
func (h *Handler) unsafe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.sameSite(r) {
			problem.Write(w, problem.ErrCrossSite)
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			problem.Write(w, problem.ErrUnsupportedMedia)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameSite reports whether the request may change state. The browser marks a request from another
// site itself: Sec-Fetch-Site says cross-site, or Origin names a host that is neither this one
// nor an allowed origin. A request without either header comes from a client that is not a
// browser and passes.
func (h *Handler) sameSite(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if h.allowed[strings.ToLower(origin)] {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// refuse is the one answer for every link the service will not serve.
//
// It is a fixed status and a fixed body. The body carries no request id: that id differs per
// request, so it would make every refusal unique. Nothing about the id, the cause or the store
// reaches the body, a header or the log.
func (h *Handler) refuse(w http.ResponseWriter, _ *http.Request) {
	problem.Write(w, problem.ErrNotAvailable)
}

// Refusal is the refusal behind the rate limit, for a request the router stops before the mux.
func (h *Handler) Refusal() http.Handler { return h.limited(http.HandlerFunc(h.refuse)) }

// UncleanPath reports whether the mux would redirect the request to a cleaned path, and the path
// is one of the secrets or the requests, as it was sent or as it would be cleaned. It returns the
// route of the refusal such a request gets. The mux cleans the escaped path, so an encoded dot or
// slash is not unclean.
func (h *Handler) UncleanPath(r *http.Request) (route string, unclean bool) {
	sent := r.URL.EscapedPath()
	if cleanPath(sent) == sent {
		return "", false
	}
	for _, collection := range h.collections() {
		if below(r.URL.Path, collection) || below(cleanPath(r.URL.Path), collection) {
			return collection + "/", true
		}
	}
	return "", false
}

func below(p, collection string) bool { return p == collection || strings.HasPrefix(p, collection+"/") }

// cleanPath cleans a path as http.ServeMux does: a trailing slash stays.
func cleanPath(p string) string {
	c := path.Clean("/" + p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c
}

// fail logs a failure inside and answers with the internal error. The log line holds the
// operation and the error of the store, never an id.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, operation string, err error) {
	h.cfg.Logger.ErrorContext(r.Context(), "secret endpoint failed", "operation", operation, "error", err.Error())
	problem.Write(w, problem.ErrInternal)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		problem.Write(w, problem.ErrInternal)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// create keeps a ciphertext for the lifetime asked for, within the limits.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req gen.CreateSecretRequest
	var wanted notifyField
	if e := h.decodeBody(w, r, h.ciphertextEnvelope(), map[string]any{
		"ciphertext": &req.Ciphertext, "lifetimeSeconds": &req.LifetimeSeconds, "notify": &wanted,
	}); e != nil {
		problem.Write(w, e)
		return
	}
	ciphertext, e := h.decodeCiphertext(req.Ciphertext)
	if e != nil {
		problem.Write(w, e)
		return
	}
	lifetime, e := h.lifetime(req.LifetimeSeconds)
	if e != nil {
		problem.Write(w, e)
		return
	}

	target, e := h.target(wanted)
	if e != nil {
		problem.Write(w, e)
		return
	}

	id, err := NewID()
	if err != nil {
		h.fail(w, r, "create", err)
		return
	}
	// The target first: a secret that can be opened already has it.
	if target != nil {
		if err := h.cfg.Notifier.Keep(r.Context(), id, *target, lifetime); err != nil {
			h.fail(w, r, "create", err)
			return
		}
	}
	if err := h.cfg.Vault.Put(r.Context(), id, ciphertext, lifetime); err != nil {
		if target != nil {
			h.cfg.Notifier.Forget(r.Context(), id)
		}
		// ErrExists included: a collision of 128 random bits is a bug, not a condition to paper
		// over with a retry.
		h.fail(w, r, "create", err)
		return
	}
	if h.cfg.Metrics != nil {
		h.cfg.Metrics.SecretCreated()
	}
	writeJSON(w, http.StatusCreated, gen.CreateSecretResponse{Id: id, ExpiresAt: h.cfg.Now().Add(lifetime).UTC()})
}

// notifyField reads the field notify of a create request, as strictly as the body around it.
type notifyField struct {
	given   bool
	webhook *webhookField
	mail    *mailField
}

// UnmarshalJSON implements json.Unmarshaler.
func (f *notifyField) UnmarshalJSON(raw []byte) error {
	f.given = true
	return unmarshalStrict(raw, map[string]any{"webhook": &f.webhook, "mail": &f.mail})
}

type webhookField notify.Webhook

// UnmarshalJSON implements json.Unmarshaler.
func (f *webhookField) UnmarshalJSON(raw []byte) error {
	return unmarshalStrict(raw, map[string]any{"url": &f.URL, "secret": &f.Secret, "label": &f.Label})
}

type mailField notify.Mail

// UnmarshalJSON implements json.Unmarshaler.
func (f *mailField) UnmarshalJSON(raw []byte) error {
	return unmarshalStrict(raw, map[string]any{"address": &f.Address})
}

// target is the notification asked for, or nil. It answers for a channel that is off before
// anything is stored.
func (h *Handler) target(f notifyField) (*notify.Target, *problem.Error) {
	if !f.given {
		return nil, nil
	}
	t := notify.Target{Webhook: (*notify.Webhook)(f.webhook), Mail: (*notify.Mail)(f.mail)}
	// Without a notifier the rules refuse every target.
	validate := notify.Rules{}.Validate
	if h.cfg.Notifier != nil {
		validate = h.cfg.Notifier.Validate
	}
	if err := validate(t); err != nil {
		return nil, problem.ErrValidation.With(err.Error())
	}
	return &t, nil
}

// ciphertextEnvelope is the largest body with a ciphertext: the base64 expansion of exactly
// MaxBytes plus the JSON around it. The decoded length is checked exactly by decodeCiphertext.
func (h *Handler) ciphertextEnvelope() int64 { return int64((h.cfg.MaxBytes+2)/3)*4 + jsonOverhead }

// decodeCiphertext decodes the ciphertext of a body and checks its size.
func (h *Handler) decodeCiphertext(s string) ([]byte, *problem.Error) {
	ciphertext, err := payload.DecodeBase64(s)
	if err != nil || len(ciphertext) == 0 {
		return nil, problem.ErrValidation.With("ciphertext must be non empty standard base64")
	}
	if len(ciphertext) > h.cfg.MaxBytes {
		return nil, problem.ErrTooLarge.With(fmt.Sprintf("ciphertext must be at most %d bytes", h.cfg.MaxBytes))
	}
	return ciphertext, nil
}

// lifetime is the lifetime asked for, or the default.
func (h *Handler) lifetime(seconds *int64) (time.Duration, *problem.Error) {
	if seconds == nil {
		return h.cfg.LifetimeDefault, nil
	}
	// Compared as seconds first, so a huge value cannot overflow the duration.
	low, high := int64(h.cfg.LifetimeMin/time.Second), int64(h.cfg.LifetimeMax/time.Second)
	if *seconds < low || *seconds > high {
		return 0, problem.ErrValidation.With(fmt.Sprintf("lifetimeSeconds must be between %d and %d", low, high))
	}
	return time.Duration(*seconds) * time.Second, nil
}

// decodeBody reads the body of a request. The size limit applies while the body is read, so an
// oversized request is never held in memory, and the body has its own deadline.
func (h *Handler) decodeBody(w http.ResponseWriter, r *http.Request, limit int64, fields map[string]any) *problem.Error {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(h.cfg.Now().Add(bodyTimeout)) // Not every writer supports it.
	return decodeObject(w, r, limit, fields)
}

// decodeObject reads one JSON object of at most limit bytes into the targets of fields. It refuses
// a field the contract does not name, null as a value and anything after the object. The fields
// are read one by one because encoding/json ignores the case of a name and reads null as an absent
// field. The first refused field ends the reading: the limit counts bytes, and a map of many small
// fields would take many times that in memory.
func decodeObject(w http.ResponseWriter, r *http.Request, limit int64, fields map[string]any) *problem.Error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := readFields(dec, fields); err != nil {
		return decodeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return decodeError(err)
		}
		return problem.ErrValidation.With("the body must hold one JSON object")
	}
	return nil
}

// errShape is a value that is not the object the contract describes.
var errShape = errors.New("secrets: not the object of the contract")

// readFields reads the next value of dec, an object, by the rules of decodeObject. An object inside
// it reads itself with unmarshalStrict, so the rules hold on every level.
func readFields(dec *json.Decoder, fields map[string]any) error {
	start, err := dec.Token()
	if err != nil {
		return fmt.Errorf("read the object: %w", err)
	}
	if start != json.Delim('{') {
		return errShape
	}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return fmt.Errorf("read a name: %w", err)
		}
		name, _ := token.(string)
		target, ok := fields[name]
		if !ok {
			return errShape
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return fmt.Errorf("read a value: %w", err)
		}
		if string(raw) == "null" {
			return errShape
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return errShape
		}
	}
	// The closing brace of the object.
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("read the end of the object: %w", err)
	}
	return nil
}

// unmarshalStrict is readFields for a value that was already read.
func unmarshalStrict(raw []byte, fields map[string]any) error {
	return readFields(json.NewDecoder(bytes.NewReader(raw)), fields)
}

// errBody is the answer for a body that is not the object of the contract.
var errBody = problem.ErrValidation.With("the body must be a JSON object the contract describes")

func decodeError(err error) *problem.Error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return problem.ErrTooLarge.With("the request body is too large")
	}
	return errBody
}

// check answers whether the secret is still there. It never takes it, and every refusal is the
// one refusal.
func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	found, err := h.cfg.Vault.Exists(r.Context(), lookupID(id))
	if err != nil {
		h.fail(w, r, "check", err)
		return
	}
	if !found || !ValidID(id) {
		h.refuse(w, r)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// open hands the ciphertext out and deletes it in one store operation, so of any number of
// concurrent readers at most one is served.
func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ciphertext, err := h.cfg.Vault.Take(r.Context(), lookupID(id))
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.opened(metrics.OpenUnavailable)
		h.refuse(w, r)
		return
	case err != nil:
		h.fail(w, r, "open", err)
		return
	case !ValidID(id):
		// Unreachable unless dummyID was ever stored. Still the refusal.
		h.opened(metrics.OpenUnavailable)
		h.refuse(w, r)
		return
	}
	h.opened(metrics.OpenServed)
	writeJSON(w, http.StatusOK, gen.OpenSecretResponse{Ciphertext: base64.StdEncoding.EncodeToString(ciphertext)})
	// After the answer, and in the background: it never delays, changes or fails it.
	if h.cfg.Notifier != nil {
		h.cfg.Notifier.Opened(id)
	}
}

func (h *Handler) opened(result string) {
	if h.cfg.Metrics != nil {
		h.cfg.Metrics.SecretOpened(result)
	}
}

// config reports what the page has to enforce before it sends anything.
func (h *Handler) config(w http.ResponseWriter, _ *http.Request) {
	var channels gen.NotifyChannels
	if h.cfg.Notifier != nil {
		channels.Webhook, channels.Mail = h.cfg.Notifier.Channels()
	}
	writeJSON(w, http.StatusOK, gen.Config{
		MaxCiphertextBytes: h.cfg.MaxBytes,
		Lifetime: gen.Lifetime{
			MinSeconds:     int64(h.cfg.LifetimeMin / time.Second),
			MaxSeconds:     int64(h.cfg.LifetimeMax / time.Second),
			DefaultSeconds: int64(h.cfg.LifetimeDefault / time.Second),
		},
		Notify: &channels,
	})
}

// version reports the running build.
func (h *Handler) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.cfg.Build)
}
