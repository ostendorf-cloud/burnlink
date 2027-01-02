// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// page is the host of the web app. It answers every request with answer and never the API.
type page struct {
	url      string
	requests recorder
	headers  http.Header
}

func newPage(t *testing.T, answer http.HandlerFunc) *page {
	t.Helper()
	p := &page{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.requests.add(r)
		p.headers = r.Header.Clone()
		answer(w, r)
	}))
	t.Cleanup(server.Close)
	p.url = server.URL
	return p
}

func settings(content string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, content)
	}
}

func hostOf(t *testing.T, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

func expectRequests(t *testing.T, who string, r *recorder, want ...string) {
	t.Helper()
	if diff := cmp.Diff(want, r.take()); diff != "" {
		t.Errorf("requests to %s (-want +got):\n%s", who, diff)
	}
}

var linkID = regexp.MustCompile("#([^.]+)[.]")

func TestTheAPIOnAHostOfItsOwn(t *testing.T) {
	t.Parallel()
	a := startAPI(t, 1000, true)
	// The settings of a real page hold more than the address.
	p := newPage(t, settings(fmt.Sprintf(`{"api_url":%q,"docs_url":"https://docs.example.com","operator_name":"Example Operator"}`, a.url)))

	// The page below a path has its settings at the root of the host.
	created := run(t, invocation{stdin: "split"}, "create", "--server", p.url+"/app")
	if created.code != 0 || !strings.HasPrefix(created.stdout, p.url+"/app/en-US/s#") {
		t.Fatalf("create = %+v", created)
	}
	expectRequests(t, "the page", &p.requests, "GET /config.json")
	expectRequests(t, "the API", &a.requests, "GET /v1/config", "POST /v1/secrets")

	opened := run(t, invocation{stdin: created.stdout}, "open", "--no-passphrase")
	if opened.code != 0 || opened.stdout != "split" {
		t.Fatalf("open = %+v", opened)
	}
	id := linkID.FindStringSubmatch(created.stdout)[1]
	expectRequests(t, "the page", &p.requests, "GET /config.json")
	expectRequests(t, "the API", &a.requests, "POST /v1/secrets/"+id+"/open")
	if p.headers.Get("User-Agent") != "burnlink-cli" || p.headers.Get("Referer") != "" || p.headers.Get("Content-Type") != "" {
		t.Errorf("headers of the request for the settings = %v", p.headers)
	}

	again := run(t, invocation{stdin: created.stdout}, "open", "--no-passphrase")
	expect(t, again, 1, "API at "+hostOf(t, a.url)+": the secret is not available")
	expectRequests(t, "the API", &a.requests, "POST /v1/secrets/"+id+"/open")
}

func TestTheAPIOnTheHostOfThePage(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"no address":    `{"operator_name":"Example Operator"}`,
		"empty address": `{"api_url":""}`,
		"another case":  `{"API_URL":"https://other.example.com"}`,
		"its own":       "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t, 1000)
			a.settings = content
			if content == "" {
				a.settings = fmt.Sprintf(`{"api_url":%q}`, a.url+"/")
			}

			created := run(t, invocation{stdin: "shared"}, "create", "--server", a.url)
			if created.code != 0 {
				t.Fatalf("create = %+v", created)
			}
			expectRequests(t, "the host", &a.requests, "GET /config.json", "GET /api/v1/config", "POST /api/v1/secrets")
			opened := run(t, invocation{stdin: created.stdout}, "open", "--no-passphrase")
			if opened.code != 0 || opened.stdout != "shared" {
				t.Fatalf("open = %+v", opened)
			}
			id := linkID.FindStringSubmatch(created.stdout)[1]
			expectRequests(t, "the host", &a.requests, "GET /config.json", "POST /api/v1/secrets/"+id+"/open")
		})
	}
}

func TestANamedAPISkipsThePage(t *testing.T) {
	t.Parallel()
	own, shared := startAPI(t, 1000, true), newAPI(t, 1000)
	for name, tc := range map[string]struct {
		api  *api
		path string
		env  map[string]string
		args []string
		// server is the page. Empty is a page that is another host.
		server string
	}{
		"flag":                   {own, "/v1", nil, []string{"--api-url", own.url}, ""},
		"variable":               {own, "/v1", map[string]string{"BURNLINK_API_URL": own.url}, nil, ""},
		"flag before variable":   {own, "/v1", map[string]string{"BURNLINK_API_URL": "https://wrong.invalid"}, []string{"--api-url", own.url}, ""},
		"flag with the page":     {shared, "/api/v1", nil, []string{"--api-url", shared.url + "/"}, shared.url},
		"variable with the page": {shared, "/api/v1", map[string]string{"BURNLINK_API_URL": shared.url}, nil, shared.url},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPage(t, settings(`{"api_url":"https://wrong.invalid"}`))
			server := tc.server
			if server == "" {
				server = p.url
			}
			created := run(t, invocation{stdin: "named", env: tc.env}, append([]string{"create", "--server", server}, tc.args...)...)
			if created.code != 0 || !strings.HasPrefix(created.stdout, server+"/en-US/s#") {
				t.Fatalf("create = %+v", created)
			}
			opened := run(t, invocation{stdin: created.stdout, env: tc.env}, append([]string{"open", "--no-passphrase"}, tc.args...)...)
			if opened.code != 0 || opened.stdout != "named" {
				t.Fatalf("open = %+v", opened)
			}
			id := linkID.FindStringSubmatch(created.stdout)[1]
			expectRequests(t, "the page", &p.requests)
			expectRequests(t, "the API", &tc.api.requests,
				"GET "+tc.path+"/config", "POST "+tc.path+"/secrets", "POST "+tc.path+"/secrets/"+id+"/open")
		})
	}
}

