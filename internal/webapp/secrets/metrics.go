// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package secrets

// The values of the label of burnlink_secrets_created_total, by the kind of
// pickup notification a stored secret asked for. They are the closed set the
// metric declares, see internal/appmetrics.
const (
	CreatedNoNotify = "none"
	CreatedWebhook  = "webhook"
	CreatedMail     = "mail"
)

// The values of the label of burnlink_secrets_opened_total.
const (
	// OpenServed is a secret handed out.
	OpenServed = "served"
	// OpenUnavailable is every refusal. The service gives one answer for an
	// unknown, expired, opened or malformed link, so the metric does too.
	OpenUnavailable = "unavailable"
	// OpenFailed is a store failure. The metric does not declare it, so it is
	// counted as "other" and stays apart from the refusals.
	OpenFailed = "error"
)

// Recorder counts the business events of the endpoints. It is the whole
// surface the package needs for metrics, so it imports no metrics library.
type Recorder interface {
	// SecretCreated counts a stored secret. kind is one of the Created values.
	SecretCreated(kind string)
	// SecretOpened counts an open request. result is one of the Open values.
	SecretOpened(result string)
}

func (h *Handler) created(kind string) {
	if h.cfg.Metrics != nil {
		h.cfg.Metrics.SecretCreated(kind)
	}
}

func (h *Handler) opened(result string) {
	if h.cfg.Metrics != nil {
		h.cfg.Metrics.SecretOpened(result)
	}
}

// createdKind names the notification a store request asked for. The request
// passed target already, so at most one of the two fields is set.
func createdKind(req storeRequest) string {
	switch {
	case req.NotifyMail != "":
		return CreatedMail
	case req.NotifyURL != "":
		return CreatedWebhook
	}
	return CreatedNoNotify
}
