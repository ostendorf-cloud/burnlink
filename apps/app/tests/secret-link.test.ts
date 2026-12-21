// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { encodeBase64url } from '../app/utils/crypto'
import { MissingKeyError, linkFromFragment, secretURL } from '../app/utils/secret-link'
import { safeName } from '../app/utils/safe-name'

const key = Uint8Array.from({ length: 32 }, (_, i) => i)

const id = 'AAAAAAAAAAAAAAAAAAAAAA'
const encodedKey = encodeBase64url(key)

describe('secretURL', () => {
  it('puts the id and the key after the #', () => {
    const url = secretURL('https://burnlink.de', '/en-US/s', id, key)
    expect(url).toBe(`https://burnlink.de/en-US/s#${id}.${encodedKey}`)
    const parsed = new URL(url)
    expect(parsed.search).toBe('')
    expect(parsed.pathname).toBe('/en-US/s')
    expect(parsed.pathname).not.toContain(id)
  })
})

describe('linkFromFragment', () => {
  it('reads an id and a key', () => {
    expect(linkFromFragment(`${id}.${encodedKey}`)).toEqual({ id, key })
  })

  it.each([
    ['empty', ''],
    ['no dot', id],
    ['only a key', encodedKey],
    ['two dots', `${id}.${encodedKey}.x`],
    ['empty id', `.${encodedKey}`],
    ['empty key', `${id}.`],
    ['id too short', `${id.slice(0, -4)}.${encodedKey}`],
    ['id too long', `${id}AAAA.${encodedKey}`],
    ['id not canonical', `${id.slice(0, -1)}B.${encodedKey}`],
    ['id in the standard alphabet', `AAAAAAAAAAAAAAAAAAA+/A.${encodedKey}`],
    ['key not base64url', `${id}.a b`],
    ['key in the standard alphabet', `${id}.ab+/`],
    ['key padded', `${id}.${encodedKey}=`],
    ['key too short', `${id}.${encodeBase64url(key.subarray(0, 31))}`],
    ['key too long', `${id}.${encodeBase64url(new Uint8Array(33))}`],
    ['key not canonical', `${id}.${encodedKey.slice(0, -1)}B`],
  ])('refuses %s', (_name, fragment) => {
    expect(() => linkFromFragment(fragment)).toThrow(MissingKeyError)
  })
})

describe('safeName', () => {
  it.each([
    ['../id_ed25519', '.._id_ed25519'],
    ['a\\b', 'a_b'],
    ['', 'secret'],
    ['..', 'secret'],
    ['a‮b', 'ab'],
  ])('cleans %j', (name, want) => {
    expect(safeName(name)).toBe(want)
  })

  it('caps the length', () => {
    expect([...safeName('x'.repeat(500))]).toHaveLength(120)
  })
})
