// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

// Package config loads and validates this service's own environment once,
// in main, aggregating every problem into one error.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/govue/analytics"
	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/envconf"
	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/operator"
)

// DefaultSiteURL is this site's own public origin, used when SITE_URL is
// unset. It is also the origin the web build bakes into the prerendered
// legal pages, sitemap.xml and robots.txt, which the server rewrites to
// SiteURL when the two differ.
const DefaultSiteURL = "https://burnlink.de"

// Config is every setting this binary reads from the environment. The
// store's and the mail relay's credentials and the webhook signing key are its
// only secret-shaped fields, and each has a _FILE twin; see Store, Mail and
// WebhookSigningKey.
type Config struct {
	// Addr is the public HTTP listener's address.
	Addr string
	// MetricsAddr is govue's metrics listener's address: /healthz, /readyz
	// and /metrics, reached only from inside the cluster, never through the
	// chart's own Ingress.
	MetricsAddr string
	LogLevel    slog.Level

	// TrustedProxies are the TCP peers whose X-Forwarded-For entry
	// internal/webapp's client address resolution trusts, fed into
	// clientip.NewResolver for the access log and the rate limit. Empty means
	// every request is attributed to its TCP peer, the secure default
	// behind no proxy at all, but the wrong one behind the chart's own
	// Ingress, where every submitter would otherwise collapse onto the
	// ingress pod's own address.
	TrustedProxies []netip.Prefix

	// Store is the Redis-compatible store's address and credentials.
	Store Store

	// Mail is the relay of the optional redeem mail. Off unless configured.
	Mail Mail

	// WebhookEnabled is NOTIFY_WEBHOOK_ENABLED, default true. False turns the
	// redeem webhook off: the page offers no target, the server refuses one
	// and sends no request, and a target stored earlier is dropped when the
	// secret is redeemed. It has no effect on the mail. The value is not
	// secret shaped, so it has no _FILE twin.
	WebhookEnabled bool
	// WebhookSigningKey is the operator key that signs every webhook
	// notification, from NOTIFY_WEBHOOK_SIGNING_KEY or the file named by
	// NOTIFY_WEBHOOK_SIGNING_KEY_FILE: base64 of 24 to 64 random bytes, with
	// an optional whsec_ prefix. Unset means the notification is sent
	// unsigned. It never appears in an error, a log line or any fmt verb, also
	// when Config is printed whole. Never hold a Config in an unexported field
	// that gets printed.
	WebhookSigningKey notify.SigningKey

	// Secrets are the size and lifetime limits of a stored secret.
	Secrets Secrets
	// RateLimit is the per client address budget of the secret endpoints.
	RateLimit RateLimit

	// Umami is the page view counting of govue's analytics package. It is
	// off unless UMAMI_URL and UMAMI_WEBSITE_ID are both set.
	Umami analytics.Config
	// SiteURL is the public origin of the site: the base of every absolute
	// URL it publishes and, through its Hostname, the hostname reported to
	// Umami for every view. It comes from SITE_URL, never from the Host
	// header of a request.
	SiteURL *url.URL

	// Operator is the operator the imprint and the privacy page name, from the
	// OPERATOR_ variables of govue's operator package. Five are required and a
	// placeholder value is refused, so a deployment that never filled them in
	// does not start. It prints as a fixed text through fmt and slog and never
	// appears in an error. Only the legal pages ever receive its values.
	Operator operator.Operator
}

// Load reads every setting through envconf, so a misconfigured deployment
// reports every mistake on the first start instead of one per restart.
func Load(getenv func(string) string) (Config, error) {
	l := envconf.New(getenv)
	resolved := resolvedGetenv(getenv)

	cfg := Config{
		Addr:        l.String("ADDR", ":8080"),
		MetricsAddr: l.String("METRICS_ADDR", ":9090"),
	}

	var problems []error
	cfg.Store, problems = loadStore(l, problems)
	cfg.Mail, problems = loadMail(l, problems)
	cfg.WebhookEnabled = l.Bool("NOTIFY_WEBHOOK_ENABLED", true)
	cfg.WebhookSigningKey, problems = loadSigningKey(l, problems)
	cfg.Secrets, cfg.RateLimit, problems = loadSecrets(l, problems)
	level, err := logging.Level(l.String("LOG_LEVEL", "info"))
	if err != nil {
		problems = append(problems, err)
	}
	cfg.LogLevel = level

	trustedProxies, err := clientip.ParseCIDRs(resolved("TRUSTED_PROXIES"))
	if err != nil {
		problems = append(problems, err)
	}
	cfg.TrustedProxies = trustedProxies

	cfg.SiteURL = loadSiteURL(l, &problems)
	umami, err := analytics.LoadConfig(getenv)
	if err != nil {
		problems = append(problems, err)
	}
	cfg.Umami = umami

	// operator.Load reports every refused variable by name, never by value.
	op, err := operator.Load(getenv)
	if err != nil {
		problems = append(problems, err)
	}
	cfg.Operator = op

	if err := errors.Join(append(problems, l.Err())...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// loadSiteURL reads SITE_URL: an absolute origin with no path, query or
// fragment, https unless the host is localhost. It is never empty, the
// default being DefaultSiteURL, so Umami always has a hostname.
func loadSiteURL(l *envconf.Loader, problems *[]error) *url.URL {
	u := l.URL("SITE_URL", DefaultSiteURL)
	switch {
	case u == nil:
		// envconf recorded the problem.
	case u.Path != "":
		*problems = append(*problems, fmt.Errorf("SITE_URL must be an origin without a path, got %q", u.String()))
	case u.Scheme == "http" && !isLocalhost(u.Hostname()):
		*problems = append(*problems, fmt.Errorf("SITE_URL must use https unless the host is localhost, got %q", u.String()))
	}
	return u
}

func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// resolvedGetenv defaults a nil lookup function to the real process
// environment, the same default envconf.New applies, so clientip.ParseCIDRs
// never has to special case a nil getenv.
func resolvedGetenv(getenv func(string) string) func(string) string {
	if getenv == nil {
		return os.Getenv
	}
	return getenv
}
