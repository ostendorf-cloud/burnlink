// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/burnlink/internal/cli"
	"github.com/ostendorf-cloud/burnlink/internal/httpserver"
	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

const maxBytes = 2048

// api is the real router over a memory store, with a count of the calls to open.
type api struct {
	url      string
	vault    *store.Secrets
	opens    atomic.Int64
	requests recorder
	// settings is the settings file of the page on the host of the API.
	settings string
}

// recorder keeps every request a server got, as method and request target.
type recorder struct {
	mu  sync.Mutex
	got []string
}

func (r *recorder) add(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, req.Method+" "+req.RequestURI)
}

// take returns the requests since the last call.
func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.got
	r.got = nil
	return got
}

type backend struct{ *memstore.Store }

func (backend) Ping(context.Context) error { return nil }

// newAPI is an installation on one host: the API below /api and the settings file of the page.
func newAPI(t *testing.T, burst int) *api {
	t.Helper()
	return startAPI(t, burst, false)
}

func startAPI(t *testing.T, burst int, ownHost bool) *api {
	t.Helper()
	mem := backend{memstore.New()}
	a := &api{vault: store.NewSecrets(mem), settings: "{}"}
	m := metrics.New()
	logger := slog.New(slog.DiscardHandler)
	handler, err := secrets.New(secrets.Config{
		Vault:           a.vault,
		Inbox:           store.NewRequests(mem, nil),
		MaxBytes:        maxBytes,
		LifetimeMin:     time.Minute,
		LifetimeMax:     7 * 24 * time.Hour,
		LifetimeDefault: 24 * time.Hour,
		Limiter:         ratelimit.New(burst, time.Hour, 0, nil),
		ClientIP:        ratelimit.NewResolver(nil),
		OwnHost:         ownHost,
		Logger:          logger,
		Metrics:         m,
	})
	if err != nil {
		t.Fatalf("secrets.New: %v", err)
	}
	router, err := httpserver.New(httpserver.Options{Logger: logger, Metrics: m, Secrets: handler})
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests.add(r)
		if strings.HasSuffix(r.URL.Path, "/open") {
			a.opens.Add(1)
		}
		if r.URL.Path == "/config.json" && !ownHost {
			_, _ = io.WriteString(w, a.settings)
			return
		}
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	a.url = server.URL
	return a
}

// terminal answers prompts from a list. With none left it reports the end of the input.
type terminal struct {
	missing bool
	answers []string
	prompts []string
}

func (t *terminal) Available() bool { return !t.missing }

func (t *terminal) ReadSecret(_ context.Context, prompt string) (string, error) {
	t.prompts = append(t.prompts, prompt)
	if len(t.answers) == 0 {
		return "", io.EOF
	}
	answer := t.answers[0]
	t.answers = t.answers[1:]
	return answer, nil
}

type invocation struct {
	stdin          string
	stdinTerminal  bool
	stdoutTerminal bool
	terminal       *terminal
	env            map[string]string
	dir            string
}

type result struct {
	code   int
	stdout string
	stderr string
}

func run(t *testing.T, in invocation, args ...string) result {
	t.Helper()
	if in.terminal == nil {
		in.terminal = &terminal{missing: true}
	}
	if in.dir == "" {
		in.dir = t.TempDir()
	}
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), args, cli.Env{
		Stdin:          strings.NewReader(in.stdin),
		Stdout:         &stdout,
		Stderr:         &stderr,
		StdinTerminal:  in.stdinTerminal,
		StdoutTerminal: in.stdoutTerminal,
		LookupEnv: func(name string) (string, bool) {
			v, ok := in.env[name]
			return v, ok
		},
		Terminal: in.terminal,
		Dir:      in.dir,
	}, "1.2.3", "abc")
	return result{code, stdout.String(), stderr.String()}
}

// create makes a secret and returns its link, which is all that standard output holds.
func create(t *testing.T, a *api, in invocation, args ...string) string {
	t.Helper()
	got := run(t, in, append([]string{"create", "--server", a.url}, args...)...)
	if got.code != 0 {
		t.Fatalf("create: exit %d: %s", got.code, got.stderr)
	}
	link, rest, _ := strings.Cut(got.stdout, "\n")
	if rest != "" || !strings.HasPrefix(link, a.url+"/") {
		t.Fatalf("standard output of create is not only the link: %q", got.stdout)
	}
	if !strings.Contains(got.stderr, "works once, until") {
		t.Errorf("standard error = %q", got.stderr)
	}
	return link
}

