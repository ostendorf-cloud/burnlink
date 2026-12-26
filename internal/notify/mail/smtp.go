// SPDX-License-Identifier: Apache-2.0

// The SMTP conversation is cut from ostendorf-cloud/ostendorf.dev, internal/mail/smtp.go
// (Apache-2.0).

// Package mail sends the mail that says a secret was opened, over SMTP with the standard library.
// Its text is fixed.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"
)

// Timeout bounds one attempt, from the dial to the end of the conversation.
const Timeout = 10 * time.Second

// Security is how the connection is protected.
type Security string

// The ways to reach the server.
const (
	// StartTLS connects in plain text and upgrades with STARTTLS, usually on port 587.
	StartTLS Security = "starttls"
	// ImplicitTLS starts with TLS, usually on port 465.
	ImplicitTLS Security = "tls"
	// Plain uses no TLS and no login. It is for a local server.
	Plain Security = "none"
)

// The reasons of a failed attempt. They are safe for a log.
const (
	ReasonTimeout    = "timeout"
	ReasonConnection = "connection"
	ReasonSMTP       = "smtp"
)

// Error is a failed attempt. It holds no address and no reply text of the server, which can echo
// what was sent.
type Error struct {
	reason string
	retry  bool
}

// Error implements error.
func (e *Error) Error() string { return "mail: " + e.reason }

// Reason is one of the reasons above.
func (e *Error) Reason() string { return e.reason }

// Retry reports whether another attempt may succeed without the reader getting the mail twice.
func (e *Error) Retry() bool { return e.retry }

// classify turns a failure before the text was sent into an Error. A network error and a 4xx reply
// may pass, anything else the server said stays.
func classify(err error) *Error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return &Error{reason: ReasonSMTP, retry: reply.Code >= 400 && reply.Code < 500}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() || errors.Is(err, context.DeadlineExceeded) {
		return &Error{reason: ReasonTimeout, retry: true}
	}
	return &Error{reason: ReasonConnection, retry: true}
}

// Config configures a Client.
type Config struct {
	// Addr is host:port of the server.
	Addr string
	// From is one address, with or without a name.
	From     string
	Security Security
	// Username and Password log in when Username is not empty. It needs TLS.
	Username string
	Password string
	// RootCAs verifies the server certificate. Nil means the system roots.
	RootCAs *x509.CertPool
}

// Client sends mail through one SMTP server.
type Client struct {
	cfg  Config
	host string
	from *mail.Address
}

// NewClient validates cfg and returns a Client.
func NewClient(cfg Config) (*Client, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" {
		return nil, errors.New("mail: the SMTP address must be host:port")
	}
	from, err := ParseFrom(cfg.From)
	if err != nil {
		return nil, errors.New("mail: the sender " + err.Error())
	}
	switch cfg.Security {
	case StartTLS, ImplicitTLS:
	case Plain:
		if cfg.Username != "" {
			return nil, errors.New("mail: a login needs TLS")
		}
	default:
		return nil, errors.New("mail: SMTP security must be starttls, tls or none")
	}
	return &Client{cfg: cfg, host: host, from: from}, nil
}

// Send makes one attempt to tell the address to that a secret was opened. Every error is an
// *Error.
func (c *Client) Send(ctx context.Context, to string, opened time.Time) error {
	if !ValidAddress(to) {
		return &Error{reason: ReasonSMTP}
	}
	data, err := build(c.from, to, opened, time.Now(), rand.Reader)
	if err != nil {
		return &Error{reason: ReasonSMTP}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", c.cfg.Addr)
	if err != nil {
		return classify(err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	// The end of the context also cuts a conversation that hangs.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	tlsCfg := &tls.Config{ServerName: c.host, MinVersion: tls.VersionTLS12, RootCAs: c.cfg.RootCAs}
	if c.cfg.Security == ImplicitTLS {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return classify(err)
		}
		conn = tc
	}
	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		_ = conn.Close()
		return classify(err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Hello("localhost"); err != nil {
		return classify(err)
	}
	if c.cfg.Security == StartTLS {
		// Never a fallback to plain text.
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return &Error{reason: ReasonSMTP}
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return classify(err)
		}
	}
	if c.cfg.Username != "" {
		auth := chooseAuth(client, c.cfg.Username, c.cfg.Password)
		if auth == nil {
			return &Error{reason: ReasonSMTP}
		}
		if err := client.Auth(auth); err != nil {
			return classify(err)
		}
	}
	if err := client.Mail(c.from.Address); err != nil {
		return classify(err)
	}
	if err := client.Rcpt(to); err != nil {
		return classify(err)
	}
	w, err := client.Data()
	if err != nil {
		return classify(err)
	}
	// From here on the server may have the text: a second attempt could deliver it twice.
	_, err = w.Write(data)
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		e := classify(err)
		e.retry = false
		return e
	}
	_ = client.Quit()
	return nil
}

// chooseAuth is nil when the server offers neither PLAIN nor LOGIN.
func chooseAuth(c *smtp.Client, user, pass string) smtp.Auth {
	_, params := c.Extension("AUTH")
	mechanisms := strings.Fields(strings.ToUpper(params))
	switch {
	case slices.Contains(mechanisms, "PLAIN"):
		return plainAuth{user, pass}
	case slices.Contains(mechanisms, "LOGIN"):
		return &loginAuth{user: user, pass: pass}
	}
	return nil
}

// plainAuth is AUTH PLAIN. smtp.PlainAuth refuses a server it does not take for local or for TLS,
// and Send logs in over TLS only.
type plainAuth struct{ user, pass string }

func (a plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}

func (plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}

// loginAuth is AUTH LOGIN, for servers that offer no PLAIN.
type loginAuth struct {
	user, pass string
	step       int
}

func (*loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.user), nil
	case 2:
		return []byte(a.pass), nil
	default:
		return nil, errors.New("unexpected server challenge")
	}
}
