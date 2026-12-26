---
status: accepted
date: 2026-12-26
---

# A notification target is stored beside the secret

## Context

A sender can ask to be told once when a secret is opened, by webhook or by mail. The server then
has to keep a URL or an address until the secret is opened or expires. The server makes a request
to a host that a stranger names, and it sends mail to an address that a stranger names.

## Options

- The target under its own key `notify:<id>`, written with `SET NX` and taken with `GETDEL`.
- The target inside the value of the secret. It changes the stored format, and secrets stored
  before the update need a second code path.
- A Lua script that takes secret and target in one step. The store gets a new command.
- Limits for mail as counters in Valkey. They hold for all replicas, and Valkey then stores a hash
  of each address.

## Decision

- The server stores one target per secret, in plain text, for webhook or mail and never both. The
  core promise holds: it still cannot read a secret, and a notification holds neither id nor link.
- The key is `notify:<id>`, with the lifetime of the secret. The target is written before the
  secret. Only the caller who took the secret takes the target.
- The operator switches each channel on. Both are off by default.
- A webhook goes to `https` on port 443. The guard judges the address of the connection and allows
  global unicast only. `NOTIFY_WEBHOOK_ALLOW_PRIVATE` adds RFC 1918 and `fc00::/7`.
- Delivery is best effort: at most three attempts in memory, no queue.
- Mail is limited to 3 per address and 100 in total per hour, counted in each process.

## Consequences

- Whoever reads the store sees the URL, the label, the signing secret or the address.
- An ACL user of the store needs the keys `notify:*` when a channel is on.
- A process that stops can lose a notification, and the sender does not learn of it.
- With several replicas each process counts its own mail limit.
