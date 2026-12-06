# burnlink

## Problem

- old_burnlink, this app's predecessor, runs on a personal-namespace scaffold and HTTP library
  (`simonostendorf/scaffold`, `simonostendorf/web-kit`), not on this organisation's own tooling.
- Nobody in this organisation can fix a server-layer bug in old_burnlink through a version bump:
  the fix has to be copied in by hand, the drift web-kit itself was built to stop.
- A user sharing a one-time secret is unaffected either way; the app that serves them just lives
  outside the conventions, the CI and the release tooling every other repository here follows.
- A later maintainer inherits an MIT-licensed, personally-owned codebase for a service this
  organisation operates.

## Goals

- Run on govue: the server layer, the security headers, the probes and the metrics come from this
  organisation's own library, not a personal one.
- Carry the crypto contract forward unchanged: same payload format, same algorithms, same HKDF
  info string, ported from old_burnlink rather than rewritten.
- Deliver one-time delivery: a reveal reads and deletes a secret in the same store operation.
- Enforce a size limit, a rate limit and a lifetime on every stored secret.
- Answer every link it will not serve, unknown, expired, already opened or malformed, with one
  indistinguishable response.
- Run against any Redis-compatible store that speaks `SET NX PX` and `GETDEL`; the deployment
  runs Valkey behind it. The owner chose Valkey on 2026-11-18, replacing Dragonfly.

## Non goals

- The three additions below ship in later milestones. This document designs them ahead of that
  work. The webhook variant of the pickup notification exists and the CLI client exists. The mail
  variant is designed in [mail-notification.md](mail-notification.md).
- No migration of old_burnlink's own stored secrets: their lifetime is at most a week, so nothing
  outlives the cutover.
- No link issued by otp.ostendorf.cloud or old_burnlink gains new compatibility; the format and
  the service name are unchanged from old_burnlink, so old_burnlink's own links keep working, but
  nothing further is done for the generation before that.
- No chosen visual identity yet: the theme stays a placeholder palette until a brand is picked.
- No change to the payload format's version or byte layout. See
  [0002](../adr/0002-the-payload-format-stays-from-old-burnlink.md).

## Approach

- A Go binary, `cmd/burnlink`, wired on govue: timeouts, graceful shutdown, security headers,
  health, readiness and metrics on a second listener, the metrics port. A Vue 3 SPA, embedded into
  the same binary, consumes govue's design-token contract and components.
- The browser does every cryptographic operation. The server stores and serves ciphertext only
  and is never handed a key.
- The payload is a fixed, versioned binary contract, not an implementation detail: version, flags,
  an optional salt, an IV, then AES-256-GCM ciphertext and tag, with everything before the
  ciphertext as additional authenticated data. See the README and
  [0002](../adr/0002-the-payload-format-stays-from-old-burnlink.md) for the full layout.
- Three endpoints carry a secret's lifecycle: store it, ask whether it is still there without
  taking it, open and delete it in one step. Config and version endpoints sit alongside them.
  See "API surface" below.
- The store contract is two primitives: `SET NX PX` so a write never overwrites an existing
  secret, `GETDEL` so a reveal and a delete happen atomically and two readers cannot both win.
  The check that asks without taking is a third, a plain `GET`. Valkey's `GET` does not touch the
  key's TTL, so asking never extends a lifetime.
- The wiring, the store client, the five endpoints and the page that calls them exist, and
  readiness reports the store.
- The sender's page encrypts under a fresh 32 byte link key, stores the payload and shows
  `/s/<id>#<key>`. The recipient's page at `/s/<id>` checks that the fragment holds a valid key,
  then asks the check endpoint whether the secret is still there, which takes nothing. It waits
  for a click before it calls the open endpoint, so a preview that loads the page does not burn
  the link. It decrypts in the browser and strips the key from the address bar. The
  server has already deleted the secret by then, so a passphrase is asked for after the fetch and
  the payload is kept in the page's memory for retries. Closing the page loses the secret.
  The recipient's browser history still records `/s/<id>#<key>` when the page loads, and
  `replaceState` does not remove that entry: an unrevealed link there can be opened by someone
  with local access. The page is served `no-store` and `noindex`, and it wipes the key, the
  payload and the plaintext when it is hidden or unmounted. An offline brute force of a weak
  passphrase by someone holding the link is a property of the design; the page tells senders to
  choose a strong one. Argon2id instead of PBKDF2 would be a format change.

### API surface

