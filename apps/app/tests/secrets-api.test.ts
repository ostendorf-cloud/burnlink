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
    expect(request.url).toBe('http://api.test/v1/secrets')
    expect(request.credentials).toBe('omit')
  })

  it('sends a notification only when one is asked for', async () => {
    const bodies: unknown[] = []
    const { api } = client(async (request) => {
      bodies.push(await request.json())
      return Response.json(
        { id: 'AAAAAAAAAAAAAAAAAAAAAA', expiresAt: '2026-12-26T10:00:00Z' },
        { status: 201 },
      )
    })
    await storeSecret(api, new Uint8Array([1, 2, 3]))
    await storeSecret(api, new Uint8Array([1, 2, 3]), 60, { mail: { address: 'me@example.com' } })
    expect(bodies).toEqual([
      { ciphertext: 'AQID' },
      { ciphertext: 'AQID', lifetimeSeconds: 60, notify: { mail: { address: 'me@example.com' } } },
    ])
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
    expect(request.url).toBe('http://api.test/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA/open')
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

describe('the address of the API', () => {
  // A page resolves a relative address, and Node does not.
  class PageRequest extends Request {
    constructor(input: RequestInfo | URL, init?: RequestInit) {
      super(typeof input === 'string' ? new URL(input, 'https://page.test') : input, init)
    }
  }
  const called = async (apiUrl: string) => {
    vi.stubGlobal('Request', PageRequest)
    try {
      const urls: string[] = []
      const api = createApiClient(apiUrl, {
        fetch: (async (request: Request) => {
          urls.push(request.url)
          return Response.json({ version: '1.2.3' })
        }) as unknown as typeof fetch,
      })
      await getConfig(api)
      await api.GET('/v1/version')
      await checkSecret(api, 'AAAAAAAAAAAAAAAAAAAAAA')
      return urls
    } finally {
      vi.unstubAllGlobals()
    }
  }

  it.each([
    ['', 'https://page.test/api'],
    ['https://api.test', 'https://api.test'],
    ['https://api.test/', 'https://api.test'],
  ])('is for "%s" below %s', async (apiUrl, base) => {
    expect(await called(apiUrl)).toEqual([
      `${base}/v1/config`,
      `${base}/v1/version`,
      `${base}/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA`,
    ])
  })
})

describe('loadSettings', () => {
  const answer = (body: string, type = 'application/json', status = 200) =>
    (async () => new Response(body, { status, headers: { 'Content-Type': type } })) as unknown as typeof fetch

  const operatorFields = {
    name: 'operator_name',
    street: 'operator_street',
    postalCode: 'operator_postal_code',
    city: 'operator_city',
    email: 'operator_email',
    country: 'operator_country',
    phone: 'operator_phone',
    representative: 'operator_representative',
    register: 'operator_register',
    vatId: 'operator_vat_id',
    contentResponsible: 'operator_content_responsible',
    dataProtection: 'operator_data_protection',
  }
  const privacyFields = {
    privacySelfHosting: 'privacy_self_hosting',
    privacyHetznerHosting: 'privacy_hetzner_hosting',
    privacyCloudflare: 'privacy_cloudflare',
    privacyHetznerMail: 'privacy_hetzner_mail',
  }
  const none = {
    apiUrl: '',
    imprintUrl: '',
    privacyUrl: '',
    docsUrl: '',
    operator: Object.fromEntries(Object.keys(operatorFields).map((key) => [key, ''])),
    ...Object.fromEntries(Object.keys(privacyFields).map((key) => [key, ''])),
  }

  it('reads the origin of the API and the legal addresses', async () => {
    const body = {
      api_url: 'https://api.example',
      imprint_url: 'https://legal.example/imprint',
      privacy_url: 'https://legal.example/privacy',
      docs_url: 'https://docs.example/en-US',
    }
    expect(await loadSettings(answer(JSON.stringify(body)))).toEqual({
      ...none,
      apiUrl: 'https://api.example',
      imprintUrl: 'https://legal.example/imprint',
      privacyUrl: 'https://legal.example/privacy',
      docsUrl: 'https://docs.example/en-US',
    })
  })

  it('reads the operator and the blocks of the privacy page', async () => {
    const all = [...Object.values(operatorFields), ...Object.values(privacyFields)]
    const body = Object.fromEntries(all.map((name) => [name, `value of ${name}`]))
    const loaded = await loadSettings(answer(JSON.stringify(body)))
    for (const [key, name] of Object.entries(operatorFields)) {
      expect(loaded.operator[key as keyof typeof loaded.operator]).toBe(`value of ${name}`)
    }
    for (const [key, name] of Object.entries(privacyFields)) {
      expect(loaded[key as keyof typeof loaded]).toBe(`value of ${name}`)
    }
  })

  it('reads a value that is no string as missing', async () => {
    const all = [...Object.values(operatorFields), ...Object.values(privacyFields)]
    for (const value of [3, true, null, ['a'], { a: 'b' }]) {
      const body = Object.fromEntries(all.map((name) => [name, value]))
      expect(await loadSettings(answer(JSON.stringify(body)))).toEqual(none)
    }
  })

  it('falls back to the origin of the page and no links', async () => {
    expect(await loadSettings(answer('<html>', 'text/html'))).toEqual(none)
    expect(await loadSettings(answer('{}', 'application/json', 404))).toEqual(none)
    expect(await loadSettings(answer('{"api_url":3}'))).toEqual(none)
    expect(
      await loadSettings((async () => Promise.reject(new Error('down'))) as unknown as typeof fetch),
    ).toEqual(none)
  })

  it('drops an address of a link that is not an http or https URL', async () => {
    for (const value of [3, 'imprint', 'javascript:alert(1)']) {
      const body = JSON.stringify({
        api_url: 'https://api.example',
        imprint_url: value,
        privacy_url: value,
        docs_url: value,
      })
      expect(await loadSettings(answer(body))).toEqual({ ...none, apiUrl: 'https://api.example' })
    }
  })
})
