# Pickup notification by mail

Issues #10 and #85. The webhook half of #10 is built, see "Pickup notification" in
[burnlink.md](burnlink.md). This document designs the mail half, #85, on top of it.

## Problem

- A sender who has no webhook receiver cannot learn that a link was opened.
- A mail needs a person's address, and the address is personal data that the server then holds.
- The address is typed by an anonymous sender, and it can belong to someone else.
- A server that mails any address on request is a tool for unwanted mail.
- A mail leaves the service's own network and passes through a provider the service does not run.

## Goals

- A sender may attach a mail address, a webhook URL or nothing. Nothing stays the default.
- Opening a secret sends one mail with the id and the time, never the payload or the key.
- The mail says nothing about who opened the link. The server does not know that either.
- The address is deleted when the secret is opened, and at the latest when the lifetime ends.
- The address never appears in a log, an error, an API answer or a metric.
- A failed mail never blocks or reverses the redemption.
- Without a configured mail sender the form offers no mail field and the server refuses a mail target.
- The server cannot be used to send a flood of mail to one address, or a large volume overall.
- Retry and timeout follow the webhook decision: 3 attempts, 5 s each, 20 s in total.

## Non goals

- Notifying the recipient.
- A delivery guarantee. A mail can be lost, and the page says so.
- A confirmation mail that proves the sender owns the address.
- Internationalised addresses. Only ASCII addresses pass.
- A kill switch and a signature for the webhook. They stay open on #10. The Helm chart's egress
  policy can only block every webhook call or allow all public ones, see its README.

## Approach

- Transport: SMTP through the standard library, to a relay the operator names. No new dependency.
- The operator sets `MAIL_SMTP_ADDR` and `MAIL_FROM`. Without `MAIL_SMTP_ADDR` the feature is off.
- Credentials come from `MAIL_SMTP_USERNAME` and `MAIL_SMTP_PASSWORD`, each with a `_FILE` twin.
- The connection needs TLS: STARTTLS by default, or implicit TLS with `MAIL_SMTP_IMPLICIT_TLS`.
  Plain SMTP is refused.
- `MAIL_MAX_PER_HOUR` sets the total budget of the whole application, 60 by default. A `MAIL_*`
  setting without `MAIL_SMTP_ADDR`, or a relay without `MAIL_FROM` or `MAIL_BUDGET_KEY`, is a
  startup error.
- `MAIL_BUDGET_KEY`, or the file named by `MAIL_BUDGET_KEY_FILE`, is the HMAC key of the budget. It
  is 32 random bytes written as 64 hex characters, for example from `openssl rand -hex 32`, and it
  is not all zero. The operator makes it once and every pod gets the same one. It is never
  generated at start and never kept in the store. A key that is missing or malformed is a startup
  error, and there is no fallback to a key made by the process. The key is never printed.
- The relay is chosen by the operator, so it is trusted and needs no address guard.
- The Helm chart carries the mail settings. The relay login and the budget key reach the pod as
  files from existing Secrets, never as values. See `charts/burnlink/README.md`.
- The chart's egress policy is on by default. It opens the relay port to any destination until the
  operator sets `networkPolicy.mail.to`. A relay on port 443 needs that value, or the render fails.
- `GET /api/v1/config` reports `notifyMail`, so the page shows the field only when mail is on.
- `POST /api/v1/secrets` takes `notifyMail` next to `notifyUrl`. Both together are refused.
- Store time check: a strict address grammar, ASCII only, at most 254 bytes, no display name, no
  comment, no quoted local part, no address literal, at least two domain labels.
- The strict grammar also keeps a line break or a command out of the SMTP dialogue.
- Storage: the same key `notify:<id>` with the secret's lifetime, value `mailto:<address>`.
  A webhook value always starts with `https://`, so the two cannot be confused.
- Delivery: the notifier dispatches on that prefix and shares the in flight cap and the retry loop.
- Retry: a 4xx reply and a transport error retry. A 5xx reply stops at once.
- The message is plain text, fixed, in English. It has the id, the time and one sentence on why
  the recipient got it. It has no link, no image and no tracking.
