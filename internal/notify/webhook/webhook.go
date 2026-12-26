// SPDX-License-Identifier: Apache-2.0

// Package webhook posts the notification of an opened secret to a URL a sender named, signed
// after Standard Webhooks when the sender supplied a signing secret.
//
// The URL comes from a stranger, so the client judges the address of every connection after the
// name was resolved, follows no redirect, uses no proxy and reads no body.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

const (
	// Timeout bounds one attempt, from the lookup of the name to the headers of the answer.
	Timeout = 5 * time.Second
	// maxHeaderBytes caps the headers of an answer.
	maxHeaderBytes = 16 << 10
	// eventType names what happened.
	eventType = "secret.opened"
	// secretPrefix marks a signing secret of Standard Webhooks.
	secretPrefix = "whsec_"
	// minKeyBytes and maxKeyBytes bound the decoded signing secret.
	minKeyBytes = 24
	maxKeyBytes = 64
)

// The reasons of a failed attempt. They are safe for a log.
const (
	ReasonTimeout    = "timeout"
	ReasonConnection = "connection"
	ReasonRefused    = "address_refused"
	ReasonStatus     = "status"
)

var errRefused = errors.New("webhook: address refused")

// Error is a failed attempt. It holds no URL, no address and no text of net or net/http.
type Error struct {
	reason string
	retry  bool
}

// Error implements error.
func (e *Error) Error() string { return "webhook: " + e.reason }

// Reason is one of the reasons above.
func (e *Error) Reason() string { return e.reason }

// Retry reports whether another attempt may succeed.
func (e *Error) Retry() bool { return e.retry }

// Key decodes a signing secret: standard base64 of 24 to 64 bytes, with an optional whsec_
// prefix. The error holds nothing of the secret.
func Key(secret string) ([]byte, error) {
	key, err := payload.DecodeBase64(strings.TrimPrefix(secret, secretPrefix))
	if err != nil || len(key) < minKeyBytes || len(key) > maxKeyBytes {
		return nil, fmt.Errorf("not standard base64 of %d to %d bytes", minKeyBytes, maxKeyBytes)
	}
	return key, nil
}

// Sign returns the value of the header webhook-signature: HMAC-SHA256 over "<id>.<seconds>.<body>".
func Sign(key []byte, id string, seconds int64, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + strconv.FormatInt(seconds, 10) + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Message is one notification.
type Message struct {
	URL string
	// Secret is the signing secret. Empty means an unsigned call.
	Secret string
	// Label is what the sender called the secret. Empty leaves it out.
	Label string
	// ID is the webhook-id, the same for every attempt.
	ID string
	// Opened is when the secret was opened.
	Opened time.Time
}

type body struct {
	Type      string   `json:"type"`
	Timestamp string   `json:"timestamp"`
	Data      bodyData `json:"data"`
}

type bodyData struct {
	Label string `json:"label,omitempty"`
}

// Client sends webhooks.
type Client struct {
	http  *http.Client
	now   func() time.Time
	allow func(netip.Addr) bool
}

// NewClient returns a Client. allowPrivate lets it call the private networks, see Allowed.
func NewClient(allowPrivate bool) *Client {
	return newClient(func(a netip.Addr) bool { return Allowed(a, allowPrivate) }, nil, Timeout)
}

func newClient(allow func(netip.Addr) bool, roots *x509.CertPool, timeout time.Duration) *Client {
	c := &Client{now: time.Now, allow: allow}
	dialer := &net.Dialer{ControlContext: c.control}
	c.http = &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			// No proxy: one from the environment would connect on our behalf, past the guard.
			Proxy:                  nil,
			DialContext:            dialer.DialContext,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: maxHeaderBytes,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c
}

// control sees the address of the connection, after the name was resolved, so a name that changes
// its answer cannot get past it.
func (c *Client) control(_ context.Context, _, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !c.allow(ap.Addr()) {
		return errRefused
	}
	return nil
}

// Send makes one attempt. Every error is an *Error.
func (c *Client) Send(ctx context.Context, m Message) error {
	raw, err := json.Marshal(body{
		Type: eventType, Timestamp: m.Opened.UTC().Format(time.RFC3339), Data: bodyData{Label: m.Label},
	})
	if err != nil {
		return &Error{reason: ReasonConnection}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.URL, bytes.NewReader(raw))
	if err != nil {
		return &Error{reason: ReasonConnection}
	}
	seconds := c.now().Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "burnlink")
	// The names of Standard Webhooks are lower case. HTTP does not tell them apart.
	req.Header.Set("webhook-id", m.ID)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(seconds, 10))
	if m.Secret != "" {
		key, err := Key(m.Secret)
		if err != nil {
			return &Error{reason: ReasonConnection}
		}
		req.Header.Set("webhook-signature", Sign(key, m.ID, seconds, raw))
	}
	res, err := c.http.Do(req) //nolint:gosec // The URL is the sender's, and control judges the address.
	if err != nil {
		return classify(err)
	}
	// The body is not read: it says nothing we act on.
	_ = res.Body.Close()
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusRequestTimeout || res.StatusCode == http.StatusTooManyRequests ||
		res.StatusCode >= 500:
		return &Error{reason: ReasonStatus, retry: true}
	}
	return &Error{reason: ReasonStatus}
}

// classify turns an error of net/http into a reason. The text of err is dropped: it holds the URL.
func classify(err error) *Error {
	var netErr net.Error
	switch {
	case errors.Is(err, errRefused):
		return &Error{reason: ReasonRefused}
	case errors.As(err, &netErr) && netErr.Timeout():
		return &Error{reason: ReasonTimeout, retry: true}
	}
	return &Error{reason: ReasonConnection, retry: true}
}
