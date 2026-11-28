// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"net"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// smtpServer is a small SMTP server for one connection at a time. It records
// the commands it saw and the message data. It listens on the loopback only.
type smtpServer struct {
	addr     string
	cert     tls.Certificate
	pool     *x509.CertPool
	starttls bool // offers STARTTLS
	implicit bool // speaks TLS from the first byte
	rcptCode int  // reply to RCPT, 250 by default

	mu       sync.Mutex
	commands []string
	lines    []string // the full command lines, in order
	data     string
}

func newSMTPServer(t *testing.T, starttls, implicit bool) *smtpServer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &smtpServer{
		addr:     ln.Addr().String(),
		cert:     tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		pool:     pool,
		starttls: starttls,
		implicit: implicit,
		rcptCode: 250,
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *smtpServer) record(cmd, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands = append(s.commands, cmd)
	s.lines = append(s.lines, line)
}

func (s *smtpServer) seenLines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lines...)
}

func (s *smtpServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...)
}

func (s *smtpServer) received() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

func (s *smtpServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	cfg := &tls.Config{Certificates: []tls.Certificate{s.cert}, MinVersion: tls.VersionTLS12}
	if s.implicit {
		conn = tls.Server(conn, cfg)
	}
	r := textproto.NewReader(bufio.NewReader(conn))
	say := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	say("220 localhost ready")
	secure := s.implicit
	for {
		line, err := r.ReadLine()
		if err != nil {
			return
		}
		verb, _, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)
		s.record(verb, line)
		switch verb {
		case "EHLO":
			say("250-localhost")
			if s.starttls && !secure {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case "STARTTLS":
			say("220 go ahead")
			conn = tls.Server(conn, cfg)
			r = textproto.NewReader(bufio.NewReader(conn))
			secure = true
		case "AUTH":
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			if string(raw) != "\x00relay-user\x00relay-pass" {
				say("535 bad credentials")
				continue
			}
			say("235 ok")
		case "MAIL":
			say("250 ok")
		case "RCPT":
			say(strconv.Itoa(s.rcptCode) + " rcpt")
		case "DATA":
			say("354 go on")
			var b strings.Builder
			for {
				l, err := r.ReadLine()
				if err != nil || l == "." {
					break
				}
				b.WriteString(l + "\n")
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("502 unknown")
		}
	}
}

func (s *smtpServer) sender(t *testing.T, implicit bool, user string) *SMTPSender {
	t.Helper()
	snd, err := NewSMTP(SMTPConfig{
		Addr:        s.addr,
		From:        testFrom,
		ImplicitTLS: implicit,
		Username:    user,
		Password:    "relay-pass",
		TLS:         &tls.Config{RootCAs: s.pool, ServerName: "localhost", MinVersion: tls.VersionTLS12},
	})
	if err != nil {
		t.Fatalf("NewSMTP() error = %v", err)
	}
	return snd
}

func sendTestMail(t *testing.T, snd *SMTPSender) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return snd.Send(ctx, testFrom, testAddr, []byte("Subject: x\r\n\r\nhello\r\n"))
}

func TestSMTPSenderDelivers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		starttls bool
		implicit bool
		user     string
	}{
		{name: "upgrades with starttls", starttls: true},
		{name: "implicit tls", implicit: true},
		{name: "starttls with a login", starttls: true, user: "relay-user"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newSMTPServer(t, tc.starttls, tc.implicit)
			if err := sendTestMail(t, srv.sender(t, tc.implicit, tc.user)); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if !strings.Contains(srv.received(), "hello") {
				t.Error("relay did not receive the message data")
			}
			if tc.user != "" && !contains(srv.seen(), "AUTH") {
				t.Error("client did not authenticate")
			}
		})
	}
}

func TestSMTPSenderNeverSendsInTheClear(t *testing.T) {
	t.Parallel()

	srv := newSMTPServer(t, false, false)
	err := sendTestMail(t, srv.sender(t, false, "relay-user"))
	if !errors.Is(err, ErrNoTLS) {
		t.Fatalf("Send() error = %v, want ErrNoTLS", err)
	}
	for _, cmd := range srv.seen() {
		if cmd == "AUTH" || cmd == "MAIL" || cmd == "RCPT" || cmd == "DATA" {
			t.Errorf("client sent %s over a connection without tls", cmd)
		}
	}
}

