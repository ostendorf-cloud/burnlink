// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { DecryptError, decodeBase64, encodeBase64, encryptSecret, type Bytes } from '../app/utils/crypto'
import { REPLY_OVERHEAD, generateRequestKeys, sealReply, unsealReply } from '../app/utils/request-crypto'

const path = fileURLToPath(new URL('../../../testdata/format/request-vectors.json', import.meta.url))

interface Vector {
  name: string
  ownerPrivateKey: string
  ownerPublicKey: string
  ephemeralPrivateKey: string
  ephemeralPublicKey: string
  linkKey: string
  payloadIv: string
  wrapIv: string
  content: { kind: 'text' | 'file'; text: string; name: string; mime: string; data: string }
  sealed: string
}

const vectors = (JSON.parse(readFileSync(path, 'utf8')) as { vectors: Vector[] }).vectors

function fromHex(hex: string): Bytes {
  const out = new Uint8Array(hex.length / 2)
  for (let i = 0; i < out.length; i++) out[i] = parseInt(hex.slice(2 * i, 2 * i + 2), 16)
  return out
}

function base64url(bytes: Uint8Array): string {
  return Buffer.from(bytes).toString('base64url')
}

const curve = { name: 'ECDH', namedCurve: 'P-256' }

async function keyPair(privateHex: string, publicHex: string): Promise<CryptoKeyPair> {
  const point = fromHex(publicHex)
  const jwk = {
    kty: 'EC',
    crv: 'P-256',
    x: base64url(point.subarray(1, 33)),
    y: base64url(point.subarray(33)),
    d: base64url(fromHex(privateHex)),
  }
  return {
    privateKey: await crypto.subtle.importKey('jwk', jwk, curve, false, ['deriveBits']),
    publicKey: await crypto.subtle.importKey('raw', point, curve, true, []),
  }
}

function content(v: Vector) {
  return v.content.kind === 'text'
    ? ({ type: 'text', text: v.content.text } as const)
    : ({
        type: 'file',
        name: v.content.name,
        mime: v.content.mime,
        data: decodeBase64(v.content.data),
      } as const)
}

afterEach(() => vi.restoreAllMocks())

describe('the shared vectors', () => {
  for (const v of vectors) {
    it(`opens and reproduces ${v.name}`, async () => {
      const owner = await keyPair(v.ownerPrivateKey, v.ownerPublicKey)
      const ephemeral = await keyPair(v.ephemeralPrivateKey, v.ephemeralPublicKey)
      const ownerPublic = fromHex(v.ownerPublicKey)

      expect(await unsealReply(owner.privateKey, ownerPublic, decodeBase64(v.sealed))).toEqual(content(v))

      const random = [fromHex(v.linkKey), fromHex(v.payloadIv), fromHex(v.wrapIv)]
      vi.spyOn(crypto, 'getRandomValues').mockImplementation(((array: Uint8Array) => {
        const next = random.shift()
        if (!next || next.length !== array.length) throw new Error('unexpected random request')
        array.set(next)
        return array
      }) as typeof crypto.getRandomValues)
      vi.spyOn(crypto.subtle, 'generateKey').mockResolvedValue(ephemeral as never)

      expect(encodeBase64(await sealReply(ownerPublic, content(v)))).toBe(v.sealed)
    })
  }
})

describe('a reply', () => {
  it('has a private key that cannot be read out', async () => {
    const keys = await generateRequestKeys()
    expect(keys.publicKey).toHaveLength(65)
    expect(keys.privateKey.extractable).toBe(false)
    await expect(crypto.subtle.exportKey('pkcs8', keys.privateKey)).rejects.toThrow()
    await expect(crypto.subtle.exportKey('jwk', keys.privateKey)).rejects.toThrow()
  })

  it('comes back as it was sealed, 126 bytes longer than its payload', async () => {
    const keys = await generateRequestKeys()
    const sent = { type: 'text', text: 'for your eyes' } as const
    const sealed = await sealReply(keys.publicKey, sent)
    const payload = await encryptSecret(sent, new Uint8Array(32))
    expect(REPLY_OVERHEAD).toBe(126)
    expect(sealed).toHaveLength(payload.length + REPLY_OVERHEAD)
    expect(await unsealReply(keys.privateKey, keys.publicKey, sealed)).toEqual(sent)
  })

  it('is refused when anything in it or the key differs', async () => {
    const v = vectors[0]!
    const owner = await keyPair(v.ownerPrivateKey, v.ownerPublicKey)
    const ownerPublic = fromHex(v.ownerPublicKey)
    const sealed = decodeBase64(v.sealed)
    const other = await generateRequestKeys()
    const flip = (index: number) => {
      const out = sealed.slice()
      out[index]! ^= 1
      return out
    }
    const otherPoint = sealed.slice()
    otherPoint.set(other.publicKey, 1)

    const cases: [string, Bytes, string][] = [
      ['nothing', new Uint8Array(0), 'malformed'],
      ['no payload', sealed.subarray(0, 126), 'malformed'],
      ['another version', flip(0), 'unsupported'],
      ['another ephemeral key', otherPoint, 'failed'],
      ['a point off the curve', flip(65), 'malformed'],
      ['a changed iv', flip(66), 'failed'],
      ['a changed wrap', flip(78), 'failed'],
      ['a changed payload', flip(sealed.length - 1), 'failed'],
    ]
    for (const [name, blob, code] of cases) {
      const error = await unsealReply(owner.privateKey, ownerPublic, blob).catch((e: unknown) => e)
      expect(error, name).toBeInstanceOf(DecryptError)
      expect((error as DecryptError).code, name).toBe(code)
    }
    await expect(unsealReply(other.privateKey, other.publicKey, sealed)).rejects.toMatchObject({
      code: 'failed',
    })
  })
})
