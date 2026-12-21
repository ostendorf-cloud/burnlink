// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { encodeBase64url } from '../app/utils/crypto'
import { MissingKeyError, linkKeyFromFragment, secretURL } from '../app/utils/secret-link'
import { safeName } from '../app/utils/safe-name'

const key = Uint8Array.from({ length: 32 }, (_, i) => i)

describe('secretURL', () => {
  it('puts the key after the #', () => {
    const url = secretURL('https://burnlink.de', '/en-US/s/AAAAAAAAAAAAAAAAAAAAAA', key)
    expect(url).toBe(`https://burnlink.de/en-US/s/AAAAAAAAAAAAAAAAAAAAAA#${encodeBase64url(key)}`)
    expect(new URL(url).search).toBe('')
  })
})

describe('linkKeyFromFragment', () => {
  it('reads a key', () => {
    expect(linkKeyFromFragment(encodeBase64url(key))).toEqual(key)
  })

  it.each([
    ['empty', ''],
    ['not base64url', 'a b'],
    ['standard alphabet', 'ab+/'],
    ['padded', `${encodeBase64url(key)}=`],
    ['too short', encodeBase64url(key.subarray(0, 31))],
    ['too long', encodeBase64url(new Uint8Array(33))],
    ['not canonical', `${encodeBase64url(key).slice(0, -1)}B`],
  ])('refuses %s', (_name, fragment) => {
    expect(() => linkKeyFromFragment(fragment)).toThrow(MissingKeyError)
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
