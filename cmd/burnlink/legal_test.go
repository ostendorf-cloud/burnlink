// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ostendorf-cloud/govue/operator"

	"github.com/ostendorf-cloud/burnlink/internal/config"
)

func getPath(t *testing.T, h http.Handler, path string, opts ...reqOpt) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func publicHandler(t *testing.T) http.Handler {
	t.Helper()
	h, err := buildHandler(testLogger(), testConfig(t), testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}
	return h
}

func TestLegalAliasesRedirectToTheMatchingLocalePage(t *testing.T) {
	h := publicHandler(t)
	tests := []struct {
		path string
		opts []reqOpt
		want string
	}{
		{"/impressum", nil, "/de/imprint"},
		{"/datenschutz", nil, "/de/privacy"},
		{"/datenschutzerklaerung", nil, "/de/privacy"},
		// A German alias is German whatever the visitor's header says.
		{"/impressum", []reqOpt{header("Accept-Language", "en")}, "/de/imprint"},
		{"/imprint", []reqOpt{header("Accept-Language", "en")}, "/en/imprint"},
		{"/privacy", []reqOpt{header("Accept-Language", "en")}, "/en/privacy"},
		{"/imprint", []reqOpt{header("Accept-Language", "de")}, "/de/imprint"},
		{"/privacy", nil, "/de/privacy"},
	}
	for _, tt := range tests {
		rec := getPath(t, h, tt.path, tt.opts...)
		if rec.Code != http.StatusFound {
			t.Errorf("GET %s = %d, want 302", tt.path, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != tt.want {
			t.Errorf("GET %s Location = %q, want %q", tt.path, got, tt.want)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s Cache-Control = %q, want no-store", tt.path, got)
		}
	}
}

func TestLegalPagesAreServedInBothLanguages(t *testing.T) {
	h := publicHandler(t)
	for _, tt := range []struct{ path, lang, text, imprint, privacy string }{
		{"/de/imprint", `lang="de"`, "Impressum", `href="/de/imprint"`, `href="/de/privacy"`},
		{"/en/imprint", `lang="en"`, "Imprint", `href="/en/imprint"`, `href="/en/privacy"`},
		{"/de/privacy", `lang="de"`, "Datenschutz", `href="/de/imprint"`, `href="/de/privacy"`},
		{"/en/privacy", `lang="en"`, "Visitor statistics with Umami", `href="/en/imprint"`, `href="/en/privacy"`},
	} {
		rec := getPath(t, h, tt.path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", tt.path, rec.Code)
		}
		body := rec.Body.String()
		// The footer links the pages of the page's own language.
		for _, want := range []string{tt.lang, tt.text, tt.imprint, tt.privacy} {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s misses %q", tt.path, want)
			}
		}
	}
}

func TestSiteWithoutTermsHasNoTermsRoute(t *testing.T) {
	h := publicHandler(t)
	for _, path := range []string{"/terms", "/agb", "/de/terms", "/en/terms"} {
		if rec := getPath(t, h, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404: the site has no terms", path, rec.Code)
		}
	}
}

func TestLegalPagesRejectOtherMethodsAndTrailingSlash(t *testing.T) {
	h := publicHandler(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/impressum", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /impressum = %d, want 405", rec.Code)
	}
	if rec := getPath(t, h, "/de/imprint/"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /de/imprint/ = %d, want 404", rec.Code)
	}
}

func TestAnalyticsCountsALegalPageAndNoAlias(t *testing.T) {
	c := newCounting(t, newUmamiStub(t, nil))

	for _, path := range []string{"/impressum", "/datenschutz", "/datenschutzerklaerung", "/imprint", "/privacy"} {
		if rec := c.get(t, path); rec.Code != http.StatusFound {
			t.Fatalf("GET %s = %d, want 302", path, rec.Code)
		}
	}
	if got := c.flushed(t); len(got) != 0 {
		t.Fatalf("a redirect alias was counted: %v", got)
	}

	c = newCounting(t, newUmamiStub(t, nil))
	if rec := c.get(t, "/de/privacy"); rec.Code != http.StatusOK {
		t.Fatalf("GET /de/privacy = %d, want 200", rec.Code)
	}
	got := c.flushed(t)
	if len(got) != 1 || payloadOf(t, got[0])["url"] != "/de/privacy" {
		t.Fatalf("reported %v, want exactly /de/privacy", got)
	}
}