| Method and path | Request | Answers |
| --- | --- | --- |
| `POST /api/v1/secrets` | JSON `{"ciphertext": <standard base64>, "lifetimeSeconds": <optional>, "notifyUrl": <optional>}` | `201` with `{"id", "expiresAt"}`, `400`, `403`, `413`, `415`, `429` |
| `HEAD /api/v1/secrets/{id}` | none | `200` with no body, or the one refusal |
| `POST /api/v1/secrets/{id}/open` | JSON content type, body ignored | `200` with `{"ciphertext"}` and the secret is gone, or the one refusal |
| `GET /api/v1/config` | none | `200` with `{"maxCiphertextBytes", "lifetime": {"minSeconds", "maxSeconds", "defaultSeconds"}}` |
| `GET /api/v1/version` | none | `200` with `{"version", "commit", "goVersion"}` |

- The id is 16 bytes from `crypto/rand`, 128 bits, as 22 characters of unpadded base64url. Only
  the canonical encoding is valid.
- The one refusal is `404` with a fixed body in govue's error shape and no request id, for an
  unknown, expired, already opened or malformed id alike, and for every other method or path under
  `/api/v1/secrets/`. On the `{id}` and `{id}/open` routes a malformed id is looked up under a
  fixed dummy id, so the store round trip happens either way. The catch-all answers without a
  store call and so in microseconds instead of milliseconds. That difference depends only on the
  path shape the client chose, never on stored state. Other timing is not equalised.
- `POST` requires the `application/json` content type, and a request the browser reports as
  cross site is refused with `403`. Every answer carries `Cache-Control: no-store`, the mux's own
  redirect of an unclean path under `/api/` included, through a middleware around the mux.
- The size limit applies to the decoded ciphertext and is enforced while the body is read. The
  JSON envelope gets 1 KiB of room on top of the base64 text, sized for compact JSON as
  `JSON.stringify` writes it. A client that escapes `/` as `\/`, as PHP does by default, can see
  a ciphertext near the limit refused with `413`. A lifetime outside the configured bounds is
  refused with `400`, never clamped. Lifetime settings are whole seconds.
- The JSON decoder is Go's own: field names match case insensitively, the last of two duplicate
  keys wins, and the base64 decoder ignores `\n` and `\r` inside the string. A space is a `400`.
- The rate limit is one budget per resolved client address across the three secret endpoints.
  The address comes from `X-Forwarded-For` only through the configured trusted proxy ranges.

Known limits:

- govue's limiter keeps at most 100000 client addresses and evicts one arbitrary bucket when it
  is full. An evicted client gets a fresh burst early.
- The check reads the whole value through `GET` and drops it, so one `HEAD` transfers up to the
  size limit from the store. The rate limit bounds that bandwidth.

### Request link

- The reverse flow: an owner publishes a link, anyone holding it can send the owner a secret back,
  and only the owner can open what arrives.
- Key material: the owner needs a keypair that lets a stranger encrypt to them without the owner
  being online at the time, which an asymmetric scheme fits. Settled in
  [0003](../adr/0003-request-link-key-material.md): a sealed box over X25519 with the existing
  AES-256-GCM AEAD, Web Crypto only, no dependency.
- Where the public key comes from: the request link's fragment carries it, the same way a send
  link's fragment carries the one-time link key, because the server must never see it either.
  Settled in 0003, with no server-side copy and no fallback.
- Where the private key lives: also settled in 0003. It is a non-extractable key in the browser's
  own storage, with no exportable copy and no second private link. A private link would be
  portable and backupable, and for that reason a long lived credential travelling through history,
  clipboards and chat logs, where one leak exposes every submission at once.
- Loss: losing the private key makes every secret ever sent to that request link permanently
  unrecoverable. The server holds only ciphertext and cannot help recover it either, because it
  was never given the private key to begin with. 0003 names what destroys it: cleared site data, another
  browser or device, a private window, or a browser that drops script written storage after a
  period without interaction.
- Owner check: the open endpoint tells the owner from a submitter by an auth value the owner
  derives from their own keypair under its own label. The server stores its SHA-256 and receives
  the raw value on each open. It is a bearer credential: whoever sees an open request can delete
  that link's submissions, but not read them. Every link gets a fresh keypair, so the value does
  not correlate one owner's links. Settled in 0003.
- Effect: the server still never learns the content of a submission, and is never handed a public
  or private key; it stores ciphertext it cannot decrypt, exactly as the send flow does. What is
  new is that a submitter has to trust the link they were given, because nothing lets them confirm
  the public key in it belongs to the owner.

