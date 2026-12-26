// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/client"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

// asProgram makes the test binary run as the program, so a test can start the real one.
const asProgram = "BURNLINK_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(asProgram) != "" {
		main()
	}
	os.Exit(m.Run())
}

// An injected writer cannot show this: only a write to the real standard output raises SIGPIPE,
// which would end the program before it saves the opened secret.
func TestOpenWithClosedPipeKeepsTheSecret(t *testing.T) {
	t.Parallel()
	const text = "the only copy\n"
	codec, err := payload.New()
	if err != nil {
		t.Fatalf("payload.New: %v", err)
	}
	key, err := codec.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	ciphertext, err := codec.Encrypt(payload.Content{Kind: payload.KindText, Text: text}, key, "")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(gen.OpenSecretResponse{Ciphertext: base64.StdEncoding.EncodeToString(ciphertext)})
	}))
	t.Cleanup(server.Close)
	address, err := client.ParseServer(server.URL)
	if err != nil {
		t.Fatalf("ParseServer: %v", err)
	}

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe: %v", err)
	}
	defer func() { _ = write.Close() }()
	if err := read.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	temp := t.TempDir()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), os.Args[0], "open", "--no-passphrase") //nolint:gosec // The test binary itself.
	cmd.Env = append(os.Environ(), asProgram+"=1", "BURNLINK_API_URL=", "TMPDIR="+temp, "TMP="+temp)
	cmd.Stdin = strings.NewReader(client.BuildLink(address, "en-US", "AAAAAAAAAAAAAAAAAAAAAA", key))
	cmd.Stdout = write
	cmd.Stderr = &stderr

	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("run = %v, want exit 1. Standard error: %s", err, stderr.String())
	}
	files, err := filepath.Glob(filepath.Join(temp, "burnlink-*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("temporary files = %v, %v. Standard error: %s", files, err, stderr.String())
	}
	if got, err := os.ReadFile(files[0]); err != nil || string(got) != text {
		t.Errorf("temporary file = %q, %v", got, err)
	}
	if !strings.Contains(stderr.String(), "The secret is saved in "+files[0]) {
		t.Errorf("standard error = %q", stderr.String())
	}
}
