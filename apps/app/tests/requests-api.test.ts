// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it, vi } from 'vitest'
import { createApiClient } from '@burnlink/api-client'

import { checkReply, checkRequest, createRequest, sendReply, takeReply } from '../app/utils/requests-api'

const id = 'AAAAAAAAAAAAAAAAAAAAAA'
const token = 'CCCCCCCCCCCCCCCCCCCCCA'

function client(respond: () => Response) {
  const requests: Request[] = []
  const fetchMock = vi.fn(async (request: Request) => {
    requests.push(request.clone())
    return respond()
  })
  return {
    api: createApiClient('http://api.test', { fetch: fetchMock as unknown as typeof fetch }),
    requests,
  }
}

const sent = (requests: Request[]) => requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)

describe('the calls of the request pages', () => {
  it('opens a request', async () => {
    const { api, requests } = client(() =>
      Response.json({ id, token, expiresAt: '2026-12-26T10:00:00Z' }, { status: 201 }),
    )
    const created = await createRequest(api, 60)
    expect(created).toMatchObject({ id, token })
    expect(created.expiresAt.toISOString()).toBe('2026-12-26T10:00:00.000Z')
    expect(sent(requests)).toEqual(['POST /api/v1/requests'])
    expect(await requests[0]!.json()).toEqual({ lifetimeSeconds: 60 })
  })

  it('sends a reply and treats a 404 as not open', async () => {
    const { api, requests } = client(() => new Response(null, { status: 204 }))
    await sendReply(api, id, new Uint8Array([1, 2, 3]))
    expect(sent(requests)).toEqual([`POST /api/v1/requests/${id}/reply`])
    expect(await requests[0]!.json()).toEqual({ ciphertext: 'AQID' })

    const gone = client(() => new Response(null, { status: 404 }))
    await expect(checkRequest(gone.api, id)).rejects.toMatchObject({ status: 404 })
    expect(sent(gone.requests)).toEqual([`HEAD /api/v1/requests/${id}`])
  })

  it('carries the token in the body and never in the path', async () => {
    const check = client(() => Response.json({ state: 'ready' }))
    expect(await checkReply(check.api, id, token)).toBe('ready')
    const open = client(() => Response.json({ ciphertext: 'AQID' }))
    expect(await takeReply(open.api, id, token)).toEqual(new Uint8Array([1, 2, 3]))
    expect(sent([...check.requests, ...open.requests])).toEqual([
      `POST /api/v1/requests/${id}/reply/check`,
      `POST /api/v1/requests/${id}/reply/open`,
    ])
    for (const request of [...check.requests, ...open.requests]) {
      expect(request.url).not.toContain(token)
      expect(await request.json()).toEqual({ token })
    }
  })
})
