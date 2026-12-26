// SPDX-License-Identifier: Apache-2.0

// The one time secret's own URL: /<locale>/s#<id>.<key>. The id and the key travel only in the
// fragment, which a browser never sends to a server, so no log of a page load holds either.
// The separator . is not in the base64url alphabet.

import { KEY_BYTES, decodeBase64url, encodeBase64url, type Bytes } from './crypto'

// A secret id is 16 bytes (SecretId in api/openapi.yaml), 22 characters of base64url.
const ID_BYTES = 16

/** Thrown when a link has no usable key. Raised before the server is asked. */
export class MissingKeyError extends Error {
  constructor() {
    super(
      'this link is missing its key. Open the link exactly as it was shared, including everything after the #',
    )
    this.name = 'MissingKeyError'
  }
}

/** isLinkId reports whether text is an id: the canonical base64url of exactly 16 bytes. */
export function isLinkId(text: string): boolean {
  try {
    return decodeBase64url(text).length === ID_BYTES
  } catch {
    return false
  }
}

/** secretURL builds the link a sender shares. The path is the localized path of the page. */
export function secretURL(origin: string, path: string, id: string, linkKey: Bytes): string {
  return `${origin}${path}#${id}.${encodeBase64url(linkKey)}`
}

/**
 * linkFromFragment reads the id and the key out of a fragment (without the #). The fragment
 * is <id>.<key>. The id must be exactly 16 bytes and the key exactly 32 bytes of canonical
 * base64url, so a mangled link is told apart from a failed decryption without spending the
 * secret and without asking the server.
 */
export function linkFromFragment(fragment: string): { id: string; key: Bytes } {
  const parts = fragment.split('.')
  if (parts.length !== 2) throw new MissingKeyError()
  const [id, encodedKey] = parts as [string, string]
  let key: Bytes
  try {
    key = decodeBase64url(encodedKey)
  } catch {
    throw new MissingKeyError()
  }
  if (!isLinkId(id) || key.length !== KEY_BYTES) throw new MissingKeyError()
  return { id, key }
}
