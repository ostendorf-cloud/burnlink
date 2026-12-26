// SPDX-License-Identifier: Apache-2.0

// A sealed reply to a request link, WebCrypto only. internal/payload/request.go is the other side,
// and testdata/format/request-vectors.json pins the bytes. See
// decisions/0004-a-reply-is-sealed-to-a-key-in-the-link.md.
//
//   version (1 byte) | ephemeral public key (65) | iv (12) |
//   AES-256-GCM of the link key with its tag (48) | v1 payload
//
// Everything before the wrapped link key is its additional data. The payload is the one of a secret
// without a passphrase, under a link key that only the wrap holds.

import format from '../../../../internal/payload/request-format.json'

import {
  DecryptError,
  IV_BYTES as PAYLOAD_IV_BYTES,
  KEY_BYTES,
  TAG_BYTES as PAYLOAD_TAG_BYTES,
  concatBytes,
  decryptSecret,
  encryptSecret,
  generateLinkKey,
  parseHeader,
  type Bytes,
  type Content,
  type ContentInput,
} from './crypto'

export const REQUEST_VERSION = format.version
export const PUBLIC_KEY_BYTES = format.publicKeyBytes
const HEADER_BYTES = 1 + PUBLIC_KEY_BYTES + format.ivBytes
/** How many bytes a sealed reply is longer than its payload. */
export const REPLY_OVERHEAD = HEADER_BYTES + KEY_BYTES + format.tagBytes
// The shortest payload: version, flags, iv and tag.
const MIN_PAYLOAD_BYTES = 2 + PAYLOAD_IV_BYTES + PAYLOAD_TAG_BYTES

const curve = { name: 'ECDH', namedCurve: format.curve }

export interface RequestKeys {
  /** Not extractable: it can derive a key in this browser and cannot be read out. */
  privateKey: CryptoKey
  /** The uncompressed point, as it is written into the link. */
  publicKey: Bytes
}

/** A key pair for one request link. */
export async function generateRequestKeys(): Promise<RequestKeys> {
  const pair = await globalThis.crypto.subtle.generateKey(curve, false, ['deriveBits'])
  const publicKey = new Uint8Array(await globalThis.crypto.subtle.exportKey('raw', pair.publicKey))
  return { privateKey: pair.privateKey, publicKey }
}

/** importPublicKey refuses, as a DecryptError, what is not a point of the curve. */
export async function importPublicKey(publicKey: Bytes): Promise<CryptoKey> {
  if (publicKey.length !== PUBLIC_KEY_BYTES) {
    throw new DecryptError('malformed', 'not a public key')
  }
  try {
    return await globalThis.crypto.subtle.importKey('raw', publicKey, curve, false, [])
  } catch {
    throw new DecryptError('malformed', 'not a public key')
  }
}

// The key around the link key. The salt names both public keys, the ephemeral one first.
async function wrappingKey(
  privateKey: CryptoKey,
  publicKey: CryptoKey,
  ephemeralPublic: Bytes,
  ownerPublic: Bytes,
  usage: 'encrypt' | 'decrypt',
): Promise<CryptoKey> {
  const { subtle } = globalThis.crypto
  const shared = new Uint8Array(
    await subtle.deriveBits({ name: 'ECDH', public: publicKey }, privateKey, format.sharedSecretBytes * 8),
  )
  const base = await subtle.importKey('raw', shared, 'HKDF', false, ['deriveKey'])
  shared.fill(0)
  return subtle.deriveKey(
    {
      name: 'HKDF',
      hash: format.hkdf.hash,
      salt: concatBytes(ephemeralPublic, ownerPublic),
      info: new TextEncoder().encode(format.hkdf.info),
    },
    base,
    { name: 'AES-GCM', length: 256 },
    false,
    [usage],
  )
}

/** sealReply returns a reply that only the private key of ownerPublic opens. */
export async function sealReply(ownerPublic: Bytes, content: ContentInput): Promise<Bytes> {
  const { subtle } = globalThis.crypto
  const owner = await importPublicKey(ownerPublic)
  const linkKey = generateLinkKey()
  try {
    const payload = await encryptSecret(content, linkKey)
    const ephemeral = await subtle.generateKey(curve, false, ['deriveBits'])
    const ephemeralPublic = new Uint8Array(await subtle.exportKey('raw', ephemeral.publicKey))
    const iv = globalThis.crypto.getRandomValues(new Uint8Array(format.ivBytes))
    const header = concatBytes(new Uint8Array([REQUEST_VERSION]), ephemeralPublic, iv)
    const key = await wrappingKey(ephemeral.privateKey, owner, ephemeralPublic, ownerPublic, 'encrypt')
    const wrapped = new Uint8Array(
      await subtle.encrypt({ name: 'AES-GCM', iv, additionalData: header, tagLength: 128 }, key, linkKey),
    )
    return concatBytes(header, wrapped, payload)
  } finally {
    linkKey.fill(0)
  }
}

/** unsealReply returns the content of a reply, or throws a DecryptError. */
export async function unsealReply(
  privateKey: CryptoKey,
  ownerPublic: Bytes,
  sealed: Bytes,
): Promise<Content> {
  if (sealed.length < 1) throw new DecryptError('malformed', 'reply too short')
  if (sealed[0] !== REQUEST_VERSION) throw new DecryptError('unsupported', 'unknown reply version')
  if (sealed.length < REPLY_OVERHEAD + MIN_PAYLOAD_BYTES) {
    throw new DecryptError('malformed', 'reply too short')
  }
  const ephemeralPublic = sealed.subarray(1, 1 + PUBLIC_KEY_BYTES)
  const header = sealed.subarray(0, HEADER_BYTES)
  const ephemeral = await importPublicKey(ephemeralPublic)
  const key = await wrappingKey(privateKey, ephemeral, ephemeralPublic, ownerPublic, 'decrypt')
  let linkKey: Bytes
  try {
    linkKey = new Uint8Array(
      await globalThis.crypto.subtle.decrypt(
        {
          name: 'AES-GCM',
          iv: header.subarray(HEADER_BYTES - format.ivBytes),
          additionalData: header,
          tagLength: 128,
        },
        key,
        sealed.subarray(HEADER_BYTES, REPLY_OVERHEAD),
      ),
    )
  } catch {
    throw new DecryptError('failed', 'decryption failed')
  }
  try {
    const payload = sealed.subarray(REPLY_OVERHEAD)
    if (parseHeader(payload).hasPassphrase) {
      throw new DecryptError('unsupported', 'a reply has no passphrase')
    }
    return await decryptSecret(payload, linkKey)
  } finally {
    linkKey.fill(0)
  }
}
