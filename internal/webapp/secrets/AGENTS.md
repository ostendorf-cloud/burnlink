# internal/webapp/secrets

`internal/webapp/secrets` serves the five endpoints of a one time secret link under
`/api/v1` (store, check, open, config, version), written against `store.Secrets`. Every link it
will not serve gets one fixed 404, see "API surface" in `docs/concepts/burnlink.md`. It uses
govue's `ratelimit`, `clientip`, `csrf` and `api`, and `internal/buildinfo` for the version.
`GET /api/v1/config` reports `notifyWebhook` and `notifyMail`. With the webhook switched off the
store call refuses `notifyUrl` with the usual fixed 400, see `internal/notify/AGENTS.md`.
`metrics.go` holds the `Recorder` interface and the label values of the two secret counters.
`Config.Metrics` is optional. Every refusal of an open counts as `unavailable`, never by cause.