func expect(t *testing.T, got result, code int, message string) {
	t.Helper()
	if got.code != code || !strings.Contains(got.stderr, message) {
		t.Fatalf("exit %d, %q. Want %d with %q", got.code, got.stderr, code, message)
	}
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // A file of the test.
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

// broken is a standard output that nothing can be written to.
type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("broken") }

// TestRescue covers a secret that was opened and cannot go where it was meant to. It sets the
// temporary directory, so it does not run in parallel.
func TestRescue(t *testing.T) {
	a := newAPI(t, 1000)
	open := func(t *testing.T, link string) (int, string) {
		t.Helper()
		var stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"open", "--no-passphrase"}, cli.Env{
			Stdin:     strings.NewReader(link),
			Stdout:    broken{},
			Stderr:    &stderr,
			LookupEnv: func(string) (string, bool) { return "", false },
			Terminal:  &terminal{missing: true},
		}, "1.2.3", "abc")
		return code, stderr.String()
	}
	setTemp := func(t *testing.T, dir string) {
		t.Helper()
		t.Setenv("TMPDIR", dir)
		t.Setenv("TMP", dir)
	}

	t.Run("saved to a temporary file", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "keep me\n"})
		temp := t.TempDir()
		setTemp(t, temp)
		code, stderr := open(t, link)
		files, err := filepath.Glob(filepath.Join(temp, "burnlink-*"))
		if err != nil || len(files) != 1 {
			t.Fatalf("temporary files = %v, %v: %s", files, err, stderr)
		}
		if code != 1 || !strings.Contains(stderr, "The secret is saved in "+files[0]) {
			t.Errorf("exit %d, %q", code, stderr)
		}
		if got := readFile(t, files[0]); got != "keep me\n" {
			t.Errorf("temporary file = %q", got)
		}
	})

	t.Run("lost without a temporary directory", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "keep me"})
		setTemp(t, filepath.Join(t.TempDir(), "missing"))
		code, stderr := open(t, link)
		if code != 1 || !strings.Contains(stderr, "so it is lost") {
			t.Errorf("exit %d, %q", code, stderr)
		}
	})
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)

	t.Run("text", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "two\nlines\r\n"})
		got := run(t, invocation{stdin: link + "\n"}, "open", "--no-passphrase")
		if got.code != 0 || got.stdout != "two\nlines\r\n" || got.stderr != "" {
			t.Fatalf("open = %+v", got)
		}
		again := run(t, invocation{stdin: link}, "open", "--no-passphrase")
		expect(t, again, 1, "not available")
	})

	t.Run("typed text and typed link", func(t *testing.T) {
		link := create(t, a, invocation{stdinTerminal: true, terminal: &terminal{answers: []string{"typed"}}})
		got := run(t, invocation{stdinTerminal: true, terminal: &terminal{answers: []string{link}}}, "open")
		if got.code != 0 || got.stdout != "typed" {
			t.Fatalf("open = %+v", got)
		}
	})

	t.Run("file", func(t *testing.T) {
		link := create(t, a, invocation{}, "--file", writeFile(t, "report.pdf", "\x00\x01binary"))
		dir := t.TempDir()
		got := run(t, invocation{stdin: link, dir: dir}, "open", "--no-passphrase")
		path := filepath.Join(dir, "report.pdf")
		if got.code != 0 || got.stdout != "" || !strings.Contains(got.stderr, path) {
			t.Fatalf("open = %+v", got)
		}
		if content := readFile(t, path); content != "\x00\x01binary" {
			t.Errorf("content = %q", content)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, %v", info.Mode(), err)
		}
	})

	t.Run("output", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "to a file"})
		path := filepath.Join(t.TempDir(), "out")
		got := run(t, invocation{stdin: link}, "open", "--no-passphrase", "--output", path)
		if got.code != 0 || got.stdout != "" || readFile(t, path) != "to a file" {
			t.Fatalf("open = %+v", got)
		}
	})

	t.Run("typed passphrase", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "guarded", terminal: &terminal{answers: []string{"pass", "pass"}}}, "--passphrase")
		before := a.opens.Load()
		asked := &terminal{answers: []string{"wrong", "", "pass"}}
		got := run(t, invocation{stdin: link, terminal: asked}, "open")
		if got.code != 0 || got.stdout != "guarded" || !strings.Contains(got.stderr, "wrong") {
			t.Fatalf("open = %+v", got)
		}
		if a.opens.Load()-before != 1 || len(asked.prompts) != 3 || !strings.Contains(asked.prompts[0], "already deleted") {
			t.Errorf("opens = %d, prompts = %q", a.opens.Load()-before, asked.prompts)
		}
	})

	t.Run("passphrase file", func(t *testing.T) {
		file := writeFile(t, "pass", "from a file\n")
		link := create(t, a, invocation{stdin: "guarded"}, "--passphrase-file", file)
		got := run(t, invocation{stdin: link}, "open", "--passphrase-file", file)
		if got.code != 0 || got.stdout != "guarded" {
			t.Fatalf("open = %+v", got)
		}
	})

	t.Run("wrong passphrase file", func(t *testing.T) {
		right := writeFile(t, "pass", "right")
		wrong := writeFile(t, "pass", "wrong")
		link := create(t, a, invocation{stdin: "guarded"}, "--passphrase-file", right)
		got := run(t, invocation{stdin: link, terminal: &terminal{answers: []string{"right"}}}, "open", "--passphrase-file", wrong)
		if got.code != 0 || got.stdout != "guarded" {
			t.Fatalf("open with a terminal = %+v", got)
		}
		link = create(t, a, invocation{stdin: "guarded"}, "--passphrase-file", right)
		expect(t, run(t, invocation{stdin: link}, "open", "--passphrase-file", wrong), 1, "so it is lost")
	})

	t.Run("passphrase that is not expected", func(t *testing.T) {
		link := create(t, a, invocation{stdin: "guarded"}, "--passphrase-file", writeFile(t, "pass", "x"))
		path := filepath.Join(t.TempDir(), "out")
		expect(t, run(t, invocation{stdin: link}, "open", "--no-passphrase", "--output", path), 1, "so it is lost")
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the empty file of --output is still there: %v", err)
		}
	})

	t.Run("address from the environment", func(t *testing.T) {
		got := run(t, invocation{stdin: "x", env: map[string]string{"BURNLINK_SERVER": a.url}}, "create", "--locale", "de-DE", "--lifetime", "1h")
		if got.code != 0 || !strings.HasPrefix(got.stdout, a.url+"/de-DE/s#") {
			t.Fatalf("create = %+v", got)
		}
	})

	t.Run("API on another origin", func(t *testing.T) {
		a := startAPI(t, 1000, true)
		got := run(t, invocation{stdin: "x"}, "create", "--server", "https://app.invalid", "--api-url", a.url)
		if got.code != 0 || !strings.HasPrefix(got.stdout, "https://app.invalid/en-US/s#") {
			t.Fatalf("create = %+v", got)
		}
		opened := run(t, invocation{stdin: got.stdout, env: map[string]string{"BURNLINK_API_URL": a.url}}, "open", "--no-passphrase")
		if opened.code != 0 || opened.stdout != "x" {
			t.Fatalf("open = %+v", opened)
		}
	})
}

