// SPDX-License-Identifier: Apache-2.0

package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a server that records the commands and the text it gets.
type fakeSMTP struct {
	startTLS bool
	implicit bool
	// replies overrides the answer to a command, by its first word. "." is the end of the text,
	// and an empty reply there closes the connection.
	replies map[string]string

	mu       sync.Mutex
	commands []string
	secure   []bool
	text     string
}

// certificate borrows the one of httptest, which is valid for 127.0.0.1.
func certificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	s := httptest.NewTLSServer(nil)
	t.Cleanup(s.Close)
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return s.TLS.Certificates[0], roots
}

func (f *fakeSMTP) start(t *testing.T) (addr string, roots *x509.CertPool) {
	t.Helper()
	cert, roots := certificate(t)
	config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if f.implicit {
			conn = tls.Server(conn, config)
		}
		f.talk(conn, config)
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return ln.Addr().String(), roots
}

func (f *fakeSMTP) talk(conn net.Conn, config *tls.Config) {
	secure := f.implicit
	in := bufio.NewReader(conn)
	say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	say("220 fake")
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		verb, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		f.mu.Lock()
		f.commands = append(f.commands, verb)
		f.secure = append(f.secure, secure)
		f.mu.Unlock()
		if reply, ok := f.replies[verb]; ok {
			say(reply)
			continue
		}
		switch verb {
		case "EHLO":
			if f.startTLS && !secure {
				say("250-fake\r\n250 STARTTLS")
			} else {
				say("250-fake\r\n250 AUTH PLAIN")
			}
		case "STARTTLS":
			say("220 go")
			conn = tls.Server(conn, config)
			in = bufio.NewReader(conn)
			secure = true
		case "AUTH":
			say("235 ok")
		case "DATA":
			say("354 go")
			var text strings.Builder
			for {
				l, err := in.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				text.WriteString(l)
			}
			f.mu.Lock()
			f.text = text.String()
			f.mu.Unlock()
			reply, ok := f.replies["."]
			switch {
			case !ok:
				say("250 ok")
			case reply == "":
				return
			default:
				say(reply)
			}
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (f *fakeSMTP) got() (commands []string, secure []bool, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.commands), slices.Clone(f.secure), f.text
}

var opened = time.Date(2026, 12, 26, 10, 5, 0, 0, time.FixedZone("x", 3600))

func send(t *testing.T, f *fakeSMTP, cfg Config) error {
	t.Helper()
	cfg.Addr, cfg.RootCAs = f.start(t)
	cfg.From = "burnlink <noreply@example.com>"
	c, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c.Send(context.Background(), "me@example.org", opened)
}

func TestTheMail(t *testing.T) {
	t.Parallel()
	f := &fakeSMTP{}
	if err := send(t, f, Config{Security: Plain}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	_, _, text := f.got()
	m, err := mail.ReadMessage(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"From": `"burnlink" <noreply@example.com>`, "To": "<me@example.org>",
		"Auto-Submitted": "auto-generated", "Content-Type": "text/plain; charset=utf-8",
	} {
		if got := m.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if id := m.Header.Get("Message-Id"); len(id) != len("<@example.com>")+32 {
		t.Errorf("Message-ID = %q", id)
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil || decoded != "Your Burnlink link was opened / Dein Burnlink-Link wurde aufgerufen" {
		t.Errorf("unexpected subject %q (%v)", decoded, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"A Burnlink link", "Ein Burnlink-Link", "has been opened", "wurde geöffnet", "Time: 2026-12-26 09:05 UTC", "you can ignore it", "kannst du sie ignorieren"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the body lacks %q:\n%s", want, body)
		}
	}
	for _, never := range []string{"http", "/s#", "%!"} {
		if strings.Contains(string(body), never) {
			t.Errorf("the body holds %q", never)
		}
	}
}

func TestLoginOnlyOverTLS(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		server   *fakeSMTP
		security Security
	}{
		{"starttls", &fakeSMTP{startTLS: true}, StartTLS},
		{"tls", &fakeSMTP{implicit: true}, ImplicitTLS},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := send(t, tt.server, Config{Security: tt.security, Username: "u", Password: "p"}); err != nil {
				t.Fatalf("Send: %v", err)
			}
			commands, secure, text := tt.server.got()
			i := slices.Index(commands, "AUTH")
			if i < 0 || !secure[i] || text == "" {
				t.Errorf("commands %v, secure %v", commands, secure)
			}
		})
	}
	if _, err := NewClient(Config{Addr: "mail:25", From: "a@example.com", Security: Plain, Username: "u", Password: "p"}); err == nil {
		t.Error("a login without TLS is accepted")
	}
}

func result(t *testing.T, err error) (string, bool) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error = %v, want an *Error", err)
	}
	if strings.Contains(e.Error(), "@") {
		t.Errorf("the error holds an address: %v", e)
	}
	return e.Reason(), e.Retry()
}

func TestAMissingSTARTTLSIsAnError(t *testing.T) {
	t.Parallel()
	f := &fakeSMTP{}
	why, retry := result(t, send(t, f, Config{Security: StartTLS}))
	commands, _, _ := f.got()
	if why != ReasonSMTP || retry || slices.Contains(commands, "MAIL") {
		t.Errorf("%s, retry %v, commands %v", why, retry, commands)
	}
}

func TestWhenToTryAgain(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		replies map[string]string
		reason  string
		retry   bool
	}{
		{"4xx before the text", map[string]string{"RCPT": "451 later me@example.org"}, ReasonSMTP, true},
		{"5xx before the text", map[string]string{"RCPT": "550 no me@example.org"}, ReasonSMTP, false},
		{"4xx after the text", map[string]string{".": "451 later"}, ReasonSMTP, false},
		{"connection lost after the text", map[string]string{".": ""}, ReasonConnection, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			why, retry := result(t, send(t, &fakeSMTP{replies: tt.replies}, Config{Security: Plain}))
			if why != tt.reason || retry != tt.retry {
				t.Errorf("%s, retry %v", why, retry)
			}
		})
	}
	t.Run("no server", func(t *testing.T) {
		t.Parallel()
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close()
		c, err := NewClient(Config{Addr: addr, From: "a@example.com", Security: Plain})
		if err != nil {
			t.Fatal(err)
		}
		why, retry := result(t, c.Send(context.Background(), "me@example.org", opened))
		if why != ReasonConnection || !retry {
			t.Errorf("%s, retry %v", why, retry)
		}
	})
}

func TestNewClientRefuses(t *testing.T) {
	t.Parallel()
	for name, cfg := range map[string]Config{
		"no port":  {Addr: "mail", From: "a@example.com", Security: StartTLS},
		"no from":  {Addr: "mail:25", Security: StartTLS},
		"no mode":  {Addr: "mail:25", From: "a@example.com"},
		"bad from": {Addr: "mail:25", From: "a@example.com\r\nBcc: b@example.com", Security: StartTLS},
	} {
		if _, err := NewClient(cfg); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