### CLI client

- Shape: a second Go binary in this repository, `cmd/burnlink-cli`, alongside `cmd/burnlink`,
  rather than a separate repository. It needs no server-layer dependency, only this repository's
  payload format and the public API, and a second repository would buy it nothing but a second
  release to keep in step.
- Drift: the page's crypto is TypeScript, ported and reviewed as `web/src/lib/crypto.ts`; a Go
  CLI reimplementing the same payload format is a second language against one format, exactly what
  old_burnlink's own ADR 0002 flagged as a risk for a single implementation. Two things hold the
  two honest. One JSON file, `internal/payload/format.json`, carries every constant of the format,
  read by `crypto.ts` and embedded by Go. A golden-vector suite in `testdata/format` holds
  payloads with their keys and plaintexts, and both `go test` (`task test:go`) and vitest
  (`task web:test`) decrypt them and reproduce them byte for byte. A change to the format fails
  both until the vectors are regenerated.
- Passphrase: the CLI reads it from the environment or a file, never from a flag. The server
  deletes a secret when it is opened, so the client cannot find out first that a passphrase is
  needed. A missing or wrong one costs the secret, and the client says so.
- Release: `.goreleaser.yaml` builds the archives, and a job in `publish.yaml` attaches them to
  the release release-me created.
- Effect: the CLI changes nothing about what the server learns. It speaks the same public API as
  the page and carries no server-side counterpart of its own.

### Pickup notification

- New state: a sender may attach a notification target, a webhook URL or a mail address, to a
  secret. That target is new, genuinely new state the server stores alongside the id, the
  payload and the lifetime it already holds; unlike the payload, the server is not blind to it.
- Delivery: redeeming the secret, the same step that already reads and deletes it, becomes the
  trigger that fires the webhook or sends the mail, something the store operation does not do
  today.
- Cost: the server now learns who wants to know about a redemption and how to reach them. That is
  new information about the transaction's participants, not only a cost in storage: an outbound
  webhook call is also a new piece of attack surface, including the SSRF risk of calling a
  sender-supplied URL, that this app does not carry today.
- Effect: the server still never learns the secret's content. It does, for the first time, learn
  something about who is involved in exchanging it, which the core design otherwise never
  collects.

Built for the webhook, as decided:

- Scope: the sender may add `notifyUrl` to the store call, or nothing, which is the default. The
  mail address is a separate milestone, see [mail-notification.md](mail-notification.md).
- Storage: the target sits under its own key `notify:<id>` with the secret's lifetime. Store
  writes the target first, then the secret, and drops the target when the secret write fails.
  Redeeming takes the secret first, then the target. The target is gone with the secret, and at
  the latest when the lifetime ends. A crash between the two takes loses the notification.
- Page: the field where the sender types the address says that the server stores it and learns
  it. The security page and the privacy text say the same.
- Delivery: after the secret is taken, one asynchronous POST with a JSON body of `id` and
  `redeemedAt` in UTC. The payload and the key never enter the notifier, and a test proves the
  body holds nothing else. A failed delivery never blocks or reverses a redemption.
- Validation at store time: scheme https, port 443 or none, no userinfo or fragment, printable
  ASCII, at most 2048 bytes, no blocked IP literal. A refusal is one fixed `400` that does not
  repeat the address.
- Validation at connect time: a `net.Dialer.Control` checks the resolved `ip:port` of every
  connection, so a name that resolves to a blocked address after the store call is still
  refused. Blocked IPv4: 0/8, 10/8, 100.64/10, 127/8, 169.254/16, 172.16/12, 192.0.0/24,
  192.0.2/24, 192.88.99/24, 192.168/16, 198.18/15, 198.51.100/24, 203.0.113/24, 224/4, 240/4.
  IPv6 allows only 2000::/3 minus 2001::/23, 2001:db8::/32, 2002::/16 and 3fff::/20. An IPv4
  mapped address is unmapped first and a zone is refused.
- Transport: no proxy, no keep-alive, redirects are never followed and a 3xx is a permanent
  failure. The response is read to 4 KiB and headers to 8 KiB.
- Retry and timeout: 3 attempts, 5 s each, 20 s in total, backoff 1 s then 4 s. A 2xx succeeds.
  A 5xx, 429, 408 or a transport error is retried. Any other 4xx, a 3xx and a blocked address
  stop at once. At most 32 notifications run at the same time, a further one is dropped and
  logged.
