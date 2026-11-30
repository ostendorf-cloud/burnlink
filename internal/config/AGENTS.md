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

`NOTIFY_WEBHOOK_SIGNING_KEY` and its `_FILE` twin (`webhook.go`) hold the operator key that signs
the webhook. It is parsed into `notify.SigningKey`, which never prints. Unset means unsigned. A
bad value is one fixed startup error, even with the webhook off, and never echoes the value.
