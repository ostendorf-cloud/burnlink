// SPDX-License-Identifier: Apache-2.0

import { readdirSync, readFileSync } from 'node:fs'
import { expect } from '@playwright/test'

/** The built file of a page. Its name is a hash, so it is found by a message key only that page uses. */
export function pageChunk(messageKey: string): string {
  const dir = new URL('../.output/public/_nuxt/', import.meta.url)
  const found = readdirSync(dir).filter(
    (name) => name.endsWith('.js') && readFileSync(new URL(name, dir), 'utf8').includes(messageKey),
  )
  expect(found).toHaveLength(1)
  return found[0]!
}
