---
status: accepted
date: 2026-12-26
---

# A reply is sealed to a key in the link

## Context

A request link lets someone send one secret back to the person who made the link. The sender has
no shared key with them, so the format needs an asymmetric step. Decision 0001 fixes payload
version 1, and the server stays unable to read anything.

## Options

- ECDH P-256 that wraps the link key of a v1 payload. The public key is 65 bytes, WebCrypto keeps
  the private key non-extractable, and payload v1 stays as it is.
- RSA-OAEP that wraps the link key. The public key is about 400 bytes in the link.
- A payload version 2 with the asymmetric step inside. It changes both sides of the format.

## Decision

ECDH P-256 around a v1 payload. The constants are in `internal/payload/request-format.json`, the
vectors in `testdata/format/request-vectors.json`.

- The link is `/{locale}/r#{id}.{public key}`, the key as an uncompressed point. The id stays in
  the fragment, as in 0003.
- A sealed reply is `version | ephemeral public key (65) | iv (12) | wrapped link key with tag
  (48) | v1 payload`. The payload has no passphrase.
- The wrapping key is HKDF-SHA-256 over the ECDH output, with the ephemeral public key followed by
  the owner's public key as salt and `burnlink.de request v1 aes-256-gcm` as info. Everything
  before the wrapped key is its additional data.
- `POST /api/v1/requests` makes an id and a token. One reply is accepted, within the lifetime of
  the request, and handed out once to a caller with the token.
- `secret:request:<id>` holds the SHA-256 of the token and the expiry. `secret:reply:<id>:<hash of
  the token>` holds the reply. The store needs no command and no key prefix it did not need before.

## Consequences

- The private key exists in one browser profile. Deleted site data loses the reply.
- The public key in a link is not authenticated. Whoever replaces the link gets the secret.
- A reply takes the request before it writes the reply key. When that write fails, the request is
  used up without a reply, and the sender has to ask for a new link.
- While no reply is there, the server cannot read the stored token hash without taking the
  request. A check then answers `waiting` for any well formed token, which tells no more than the
  `HEAD` that anyone with the link may send.
