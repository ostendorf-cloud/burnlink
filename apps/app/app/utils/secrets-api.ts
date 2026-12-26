// SPDX-License-Identifier: Apache-2.0

// The calls of the page against /api/v1. Only ciphertext goes out and comes back: the link key
// never reaches this file.
import { ApiError, createApiClient, type ApiClient, type Schemas } from '@burnlink/api-client'

import type { Operator } from '#ui/operator'

import { decodeBase64, encodeBase64, type Bytes } from './crypto'

export type SecretConfig = Schemas['Config']

export interface StoredSecret {
  id: string
  expiresAt: Date
}

export interface RuntimeSettings {
  /** The origin of the API, or an empty string for the origin of the page. */
  apiUrl: string
  /** The address of the imprint, or an empty string for no link. */
  imprintUrl: string
  /** The address of the privacy policy, or an empty string for no link. */
  privacyUrl: string
  /** The address of the documentation, or an empty string for no link. */
  docsUrl: string
  /** The operator of the imprint and the privacy page. A value that is not set is an empty string. */
  operator: Required<Operator>
  /** The blocks of the privacy page about the deployment. An empty string leaves one out. */
  privacySelfHosting: string
  privacyHetznerHosting: string
  privacyCloudflare: string
  privacyHetznerMail: string
}

const text = (value: unknown): string => (typeof value === 'string' ? value : '')

/** The settings of the fields of /config.json, each missing or wrong one as an empty string. */
function fromFields(fields: Record<string, unknown>): RuntimeSettings {
  return {
    apiUrl: text(fields.api_url),
    imprintUrl: linkAddress(fields.imprint_url),
    privacyUrl: linkAddress(fields.privacy_url),
    docsUrl: linkAddress(fields.docs_url),
    operator: {
      name: text(fields.operator_name),
      street: text(fields.operator_street),
      postalCode: text(fields.operator_postal_code),
      city: text(fields.operator_city),
      email: text(fields.operator_email),
      country: text(fields.operator_country),
      phone: text(fields.operator_phone),
      representative: text(fields.operator_representative),
      register: text(fields.operator_register),
      vatId: text(fields.operator_vat_id),
      contentResponsible: text(fields.operator_content_responsible),
      dataProtection: text(fields.operator_data_protection),
    },
    privacySelfHosting: text(fields.privacy_self_hosting),
    privacyHetznerHosting: text(fields.privacy_hetzner_hosting),
    privacyCloudflare: text(fields.privacy_cloudflare),
    privacyHetznerMail: text(fields.privacy_hetzner_mail),
  }
}

/** A link address counts only as an absolute http or https URL, so no other scheme reaches an href. */
function linkAddress(value: unknown): string {
  if (typeof value !== 'string') return ''
  try {
    const { protocol } = new URL(value)
    return protocol === 'https:' || protocol === 'http:' ? value : ''
  } catch {
    return ''
  }
}

/**
 * Reads /config.json, which static-server writes from its settings STATIC_SERVER_VAR_*, see
 * build/app/static-server.yaml. The file is optional: without it, in development and in the image
 * without these settings, the page calls its own origin, shows no imprint, privacy and docs links,
 * and its legal pages have no operator.
 */
export async function loadSettings(
  doFetch: typeof fetch = (...args) => fetch(...args),
): Promise<RuntimeSettings> {
  try {
    const response = await doFetch('/config.json', { cache: 'no-store' })
    if (!response.ok || !(response.headers.get('content-type') ?? '').includes('json')) {
      return fromFields({})
    }
    const body: unknown = await response.json()
    return fromFields(typeof body === 'object' && body !== null ? (body as Record<string, unknown>) : {})
  } catch {
    return fromFields({})
  }
}

let sharedSettings: Promise<RuntimeSettings> | null = null

/** The settings of the page, read once. */
export function settings(): Promise<RuntimeSettings> {
  sharedSettings ??= loadSettings()
  return sharedSettings
}

let shared: Promise<ApiClient> | null = null

/** The one client of the page. */
export function apiClient(): Promise<ApiClient> {
  shared ??= settings().then((s) => createApiClient(s.apiUrl))
  return shared
}

/** getConfig reads the limits the page enforces before it sends anything. */
export async function getConfig(client: ApiClient): Promise<SecretConfig> {
  const { data } = await client.GET('/api/v1/config')
  if (!data) throw new ApiError('internal', 500, 'No config')
  return data
}

/**
 * storeSecret uploads a payload and returns the id the server chose. With notify the server tells
 * the sender once when the secret is opened.
 */
export async function storeSecret(
  client: ApiClient,
  payload: Bytes,
  lifetimeSeconds?: number,
  notify?: Schemas['Notify'],
): Promise<StoredSecret> {
  const body: Schemas['CreateSecretRequest'] = { ciphertext: encodeBase64(payload) }
  if (lifetimeSeconds !== undefined) body.lifetimeSeconds = lifetimeSeconds
  if (notify !== undefined) body.notify = notify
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
