# internal/config

`internal/config` loads and validates this service's own environment once, aggregated into
one error. The store's address (`STORE_ADDR`, required), `STORE_TLS` and its two credentials,
`STORE_USERNAME` and `STORE_PASSWORD`, each with a `_FILE` twin, are in `config.Store`, which
never prints a credential. `config.Mail` (`MAIL_*`) is the same for the mail relay: off unless
`MAIL_SMTP_ADDR` is set, and any other `MAIL_*` without it is a startup error.

`internal/config` also loads `SECRET_*` and `RATE_LIMIT_*`, none of them secret shaped.
`NOTIFY_WEBHOOK_ENABLED` (default true, no `_FILE` twin) turns the redeem webhook off with
`false`, see "Pickup notification" in `docs/concepts/burnlink.md`. Any value `strconv.ParseBool`
refuses is a startup error, so a typo never leaves the webhook on.
