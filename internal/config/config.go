// SPDX-License-Identifier: Apache-2.0

// Package config reads the settings of the server from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/notify/mail"
)

// Prefix is the prefix of every environment variable of the server. It is empty:
// burnlink keeps the names of its first version.
const Prefix = ""

// The defaults and the bounds of the limits. None of the values is secret shaped, so none has a
// _FILE twin.
const (
	// defaultSecretMaxBytes is the default of SECRET_MAX_BYTES, 1 MiB.
	defaultSecretMaxBytes = 1 << 20
	// hardSecretMaxBytes caps SECRET_MAX_BYTES, so the size arithmetic of the handlers cannot
	// overflow and one request cannot hold the whole memory limit of a pod.
	hardSecretMaxBytes = 64 << 20

	// defaultLifetimeFloor is the default of SECRET_LIFETIME_MIN.
	defaultLifetimeFloor = time.Minute
	// defaultLifetimeCeiling is the default of SECRET_LIFETIME_MAX.
	defaultLifetimeCeiling = 7 * 24 * time.Hour
	// defaultLifetimeStart is the default of SECRET_LIFETIME_DEFAULT.
	defaultLifetimeStart = 24 * time.Hour
	// hardLifetimeCeiling is the longest lifetime an operator may allow.
	hardLifetimeCeiling = 30 * 24 * time.Hour

	// defaultRateLimitBurst is the default of RATE_LIMIT_BURST.
	defaultRateLimitBurst = 10
	// hardRateLimitBurst caps RATE_LIMIT_BURST.
	hardRateLimitBurst = 100_000
	// defaultRateLimitPer is the default of RATE_LIMIT_PER.
	defaultRateLimitPer = time.Minute
	// hardRateLimitPer caps RATE_LIMIT_PER.
	hardRateLimitPer = 24 * time.Hour
)

// Secret is a string that never shows itself in a log line, an error or an
// encoded document.
type Secret string

// String hides the value.
func (Secret) String() string { return "[redacted]" }

// GoString hides the value.
func (Secret) GoString() string { return "[redacted]" }

// LogValue hides the value in a structured log line.
func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// MarshalText hides the value in JSON and other text encodings.
func (Secret) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }

// Reveal returns the value.
func (s Secret) Reveal() string { return string(s) }

// Config holds every setting of the server. It is read once at start.
type Config struct {
	// Addr is the address of the API.
	Addr string
	// MetricsAddr is the address of /healthz, /readyz and /metrics. It is reached from inside
	// the cluster only and never through the ingress.
	MetricsAddr string
	// LogLevel is the minimum level of the log.
	LogLevel slog.Level
	// TrustedProxies are the peers whose X-Forwarded-For entry names the client address. Empty
	// means every request counts as coming from its TCP peer.
	TrustedProxies []netip.Prefix
	// APIURL is the public origin of the API when it has a host of its own, from API_URL. The API
	// then answers below /v1. Empty means the API shares the host of the page, below /api/v1.
	APIURL string
	// AllowedOrigins are the origins of a web app on another host. Empty means no CORS.
	AllowedOrigins []string
	// Store is the address and the credentials of the Valkey store.
	Store Store
	// Secrets are the size and lifetime limits of a stored secret.
	Secrets Secrets
	// RateLimit is the per client address budget of the secret endpoints.
	RateLimit RateLimit
	// Notify is what a sender may ask to be told by.
	Notify Notify
}

// Notify switches the channels of the notifications. Both are off by default.
type Notify struct {
	// Webhook is from NOTIFY_WEBHOOK_ENABLED.
	Webhook bool
	// AllowPrivate lets a webhook go to the private networks, from NOTIFY_WEBHOOK_ALLOW_PRIVATE.
	AllowPrivate bool
	// Mail is from NOTIFY_MAIL_ENABLED.
	Mail bool
	// SMTP is the mail server. Mail needs its address and sender.
	SMTP SMTP
}

