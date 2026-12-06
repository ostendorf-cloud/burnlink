# cmd/burnlink

`cmd/burnlink` wires the app: `main.go` builds the public handler (the embedded SPA behind
govue's default security headers and access log) and the metrics handler (health, readiness and
metrics on a second listener, through `httpserver.RunMetrics`), and runs both.
`embed.go` embeds `dist/` (the built SPA, written by `task web:build`) next to the Go source
file, which is why it sits under `cmd/` rather than `internal/`.

## Metrics

`newInstruments` builds one registry per process: runtime collectors, `internal/appmetrics` and
govue's HTTP metrics. The HTTP middleware wraps the mux directly, next to page view counting,
for the same reason. The metrics handler serves the registry on `/metrics`. Tests build their own
instruments, `TestScrapeShowsBusinessAndHTTPMetrics` pins that no id reaches a label.

## Page view counting

Page views are counted by govue's `analytics`, wired in `cmd/burnlink` directly around the mux
(innermost: it reads the route pattern the mux sets, which `RequestID` and the security
middleware would hide). `UMAMI_URL` and `UMAMI_WEBSITE_ID` come from
`internal/config`, and so does `SITE_URL` (default `https://burnlink.de`), whose bare hostname
is the one reported. `mountLegal` rewrites the origin the web build bakes into the legal
pages, `sitemap.xml` and `robots.txt` to `SITE_URL`. `mountLegal` also injects `cfg.Operator`
into the four prerendered legal pages twice. `Operator.Fill` replaces the
`__GOVUE_OPERATOR_*__` tokens in the text, so a visitor without JavaScript reads the operator.
`Operator.Inject` replaces the `__BURNLINK_OPERATOR__` placeholder in the operator meta tag for
the browser render. It refuses to start when a page lacks a token or the placeholder.

Never count an id, a query or an API route; the tests in `cmd/burnlink/analytics_test.go` pin
that. A change to what is reported also changes the "What is counted" card in
`SecurityView.vue`.
