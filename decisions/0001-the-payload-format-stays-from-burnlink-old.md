---
status: accepted
date: 2026-12-20
---

# The payload format stays from the old burnlink

## Context

burnlink.de has run for a while, and links made by it are in chats and mails. Its payload is
AES-256-GCM over a padded JSON plaintext, with an HKDF key from a 32 byte link key and, with a
passphrase, PBKDF2 output. The rebuild could pick a new format, or keep this one.

## Options

- A new format: free to change every constant, but every open link of the old site stops working.
- The same format: a link made by the old site opens on the new one, and the page and the Go code
  have an existing set of vectors to be tested against.

## Decision

Keep the format as it is, version 1. The constants live in `internal/payload/format.json`. The
Go package reads them through `go:embed` and the page imports the same file, so the two cannot
drift apart. The vectors in `testdata/format/vectors.json` and two payloads made by the old site
(`old-burnlink-text.v1`, `old-burnlink-text-with-passphrase.v1`) are decrypted and, with salt and
iv fixed, reproduced byte for byte by both sides.

A change to the layout, the key derivation or a constant is a new version, not an edit. The page
refuses a version it does not know.

## Consequences

- A link of the old site opens on the new one until it expires.
- `crypto.ts` is a port of the old file, not a rewrite. Its constants come from `format.json`.
- The 600000 iterations of PBKDF2 stay fixed per version and are never read from a payload.
