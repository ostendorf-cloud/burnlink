// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

// Package appmetrics holds burnlink's business metrics, built on govue's
// labelled counters. The domain packages see only the small Recorder
// interfaces they declare themselves, so they never import a metrics library.
//
// The names follow `<app>_<noun>_<verb>_total`. A label is a fixed enum: a
// value outside it is counted as "other", and no label ever holds an id, a
// target, an address, a path or an error text.
//
//	burnlink_secrets_created_total{notify}       none, webhook, mail
//	burnlink_secrets_opened_total{result}        served, unavailable
//	burnlink_notifications_sent_total{channel,result}
//	                                             channel: webhook, mail
//	                                             result: ok, error, refused
//
// docs/concepts/burnlink.md lists them with their meaning.
package appmetrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ostendorf-cloud/govue/metrics"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/webapp/secrets"
)

// Metrics counts the business events of burnlink. It implements
// secrets.Recorder and notify.Recorder.
type Metrics struct {
	created       *metrics.CounterVec
	opened        *metrics.CounterVec
	notifications *metrics.CounterVec
}

var (
	_ secrets.Recorder = (*Metrics)(nil)
	_ notify.Recorder  = (*Metrics)(nil)
)

// New registers the business metrics into registry, the one main hands to
// metrics.Handler. A second call on one registry panics, like govue's helpers.
func New(registry prometheus.Registerer) *Metrics {
	return &Metrics{
		created: metrics.NewCounterVec(registry,
			"burnlink_secrets_created_total",
			"Secrets stored, by the kind of pickup notification they asked for.",
			metrics.Label{Name: "notify", Values: []string{
				secrets.CreatedNoNotify, secrets.CreatedWebhook, secrets.CreatedMail,
			}}),
		opened: metrics.NewCounterVec(registry,
			"burnlink_secrets_opened_total",
			"Open requests, by result. Unavailable covers every refusal.",
			metrics.Label{Name: "result", Values: []string{
				secrets.OpenServed, secrets.OpenUnavailable,
			}}),
		notifications: metrics.NewCounterVec(registry,
			"burnlink_notifications_sent_total",
			"Pickup notifications, by channel and result. Refused is the mail budget.",
			metrics.Label{Name: "channel", Values: []string{
				notify.ChannelWebhook, notify.ChannelMail,
			}},
			metrics.Label{Name: "result", Values: []string{
				notify.ResultOK, notify.ResultError, notify.ResultRefused,
			}}),
	}
}

// SecretCreated counts a stored secret by the kind of notification it asked for.
func (m *Metrics) SecretCreated(kind string) { m.created.Inc(kind) }

// SecretOpened counts an open request by its result.
func (m *Metrics) SecretOpened(result string) { m.opened.Inc(result) }

// NotificationSent counts a pickup notification by channel and result.
func (m *Metrics) NotificationSent(channel, result string) {
	m.notifications.Inc(channel, result)
}
