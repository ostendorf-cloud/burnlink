// SPDX-License-Identifier: Apache-2.0

// The calls of the page against /api/v1. Only ciphertext goes out and comes back: the link key
// never reaches this file.
import { ApiError, createApiClient, type ApiClient, type Schemas } from '@burnlink/api-client'

import { decodeBase64, encodeBase64, type Bytes } from './crypto'

export type SecretConfig = Schemas['Config']

export interface StoredSecret {
  id: string
  expiresAt: Date
}

export interface RuntimeSettings {
  /** The origin of the API, or an empty string for the origin of the page. */
  apiUrl: string
}

/**
 * Reads /config.json, which static-server writes from its settings. The file is optional: without
 * it, in development and in the image without STATIC_SERVER_VAR_API_URL, the page calls its own
 * origin.
 */
export async function loadSettings(
  doFetch: typeof fetch = (...args) => fetch(...args),
): Promise<RuntimeSettings> {
  try {
    const response = await doFetch('/config.json', { cache: 'no-store' })
    if (!response.ok || !(response.headers.get('content-type') ?? '').includes('json')) {
      return { apiUrl: '' }
    }
    const body: unknown = await response.json()
    const url = typeof body === 'object' && body !== null ? (body as { api_url?: unknown }).api_url : ''
    return { apiUrl: typeof url === 'string' ? url : '' }
  } catch {
    return { apiUrl: '' }
  }
}

let shared: Promise<ApiClient> | null = null

/** The one client of the page. */
export function apiClient(): Promise<ApiClient> {
  shared ??= loadSettings().then((settings) => createApiClient(settings.apiUrl))
  return shared
}

/** getConfig reads the limits the page enforces before it sends anything. */
export async function getConfig(client: ApiClient): Promise<SecretConfig> {
  const { data } = await client.GET('/api/v1/config')
  if (!data) throw new ApiError('internal', 500, 'No config')
  return data
}

/** storeSecret uploads a payload and returns the id the server chose. */
export async function storeSecret(
  client: ApiClient,
  payload: Bytes,
  lifetimeSeconds?: number,
): Promise<StoredSecret> {
  const body: Schemas['CreateSecretRequest'] = { ciphertext: encodeBase64(payload) }
  if (lifetimeSeconds !== undefined) body.lifetimeSeconds = lifetimeSeconds
  const { data } = await client.POST('/api/v1/secrets', { body })
  if (!data) throw new ApiError('internal', 500, 'No answer')
  return { id: data.id, expiresAt: new Date(data.expiresAt) }
}

/**
 * checkSecret asks whether the secret id names is still there. It takes nothing and leaves the
 * lifetime alone. Every refusal is the same 404, so an unknown, expired and already opened id look
 * alike.
 */
export async function checkSecret(client: ApiClient, id: string): Promise<void> {
  await client.HEAD('/api/v1/secrets/{id}', { params: { path: { id } } })
}

/**
 * openSecret reads and deletes the secret id names. The server removes it in the same step: a
 * caller that loses the answer cannot ask again.
 */
export async function openSecret(client: ApiClient, id: string): Promise<Bytes> {
  const { data } = await client.POST('/api/v1/secrets/{id}/open', {
    params: { path: { id } },
    body: {},
  })
  if (!data) throw new ApiError('internal', 500, 'No answer')
  return decodeBase64(data.ciphertext)
}