- Headers: `Auto-Submitted: auto-generated`, a random `Message-ID` under the sender's domain.
  No server host name enters a header.
- Abuse budget, counted in the store and shared by all pods: at most 3 mails per recipient per hour
  and at most `MAIL_MAX_PER_HOUR` mails per hour in total, 60 by default. A mail over budget is
  dropped and logged with a fixed reason.
- The window is fixed, one hour from the first mail. A counter is `INCR` plus `PEXPIRE key ms NX`
  in one `MULTI` and `EXEC`: the first call starts the lifetime, a later call never extends it, and
  a key that lost its lifetime gets one again. `NX` needs Redis 7 or Valkey.
- Keys: `mailbudget:addr:<hex>` and `mailbudget:total`. `<hex>` is the HMAC-SHA-256 of the lower
  case address under `MAIL_BUDGET_KEY`, 64 characters. A key holds no address, and every counter
  is gone after at most one hour.
- Order of the draws: the address counter first, then the total. A flood to one address stops at
  the address counter and does not use up the total. A mail the total refuses has already drawn
  from its address, so that address may be refused for the rest of the hour.
- Rotation: a new key maps every address to a new counter, so the counters of the running hour
  start again. The old keys end with their lifetime. The total counter does not depend on the key.
- Failure: if the store cannot count, the mail is not sent. It is not retried and the log names
  only "mail budget unavailable", never the key, the host or the address. The secret is created
  and opened as before. A budget that is open when the store is down would let a flood through,
  so the budget fails closed.
- A retry of one mail draws once. The budget runs before the first attempt only.
- Logging: one line with a fixed reason, never the address, the host or the id.
- Privacy text: the page, the security page and `PrivacyText.vue` in German and English name the
  mail address, the provider that relays it and the deletion. The owner reviews them.

What the mail provider sees: the address, the id, the time and the operator's server address. It
sees no secret and no reader.

## Alternatives considered

Consent of the address owner:

- Mail the address as typed, with a budget (recommended). Matches #85 and keeps one step for the
  sender. Residual risk: a third party can get up to 3 unrequested mails an hour.
- Confirm the address first through a link in a mail. Rejected: it mails the third party as well,
  adds a pending state and a second address copy, and breaks the single step form.
- Allow only the operator's own domains. Not built: it suits a private install and not the public
  site. Cheap to add later as an operator setting.
- Offer no mail. This is the safe answer to the consent risk, and the owner may still choose it.

Transport:

- SMTP to an operator relay (recommended). Standard, no dependency, works with any provider.
- An HTTP mail API of one provider. Rejected: it locks the service to a vendor and needs a second
  outbound request guard.
- A direct send from the pod to the recipient's mail server. Rejected: it needs port 25 egress, a
  reputation and a reverse DNS record, and it makes the pod itself a mail relay.

Budget:

- Counters in the store under an HMAC (chosen, since issue #99). Exact across pods and restarts. The
  store holds a recipient derived value, but only the keyed hash and only for an hour.
- Per recipient and in total, in memory per pod (first version). Rejected: with N pods the
  real limit is N times the stated one, and a restart starts the count again.
- Only the existing per client rate limit. Rejected: it does not stop many clients mailing one address.

## Open questions

- Owner: is unrequested mail to a third party acceptable on burnlink.de, with a budget of 3 an
  hour per address? The feature is off until the operator configures it, so the answer can wait.
- Owner: does the relay for burnlink.de exist, and which domain signs the mail with SPF and DKIM?
- Owner: are 3 per address and 60 in total per hour for the whole application the right numbers?
- Owner: review of the privacy wording in `PrivacyText.vue` and `SecurityView.vue`.
- Next step on request: an operator allow list of mail domains for private installs.

## Related ADRs

- None yet. The transport and the consent model become an ADR once the owner has decided.
