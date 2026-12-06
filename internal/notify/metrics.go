// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"errors"
	"strings"
)

// The values of the two labels of burnlink_notifications_sent_total. They are
// the closed set the metric declares, see internal/appmetrics.
const (
	ChannelWebhook = "webhook"
	ChannelMail    = "mail"

	ResultOK = "ok"
	// ResultError is every delivery that did not succeed and was not refused
	// by the mail budget, including a notification dropped before it started.
	ResultError = "error"
	// ResultRefused is the mail budget refusal.
	ResultRefused = "refused"
)

// Recorder counts the outcome of a pickup notification. It is the whole
// surface the package needs for metrics, so it imports no metrics library.
type Recorder interface {
	NotificationSent(channel, result string)
}

// record reports one notification to the recorder, if there is one.
func (n *Notifier) record(target, result string) {
	if n.metrics == nil {
		return
	}
	n.metrics.NotificationSent(channelOf(target), result)
}

// channelOf names the channel a stored target belongs to.
func channelOf(target string) string {
	if strings.HasPrefix(target, mailPrefix) {
		return ChannelMail
	}
	return ChannelWebhook
}

// resultOf maps the outcome of a delivery to the label value.
func resultOf(err error) string {
	switch {
	case err == nil:
		return ResultOK
	case errors.Is(err, errMailBudget):
		return ResultRefused
	default:
		return ResultError
	}
}
