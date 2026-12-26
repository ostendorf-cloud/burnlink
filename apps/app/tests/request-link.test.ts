// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { generateRequestKeys } from '../app/utils/request-crypto'
import { requestFromFragment, requestURL } from '../app/utils/request-link'
import { isStaleRequest } from '../app/utils/request-store'
import { MissingKeyError } from '../app/utils/secret-link'

const id = 'AAAAAAAAAAAAAAAAAAAAAA'

describe('a request link', () => {
  it('carries the id and the public key in the fragment', async () => {
    const { publicKey } = await generateRequestKeys()
    const url = requestURL('https://burnlink.de', '/en-US/r', id, publicKey)
    expect(url).toMatch(/^https:\/\/burnlink\.de\/en-US\/r#[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{87}$/)
    expect(requestFromFragment(url.split('#')[1]!)).toEqual({ id, publicKey })
  })

  it('refuses anything else', async () => {
    const { publicKey } = await generateRequestKeys()
    const key = requestURL('', '', id, publicKey).split('.')[1]!
    const compressed = Buffer.from(publicKey)
    compressed[0] = 2
    for (const fragment of [
      '',
      id,
      key,
      `${id}.`,
      `${id}.${key}.x`,
      `${id}.${key}=`,
      `${id}.${key.slice(1)}`,
      `${id}.${compressed.toString('base64url')}`,
      `${id.slice(1)}.${key}`,
      `AAAAAAAAAAAAAAAAAAAAAB.${key}`,
    ]) {
      expect(() => requestFromFragment(fragment), fragment).toThrow(MissingKeyError)
    }
  })
})

describe('a saved request', () => {
  it('stays for 24 hours after its expiry', () => {
    const day = 24 * 60 * 60 * 1000
    expect(isStaleRequest(1000, 0)).toBe(false)
    expect(isStaleRequest(1000, 1000 + day)).toBe(false)
    expect(isStaleRequest(1000, 1001 + day)).toBe(true)
  })
})
