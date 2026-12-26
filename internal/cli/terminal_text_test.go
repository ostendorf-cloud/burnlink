// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/ostendorf-cloud/burnlink/internal/cli"
)

// A link to open that is well formed up to its host.
const linkPath = "/en-US/s#c2VjcmV0LWlkLTAxMjM0NQ.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// checkPlain fails on a character that steers a terminal. Only the line break that ends the
// message may be there.
func checkPlain(t *testing.T, stderr string) {
	t.Helper()
	for _, r := range strings.TrimSuffix(stderr, "\n") {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			t.Fatalf("standard error holds %U raw: %q", r, stderr)
		}
	}
}

// namedServer is a TLS server with a self-signed certificate for name.
func namedServer(t *testing.T, name string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{name},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("certificate: %v", err)
	}
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	// By name: for an IP address the error does not list the names of the certificate.
	return strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
}

func TestTheCertificateIsNotRepeated(t *testing.T) {
	t.Parallel()
	url := namedServer(t, "a\x1b]0;title\x07\x1b[2J\nburnlink: done")
	for name, got := range map[string]result{
		"open":   run(t, invocation{stdin: url + linkPath}, "open", "--no-passphrase"),
		"create": run(t, invocation{stdin: "text"}, "create", "--server", url),
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, got, 1, "the certificate of the server is not valid for this address or not trusted")
			checkPlain(t, got.stderr)
			if strings.Contains(got.stderr, "title") {
				t.Errorf("standard error repeats the certificate: %q", got.stderr)
			}
		})
	}
}

func TestTheHostIsNotRepeated(t *testing.T) {
	t.Parallel()
	for name, host := range map[string]string{
		"raw":     "a\u009bb\u202ec.invalid",
		"encoded": "a%C2%9Bb%E2%80%AEc.invalid",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := run(t, invocation{stdin: "https://" + host + linkPath}, "open", "--no-passphrase")
			if got.code == 0 {
				t.Fatalf("exit 0: %q", got.stderr)
			}
			checkPlain(t, got.stderr)
		})
	}
}

// A message of one line stays one line, also with a line break in a path. It sets the temporary
// directory, so it does not run in parallel.
func TestAPathInAnErrorIsEscaped(t *testing.T) {
	a := newAPI(t, 1000)
	link := create(t, a, invocation{stdin: "text"})
	dir := filepath.Join(t.TempDir(), "a\nb\x1bc\u009bd\u202ee")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Setenv("TMPDIR", dir)

	var stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"open", "--no-passphrase"}, cli.Env{
		Stdin:     strings.NewReader(link),
		Stdout:    broken{},
		Stderr:    &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Terminal:  &terminal{missing: true},
	}, "1.2.3", "abc")
	expect(t, result{code: code, stderr: stderr.String()}, 1, `a\u000ab\u001bc\u009bd\u202ee`)
	checkPlain(t, stderr.String())
}