// SMTP is how to reach the mail server.
type SMTP struct {
	// Addr is host:port, from SMTP_ADDR.
	Addr string
	// From is one address, with or without a name, from SMTP_FROM.
	From string
	// Security is from SMTP_TLS: starttls, tls or none.
	Security mail.Security
	// Username and Password are from SMTP_USERNAME and SMTP_PASSWORD or their _FILE twins. Both
	// are set or neither.
	Username Secret
	Password Secret
}

// Store is how to reach Valkey.
type Store struct {
	// Addr is host:port, from STORE_ADDR. It is required.
	Addr string
	// Username is the ACL user, from STORE_USERNAME or STORE_USERNAME_FILE. Empty means the
	// default user.
	Username Secret
	// Password is from STORE_PASSWORD or STORE_PASSWORD_FILE. Empty means no authentication.
	Password Secret
	// TLS turns on TLS for the connection, from STORE_TLS.
	TLS bool
}

// Secrets is what the API enforces on every stored secret.
type Secrets struct {
	// MaxBytes is the largest ciphertext accepted, decoded, from SECRET_MAX_BYTES.
	MaxBytes int
	// LifetimeMin, LifetimeMax and LifetimeDefault bound the lifetime a sender may ask for and
	// name the one used when none is asked for.
	LifetimeMin     time.Duration
	LifetimeMax     time.Duration
	LifetimeDefault time.Duration
}

// RateLimit is the per client address budget of the secret endpoints: Burst requests at once,
// refilled completely every Per.
type RateLimit struct {
	Burst int
	Per   time.Duration
}

// Lookup reads one environment variable. os.LookupEnv is the production value.
type Lookup func(name string) (string, bool)

