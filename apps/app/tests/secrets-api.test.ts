// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it, vi } from 'vitest'
import { ApiError, createApiClient, toApiError } from '@burnlink/api-client'

import { decodeBase64 } from '../app/utils/crypto'
import { checkSecret, getConfig, loadSettings, openSecret, storeSecret } from '../app/utils/secrets-api'

const problem = (status: number, code: string) =>
  new Response(JSON.stringify({ type: 'about:blank', title: 'x', status, code }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  })

function client(respond: (request: Request) => Response | Promise<Response>) {
  const fetchMock = vi.fn(async (request: Request) => respond(request))
  return {
    api: createApiClient('http://api.test/', { fetch: fetchMock as unknown as typeof fetch }),
    fetchMock,
  }
}

describe('toApiError', () => {
  it('keeps the code of a problem', () => {
    const error = toApiError(429, { type: 'about:blank', title: 'Slow', status: 429, code: 'rate_limited' })
    expect(error).toBeInstanceOf(ApiError)
    expect(error.code).toBe('rate_limited')
  })

  it('maps what it does not know', () => {
    expect(toApiError(400, { type: 'x', title: 'x', status: 400, code: 'new' }).code).toBe('unknown')
    expect(toApiError(502, null).code).toBe('internal')
    expect(toApiError(404, null).code).toBe('not_found')
  })
})

describe('the calls of the page', () => {
  it('stores a ciphertext as base64 and reads the id', async () => {
    const { api, fetchMock } = client(async (request) => {
      expect(await request.json()).toEqual({ ciphertext: 'AQID', lifetimeSeconds: 60 })
      return Response.json(
        { id: 'AAAAAAAAAAAAAAAAAAAAAA', expiresAt: '2026-12-20T10:00:00Z' },
        { status: 201 },
      )
    })
    const stored = await storeSecret(api, new Uint8Array([1, 2, 3]), 60)
    expect(stored.id).toBe('AAAAAAAAAAAAAAAAAAAAAA')
    expect(stored.expiresAt.toISOString()).toBe('2026-12-20T10:00:00.000Z')
    const request = fetchMock.mock.calls[0]![0]
    expect(request.url).toBe('http://api.test/api/v1/secrets')
    expect(request.credentials).toBe('omit')
  })

  it('checks with HEAD and treats a 404 as gone', async () => {
    const { api, fetchMock } = client(() => new Response(null, { status: 404 }))
    await expect(checkSecret(api, 'AAAAAAAAAAAAAAAAAAAAAA')).rejects.toMatchObject({
      status: 404,
      code: 'not_found',
    })
    expect(fetchMock.mock.calls[0]![0].method).toBe('HEAD')
  })

  it('opens with POST and a JSON body and decodes the ciphertext', async () => {
    const { api, fetchMock } = client(() => Response.json({ ciphertext: 'AQID' }))
    expect(await openSecret(api, 'AAAAAAAAAAAAAAAAAAAAAA')).toEqual(decodeBase64('AQID'))
    const request = fetchMock.mock.calls[0]![0]
    expect(request.method).toBe('POST')
    expect(request.headers.get('content-type')).toBe('application/json')
    expect(request.url.endsWith('/api/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA/open')).toBe(true)
  })

  it('reads the limits and the error codes', async () => {
    const config = { maxCiphertextBytes: 10, lifetime: { minSeconds: 1, maxSeconds: 2, defaultSeconds: 1 } }
    expect(await getConfig(client(() => Response.json(config)).api)).toEqual(config)
    await expect(
      storeSecret(client(() => problem(413, 'payload_too_large')).api, new Uint8Array(1)),
    ).rejects.toMatchObject({
      code: 'payload_too_large',
    })
  })
})

describe('loadSettings', () => {
  const answer = (body: string, type = 'application/json', status = 200) =>
    (async () => new Response(body, { status, headers: { 'Content-Type': type } })) as unknown as typeof fetch

  it('reads the origin of the API', async () => {
    expect(await loadSettings(answer('{"api_url":"https://api.example"}'))).toEqual({
      apiUrl: 'https://api.example',
    })
  })

  it('falls back to the origin of the page', async () => {
    expect(await loadSettings(answer('<html>', 'text/html'))).toEqual({ apiUrl: '' })
    expect(await loadSettings(answer('{}', 'application/json', 404))).toEqual({ apiUrl: '' })
    expect(await loadSettings(answer('{"api_url":3}'))).toEqual({ apiUrl: '' })
    expect(
      await loadSettings((async () => Promise.reject(new Error('down'))) as unknown as typeof fetch),
    ).toEqual({ apiUrl: '' })
  })
})