// put stores a payload as the store of an older secret holds it and returns its link.
func put(t *testing.T, a *api, number int, ciphertext, key []byte) string {
	t.Helper()
	id := payload.EncodeBase64URL([]byte("stored-secret-" + strconv.Itoa(10+number)))
	if err := a.vault.Put(context.Background(), id, ciphertext, time.Hour); err != nil {
		t.Fatalf("Put: %v", err)
	}
	return a.url + "/en-US/s#" + id + "." + payload.EncodeBase64URL(key)
}

func TestVectorsOpen(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	var file struct {
		Vectors []struct {
			Name, LinkKey, Passphrase, Payload string
			Content                            struct{ Kind, Text, Data string }
		}
	}
	if err := json.Unmarshal([]byte(readFile(t, "../../testdata/format/vectors.json")), &file); err != nil {
		t.Fatalf("vectors: %v", err)
	}
	opened := 0
	for i, v := range file.Vectors {
		key, err := hex.DecodeString(v.LinkKey)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		ciphertext, err := payload.DecodeBase64(v.Payload)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		want := v.Content.Text
		if v.Content.Kind == "file" {
			data, err := payload.DecodeBase64(v.Content.Data)
			if err != nil {
				t.Fatalf("%s: %v", v.Name, err)
			}
			want = string(data)
		} else if v.Content.Kind != "text" {
			continue
		}
		if len(ciphertext) > maxBytes {
			continue
		}
		out := filepath.Join(t.TempDir(), "out")
		args := []string{"open", "--output", out, "--no-passphrase"}
		if v.Passphrase != "" {
			args = []string{"open", "--output", out, "--passphrase-file", writeFile(t, "pass", v.Passphrase)}
		}
		got := run(t, invocation{stdin: put(t, a, i, ciphertext, key)}, args...)
		if got.code != 0 {
			t.Fatalf("%s: %s", v.Name, got.stderr)
		}
		if diff := cmp.Diff(want, readFile(t, out)); diff != "" {
			t.Errorf("%s: %s", v.Name, diff)
		}
		opened++
	}
	if opened < 3 {
		t.Errorf("only %d vectors were opened", opened)
	}
}

