// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { afterEach, describe, expect, it, vi } from 'vitest'

import {
  DecryptError,
  PAD_BLOCK,
  decodeBase64,
  decryptSecret,
  encodeBase64,
  encryptSecret,
  generateLinkKey,
  needsPassphrase,
  parseHeader,
  type Bytes,
  type Content,
} from '../app/utils/crypto'

const dir = fileURLToPath(new URL('../../../testdata/format/', import.meta.url))

interface Vector {
  name: string
  linkKey: string
  passphrase: string
  salt: string
  iv: string
  content: { kind: 'text'; text: string } | { kind: 'file'; name: string; mime: string; data: string }
  payload: string
}

const vectors = (JSON.parse(readFileSync(`${dir}vectors.json`, 'utf8')) as { vectors: Vector[] }).vectors

function fromHex(hex: string): Bytes {
  const out = new Uint8Array(hex.length / 2)
  for (let i = 0; i < out.length; i++) out[i] = parseInt(hex.slice(2 * i, 2 * i + 2), 16)
  return out
}

function input(content: Vector['content']) {
  return content.kind === 'text'
    ? ({ type: 'text', text: content.text } as const)
    : ({ type: 'file', name: content.name, mime: content.mime, data: decodeBase64(content.data) } as const)
}

function sequence(n: number, start: number): Bytes {
  return Uint8Array.from({ length: n }, (_, i) => (start + i) & 0xff)
}

afterEach(() => vi.restoreAllMocks())

// Replaces the random numbers of the browser with the queue, in the order encryptSecret asks.
function fixRandom(...queue: Bytes[]) {
  vi.spyOn(globalThis.crypto, 'getRandomValues').mockImplementation(((array: Uint8Array) => {
    const next = queue.shift()
    if (!next || next.length !== array.length) throw new Error('unexpected random request')
    array.set(next)
    return array
  }) as typeof globalThis.crypto.getRandomValues)
}

describe('the golden vectors', () => {
  for (const vector of vectors) {
    it(`decrypts: ${vector.name}`, async () => {
      const got = await decryptSecret(
        decodeBase64(vector.payload),
        fromHex(vector.linkKey),
        vector.passphrase,
      )
      expect(got.type).toBe(vector.content.kind)
      if (vector.content.kind === 'text') {
        expect(got).toEqual({ type: 'text', text: vector.content.text })
      } else {
        const want = decodeBase64(vector.content.data)
        expect(got).toEqual({
          type: 'file',
          name: vector.content.name,
          mime: vector.content.mime,
          data: want,
        })
      }
    })

    it(`reproduces byte for byte: ${vector.name}`, async () => {
      fixRandom(...(vector.salt ? [fromHex(vector.salt)] : []), fromHex(vector.iv))
      const payload = await encryptSecret(input(vector.content), fromHex(vector.linkKey), vector.passphrase)
      expect(encodeBase64(payload)).toBe(vector.payload)
    })
  }
})

describe('payloads of the old burnlink', () => {
  const files = [
    {
      name: 'plain',
      file: 'old-burnlink-text.v1',
      key: sequence(32, 0),
      passphrase: '',
      text: 'a secret the predecessor already sent',
    },
    {
      name: 'with a passphrase',
      file: 'old-burnlink-text-with-passphrase.v1',
      key: Uint8Array.from({ length: 32 }, (_, i) => 31 - i),
      passphrase: 'correct horse battery staple',
      text: 'a secret that needed a passphrase',
    },
  ]
  for (const item of files) {
    it(`opens and reproduces: ${item.name}`, async () => {
      const raw = new Uint8Array(readFileSync(`${dir}${item.file}`))
      expect(needsPassphrase(raw)).toBe(item.passphrase !== '')
      expect(await decryptSecret(raw, item.key, item.passphrase)).toEqual({ type: 'text', text: item.text })

      const header = parseHeader(raw)
      fixRandom(...(header.salt ? [new Uint8Array(header.salt)] : []), new Uint8Array(header.iv))
      const again = await encryptSecret({ type: 'text', text: item.text }, item.key, item.passphrase)
      expect(Buffer.from(again).equals(Buffer.from(raw))).toBe(true)
    })
  }
})

describe('encryption', () => {
  it('round trips a text and a file', async () => {
    const key = generateLinkKey()
    const text = await encryptSecret({ type: 'text', text: 'hello ✓' }, key)
    expect(await decryptSecret(text, key)).toEqual({ type: 'text', text: 'hello ✓' })

    const data = sequence(300, 7)
    const file = await encryptSecret({ type: 'file', name: 'a.bin', mime: 'x/y', data }, key, 'pass')
    expect(await decryptSecret(file, key, 'pass')).toEqual({ type: 'file', name: 'a.bin', mime: 'x/y', data })
  })

  it('fails with a wrong passphrase and a wrong key', async () => {
    const key = generateLinkKey()
    const payload = await encryptSecret({ type: 'text', text: 'x' }, key, 'right')
    await expect(decryptSecret(payload, key, 'wrong')).rejects.toMatchObject({ code: 'failed' })
    await expect(decryptSecret(payload, generateLinkKey(), 'right')).rejects.toMatchObject({ code: 'failed' })
    await expect(decryptSecret(payload, key)).rejects.toMatchObject({ code: 'passphrase_required' })
  })

  it('pads the plaintext to blocks of 256 bytes', async () => {
    const key = generateLinkKey()
    const small = await encryptSecret({ type: 'text', text: 'a' }, key)
    const tiny = await encryptSecret(
      { type: 'text', text: 'a much longer secret text than the first one' },
      key,
    )
    expect(small.length).toBe(tiny.length)
    expect(small.length).toBe(2 + 12 + PAD_BLOCK + 16)
  })

  it('refuses a payload that was changed', async () => {
    const key = generateLinkKey()
    const payload = await encryptSecret({ type: 'text', text: 'x' }, key)
    const flipped = new Uint8Array(payload)
    flipped[flipped.length - 1] = (flipped[flipped.length - 1] ?? 0) ^ 1
    await expect(decryptSecret(flipped, key)).rejects.toBeInstanceOf(DecryptError)
    const flag = new Uint8Array(payload)
    flag[1] = 1
    await expect(decryptSecret(flag, key, 'x')).rejects.toBeInstanceOf(DecryptError)
    const version = new Uint8Array(payload)
    version[0] = 2
    await expect(decryptSecret(version, key)).rejects.toMatchObject({ code: 'unsupported' })
    await expect(decryptSecret(new Uint8Array(1), key)).rejects.toMatchObject({ code: 'malformed' })
  })

  it('refuses a key that is not 32 bytes', async () => {
    await expect(encryptSecret({ type: 'text', text: 'x' }, new Uint8Array(31))).rejects.toBeInstanceOf(
      DecryptError,
    )
  })

  it('never returns content of an unknown shape', async () => {
    const key = generateLinkKey()
    const payload = await encryptSecret({ type: 'text', text: 'x' }, key)
    expect((await decryptSecret(payload, key)) satisfies Content).toEqual({ type: 'text', text: 'x' })
    await expect(encryptSecret({ type: 'nope' } as never, key)).rejects.toBeInstanceOf(TypeError)
  })
})