func TestSMTPSenderChecksTheCertificate(t *testing.T) {
	t.Parallel()

	srv := newSMTPServer(t, true, false)
	snd, err := NewSMTP(SMTPConfig{Addr: srv.addr, From: testFrom}) // system roots, the test certificate is not in them
	if err != nil {
		t.Fatalf("NewSMTP() error = %v", err)
	}
	if err := sendTestMail(t, snd); err == nil {
		t.Fatal("Send() accepted a certificate no root vouches for")
	}
	if contains(srv.seen(), "MAIL") {
		t.Error("client sent a mail after a failed handshake")
	}
}

func TestSMTPSenderRecipientRefused(t *testing.T) {
	t.Parallel()

	srv := newSMTPServer(t, true, false)
	srv.rcptCode = 550
	err := sendTestMail(t, srv.sender(t, false, ""))
	var perr *textproto.Error
	if !errors.As(err, &perr) || perr.Code != 550 {
		t.Fatalf("Send() error = %v, want a 550 reply", err)
	}
	if contains(srv.seen(), "DATA") {
		t.Error("client sent data after the recipient was refused")
	}
}

func TestSMTPSenderBadCredentials(t *testing.T) {
	t.Parallel()

	srv := newSMTPServer(t, true, false)
	snd, err := NewSMTP(SMTPConfig{
		Addr: srv.addr, From: testFrom, Username: "relay-user", Password: "wrong",
		TLS: &tls.Config{RootCAs: srv.pool, ServerName: "localhost", MinVersion: tls.VersionTLS12},
	})
	if err != nil {
		t.Fatalf("NewSMTP() error = %v", err)
	}
	err = sendTestMail(t, snd)
	var perr *textproto.Error
	if !errors.As(err, &perr) || perr.Code != 535 {
		t.Fatalf("Send() error = %v, want a 535 reply", err)
	}
}

func TestSMTPSenderStopsWithTheContext(t *testing.T) {
	t.Parallel()

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		// Accept and say nothing: a relay that hangs after the connect.
		conn, err := ln.Accept()
		if err == nil {
			t.Cleanup(func() { _ = conn.Close() })
		}
	}()
	snd, err := NewSMTP(SMTPConfig{Addr: ln.Addr().String(), From: testFrom})
	if err != nil {
		t.Fatalf("NewSMTP() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := snd.Send(ctx, testFrom, testAddr, []byte("x")); err == nil {
		t.Fatal("Send() succeeded against a silent relay")
	}
	if time.Since(start) > 3*time.Second {
		t.Error("Send() outlived its context")
	}
}

func TestNewSMTPAddress(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{"", "smtp.example.org", ":587"} {
		if _, err := NewSMTP(SMTPConfig{Addr: addr, From: testFrom}); err == nil {
			t.Errorf("NewSMTP(%q) accepted an address without host and port", addr)
		}
	}
	if _, err := NewSMTP(SMTPConfig{Addr: "smtp.example.org:587", From: testFrom}); err != nil {
		t.Errorf("NewSMTP(valid) error = %v", err)
	}
}

func TestNewSMTPSender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		from string
	}{
		{name: "empty", from: ""},
		{name: "no domain", from: "noreply"},
		{name: "single label domain", from: "noreply@localhost"},
		{name: "display name", from: "Burnlink <noreply@burnlink.example>"},
		{name: "line break", from: "noreply@burnlink.example\r\nRCPT TO:<x@example.org>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSMTP(SMTPConfig{Addr: "smtp.example.org:587", From: tc.from})
			if !errors.Is(err, ErrInvalidMail) {
				t.Errorf("NewSMTP() error = %v, want ErrInvalidMail", err)
			}
		})
	}
}

func TestSMTPSenderGreetsWithTheSenderDomain(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		starttls bool
		implicit bool
	}{
		{name: "starttls", starttls: true},
		{name: "implicit tls", implicit: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newSMTPServer(t, tc.starttls, tc.implicit)
			if err := sendTestMail(t, srv.sender(t, tc.implicit, "")); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			lines := srv.seenLines()
			if len(lines) == 0 || lines[0] != "EHLO "+domainOf(testFrom) {
				t.Fatalf("first command = %v, want EHLO %s", lines, domainOf(testFrom))
			}
			for i, l := range lines {
				verb, _, _ := strings.Cut(l, " ")
				if verb == "EHLO" && l != "EHLO "+domainOf(testFrom) {
					t.Errorf("command %d = %q, want EHLO %s", i, l, domainOf(testFrom))
				}
			}
			if tc.starttls {
				verbs := srv.seen()
				if i := slices.Index(verbs, "STARTTLS"); i < 1 || verbs[0] != "EHLO" {
					t.Errorf("commands = %v, want EHLO before STARTTLS", verbs)
				}
			}
		})
	}
}

func contains(list []string, want string) bool { return slices.Contains(list, want) }