// The payloads of the site before burnlink moved here (record 0001).
func TestOldPayloadsOpen(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	for i, name := range []string{"old-burnlink-text", "old-burnlink-text-with-passphrase"} {
		fields := oldPayload(t, name)
		got := run(t, invocation{stdin: put(t, a, i, fields.payload, fields.key), terminal: &terminal{answers: []string{fields.passphrase}}}, "open")
		if got.code != 0 || got.stdout != fields.text {
			t.Errorf("%s: %+v, want %q", name, got, fields.text)
		}
	}
}

func TestNothingIsTakenWhenTheCommandCannotRun(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	link := create(t, a, invocation{stdin: "still there"})
	existing := writeFile(t, "existing", "keep")
	ask := func() *terminal { return &terminal{} }
	for name, tc := range map[string]struct {
		in      invocation
		args    []string
		code    int
		message string
	}{
		"missing passphrase file": {invocation{stdin: link}, []string{"--passphrase-file", "/nonexistent/x"}, 1, "--passphrase-file"},
		"empty passphrase file":   {invocation{stdin: link}, []string{"--passphrase-file", writeFile(t, "p", "\n")}, 2, "empty"},
		"existing output":         {invocation{stdin: link, terminal: ask()}, []string{"--output", existing}, 1, "was not opened"},
		"bad link":                {invocation{stdin: link[:len(link)-1], terminal: ask()}, nil, 1, "not a Burnlink link"},
		"no terminal":             {invocation{stdin: link}, nil, 2, "was not opened"},
		"both passphrase flags":   {invocation{stdin: link}, []string{"--passphrase-file", existing, "--no-passphrase"}, 2, "not both"},
		"bad API address":         {invocation{stdin: link}, []string{"--no-passphrase", "--api-url", ""}, 2, "--api-url"},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, run(t, tc.in, append([]string{"open"}, tc.args...)...), tc.code, tc.message)
		})
	}
	if readFile(t, existing) != "keep" || a.opens.Load() != 0 {
		t.Errorf("the file was changed or the secret opened %d times", a.opens.Load())
	}
	got := run(t, invocation{stdin: link}, "open", "--no-passphrase")
	if got.stdout != "still there" {
		t.Errorf("open = %+v", got)
	}
}

func TestTooManyRequestsKeepsTheSecret(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1)
	link := create(t, a, invocation{stdin: "x"})
	expect(t, run(t, invocation{stdin: link}, "open", "--no-passphrase"), 1, "too many requests. The secret was not opened")
	id, _, _ := strings.Cut(link[strings.Index(link, "#")+1:], ".")
	if there, err := a.vault.Exists(context.Background(), id); err != nil || !there {
		t.Errorf("the secret is gone: %v", err)
	}
	expect(t, run(t, invocation{stdin: "y"}, "create", "--server", a.url), 1, "No link was made")
}