// Load reads and validates the settings. It reports every problem at once.
func Load(lookup Lookup) (Config, error) {
	r := reader{lookup: lookup}

	cfg := Config{
		Addr:        r.value("ADDR", ":8080"),
		MetricsAddr: r.value("METRICS_ADDR", ":9090"),
	}
	r.checkAddr("ADDR", cfg.Addr)
	r.checkAddr("METRICS_ADDR", cfg.MetricsAddr)
	if cfg.Addr == cfg.MetricsAddr {
		r.fail("METRICS_ADDR", errors.New("must differ from ADDR"))
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(r.value("LOG_LEVEL", "info"))); err != nil {
		r.fail("LOG_LEVEL", errors.New("must be debug, info, warn or error"))
	}

	proxies, err := ParsePrefixes(r.value("TRUSTED_PROXIES", ""))
	if err != nil {
		r.fail("TRUSTED_PROXIES", err)
	}
	cfg.TrustedProxies = proxies

	if v := r.value("API_URL", ""); v != "" {
		if cfg.APIURL, err = parseOrigin(v); err != nil {
			// The value is not echoed: a pasted URL can carry a password.
			r.fail("API_URL", fmt.Errorf("must be one origin like https://api.example.com: %w", err))
		}
	}

	origins, err := parseOrigins(splitList(r.value("ALLOWED_ORIGINS", "")))
	if err != nil {
		r.fail("ALLOWED_ORIGINS", err)
	}
	cfg.AllowedOrigins = origins

	cfg.Store = loadStore(&r)
	cfg.Secrets = loadSecrets(&r)
	cfg.RateLimit = loadRateLimit(&r)
	cfg.Notify = loadNotify(&r)

	if err := errors.Join(r.errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

// LoadMetricsAddr reads the one setting the health check needs: the address of /healthz.
func LoadMetricsAddr(lookup Lookup) (string, error) {
	r := reader{lookup: lookup}
	addr := r.value("METRICS_ADDR", ":9090")
	r.checkAddr("METRICS_ADDR", addr)
	if err := errors.Join(r.errs...); err != nil {
		return "", fmt.Errorf("invalid configuration: %w", err)
	}
	return addr, nil
}

func loadStore(r *reader) Store {
	s := Store{
		Addr:     r.value("STORE_ADDR", ""),
		Username: Secret(r.secret("STORE_USERNAME")),
		Password: Secret(r.secret("STORE_PASSWORD")),
		TLS:      r.boolean("STORE_TLS"),
	}
	if s.Addr == "" {
		r.fail("STORE_ADDR", errors.New("is required"))
	} else if host, port, err := net.SplitHostPort(s.Addr); err != nil || host == "" || !validPort(port) {
		// The value is not echoed: a pasted URL can carry a password.
		r.fail("STORE_ADDR", errors.New("must be host:port with a port between 1 and 65535"))
	}
	return s
}

func loadSecrets(r *reader) Secrets {
	s := Secrets{
		MaxBytes:        r.integer("SECRET_MAX_BYTES", defaultSecretMaxBytes, 1, hardSecretMaxBytes),
		LifetimeMin:     r.duration("SECRET_LIFETIME_MIN", defaultLifetimeFloor, hardLifetimeCeiling),
		LifetimeMax:     r.duration("SECRET_LIFETIME_MAX", defaultLifetimeCeiling, hardLifetimeCeiling),
		LifetimeDefault: r.duration("SECRET_LIFETIME_DEFAULT", defaultLifetimeStart, hardLifetimeCeiling),
	}
	// The cross field rules make sense only when every single value parsed. Otherwise a typo
	// would also report a misleading ordering problem.
	if len(r.errs) > 0 {
		return s
	}
	// The API compares and reports lifetimes in whole seconds, so a fraction would let a
	// lifetime through that is below the minimum.
	for _, d := range []struct {
		name  string
		value time.Duration
	}{
		{"SECRET_LIFETIME_MIN", s.LifetimeMin},
		{"SECRET_LIFETIME_MAX", s.LifetimeMax},
		{"SECRET_LIFETIME_DEFAULT", s.LifetimeDefault},
	} {
		if d.value%time.Second != 0 {
			r.fail(d.name, fmt.Errorf("(%s) must be a whole number of seconds", d.value))
		}
	}
	switch {
	case s.LifetimeMin > s.LifetimeMax:
		r.fail("SECRET_LIFETIME_MIN", fmt.Errorf("(%s) must not exceed SECRET_LIFETIME_MAX (%s)", s.LifetimeMin, s.LifetimeMax))
	case s.LifetimeDefault < s.LifetimeMin || s.LifetimeDefault > s.LifetimeMax:
		r.fail("SECRET_LIFETIME_DEFAULT", fmt.Errorf("(%s) must lie between SECRET_LIFETIME_MIN (%s) and SECRET_LIFETIME_MAX (%s)",
			s.LifetimeDefault, s.LifetimeMin, s.LifetimeMax))
	}
	return s
}

func loadRateLimit(r *reader) RateLimit {
	return RateLimit{
		Burst: r.integer("RATE_LIMIT_BURST", defaultRateLimitBurst, 1, hardRateLimitBurst),
		Per:   r.duration("RATE_LIMIT_PER", defaultRateLimitPer, hardRateLimitPer),
	}
}

func loadNotify(r *reader) Notify {
	n := Notify{
		Webhook:      r.boolean("NOTIFY_WEBHOOK_ENABLED"),
		AllowPrivate: r.boolean("NOTIFY_WEBHOOK_ALLOW_PRIVATE"),
		Mail:         r.boolean("NOTIFY_MAIL_ENABLED"),
		SMTP: SMTP{
			Addr:     r.value("SMTP_ADDR", ""),
			From:     r.value("SMTP_FROM", ""),
			Security: mail.Security(r.value("SMTP_TLS", string(mail.StartTLS))),
			Username: Secret(r.secret("SMTP_USERNAME")),
			Password: Secret(r.secret("SMTP_PASSWORD")),
		},
	}
	s := n.SMTP
	if s.Addr == "" && n.Mail {
		r.fail("SMTP_ADDR", errors.New("is required with NOTIFY_MAIL_ENABLED"))
	}
	// The value is not echoed: a pasted URL can carry a password.
	if host, port, err := net.SplitHostPort(s.Addr); s.Addr != "" && (err != nil || host == "" || !validPort(port)) {
		r.fail("SMTP_ADDR", errors.New("must be host:port with a port between 1 and 65535"))
	}
	if s.From == "" && n.Mail {
		r.fail("SMTP_FROM", errors.New("is required with NOTIFY_MAIL_ENABLED"))
	}
	if _, err := mail.ParseFrom(s.From); s.From != "" && err != nil {
		r.fail("SMTP_FROM", err)
	}
	switch s.Security {
	case mail.StartTLS, mail.ImplicitTLS:
	case mail.Plain:
		if s.Username != "" || s.Password != "" {
			r.fail("SMTP_TLS", errors.New("none sends no login: unset SMTP_USERNAME and SMTP_PASSWORD"))
		}
	default:
		r.fail("SMTP_TLS", errors.New("must be starttls, tls or none"))
	}
	if (s.Username == "") != (s.Password == "") {
		r.fail("SMTP_USERNAME", errors.New("and SMTP_PASSWORD are set together or not at all"))
	}
	return n
}

type reader struct {
	lookup Lookup
	errs   []error
}

func (r *reader) fail(name string, err error) {
	r.errs = append(r.errs, fmt.Errorf("%s%s: %w", Prefix, name, err))
}

func (r *reader) checkAddr(name, addr string) {
	if _, port, err := net.SplitHostPort(addr); err != nil || port == "" {
		r.fail(name, errors.New("must be host:port or :port"))
	}
}

// value returns the trimmed variable, or the fallback when it is empty.
func (r *reader) value(name, fallback string) string {
	if v, ok := r.lookup(Prefix + name); ok {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return fallback
}

// secret reads NAME or, when it is not set, the file named in NAME_FILE.
// Setting both is an error.
func (r *reader) secret(name string) string {
	direct := r.value(name, "")
	path := r.value(name+"_FILE", "")
	switch {
	case direct != "" && path != "":
		r.fail(name, fmt.Errorf("set either %s%s or %s%s_FILE, not both", Prefix, name, Prefix, name))
		return ""
	case path != "":
		data, err := os.ReadFile(path) //nolint:gosec // The path is operator configuration.
		if err != nil {
			r.fail(name+"_FILE", errors.New("cannot read the file"))
			return ""
		}
		return strings.TrimSpace(string(data))
	case direct != "":
		return direct
	}
	return ""
}

// boolean reads a switch. It is off unless set.
func (r *reader) boolean(name string) bool {
	v := r.value(name, "")
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail(name, errors.New("must be true or false"))
		return false
	}
	return b
}

func (r *reader) integer(name string, fallback, minimum, maximum int) int {
	v := r.value(name, "")
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minimum || n > maximum {
		r.fail(name, fmt.Errorf("must be a whole number between %d and %d", minimum, maximum))
		return fallback
	}
	return n
}

func (r *reader) duration(name string, fallback, maximum time.Duration) time.Duration {
	v := r.value(name, "")
	if v == "" {
		return fallback
	}
	d, err := ParseDuration(v)
	if err != nil || d < time.Second || d > maximum {
		r.fail(name, fmt.Errorf("must be a duration like 90s, 24h or 7d between %s and %s", time.Second, maximum))
		return fallback
	}
	return d
}

// ParseDuration reads a Go duration, with a whole number of days as an extra form: 7d.
func ParseDuration(s string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n < 0 || n > 3650 {
			return 0, errors.New("not a duration")
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("parse duration: %w", err)
	}
	return d, nil
}

// ParsePrefixes reads a comma separated list of CIDR ranges and single addresses.
func ParsePrefixes(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range splitList(list) {
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("%q is not an address or a range like 10.0.0.0/8", item)
		}
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseOrigins(list []string) ([]string, error) {
	var out []string
	for _, item := range list {
		origin, err := parseOrigin(item)
		if err != nil {
			return nil, fmt.Errorf("%q is not an origin like https://app.example.com: %w", item, err)
		}
		out = append(out, origin)
	}
	return out, nil
}

// parseOrigin reads one origin as a browser sends it, in lower case. Its errors do not repeat s.
func parseOrigin(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		(u.Path != "" && u.Path != "/") || u.User != nil || strings.ContainsAny(s, "?#") {
		return "", errors.New("it needs http or https and a host, and nothing after the host")
	}
	if strings.HasSuffix(u.Hostname(), ".") {
		return "", errors.New("it has a trailing dot, and browsers send the origin without it")
	}
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		return "", errors.New("it names the default port, and browsers send the origin without it")
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}

func validPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535 && p == strconv.Itoa(n)
}
