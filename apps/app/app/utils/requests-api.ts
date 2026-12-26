// SPDX-License-Identifier: Apache-2.0

// The calls of the request pages against /api/v1/requests. Only a sealed reply goes out and comes
// back: no key reaches this file. The token travels in a body, never in a path.
import { ApiError, type ApiClient, type Schemas } from '@burnlink/api-client'

import { decodeBase64, encodeBase64, type Bytes } from './crypto'

export interface CreatedRequest {
  id: string
  token: string
  expiresAt: Date
}

export type ReplyState = Schemas['ReplyStateResponse']['state']

/** createRequest opens a request that takes one reply. */
export async function createRequest(client: ApiClient, lifetimeSeconds?: number): Promise<CreatedRequest> {
  const body: Schemas['CreateRequestRequest'] = {}
  if (lifetimeSeconds !== undefined) body.lifetimeSeconds = lifetimeSeconds
  const { data } = await client.POST('/api/v1/requests', { body })
  if (!data) throw new ApiError('internal', 500, 'No answer')
  return { id: data.id, token: data.token, expiresAt: new Date(data.expiresAt) }
}

/** checkRequest asks whether a reply is still accepted. A 404 says it is not. */
export async function checkRequest(client: ApiClient, id: string): Promise<void> {
  await client.HEAD('/api/v1/requests/{id}', { params: { path: { id } } })
}

/** sendReply stores the one reply of a request. */
export async function sendReply(client: ApiClient, id: string, sealed: Bytes): Promise<void> {
  await client.POST('/api/v1/requests/{id}/reply', {
    params: { path: { id } },
    body: { ciphertext: encodeBase64(sealed) },
  })
}

/** checkReply asks whether the reply is there. It takes nothing. */
export async function checkReply(client: ApiClient, id: string, token: string): Promise<ReplyState> {
  const { data } = await client.POST('/api/v1/requests/{id}/reply/check', {
    params: { path: { id } },
    body: { token },
  })
  if (!data) throw new ApiError('internal', 500, 'No answer')
  return data.state
}

/** takeReply reads and deletes the reply: a caller that loses the answer cannot ask again. */
export async function takeReply(client: ApiClient, id: string, token: string): Promise<Bytes> {
  const { data } = await client.POST('/api/v1/requests/{id}/reply/open', {
    params: { path: { id } },
    body: { token },
  })
  if (!data) throw new ApiError('internal', 500, 'No answer')
  return decodeBase64(data.ciphertext)
}