func TestReceivedFileNames(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	codec, err := payload.New()
	if err != nil {
		t.Fatalf("payload.New: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "taken.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	for i, tc := range []struct{ sent, saved string }{
		{"../x", "_x"},
		{".bashrc", "bashrc"},
		{"taken.txt", "taken-1.txt"},
		{"taken.txt", "taken-2.txt"},
		{"..", "secret"},
		{"a\u202eb\x1b[2J\u009b<c>:d", "ab_[2J__c__d"},
		{strings.Repeat("ä", 500), strings.Repeat("ä", 100)},
	} {
		key := make([]byte, codec.KeyBytes())
		ciphertext, err := codec.Encrypt(payload.Content{Kind: payload.KindFile, Name: tc.sent, Data: []byte("sent")}, key, "")
		if err != nil {
			t.Fatalf("Encrypt: %v", err)
		}
		got := run(t, invocation{stdin: put(t, a, i, ciphertext, key), dir: dir}, "open", "--no-passphrase")
		if got.code != 0 || got.stderr != "Saved "+filepath.Join(dir, tc.saved)+"\n" {
			t.Errorf("%q: %+v, want %q", tc.sent, got, tc.saved)
		}
	}
	if readFile(t, filepath.Join(dir, "taken.txt")) != "mine" {
		t.Error("a file was overwritten")
	}
}

func TestFileGoesToATemporaryFileWhenTheDirectoryCannotBeWritten(t *testing.T) {
	a := newAPI(t, 1000)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	link := create(t, a, invocation{}, "--file", writeFile(t, "report.pdf", "kept"))
	got := run(t, invocation{stdin: link, dir: filepath.Join(temp, "missing")}, "open", "--no-passphrase")
	expect(t, got, 0, "Cannot write to the current directory. Saved "+temp)
	_, path, _ := strings.Cut(strings.TrimSpace(got.stderr), "Saved ")
	if readFile(t, path) != "kept" {
		t.Errorf("content of %s", path)
	}
}

func TestControlCharacters(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	const text = "a\tb\n\x1b]0;x\x07\r\u202e\u009b"
	link := create(t, a, invocation{stdin: text})
	shown := run(t, invocation{stdin: link, stdoutTerminal: true}, "open", "--no-passphrase")
	if want := "a\tb\n\\u001b]0;x\\u0007\\u000d\\u202e\\u009b"; shown.stdout != want {
		t.Errorf("on a terminal: %q, want %q", shown.stdout, want)
	}
	if !strings.Contains(shown.stderr, "shown as") {
		t.Errorf("standard error = %q", shown.stderr)
	}
	link = create(t, a, invocation{stdin: text})
	if piped := run(t, invocation{stdin: link}, "open", "--no-passphrase"); piped.stdout != text {
		t.Errorf("through a pipe: %q", piped.stdout)
	}
}

func TestCreateRefuses(t *testing.T) {
	t.Parallel()
	a := newAPI(t, 1000)
	for name, tc := range map[string]struct {
		in      invocation
		args    []string
		code    int
		message string
	}{
		"empty":                   {invocation{}, nil, 1, "empty"},
		"empty file":              {invocation{}, []string{"--file", writeFile(t, "e", "")}, 1, "empty"},
		"not UTF-8":               {invocation{stdin: "\xff"}, nil, 1, "--file"},
		"input over the limit":    {invocation{stdin: strings.Repeat("x", maxBytes+1)}, nil, 1, "too large"},
		"payload over the limit":  {invocation{stdin: strings.Repeat("x", maxBytes-10)}, nil, 1, "too large"},
		"missing file":            {invocation{}, []string{"--file", "/nonexistent/x"}, 1, "--file"},
		"lifetime too short":      {invocation{stdin: "x"}, []string{"--lifetime", "30s"}, 2, "limits"},
		"lifetime too long":       {invocation{stdin: "x"}, []string{"--lifetime", "8d"}, 2, "limits"},
		"lifetime not a duration": {invocation{stdin: "x"}, []string{"--lifetime", "soon"}, 2, "--lifetime"},
		"lifetime with fraction":  {invocation{stdin: "x"}, []string{"--lifetime", "90500ms"}, 2, "--lifetime"},
		"locale":                  {invocation{stdin: "x"}, []string{"--locale", "fr-FR"}, 2, "--locale"},
		"empty passphrase":        {invocation{stdin: "x", terminal: &terminal{answers: []string{""}}}, []string{"--passphrase"}, 2, "empty"},
		"passphrases differ":      {invocation{stdin: "x", terminal: &terminal{answers: []string{"a", "b"}}}, []string{"--passphrase"}, 1, "differ"},
		"passphrase, no terminal": {invocation{stdin: "x"}, []string{"--passphrase"}, 2, "--passphrase-file"},
		"both passphrase flags":   {invocation{stdin: "x", terminal: &terminal{}}, []string{"--passphrase", "--passphrase-file", "x"}, 2, "not both"},
		"empty passphrase file":   {invocation{stdin: "x"}, []string{"--passphrase-file", writeFile(t, "p", "")}, 2, "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			got := run(t, tc.in, append([]string{"create", "--server", a.url}, tc.args...)...)
			expect(t, got, tc.code, tc.message)
			if got.stdout != "" {
				t.Errorf("standard output = %q", got.stdout)
			}
		})
	}
}

func TestWrongUse(t *testing.T) {
	t.Parallel()
	const link = "https://burnlink.de/en-US/s#AAAAAAAAAAAAAAAAAAAAAA.AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	const key = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	lines := [][]string{
		{link},
		{"--" + link},
		{"--unknown"},
		{"help", link},
		{"help", "open", link},
		{"__complete", link},
		{"__completeNoDesc", "open", link},
		{"completion"},
	}
	for _, command := range []string{"create", "open", "version"} {
		lines = append(lines,
			[]string{command, link},
			[]string{command, "--unknown"},
			[]string{command, "--" + link},
			[]string{command, "--help=" + link},
		)
	}
	lines = append(lines,
		[]string{"open", "--no-passphrase=" + link},
		[]string{"open", "--passphrase-file"},
		[]string{"create", "--passphrase=" + link},
		[]string{"create", "--server", link},
		[]string{"create", "--lifetime", link},
		[]string{"create", "--locale", link},
	)
	for _, args := range lines {
		got := run(t, invocation{stdin: "x"}, args...)
		if got.code != 2 {
			t.Errorf("%q: exit %d, %q", args, got.code, got.stderr)
		}
		if strings.Contains(got.stdout+got.stderr, key) {
			t.Errorf("%q repeats the link: %q", args, got.stdout+got.stderr)
		}
	}
	// A link where a path belongs fails, and is not repeated either.
	for _, args := range [][]string{
		{"create", "--file", link},
		{"create", "--passphrase-file", link},
		{"open", "--passphrase-file", link},
	} {
		got := run(t, invocation{stdin: link}, args...)
		if got.code != 1 || strings.Contains(got.stdout+got.stderr, key) {
			t.Errorf("%q: exit %d, %q", args, got.code, got.stderr)
		}
	}
}