// operatorMeta returns the content of the operator meta tag of a served page, still escaped for
// the attribute, and whether the page has one.
func operatorMeta(body string) (string, bool) {
	_, rest, ok := strings.Cut(body, `<meta name="operator" content="`)
	if !ok {
		return "", false
	}
	content, _, ok := strings.Cut(rest, `">`)
	return content, ok
}

func fixtureOperatorValue(t *testing.T, overrides map[string]string) operator.Operator {
	t.Helper()
	op, err := operator.Load(func(key string) string {
		if v, ok := overrides[key]; ok {
			return v
		}
		return fixtureOperator[key]
	})
	if err != nil {
		t.Fatalf("operator.Load() error = %v", err)
	}
	return op
}

func TestLegalPagesCarryTheInjectedOperator(t *testing.T) {
	h := publicHandler(t)
	for _, path := range []string{"/de/imprint", "/en/imprint", "/de/privacy", "/en/privacy"} {
		body := getPath(t, h, path).Body.String()
		if strings.Contains(body, operatorPlaceholder) {
			t.Errorf("GET %s still holds the placeholder", path)
		}
		meta, ok := operatorMeta(body)
		if !ok {
			t.Fatalf("GET %s has no operator meta tag", path)
		}
		// The attribute is HTML escaped, the value inside is JSON.
		decoded := html.UnescapeString(meta)
		var got map[string]string
		if err := json.Unmarshal([]byte(decoded), &got); err != nil {
			t.Fatalf("GET %s operator tag %q is no JSON object: %v", path, meta, err)
		}
		if got["name"] != fixtureOperator["OPERATOR_NAME"] || got["email"] != fixtureOperator["OPERATOR_EMAIL"] {
			t.Errorf("GET %s operator = %v, want the fixture operator", path, got)
		}
	}
}

func TestLegalPagesEscapeTheOperator(t *testing.T) {
	// A value that would end the attribute or open a tag if it were written raw.
	hostile := `Hostile "Co" & <script>alert(1)</script>`
	h := siteHandlerWith(t, "", map[string]string{"OPERATOR_NAME": hostile})
	body := getPath(t, h, "/de/imprint").Body.String()

	meta, ok := operatorMeta(body)
	if !ok {
		t.Fatal("the page has no operator meta tag")
	}
	for _, raw := range []string{`"`, "<", ">"} {
		if strings.Contains(meta, raw) {
			t.Errorf("operator meta content holds an unescaped %q: %s", raw, meta)
		}
	}
	if strings.Contains(body, "<script>alert(1)") {
		t.Error("the page holds the hostile value as markup")
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(html.UnescapeString(meta)), &got); err != nil {
		t.Fatalf("operator tag is no JSON object: %v", err)
	}
	if got["name"] != hostile {
		t.Errorf("operator name = %q, want %q", got["name"], hostile)
	}
}

func TestMountLegalInjectsTheOperatorIntoEveryPage(t *testing.T) {
	dist := builtPages()
	mux := http.NewServeMux()
	site := &url.URL{Scheme: "https", Host: "burnlink.de"}
	if err := mountLegal(mux, dist, site, fixtureOperatorValue(t, nil)); err != nil {
		t.Fatalf("mountLegal() error = %v", err)
	}
	for _, path := range []string{"/de/imprint", "/de/privacy", "/en/imprint", "/en/privacy"} {
		body := getPath(t, mux, path).Body.String()
		if strings.Contains(body, operatorPlaceholder) || !strings.Contains(body, fixtureOperator["OPERATOR_NAME"]) {
			t.Errorf("GET %s = %q, want the operator written over the placeholder", path, body)
		}
	}
}

