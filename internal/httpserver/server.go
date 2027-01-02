// SPDX-License-Identifier: Apache-2.0

// Package httpserver builds the HTTP side of the server: the router and its middleware, the
// listener of the health endpoints and the metrics, and the life cycle.
package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/problem"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	readyTimeout      = 2 * time.Second
)

// Pinger checks that a backing service answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options are the inputs of the router.
type Options struct {
	Logger  *slog.Logger
	Metrics *metrics.Metrics
	// Secrets answers the endpoints of the API.
	Secrets *secrets.Handler
	// AllowedOrigins are the origins of a web app on another host. Empty means no CORS.
	AllowedOrigins []string
	// NewID makes a request ID. The default is 16 random bytes in hex.
	NewID func() string
}

// New builds the handler of the API with its middleware.
func New(opts Options) (http.Handler, error) {
	if opts.Secrets == nil || opts.Metrics == nil {
		return nil, errors.New("httpserver: Secrets and Metrics are required")
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.NewID == nil {
		opts.NewID = NewRequestID
	}

	mux := http.NewServeMux()
	opts.Secrets.Register(mux)

	// The route of a request is the pattern of the mux, never its path: a path can hold an id.
	route := func(r *http.Request) string {
		if refused, unclean := opts.Secrets.UncleanPath(r); unclean {
			return refused
		}
		if _, pattern := mux.Handler(r); pattern != "" {
			if _, rest, ok := strings.Cut(pattern, " "); ok {
				return rest
			}
			return pattern
		}
		return metrics.Unmatched
	}

	// The mux answers an unclean path with a redirect. Below the secrets and the requests it is the
	// refusal.
	refusal := opts.Secrets.Refusal()
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, unclean := opts.Secrets.UncleanPath(r); unclean {
			refusal.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})

	// From the outside in. The headers come first, so the answers the mux writes itself, such as
	// the redirect for an unclean path, carry them as well.
	return chain(root,
		requestIDMiddleware(opts.NewID),
		securityHeadersMiddleware(),
		observeMiddleware(opts.Logger, opts.Metrics, route),
		recoverMiddleware(opts.Logger),
		corsMiddleware(opts.AllowedOrigins),
	), nil
}

// NewRequestID returns a random request ID.
func NewRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}

// NewServer wraps a handler in an http.Server with the timeouts every server of the process uses.
// The body of a request gets its own deadline in the handler.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		WriteTimeout:      60 * time.Second,
	}
}

// NewOperationsServer builds the server of the port the cluster reaches: /healthz, /readyz and
// /metrics.
func NewOperationsServer(addr string, m *metrics.Metrics, store Pinger, lc *Lifecycle) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(store, lc))
	mux.Handle("GET /metrics", m.Handler())
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       idleTimeout,
	}
}

type middleware func(http.Handler) http.Handler

func chain(h http.Handler, ms ...middleware) http.Handler {
	for _, m := range slices.Backward(ms) {
		h = m(h)
	}
	return h
}

// statusWriter records the status and the size of an answer.
type statusWriter struct {
	http.ResponseWriter
	status int
	size   int64
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.size += int64(n)
	return n, err //nolint:wrapcheck // The error is the one of the connection.
}

// Unwrap lets http.ResponseController reach the connection.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func requestIDMiddleware(newID func() string) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Always a fresh ID: one from the client could carry anything into the log.
			id := newID()
			w.Header().Set("X-Request-ID", id)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
		})
	}
}

type requestIDKey struct{}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// securityHeadersMiddleware sets the headers of every answer of the API, errors and redirects
// included. Nothing is cached, no other site receives a path as a referrer, and an answer is
// never read as anything but what it says it is.
func securityHeadersMiddleware() middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Cache-Control", "no-store")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			next.ServeHTTP(w, r)
		})
	}
}

// observeMiddleware logs and counts every request. The log line names the route pattern, never
// the path, so it holds no id. It holds no client address either.
func observeMiddleware(logger *slog.Logger, m *metrics.Metrics, route func(*http.Request) string) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			if sw.status == 0 {
				sw.status = http.StatusOK
			}
			pattern := route(r)
			elapsed := time.Since(start)
			m.Observe(r.Method, pattern, sw.status, elapsed)
			logger.LogAttrs(r.Context(), slog.LevelInfo, "request",
				slog.String("request_id", requestID(r.Context())),
				slog.String("method", knownMethod(r.Method)),
				slog.String("route", pattern),
				slog.Int("status", sw.status),
				slog.Int64("bytes", sw.size),
				slog.Duration("duration", elapsed),
			)
		})
	}
}

func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions:
		return method
	}
	return "other"
}

// recoverMiddleware answers a panic of a handler with the internal error. The log line holds the
// panic value and no path.
func recoverMiddleware(logger *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler { //nolint:errorlint // The sentinel is compared by identity, as net/http does.
						panic(v)
					}
					logger.ErrorContext(ctx, "handler panicked", "request_id", requestID(ctx), "panic", fmt.Sprint(v))
					problem.Write(w, problem.ErrInternal)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// corsMiddleware lets the web app of an allowed origin call the API from another host. Without
// allowed origins it does nothing. The API has no cookie and no credential, so no answer allows
// them.
func corsMiddleware(origins []string) middleware {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[o] = true
	}
	return func(next http.Handler) http.Handler {
		if len(allowed) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.ToLower(r.Header.Get("Origin"))
			if origin == "" || !allowed[origin] {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			h.Set("Access-Control-Expose-Headers", "X-Request-ID")
			next.ServeHTTP(w, r)
		})
	}
}
