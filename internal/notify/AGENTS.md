# internal/notify

`internal/notify` sends the optional redeem webhook (`notifyUrl`) to an untrusted destination.
`Validate` checks it at store time, `guardControl` checks the resolved address at connect time
(blocked ranges: `guard.go` and "Pickup notification" in `docs/concepts/burnlink.md`). Redirects
are never followed, no proxy, the body is `id` and `redeemedAt` only. Delivery is asynchronous
and never blocks or undoes a redemption. Retry: 3 attempts, 5 s each, 20 s total, backoff 1 s
then 4 s, only 5xx, 429, 408 and transport errors retry, at most 32 in flight, response read
to 4 KiB. No delivery guarantee. A change here changes `PrivacyText.vue` and `SecurityView.vue`.
`Config.WebhookDisabled` (from `NOTIFY_WEBHOOK_ENABLED=false`) refuses every URL in `Validate`
and drops a stored webhook target in `Notify` before any request. A test pins zero requests.

`sign.go` signs each webhook attempt with the one operator key `Config.WebhookSigningKey`
(Standard Webhooks `v1`: headers `Webhook-Id`, `Webhook-Timestamp`, `Webhook-Signature`, HMAC-SHA256
over `id.timestamp.body`). The timestamp is taken per attempt. No key sends no headers.
`SigningKey` prints a fixed marker under every verb and in a log, also inside a struct with an
exported field of that type. fmt cannot call a method on an unexported field, so never print
`Notifier` (field `signKey`). The key never reaches a body, a log or an error text, and tests pin
that. Concept: "Webhook signature" in
`docs/concepts/burnlink.md`.

`metrics.go` holds the `Recorder` interface and the label values of
`burnlink_notifications_sent_total`. `Config.Metrics` is optional. A delivery is counted once when
it ends, `refused` is the mail budget, and a drop before the start counts as `error`.

The mail target (`notifyMail`, `mail*.go`, `smtp.go`, "Pickup notification by mail" in
`docs/concepts/mail-notification.md`) excludes the webhook and exists only with a relay. It has a
strict ASCII address grammar and a fixed message with the id and the time. It sends over TLS
only (STARTTLS or implicit) and has a budget of 3 per address and `MAIL_MAX_PER_HOUR` for the
whole application. The counters live in the store under an HMAC with `MAIL_BUDGET_KEY`, so every
pod shares them, and a store error sends no mail. A 5xx reply is final. The address, the host and
the id never reach a log or an error text, and a test pins that.
