// SPDX-License-Identifier: Apache-2.0

import createClient, { type Middleware } from 'openapi-fetch'
import { errorCodes } from './enums.ts'
import type { components, paths } from './schema'

export * from './enums.ts'
export type { components, paths }
export type Schemas = components['schemas']
export type ErrorCode = Schemas['ErrorCode']
export type Problem = Schemas['Problem']

/** Error thrown for every answer that is not a success. Carries the stable `code`. */
export class ApiError extends Error {
  readonly code: ErrorCode | 'unknown'
  readonly status: number

  constructor(code: ErrorCode | 'unknown', status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

const knownCodes: readonly string[] = errorCodes

function isProblem(value: unknown): value is Problem {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.code === 'string' && typeof v.status === 'number' && typeof v.title === 'string'
}

/** Maps a failed response body to a typed error. An unknown code stays readable as `unknown`. */
export function toApiError(status: number, body: unknown): ApiError {
  if (isProblem(body)) {
    return new ApiError(knownCodes.includes(body.code) ? body.code : 'unknown', status, body.title)
  }
  // A HEAD answer has no body: the status alone tells the 404 of a secret.
  if (status === 404) return new ApiError('not_found', status, 'Not found')
  return new ApiError(status >= 500 ? 'internal' : 'unknown', status, `Request failed with status ${status}`)
}

function trimSlashes(value: string): string {
  let end = value.length
  while (end > 0 && value[end - 1] === '/') end -= 1
  return value.slice(0, end)
}

/** Where the API answers on the host of the page. */
const sharedBase = '/api'

export interface ClientOptions {
  /** Replaces the global `fetch`, for tests. */
  fetch?: typeof fetch
}

/**
 * Builds the API client. `apiUrl` is the origin of an API on a host of its own, which answers at its
 * root. An empty string is the API on the host of the page, below /api. The client sends no cookie and throws an `ApiError` for every answer that is not a
 * success.
 */
export function createApiClient(apiUrl: string, options: ClientOptions = {}) {
  const client = createClient<paths>({
    baseUrl: trimSlashes(apiUrl) || sharedBase,
    credentials: 'omit',
    // The page needs no caching of a secret, and the API says no-store as well.
    cache: 'no-store',
    // The fetch of the page when none is given, looked up at call time so a test may replace it.
    fetch: options.fetch ?? ((request) => globalThis.fetch(request)),
  })
  const throwOnProblem: Middleware = {
    async onResponse({ response }) {
      if (response.ok) return undefined
      let body: unknown = null
      try {
        body = await response.clone().json()
      } catch {
        body = null
      }
      throw toApiError(response.status, body)
    },
  }
  client.use(throwOnProblem)
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>
