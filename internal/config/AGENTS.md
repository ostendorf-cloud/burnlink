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

`config.Operator` holds the facts of the person behind the site, read through govue's `operator`
package. `OPERATOR_NAME`, `OPERATOR_STREET`, `OPERATOR_POSTAL_CODE`, `OPERATOR_CITY` and
`OPERATOR_EMAIL` are required. `OPERATOR_COUNTRY`, `_PHONE`, `_REPRESENTATIVE`, `_REGISTER`,
`_VAT_ID`, `_CONTENT_RESPONSIBLE` and `_DATA_PROTECTION` are optional. A missing, malformed or
placeholder value is a startup error that names the variable and never quotes the value. No
operator fact lives in source, tests or docs, tests use a fixture operator.

`NOTIFY_WEBHOOK_SIGNING_KEY` and its `_FILE` twin (`webhook.go`) hold the operator key that signs
the webhook. It is parsed into `notify.SigningKey`, which never prints. Unset means unsigned. A
bad value is one fixed startup error, even with the webhook off, and never echoes the value.
