// SPDX-License-Identifier: Apache-2.0

import type { components } from './schema'

// The value lists of the contract, one source for the whole app. Each list is built from a
// `Record<Enum, true>`, so a new value in the contract fails the type check until it is added here.

type Schemas = components['schemas']

function listOf<T extends string>(record: Record<T, true>): T[] {
  return Object.keys(record) as T[]
}

export const errorCodes = listOf<Schemas['ErrorCode']>({
  not_found: true,
  validation_failed: true,
  origin_not_allowed: true,
  unsupported_media_type: true,
  payload_too_large: true,
  rate_limited: true,
  internal: true,
})