- Logging: one line with a fixed reason, never the URL, the host or the id.
- Operator switch: `NOTIFY_WEBHOOK_ENABLED`, default true, `false` turns the webhook off with no
  release. The notifier is the one place that enforces it. Its store time check refuses every URL
  with the same fixed `400`, so the sender gets no hint that the switch is the cause. A target
  stored before the switch was set is taken and deleted at redeem time as usual, and the notifier
  drops it before any goroutine, lookup or request. The log line carries the fixed reason
  `webhook not enabled`. `GET /api/v1/config` reports `notifyWebhook`, and the form shows no
  webhook field when it is false. The mail target is not affected. The chart sets the variable
  from `config.webhook.enabled`. It is separate from `networkPolicy.webhook.allowPublic`, which
  only opens or closes egress on 443. A test with a transport that fails on any request proves
  that a disabled webhook sends nothing.
- Signature: see "Webhook signature" below.
- Guarantee: none beyond this. A notification can be lost, and the page says so.
- Known limits: a sender can make the server send one fixed POST to any public https host on
  port 443, bounded by the rate limit and the cap of 32. A server restart drops notifications in
  flight, the shutdown waits for them up to a fixed time.

#### Webhook signature

The receiver of a webhook cannot tell a real notification from a request anyone else sends to its
URL. A signature lets it check that the service sent the request and that the request is fresh.

- Key choice: one operator key signs every notification. The operator sets it in an operator
  secret and tells the receiver out of band. The service stores nothing new per link and learns
  nothing new from a sender.
- Rejected, a per sender secret stored with the link: the sender would give the server a secret
  at store time, and each receiver would verify with its own. That is more personal data the
  server stores, so it needs a privacy text change and a new form field. It also adds a second
  secret to the `notify:<id>` record that the redeem step must read and delete. One operator key
  needs none of this. The cost is that every receiver of one installation shares the same key.
  A receiver can tell it came from this installation, not which sender made the link.
- Scheme: Standard Webhooks, symmetric version `v1`, as published at standardwebhooks.com and
  checked on 2026-11-30. It is a well known format, so a receiver can use an existing library.
- Headers: `Webhook-Id` holds the `id` of the body, `Webhook-Timestamp` the send time in Unix
  seconds, `Webhook-Signature` holds `v1,` and the base64 of the HMAC.
- Signed string: `<id>.<timestamp>.<body>`, joined by full stops, with the body exactly as sent.
  The MAC is HMAC-SHA256 with the key bytes.
- Key form: base64 of 24 to 64 random bytes, an optional `whsec_` prefix, as the scheme defines
  it. The service refuses an all zero key. `NOTIFY_WEBHOOK_SIGNING_KEY` or
  `NOTIFY_WEBHOOK_SIGNING_KEY_FILE` sets it, never both, like the other secrets. The chart mounts
  a Secret and sets the `_FILE` variable. The key is never logged, never part of a body and never
  part of an error text. The type that holds it prints a fixed marker under every format verb and
  in a log record, also inside a struct with an exported field of that type. The standard library
  cannot call a method on an unexported field, so a struct that holds the key in one must not be
  printed. A bad key gives one fixed startup error that does not repeat the value.
- Replay: the timestamp is part of the signed string, so a replayed request keeps its old
  timestamp and a changed timestamp breaks the signature. The receiver rejects a request whose
  timestamp is outside a window it chooses, for example five minutes, and may remember
  `Webhook-Id` to drop a repeat inside the window. Each retry gets a new timestamp and a new
  signature, the id stays the same. The scheme names no window, so the choice is the receiver's.
- No key: the service sends the webhook unsigned and logs one warning at startup. The other
  choice, refusing to start with the webhook on, would break every installation that runs today
  with the default. An unsigned request is what every receiver gets now, so a receiver that wants
  proof must not accept a request without the three headers. A test pins that no key means no
  signature headers. A key that is set but invalid always stops the start, even with the webhook
  off, so a typo never turns into silent unsigned delivery.
- Test: the send path is run with a fake transport. The test verifies the signature in the
  captured request as a receiver would, with its own code and a golden vector made with
  `openssl`, and shows that a changed body, id, timestamp or key fails the check.
- Visitor facing text: the security page says that a notification is signed with an operator key.
  The form and the privacy text stay as they are, since nothing new is stored or sent.

### Page view counting