func TestMountLegalRefusesAPageWithoutThePlaceholder(t *testing.T) {
	dist := builtPages()
	dist["en/privacy/index.html"] = &fstest.MapFile{Data: []byte("<html>no operator tag</html>")}
	site := &url.URL{Scheme: "https", Host: "burnlink.de"}
	if err := mountLegal(http.NewServeMux(), dist, site, fixtureOperatorValue(t, nil)); err == nil {
		t.Fatal("mountLegal() error = nil, want a refusal: a page would be served without its operator")
	}
}

func TestMountLegalRefusesAPageWithoutAToken(t *testing.T) {
	dist := builtPages()
	dist["en/privacy/index.html"] = &fstest.MapFile{
		Data: []byte(`<html><head><meta name="operator" content="` + operatorPlaceholder + `"></head></html>`),
	}
	site := &url.URL{Scheme: "https", Host: "burnlink.de"}
	if err := mountLegal(http.NewServeMux(), dist, site, fixtureOperatorValue(t, nil)); err == nil {
		t.Fatal("mountLegal() error = nil, want a refusal: a page without a token shows no operator without JavaScript")
	}
}

var (
	scriptBlocks = regexp.MustCompile(`(?s)<script\b.*?</script>`)
	metaTags     = regexp.MustCompile(`<meta\b[^>]*>`)
	anyTag       = regexp.MustCompile(`<[^>]*>`)
)

// textWithoutScripts is what a visitor without JavaScript reads: the page with every script
// block, meta tag and tag removed, entities decoded and whitespace collapsed. The operator meta
// tag is removed so a pass cannot come from the JSON the browser render reads.
func textWithoutScripts(body string) string {
	body = scriptBlocks.ReplaceAllString(body, " ")
	body = metaTags.ReplaceAllString(body, " ")
	body = anyTag.ReplaceAllString(body, " ")
	return strings.Join(strings.Fields(html.UnescapeString(body)), " ")
}

func TestLegalPagesNameTheOperatorWithoutJavaScript(t *testing.T) {
	h := publicHandler(t)
	for _, path := range []string{"/de/imprint", "/en/imprint", "/de/privacy", "/en/privacy"} {
		text := textWithoutScripts(getPath(t, h, path).Body.String())
		for _, want := range []string{
			fixtureOperator["OPERATOR_NAME"],
			fixtureOperator["OPERATOR_STREET"],
			fixtureOperator["OPERATOR_POSTAL_CODE"] + " " + fixtureOperator["OPERATOR_CITY"],
			fixtureOperator["OPERATOR_COUNTRY"],
			fixtureOperator["OPERATOR_PHONE"],
			fixtureOperator["OPERATOR_EMAIL"],
		} {
			if !strings.Contains(text, want) {
				t.Errorf("GET %s without scripts misses %q", path, want)
			}
		}
		if strings.Contains(text, "__GOVUE_OPERATOR_") {
			t.Errorf("GET %s still holds an operator token", path)
		}
	}
	// The imprint prints the VAT ID, the privacy page does not.
	for _, path := range []string{"/de/imprint", "/en/imprint"} {
		text := textWithoutScripts(getPath(t, h, path).Body.String())
		if !strings.Contains(text, fixtureOperator["OPERATOR_VAT_ID"]) {
			t.Errorf("GET %s without scripts misses the VAT ID", path)
		}
	}
}

func TestLegalPagesLeaveOutUnsetOptionalLinesWithoutJavaScript(t *testing.T) {
	unset := map[string]string{}
	for _, key := range []string{"OPERATOR_COUNTRY", "OPERATOR_PHONE", "OPERATOR_VAT_ID"} {
		unset[key] = ""
	}
	// withOperator falls back to the fixture for an empty value, so build the operator directly.
	op := fixtureOperatorValue(t, unset)
	mux := http.NewServeMux()
	if err := mountLegal(mux, os.DirFS("dist"), &url.URL{Scheme: "https", Host: "burnlink.de"}, op); err != nil {
		t.Fatalf("mountLegal() error = %v", err)
	}
	for _, path := range []string{"/de/imprint", "/en/imprint", "/de/privacy", "/en/privacy"} {
		text := textWithoutScripts(getPath(t, mux, path).Body.String())
		if !strings.Contains(text, fixtureOperator["OPERATOR_NAME"]) {
			t.Errorf("GET %s misses the operator name", path)
		}
		for _, absent := range []string{
			fixtureOperator["OPERATOR_COUNTRY"],
			fixtureOperator["OPERATOR_PHONE"],
			fixtureOperator["OPERATOR_VAT_ID"],
			"Telefon:", "Phone:", "Umsatzsteuer-ID", "VAT ID", "__GOVUE_OPERATOR_",
		} {
			if strings.Contains(text, absent) {
				t.Errorf("GET %s holds %q although the operator sets none", path, absent)
			}
		}
	}
}

