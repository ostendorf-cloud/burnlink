// SPDX-License-Identifier: Apache-2.0

package client_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ostendorf-cloud/burnlink/internal/client"
)

const secretID = "c2VjcmV0LWlkLTAxMjM0NQ" //nolint:gosec // A made up id, it opens nothing.

func newClient(t *testing.T, address string) *client.Client {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return client.New(client.APIAt(u, u))
}

func checkSilent(t *testing.T, err error, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	for _, part := range []string{secretID, encodedKey, "/secrets/"} {
		if strings.Contains(err.Error(), part) {
			t.Errorf("the error repeats the request: %v", err)
		}
	}
}

func TestOpenFailures(t *testing.T) {
	t.Parallel()
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    error
	}{
		"not available": {answer(404, `{"code":"not_found"}`), client.ErrNotAvailable},
		"other 404":     {answer(404, "not found"), client.ErrNotBurnlink},
		"rate limited":  {answer(429, "slow down"), client.ErrRateLimited},
		"internal":      {answer(500, `{"code":"internal","detail":"`+secretID+`"}`), client.ErrRejected},
		"unknown code":  {answer(500, `{"code":"`+secretID+`"}`), client.ErrNotBurnlink},
		"not JSON":      {answer(200, "<html>"), client.ErrNotBurnlink},
		"empty":         {answer(200, "{}"), client.ErrNotBurnlink},
		"cut off": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "{")
		}, client.ErrConnectionLost},
		"no answer": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, client.ErrConnectionLost},
		"bad redirect": {func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "://"+r.URL.Path)
			w.WriteHeader(http.StatusFound)
		}, client.ErrNotBurnlink},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(tc.handler)
			t.Cleanup(server.Close)
			_, err := newClient(t, server.URL).Open(context.Background(), secretID)
			checkSilent(t, err, tc.want)
		})
	}
}

func TestNoRedirectIsFollowed(t *testing.T) {
	t.Parallel()
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	t.Cleanup(target.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect) //nolint:gosec // The test needs a redirect.
	}))
	t.Cleanup(server.Close)

	_, err := newClient(t, server.URL).Open(context.Background(), secretID)
	checkSilent(t, err, client.ErrNotBurnlink)
	if followed.Load() {
		t.Error("the redirect was followed")
	}
}

func TestNoConnection(t *testing.T) {
	t.Parallel()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	address := "http://" + listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	_, err = newClient(t, address).Open(context.Background(), secretID)
	checkSilent(t, err, client.ErrNoConnection)
}

func TestOpenSendsAnEmptyObjectAndNoOrigin(t *testing.T) {
	t.Parallel()
	got := make(chan []string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- []string{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.Header.Get("Origin"), string(body)}
		_, _ = io.WriteString(w, `{"ciphertext":"AQID"}`)
	}))
	t.Cleanup(server.Close)

	ciphertext, err := newClient(t, server.URL).Open(context.Background(), secretID)
	if err != nil || string(ciphertext) != "\x01\x02\x03" {
		t.Fatalf("Open = %v, %v", ciphertext, err)
	}
	want := "POST /api/v1/secrets/" + secretID + "/open application/json  {}"
	if request := strings.Join(<-got, " "); request != want {
		t.Errorf("request = %q, want %q", request, want)
	}
}

func TestAPIAt(t *testing.T) {
	t.Parallel()
	got := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.URL.Path
		_, _ = io.WriteString(w, `{"ciphertext":"AQID"}`)
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]string{
		server.URL:                 "/api/v1/secrets/",
		server.URL + "/app":        "/api/v1/secrets/",
		"https://" + address.Host:  "/v1/secrets/",
		"https://burnlink.example": "/v1/secrets/",
		"http://localhost:1":       "/v1/secrets/",
	} {
		p, err := url.Parse(page)
		if err != nil {
			t.Fatal(err)
		}
		api := client.APIAt(p, address)
		if api.Host() != address.Host {
			t.Errorf("Host = %q, want %q", api.Host(), address.Host)
		}
		if _, err := client.New(api).Open(t.Context(), secretID); err != nil {
			t.Fatalf("Open: %v", err)
		}
		if path := <-got; path != want+secretID+"/open" {
			t.Errorf("page %s: path = %q, want %q below it", page, path, want)
		}
	}
}

// Two spellings of one origin are the same host.
func TestDiscoverAPIKnowsThePageByAnotherSpelling(t *testing.T) {
	t.Parallel()
	var settings string
	paths := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/config.json" {
			_, _ = io.WriteString(w, settings)
			return
		}
		paths <- r.URL.Path
		_, _ = io.WriteString(w, `{"ciphertext":"AQID"}`)
	}))
	t.Cleanup(server.Close)
	_, port, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	page, err := client.ParseServer("http://localhost:" + port)
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"http://LOCALHOST:" + port + "/": "/api/v1/secrets/" + secretID + "/open",
		"http://127.0.0.1:" + port:       "/v1/secrets/" + secretID + "/open",
	} {
		settings = `{"api_url":"` + address + `"}`
		api, err := client.DiscoverAPI(t.Context(), page)
		if err != nil {
			t.Fatalf("DiscoverAPI: %v", err)
		}
		if _, err := client.New(api).Open(t.Context(), secretID); err != nil {
			t.Fatalf("Open: %v", err)
		}
		if got := <-paths; got != want {
			t.Errorf("%s: path = %q, want %q", address, got, want)
		}
	}
}

func TestServiceName(t *testing.T) {
	for err, want := range map[error]string{
		client.ErrNotBurnlink: "the answer is not from a Burnlink API",
		client.ErrLink:        "this is not a Burnlink link. Use the link exactly as it was shared, including everything after the #",
	} {
		if err.Error() != want {
			t.Errorf("got %q, want %q", err, want)
		}
	}
}
