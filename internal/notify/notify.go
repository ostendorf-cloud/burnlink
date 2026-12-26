// SPDX-License-Identifier: Apache-2.0

// Package notify tells the sender of a secret, once, that it was opened: by a webhook or by a
// mail. Delivery is best effort and runs in the background.
//
// A target is a URL or a mail address, and it is as private as a secret: no error and no log line
// holds it, its signing secret or its label.
package notify

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ostendorf-cloud/burnlink/internal/notify/mail"
	"github.com/ostendorf-cloud/burnlink/internal/notify/webhook"
)

// The channels, as the metrics name them.
const (
	ChannelWebhook = "webhook"
	ChannelMail    = "mail"
)

const (
	maxURLBytes = 2048
	maxLabel    = 64
)

// Target is where the notification of one secret goes. Exactly one field is set. The server stores
// it as JSON until the secret is opened or expires.
type Target struct {
	Webhook *Webhook `json:"webhook,omitempty"`
	Mail    *Mail    `json:"mail,omitempty"`
}

// Webhook is the target of a webhook. Secret and Label are nil when the sender gave none.
type Webhook struct {
	URL    string  `json:"url"`
	Secret *string `json:"secret,omitempty"`
	Label  *string `json:"label,omitempty"`
}

// Mail is the target of a mail.
type Mail struct {
	Address string `json:"address"`
}

// Rules are what a target has to satisfy on this installation.
type Rules struct {
	// Webhook and Mail are the channels the operator switched on.
	Webhook bool
	Mail    bool
	// AllowPrivate lets a webhook go to the private networks.
	AllowPrivate bool
}

// Validate checks a target a sender asked for. The text of the error names the field and the rule
// and never the value, so it can go into an answer. No name is resolved here.
func (r Rules) Validate(t Target) error {
	switch {
	case (t.Webhook == nil) == (t.Mail == nil):
		return errors.New("notify must name exactly one of webhook and mail")
	case t.Webhook != nil:
		if !r.Webhook {
			return errors.New("notify.webhook is not switched on")
		}
		return r.validateWebhook(t.Webhook)
	case !r.Mail:
		return errors.New("notify.mail is not switched on")
	case !mail.ValidAddress(t.Mail.Address):
		return errors.New("notify.mail.address must be one bare ASCII address of at most 254 bytes")
	}
	return nil
}

func (r Rules) validateWebhook(w *Webhook) error {
	if err := r.validateURL(w.URL); err != nil {
		return err
	}
	if w.Secret != nil {
		if _, err := webhook.Key(*w.Secret); err != nil {
			return errors.New("notify.webhook.secret must be standard base64 of 24 to 64 bytes, with an optional whsec_ prefix")
		}
	}
	if w.Label != nil {
		n := utf8.RuneCountInString(*w.Label)
		if n < 1 || n > maxLabel || !utf8.ValidString(*w.Label) || strings.ContainsFunc(*w.Label, unicode.IsControl) {
			return errors.New("notify.webhook.label must be 1 to 64 characters without control characters")
		}
	}
	return nil
}

func (r Rules) validateURL(raw string) error {
	invalid := func(rule string) error { return errors.New("notify.webhook.url " + rule) }
	if len(raw) > maxURLBytes {
		return invalid("must be at most 2048 bytes")
	}
	if strings.ContainsFunc(raw, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return invalid("must be printable ASCII without spaces")
	}
	// Looked for in the raw text: an empty fragment leaves no trace in the parsed URL.
	if strings.Contains(raw, "#") {
		return invalid("must have no fragment")
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return invalid("must be a URL")
	case u.Scheme != "https":
		return invalid("must use https")
	case u.Hostname() == "":
		return invalid("must name a host")
	case u.User != nil:
		return invalid("must have no user info")
	case u.Port() != "" && u.Port() != "443":
		return invalid("must use port 443")
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil && !webhook.Allowed(addr, r.AllowPrivate) {
		return invalid("names an address the server does not call")
	}
	return nil
}