- Shape: govue's `analytics` package, wired directly around the mux in `cmd/burnlink`. Off unless
  `UMAMI_URL` and `UMAMI_WEBSITE_ID` are both set. The server reports a view after the page was
  served, so nothing reaches the browser and no cookie is set.
- What is reported: the route pattern only, `/r/{id}` for every request link, never an id, a
  query string or the URL fragment. The fragment never reaches the server at all. The client
  address is masked to its /24 or /48. Do Not Track, Global Privacy Control, prefetch, bots and
  private client addresses are left out, and so are the API and every file the page loads.
- Effect: a counted view says that some page was opened. It never says which link, and a reveal is
  not an event. The server still never receives a key or a plaintext.
- The visitor facing text is the "What is counted" section of the security page.

### Metrics

- Shape: `/metrics` on the metrics listener serves one registry. It holds the Go runtime metrics,
  govue's HTTP metrics (`http_requests_total`, `http_request_duration_seconds`,
  `http_requests_in_flight`) and the business metrics below. The HTTP metrics wrap the mux, so a
  route is a pattern such as `POST /api/v1/secrets/{id}/open`, never a path with an id.
- Names: `burnlink_<noun>_<verb>_total`, built with govue's labelled counters in
  `internal/appmetrics`. The domain packages declare a small `Recorder` interface and import no
  metrics library.
- A label is a fixed enum. A value outside it is counted as `other`. No label holds a user, an id,
  a token, a target, a mail address, an IP address, a path or an error text.

| Metric | Labels and values | Counts |
| --- | --- | --- |
| `burnlink_secrets_created_total` | `notify`: `none`, `webhook`, `mail` | A stored secret, by the notification it asked for. |
| `burnlink_secrets_opened_total` | `result`: `served`, `unavailable` | An open request. `unavailable` is every refusal. |
| `burnlink_notifications_sent_total` | `channel`: `webhook`, `mail`. `result`: `ok`, `error`, `refused` | A pickup notification, counted once when its delivery ends. |

- `refused` is the mail budget. `error` is every other failure, including a notification dropped
  before it started, because the in flight limit was reached or the operator turned the webhook off.
- A store failure while opening is counted as `other` in `result`, apart from the refusals.
- Not counted: a secret that expires unopened, the time to live has no hook in the store.
- The ServiceMonitor that scrapes the port is a chart matter, see the chart's README.

## Alternatives considered

- Keep rewriting old_burnlink in place. Smaller change, no new repository. Rejected: old_burnlink's
  tooling, web-kit and its `simonostendorf/scaffold` generator, belongs to a personal namespace;
  moving the code without moving the repository leaves that mismatch unresolved.
- Depend on web-kit directly instead of govue. Reuses the exact library old_burnlink already runs
  on. Rejected: web-kit is not this organisation's library, and this repository already builds on
  govue, this organisation's own equivalent. Whether govue is a deliberate successor to web-kit or
  an independent library is not recorded anywhere either author's own documentation covers; see
  Open questions.
- Keep a server-rendered page instead of a Vue SPA. Keeps old_burnlink's no-build-step property.
  Rejected for the reason old_burnlink's own ADR 0001 already gave for its predecessor: the design
  system here is Vue components, and a hand-written page is exactly what that system replaces.

## Open questions

- Is govue a deliberate successor to web-kit, or an independent library this organisation wrote
  for the same purpose. Neither repository's own docs say. Next step: ask whoever set up govue, or
  check web-kit's own history once it is reachable.
- Request link's keypair primitive and where the keys live: decided in
  [0003](../adr/0003-request-link-key-material.md). Still open there: whether a submitter can be
  given any way to confirm the public key they were handed belongs to the owner, with the owner
  offline. Nothing was found that does this for an anonymous submitter. Next step: none known.
- The CLI cannot send a pickup notification target yet, and it keeps no ciphertext for a retry
  after a failed store. Next step: a follow up issue if either is wanted.
- Pickup notification by mail: designed in [mail-notification.md](mail-notification.md), with its
  own open questions. The webhook variant is built and decided, see "Pickup notification". Still
  open there: whether port 443 is too strict. The operator switch to turn the webhook off and the
  signature on the request are built.

## Related ADRs

- [0001](../adr/0001-burnlink-succeeds-old-burnlink.md)
- [0002](../adr/0002-the-payload-format-stays-from-old-burnlink.md)
- [0003](../adr/0003-request-link-key-material.md)
