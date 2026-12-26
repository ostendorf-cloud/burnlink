// SPDX-License-Identifier: Apache-2.0

// A request link: /<locale>/r#<id>.<public key>. The id and the public key of the owner travel only
// in the fragment, as the id and the key of a secret do.

import { decodeBase64url, encodeBase64url, type Bytes } from './crypto'
import { PUBLIC_KEY_BYTES } from './request-crypto'
import { MissingKeyError, isLinkId } from './secret-link'

// The first byte of an uncompressed point.
const UNCOMPRESSED = 0x04

/** requestURL builds the link an owner shares. The path is the localized path of the page. */
export function requestURL(origin: string, path: string, id: string, publicKey: Bytes): string {
  return `${origin}${path}#${id}.${encodeBase64url(publicKey)}`
}

/**
 * requestFromFragment reads the id and the public key out of a fragment (without the #), and
 * refuses anything else before the server is asked. Whether the point lies on the curve is checked
 * by importPublicKey.
 */
export function requestFromFragment(fragment: string): { id: string; publicKey: Bytes } {
  const parts = fragment.split('.')
  if (parts.length !== 2) throw new MissingKeyError()
  const [id, encodedKey] = parts as [string, string]
  let publicKey: Bytes
  try {
    publicKey = decodeBase64url(encodedKey)
  } catch {
    throw new MissingKeyError()
  }
  if (!isLinkId(id) || publicKey.length !== PUBLIC_KEY_BYTES || publicKey[0] !== UNCOMPRESSED) {
    throw new MissingKeyError()
  }
  return { id, publicKey }
}