func TestMountLegalRefusesAnEmptyOperator(t *testing.T) {
	site := &url.URL{Scheme: "https", Host: "burnlink.de"}
	if err := mountLegal(http.NewServeMux(), builtPages(), site, operator.Operator{}); err == nil {
		t.Fatal("mountLegal() error = nil, want a refusal of the zero operator")
	}
}

// builtPages is a minimal build with the four legal pages, each holding the placeholder and
// the name token of operator.Fill.
func builtPages() fstest.MapFS {
	page := []byte(`<html><head><meta name="operator" content="` + operatorPlaceholder + `"></head>` +
		`<body><p>__GOVUE_OPERATOR_NAME__</p></body></html>`)
	return fstest.MapFS{
		"de/imprint/index.html": {Data: page},
		"de/privacy/index.html": {Data: page},
		"en/imprint/index.html": {Data: page},
		"en/privacy/index.html": {Data: page},
		"robots.txt":            {Data: []byte("x")},
		"sitemap.xml":           {Data: []byte("x")},
	}
}

func TestMountLegalFailsWhenABuiltPageIsMissing(t *testing.T) {
	dist := builtPages()
	delete(dist, "en/privacy/index.html")
	site := &url.URL{Scheme: "https", Host: "burnlink.de"}
	if err := mountLegal(http.NewServeMux(), dist, site, fixtureOperatorValue(t, nil)); err == nil || !strings.Contains(err.Error(), "en/privacy/index.html") {
		t.Fatalf("mountLegal() error = %v, want one naming en/privacy/index.html", err)
	}
}

func siteHandler(t *testing.T, siteURL string) http.Handler {
	t.Helper()
	return siteHandlerWith(t, siteURL, nil)
}

func siteHandlerWith(t *testing.T, siteURL string, env map[string]string) http.Handler {
	t.Helper()
	cfg, err := config.Load(withOperator(func(key string) string {
		if v, ok := env[key]; ok {
			return v
		}
		switch key {
		case "STORE_ADDR":
			return "store.invalid:6379"
		case "SITE_URL":
			return siteURL
		}
		return ""
	}))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	h, err := buildHandler(testLogger(), cfg, testVault())
	if err != nil {
		t.Fatalf("buildHandler() error = %v", err)
	}
	return h
}

func TestSiteURLReachesRobotsSitemapAndCanonicalLinks(t *testing.T) {
	h := siteHandler(t, "https://staging.burnlink.test")
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/de/imprint", "/en/privacy"} {
		rec := getPath(t, h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, config.DefaultSiteURL) {
			t.Errorf("GET %s still names %s", path, config.DefaultSiteURL)
		}
		if !strings.Contains(body, "https://staging.burnlink.test") {
			t.Errorf("GET %s does not name the configured origin", path)
		}
	}
	if got := getPath(t, h, "/robots.txt").Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("robots.txt Content-Type = %q, want text/plain", got)
	}
}

func TestDefaultSiteURLLeavesTheBuiltFilesAsTheyAre(t *testing.T) {
	h := siteHandler(t, "")
	body := getPath(t, h, "/robots.txt").Body.String()
	if !strings.Contains(body, "Sitemap: "+config.DefaultSiteURL+"/sitemap.xml") {
		t.Errorf("robots.txt = %q, want the default sitemap URL", body)
	}
}