func TestVersionAndHelp(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if got := run(t, invocation{}, args...); got.code != 0 || got.stdout != "burnlink 1.2.3 (abc)\n" {
			t.Errorf("%q: %+v", args, got)
		}
	}
	for _, args := range [][]string{{}, {"help"}, {"help", "open"}, {"create", "--help"}} {
		if got := run(t, invocation{}, args...); got.code != 0 || !strings.Contains(got.stdout, "Usage:") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

type old struct {
	payload, key     []byte
	passphrase, text string
}

// oldPayload reads a fixture with the key and the passphrase that
// internal/payload/payload_test.go gives it.
func oldPayload(t *testing.T, name string) old {
	t.Helper()
	o := old{payload: []byte(readFile(t, "../../testdata/format/"+name+".v1")), key: make([]byte, 32)}
	withPassphrase := strings.HasSuffix(name, "passphrase")
	for i := range o.key {
		o.key[i] = byte(i) //nolint:gosec // i is below 32.
		if withPassphrase {
			o.key[i] = byte(31 - i) //nolint:gosec // i is below 32.
		}
	}
	o.text = "a secret the predecessor already sent"
	if withPassphrase {
		o.passphrase, o.text = "correct horse battery staple", "a secret that needed a passphrase"
	}
	return o
}

func TestDocumentedFlags(t *testing.T) {
	t.Parallel()
	// Each example starts a section with its command. Compare its rows with Cobra's help.
	row := regexp.MustCompile("(?m)^\\| `(--[a-z-]+)` \\|")
	for _, command := range []string{"create", "open"} {
		help := run(t, invocation{}, "help", command)
		if help.code != 0 {
			t.Fatalf("help %s: exit %d", command, help.code)
		}
		var want []string
		for line := range strings.SplitSeq(help.stdout, "\n") {
			if fields := strings.Fields(line); len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
				want = append(want, fields[0])
			}
		}
		slices.Sort(want)
		for _, path := range []string{"04.reference/6.command-line.md", "de/04.reference/6.command-line.md"} {
			data, err := fs.ReadFile(os.DirFS("../../docs"), path)
			if err != nil {
				t.Fatal(err)
			}
			_, section, ok := strings.Cut(string(data), "\n```sh\nburnlink "+command)
			if !ok {
				t.Fatalf("%s: missing %s example", path, command)
			}
			section, _, _ = strings.Cut(section, "\n## ")
			var got []string
			for _, match := range row.FindAllStringSubmatch(section, -1) {
				got = append(got, match[1])
			}
			slices.Sort(got)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("%s %s flags (-help +docs):\n%s", path, command, diff)
			}
		}
	}
}
