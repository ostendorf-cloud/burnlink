// SPDX-License-Identifier: Apache-2.0

package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

const (
	// timeout covers one call with its answer. It leaves room for a large secret on a slow line.
	timeout = 2 * time.Minute

	// MaxCiphertextBytes is the largest ciphertext a server can be set to accept.
	MaxCiphertextBytes = 64 << 20

	// maxAnswer caps every answer that is read: the largest ciphertext as base64 and its JSON.
	maxAnswer = (MaxCiphertextBytes+2)/3*4 + 4096
)

// What can go wrong with a call. Callers compare with errors.Is.
var (
	// ErrNotAvailable is the one answer for a secret that cannot be opened.
	ErrNotAvailable = errors.New("the secret is not available")
	// ErrRateLimited means the call was refused before anything happened.
	ErrRateLimited = errors.New("too many requests")
	// ErrNoConnection means the request never left.
	ErrNoConnection = errors.New("no connection to the server")
	// ErrConnectionLost means the request may have arrived, but no full answer came back.
	ErrConnectionLost = errors.New("the connection was lost after the request was sent")
	// ErrNotBurnlink means the answer is not one of the burnlink API.
	ErrNotBurnlink = errors.New("the answer is not from a Burnlink API")
	// ErrRejected means the burnlink API answered with an error.
	ErrRejected = errors.New("the server refused the request")
)

// Client calls the API of one server.
type Client struct {
	api API
}

// New returns a client for the API at api.
func New(api API) *Client { return &Client{api: api} }

// Config returns the limits of the server.
func (c *Client) Config(ctx context.Context) (gen.Config, error) {
	var out gen.Config
	if err := c.call(ctx, http.MethodGet, "/config", nil, http.StatusOK, &out); err != nil {
		return gen.Config{}, err
	}
	l := out.Lifetime
	if out.MaxCiphertextBytes < 1 || l.MinSeconds < 1 || l.MaxSeconds < l.MinSeconds {
		return gen.Config{}, fmt.Errorf("%w: the limits make no sense", ErrNotBurnlink)
	}
	return out, nil
}

// Create stores a ciphertext. Without a lifetime the default of the server applies.
func (c *Client) Create(ctx context.Context, ciphertext []byte, lifetimeSeconds *int64) (gen.CreateSecretResponse, error) {
	in := gen.CreateSecretRequest{
		Ciphertext:      base64.StdEncoding.EncodeToString(ciphertext),
		LifetimeSeconds: lifetimeSeconds,
	}
	var out gen.CreateSecretResponse
	if err := c.call(ctx, http.MethodPost, "/secrets", in, http.StatusCreated, &out); err != nil {
		return gen.CreateSecretResponse{}, err
	}
	if !validID(out.Id) || out.ExpiresAt.IsZero() {
		return gen.CreateSecretResponse{}, fmt.Errorf("%w: unexpected content", ErrNotBurnlink)
	}
	return out, nil
}

// Open takes the ciphertext from the server, which deletes it. id comes from ParseLink.
func (c *Client) Open(ctx context.Context, id string) ([]byte, error) {
	var out gen.OpenSecretResponse
	err := c.call(ctx, http.MethodPost, "/secrets/"+url.PathEscape(id)+"/open", struct{}{}, http.StatusOK, &out)
	if err != nil {
		return nil, err
	}
	ciphertext, err := payload.DecodeBase64(out.Ciphertext)
	if err != nil || len(ciphertext) == 0 {
		return nil, fmt.Errorf("%w: unexpected content", ErrNotBurnlink)
	}
	return ciphertext, nil
}

func (c *Client) call(ctx context.Context, method, path string, in any, want int, out any) error {
	r := request{method: method, address: c.api.base + path, limit: maxAnswer}
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encode the request: %w", err)
		}
		r.body = encoded
	}
	status, answer, err := send(ctx, r)
	switch {
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case isRedirect(status):
		// The target is not printed: it can hold the id.
		return fmt.Errorf("%w: it is a redirect, which is not followed", ErrNotBurnlink)
	case err != nil:
		return err
	case len(answer) > maxAnswer:
		return fmt.Errorf("%w: it is too large", ErrNotBurnlink)
	case status != want:
		return refusal(status, answer)
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("%w: it is not the expected JSON", ErrNotBurnlink)
	}
	return nil
}

func isRedirect(status int) bool { return status >= 300 && status < 400 }

type request struct {
	method, address string
	// body is JSON, or nil for none.
	body []byte
	// limit is the largest answer in bytes. One byte more is read, so the caller sees a larger one.
	limit int
	// closes ends the connection after the answer.
	closes bool
}

// send makes one request. The status is 0 when no answer came, and set when only the body of the
// answer was cut off. It does not use http.Client, for two reasons: no redirect is followed, and
// no error of it names the address of a request, which can hold an id.
//
// No request is repeated by itself. A repeated open cannot tell a lost reply from a spent link, and
// a repeated create can leave a second secret.
func send(ctx context.Context, r request) (status int, answer []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { sent.Store(true) },
	})

	var body io.Reader
	if r.body != nil {
		body = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.address, body)
	if err != nil {
		// The error repeats the address.
		return 0, nil, ErrAddress
	}
	// Without GetBody the transport cannot send a body a second time.
	req.GetBody = nil
	req.Close = r.closes
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "burnlink-cli")

	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		kind := ErrNoConnection
		if sent.Load() {
			kind = ErrConnectionLost
		}
		return 0, nil, withCause(kind, err)
	}
	defer func() { _ = res.Body.Close() }()

	answer, err = io.ReadAll(io.LimitReader(res.Body, int64(r.limit)+1))
	if err != nil {
		return res.StatusCode, nil, withCause(ErrConnectionLost, err)
	}
	return res.StatusCode, answer, nil
}

// refusal reads an error answer. Only the code is used, and only a code of the contract: every
// other text of the answer could repeat the request.
func refusal(status int, answer []byte) error {
	var p gen.Problem
	if err := json.Unmarshal(answer, &p); err == nil {
		switch p.Code {
		case gen.NotFound:
			if status == http.StatusNotFound {
				return ErrNotAvailable
			}
		case gen.RateLimited:
			return ErrRateLimited
		case gen.ValidationFailed, gen.OriginNotAllowed, gen.UnsupportedMediaType, gen.PayloadTooLarge, gen.Internal:
			return fmt.Errorf("%w: %s", ErrRejected, p.Code)
		}
	}
	return fmt.Errorf("%w: HTTP status %d", ErrNotBurnlink, status)
}

// withCause adds the cause of a failed connection to kind, but only a cause that is known to
// hold nothing of the request. An answer that is not HTTP, for one, is quoted by its error.
// The errors of a name and of a certificate repeat text of others, so they get fixed words.
func withCause(kind, err error) error {
	var (
		opErr   *net.OpError
		dnsErr  *net.DNSError
		certErr *tls.CertificateVerificationError
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: timed out", kind)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w: interrupted", kind)
	case errors.As(err, &dnsErr):
		return fmt.Errorf("%w: the name of the server cannot be resolved", kind)
	case errors.As(err, &certErr):
		return fmt.Errorf("%w: the certificate of the server is not valid for this address or not trusted", kind)
	case errors.As(err, &opErr):
		return fmt.Errorf("%w: %s", kind, opErr.Error())
	}
	return kind
}
