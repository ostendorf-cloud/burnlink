// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
)

// ErrNoTLS is returned by SMTPSender.Send when the relay offers no TLS. The
// address and the message are never sent in the clear.
var ErrNoTLS = errors.New("notify: mail relay offers no tls")

// MailSender hands one finished message to a mail relay. The relay is chosen
// by the operator, so it is trusted, unlike a webhook destination.
type MailSender interface {
	Send(ctx context.Context, from, to string, msg []byte) error
}

// SMTPConfig is what NewSMTP needs.
type SMTPConfig struct {
	// Addr is the relay's host:port.
	Addr string
	// From is the sender address of every mail. Its domain is the name the
	// client greets the relay with, in place of net/smtp's "localhost".
	// NewSMTP refuses an address ValidateMail refuses.
	From string
	// ImplicitTLS connects with TLS from the first byte, as on port 465.
	// Otherwise the connection starts in clear text and must upgrade through
	// STARTTLS before anything else is sent.
	ImplicitTLS bool
	// Username and Password are the relay credentials. Without a Username the
	// client does not authenticate.
	Username string
	Password string
	// TLS replaces the TLS settings. Tests only: the zero value verifies the
	// relay's certificate against the system roots and its host name.
	TLS *tls.Config
}

// SMTPSender sends through an SMTP relay over TLS. Build it with NewSMTP.
type SMTPSender struct {
	cfg   SMTPConfig
	host  string
	hello string // domain of cfg.From, sent with EHLO
}

// NewSMTP returns a sender for cfg.
func NewSMTP(cfg SMTPConfig) (*SMTPSender, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" {
		return nil, errors.New("notify: smtp address must be host:port")
	}
	// The same check MAIL_FROM passes at startup. The error carries no part of
	// the address.
	if err := ValidateMail(cfg.From); err != nil {
		return nil, fmt.Errorf("notify: smtp sender: %w", err)
	}
	return &SMTPSender{cfg: cfg, host: host, hello: domainOf(cfg.From)}, nil
}

func (s *SMTPSender) tlsConfig() *tls.Config {
	if s.cfg.TLS != nil {
		c := s.cfg.TLS.Clone()
		if c.ServerName == "" {
			c.ServerName = s.host
		}
		return c
	}
	return &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
}

// Send delivers msg from one address to another in one SMTP transaction. The
// whole exchange ends with ctx. An error from the relay can name the
// recipient, so a caller must not log its text.
func (s *SMTPSender) Send(ctx context.Context, from, to string, msg []byte) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("notify: smtp dial: %w", err)
	}
	// One deadline for the whole dialogue, and a close that unblocks a read
	// when ctx ends first.
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl) // a failure surfaces as a failed read or write below
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if s.cfg.ImplicitTLS {
		conn = tls.Client(conn, s.tlsConfig())
	}
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("notify: smtp greeting: %w", err)
	}
	defer func() { _ = c.Close() }() // the transaction's result is already decided

	// Greet with the sender's domain, before STARTTLS. Without this net/smtp
	// says "EHLO localhost", which a strict relay can refuse.
	if err := c.Hello(s.hello); err != nil {
		return fmt.Errorf("notify: smtp hello: %w", err)
	}

	if !s.cfg.ImplicitTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return ErrNoTLS
		}
		if err := c.StartTLS(s.tlsConfig()); err != nil {
			return fmt.Errorf("notify: smtp starttls: %w", err)
		}
	}
	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.host)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("notify: smtp auth: %w", err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("notify: smtp mail: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("notify: smtp rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("notify: smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("notify: smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("notify: smtp data end: %w", err)
	}
	// The relay accepted the message when the data ended. A failed QUIT does
	// not undo that.
	_ = c.Quit()
	return nil
}
