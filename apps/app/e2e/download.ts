// SPDX-License-Identifier: Apache-2.0

import { readFile } from 'node:fs/promises'
import { expect, type Page } from '@playwright/test'

export const longFile = {
  name: 'W'.repeat(115) + '.txt',
  mimeType: 'text/plain',
  buffer: Buffer.from('from a file'),
}

export async function checkDownload(page: Page, label: string) {
  const link = page.getByTestId('revealed-file')
  await expect(link).toBeVisible()
  await expect(link).toHaveText(label)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  const pending = page.waitForEvent('download')
  await link.click()
  const download = await pending
  expect(download.suggestedFilename()).toBe(longFile.name)
  expect(await readFile(await download.path())).toEqual(longFile.buffer)
}