func TestUnusableSettingsSendNothingToTheAPI(t *testing.T) {
	t.Parallel()
	a := startAPI(t, 1000, true)
	link := run(t, invocation{stdin: "still there"}, "create", "--server", "https://app.invalid", "--api-url", a.url).stdout
	if link == "" {
		t.Fatal("no link")
	}
	_, fragment, _ := strings.Cut(strings.TrimSpace(link), "#")
	id, key, _ := strings.Cut(fragment, ".")
	a.requests.take()

	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = fmt.Fprintf(w, `{"api_url":%q}`, a.url)
		}
	}
	for name, tc := range map[string]struct {
		answer  http.HandlerFunc
		message string
	}{
		"redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, a.url+"/config.json", http.StatusFound)
		}, "redirect"},
		"not found":       {status(http.StatusNotFound), "HTTP status 404"},
		"server error":    {status(http.StatusInternalServerError), "HTTP status 500"},
		"another success": {status(http.StatusAccepted), "HTTP status 202"},
		"too large":       {settings(`{"x":"` + strings.Repeat("x", 64<<10) + `"}`), "too large"},
		"cut off": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "{")
		}, "connection was lost"},
		"no answer":        {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, "connection was lost"},
		"a page":           {settings("<html>marker</html>"), "not a JSON object"},
		"empty":            {settings(""), "not a JSON object"},
		"list":             {settings("[]"), "not a JSON object"},
		"null":             {settings("null"), "not a JSON object"},
		"more than one":    {settings("{}{}"), "not a JSON object"},
		"address a number": {settings(`{"api_url":1}`), "api_url"},
		"address null":     {settings(`{"api_url":null}`), "api_url"},
		"plain http":       {settings(`{"api_url":"http://marker.example.com"}`), "api_url"},
		"path":             {settings(fmt.Sprintf(`{"api_url":%q}`, a.url+"/marker")), "api_url"},
		"query":            {settings(fmt.Sprintf(`{"api_url":%q}`, a.url+"?marker")), "api_url"},
		"fragment":         {settings(fmt.Sprintf(`{"api_url":%q}`, a.url+"#marker")), "api_url"},
		"credentials":      {settings(`{"api_url":"https://marker:x@api.example.com"}`), "api_url"},
		"other scheme":     {settings(`{"api_url":"ftp://localhost"}`), "api_url"},
		"white space":      {settings(`{"api_url":" "}`), "api_url"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPage(t, tc.answer)
			check := func(got result, unchanged string) {
				t.Helper()
				expect(t, got, 1, "cannot ask the page at "+hostOf(t, p.url)+" for its API: ")
				for _, want := range []string{tc.message, unchanged, "--api-url"} {
					if !strings.Contains(got.stderr, want) {
						t.Errorf("standard error lacks %q: %q", want, got.stderr)
					}
				}
				for _, part := range []string{id, key, "marker", "the text"} {
					if strings.Contains(got.stdout+got.stderr, part) {
						t.Errorf("the output holds %q: %q", part, got.stdout+got.stderr)
					}
				}
				expectRequests(t, "the page", &p.requests, "GET /config.json")
			}
			output := filepath.Join(t.TempDir(), "out")
			check(run(t, invocation{stdin: p.url + "/en-US/s#" + fragment}, "open", "--no-passphrase", "--output", output), "The secret was not opened")
			if _, err := os.Stat(output); err == nil {
				t.Error("the empty file of --output is still there")
			}
			check(run(t, invocation{stdin: "the text"}, "create", "--server", p.url), "No link was made")
			expectRequests(t, "the API", &a.requests)
		})
	}

	opened := run(t, invocation{stdin: link}, "open", "--no-passphrase", "--api-url", a.url)
	if opened.code != 0 || opened.stdout != "still there" {
		t.Errorf("open afterwards = %+v", opened)
	}
}

// After the call that takes the secret there is no second try, neither there nor on the page.
func TestAFailedOpenIsNotTriedElsewhere(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]http.HandlerFunc{
		"refused":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"no answer": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			broken := newPage(t, answer)
			p := newPage(t, settings(fmt.Sprintf(`{"api_url":%q}`, broken.url)))
			link := p.url + "/en-US/s#AAAAAAAAAAAAAAAAAAAAAA.AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
			expect(t, run(t, invocation{stdin: link}, "open", "--no-passphrase"), 1, "API at "+hostOf(t, broken.url)+": ")
			expectRequests(t, "the page", &p.requests, "GET /config.json")
			expectRequests(t, "the API", &broken.requests, "POST /v1/secrets/AAAAAAAAAAAAAAAAAAAAAA/open")
		})
	}
}

// Every mistake the program can see by itself comes before the first request.
func TestALocalMistakeAsksNoPage(t *testing.T) {
	t.Parallel()
	p := newPage(t, settings("{}"))
	link := p.url + "/en-US/s#AAAAAAAAAAAAAAAAAAAAAA.AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	existing := writeFile(t, "existing", "keep")
	expect(t, run(t, invocation{stdin: link}, "open"), 2, "no terminal")
	expect(t, run(t, invocation{stdin: link}, "open", "--no-passphrase", "--output", existing), 1, "--output")
	expect(t, run(t, invocation{stdin: link}, "open", "--no-passphrase", "--api-url", "https://api.example.com/v1"), 2, "--api-url")
	expect(t, run(t, invocation{stdin: "x"}, "create", "--server", p.url, "--passphrase-file", "/nonexistent/x"), 1, "--passphrase-file")
	expectRequests(t, "the page", &p.requests)
}
