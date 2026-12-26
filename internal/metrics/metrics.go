// SPDX-License-Identifier: Apache-2.0

// Package metrics holds the Prometheus metrics of the server: the HTTP metrics by route pattern
// and the counters of the secrets and the notifications. No label ever holds an id, a path or an address.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// The values of the label result of burnlink_secrets_opened_total.
const (
	// OpenServed is a secret that was handed out.
	OpenServed = "served"
	// OpenUnavailable is every refusal: the answer for an unknown, expired, opened or malformed
	// link is one, so the metric is too.
	OpenUnavailable = "unavailable"
)

// The values of the label result of burnlink_notifications_total.
const (
	// NotificationSent is a notification the receiver or the mail server took.
	NotificationSent = "sent"
	// NotificationFailed is one given up after its attempts.
	NotificationFailed = "failed"
	// NotificationDropped is one never tried: over a limit, or its channel is off.
	NotificationDropped = "dropped"
)

// Unmatched is the route label of a request no route matched.
const Unmatched = "unmatched"

// Metrics holds the metrics and their registry.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	created  prometheus.Counter
	opened   *prometheus.CounterVec
	notified *prometheus.CounterVec
}

// New creates the registry with the metrics and the Go and process collectors.
func New() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "burnlink_http_requests_total",
			Help: "HTTP requests by method, route pattern and status.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "burnlink_http_request_duration_seconds",
			Help:    "Duration of HTTP requests by method and route pattern.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route"}),
		created: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "burnlink_secrets_created_total",
			Help: "Secrets stored.",
		}),
		opened: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "burnlink_secrets_opened_total",
			Help: "Open requests by result: served or unavailable.",
		}, []string{"result"}),
		notified: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "burnlink_notifications_total",
			Help: "Notifications of opened secrets by channel and result: sent, failed or dropped.",
		}, []string{"channel", "result"}),
	}
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.requests, m.duration, m.created, m.opened, m.notified,
	)
	// Both results exist from the start, so a rate has a series to start from.
	m.opened.WithLabelValues(OpenServed)
	m.opened.WithLabelValues(OpenUnavailable)
	for _, channel := range []string{"webhook", "mail"} {
		for _, result := range []string{NotificationSent, NotificationFailed, NotificationDropped} {
			m.notified.WithLabelValues(channel, result)
		}
	}
	return m
}

// Registry returns the registry.
func (m *Metrics) Registry() *prometheus.Registry { return m.registry }

// Handler serves the metrics in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// SecretCreated counts a stored secret.
func (m *Metrics) SecretCreated() { m.created.Inc() }

// SecretOpened counts an open request. result is OpenServed or OpenUnavailable.
func (m *Metrics) SecretOpened(result string) {
	if result != OpenServed {
		result = OpenUnavailable
	}
	m.opened.WithLabelValues(result).Inc()
}

// Notification counts a notification. channel is webhook or mail, result one of the values above.
func (m *Metrics) Notification(channel, result string) {
	m.notified.WithLabelValues(channel, result).Inc()
}

// knownMethods keep the label bounded: a client can send any word as a method.
var knownMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true,
}

// Observe records one request. The route is a pattern, never a raw path.
func (m *Metrics) Observe(method, route string, status int, d time.Duration) {
	if !knownMethods[method] {
		method = "other"
	}
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.duration.WithLabelValues(method, route).Observe(d.Seconds())
}
