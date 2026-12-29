// SPDX-License-Identifier: Apache-2.0

import { expect, type Locator, type Page } from '@playwright/test'

export async function denyFirstWrite(page: Page) {
  await page.evaluate(() => {
    let value = ''
    navigator.clipboard.writeText = async () => {
      navigator.clipboard.writeText = async (text) => {
        value = text
      }
      throw new DOMException('', 'NotAllowedError')
    }
    navigator.clipboard.readText = async () => value
  })
}

export async function expectSelected(field: Locator) {
  expect
    .soft(
      await field.evaluate(
        (input: HTMLInputElement) =>
          input === document.activeElement &&
          input.selectionStart === 0 &&
          input.selectionEnd === input.value.length,
      ),
    )
    .toBe(true)
}

export async function expectCopied(field: Locator) {
  expect(
    await field.evaluate(
      async (input: HTMLInputElement) => (await navigator.clipboard.readText()) === input.value,
    ),
  ).toBe(true)
}
