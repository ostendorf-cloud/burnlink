// SPDX-License-Identifier: Apache-2.0

import { expect, test, type Page } from '@playwright/test'

const api = `http://127.0.0.1:${process.env.E2E_API_PORT ?? '8787'}`

interface State {
  calls: { create: number; check: number; open: number }
  stored: number
}

async function state(page: Page): Promise<State> {
  return (await (await page.request.get(`${api}/__state`)).json()) as State
}

// Fails a test on a console error, which includes a violation of the content security policy.
test.beforeEach(({ page }) => {
  page.on('console', (message) => {
    if (message.type() === 'error') throw new Error(`console error: ${message.text()}`)
  })
  page.on('pageerror', (error) => {
    throw error
  })
})

async function share(page: Page, text: string, passphrase = ''): Promise<string> {
  await page.goto('/en-US/')
  await page.getByLabel('Secret text').fill(text)
  if (passphrase) await page.getByLabel('Passphrase (optional)').fill(passphrase)
  await page.getByRole('button', { name: 'Create link' }).click()
  const field = page.getByLabel('Secret link')
  await expect(field).toBeVisible()
  const link = await field.inputValue()
  expect(link).toMatch(/\/en-US\/s\/[A-Za-z0-9_-]{22}#[A-Za-z0-9_-]{43}$/)
  return link
}

test('a secret is created, revealed once and then gone', async ({ page, context }) => {
  const link = await share(page, 'the launch code is 1234')

  const reader = await context.newPage()
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  // Loading the page only checked the secret.
  expect((await state(reader)).calls.open).toBe(0)

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('the launch code is 1234')
  expect((await state(reader)).calls.open).toBe(1)
  // The key is gone from the address bar.
  expect(reader.url()).not.toContain('#')
  expect(new URL(reader.url()).pathname).toMatch(/^\/en-US\/s\//)

  // A reload has no key any more, and the whole link finds nothing on the server.
  await reader.reload()
  await expect(reader.getByText('This link has no usable key.')).toBeVisible()
  const again = await context.newPage()
  await again.goto(link)
  await expect(again.getByText('The link is unknown, expired or was already opened.')).toBeVisible()
  expect((await state(again)).calls.open).toBe(1)
})

test('a link preview does not burn the secret', async ({ page, request }) => {
  const link = await share(page, 'preview me')
  // A chat program fetches the page, without running its script.
  const html = await request.get(link.split('#')[0]!)
  expect(html.status()).toBe(200)
  expect((await state(page)).stored).toBeGreaterThan(0)
  const before = (await state(page)).calls.open

  const reader = await page.context().newPage()
  await reader.goto(link)
  await expect(reader.getByRole('button', { name: 'Reveal the secret' })).toBeVisible()
  expect((await state(reader)).calls.open).toBe(before)
})

test('a passphrase is asked after the fetch, and a wrong one costs nothing', async ({ page, context }) => {
  const link = await share(page, 'behind a passphrase', 'correct horse')
  const reader = await context.newPage()
  await reader.goto(link)
  const before = (await state(reader)).calls.open
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()

  await expect(reader.getByRole('heading', { name: 'Passphrase needed' })).toBeVisible()
  await reader.getByLabel('Passphrase', { exact: true }).fill('wrong')
  await reader.getByRole('button', { name: 'Open' }).click()
  await expect(reader.getByText('The passphrase or the link is wrong.')).toBeVisible()

  await reader.getByLabel('Passphrase', { exact: true }).fill('correct horse')
  await reader.getByRole('button', { name: 'Open' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('behind a passphrase')
  // The server saw one open call, however many guesses there were.
  expect((await state(reader)).calls.open).toBe(before + 1)
})

test('a link without a key never reaches the server', async ({ page }) => {
  const before = (await state(page)).calls
  await page.goto('/en-US/s/AAAAAAAAAAAAAAAAAAAAAA')
  await expect(page.getByText('This link has no usable key.')).toBeVisible()
  expect((await state(page)).calls).toEqual(before)
})

test('the page of a secret asks search engines to stay away', async ({ page }) => {
  await page.goto('/en-US/s/AAAAAAAAAAAAAAAAAAAAAA#x')
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex, nofollow')
  const robots = await (await page.request.get('/robots.txt')).text()
  for (const path of ['/de-DE/s/', '/en-US/s/', '/de/s/', '/en/s/', '/s/', '/r/']) {
    expect(robots).toContain(`Disallow: ${path}`)
  }
})

test('the policy has no inline allowance and no third party', async ({ page }) => {
  const response = await page.goto('/en-US/')
  const csp = response?.headers()['content-security-policy'] ?? ''
  expect(csp).not.toContain('unsafe-inline')
  expect(csp).not.toContain('unsafe-eval')
  // Only the origin of the page and the origin of the API are named.
  const hosts = csp.match(/(?:https?|wss?):\/\/[^\s;']+/g) ?? []
  expect(new Set(hosts)).toEqual(new Set([api, api.replace('http', 'ws')]))
  await expect(page.getByRole('heading', { name: 'Share a secret' })).toBeVisible()
})

test('the language and the color mode can be switched', async ({ page }) => {
  await page.goto('/en-US/')
  await page.getByRole('button', { name: /^Language:/ }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(page).toHaveURL(/\/de-DE\/?$/)
  await expect(page.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')

  const mode = page.getByRole('button', { name: /^Farbmodus:/ })
  await mode.click()
  await mode.click()
  await expect(page.locator('html')).toHaveClass(/dark/)
})

test('the security page and the legal links are there', async ({ page }) => {
  await page.goto('/en-US/security')
  await expect(page.getByRole('heading', { name: 'How a secret stays secret' })).toBeVisible()
  await expect(page.getByText('600,000 iterations')).toBeVisible()
  const footer = page.getByRole('navigation', { name: 'Footer' })
  await expect(footer.getByRole('link', { name: /^Imprint/ })).toHaveAttribute(
    'href',
    'https://simon-ostendorf.de/imprint',
  )
  await expect(footer.getByRole('link', { name: /^Privacy/ })).toHaveAttribute(
    'href',
    'https://simon-ostendorf.de/privacy',
  )
})

const oldId = 'AAAAAAAAAAAAAAAAAAAAAA'
const oldKey = 'A'.repeat(43)

for (const oldPath of [`/en/s/${oldId}`, `/s/${oldId}`]) {
  test(`the old secret link ${oldPath.replace(oldId, '<id>')} moves and keeps its key`, async ({ page }) => {
    await page.goto(`${oldPath}#${oldKey}`)
    await expect(page).toHaveURL(new RegExp(`/en-US/s/${oldId}#${oldKey}$`))
    await expect(page.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
    await expect(page.getByText('This page does not exist')).toHaveCount(0)
  })
}

test('old pages move to the new language paths', async ({ page }) => {
  await page.goto('/de/security')
  await expect(page).toHaveURL(/\/de-DE\/security$/)
  await page.goto('/de/')
  await expect(page).toHaveURL(/\/de-DE\/?$/)
})

test('an old path without a language follows the language of the browser', async ({ browser }) => {
  const context = await browser.newContext({ locale: 'de-DE' })
  const page = await context.newPage()
  await page.goto('/security')
  await expect(page).toHaveURL(/\/de-DE\/security$/)
  await context.close()
})

test('Back after a redirect does not return to the old address', async ({ page }) => {
  await page.goto('/en-US/security')
  await page.goto('/en/s/AAAAAAAAAAAAAAAAAAAAAA#x')
  await expect(page).toHaveURL(/\/en-US\/s\//)
  await page.goBack()
  await expect(page).toHaveURL(/\/en-US\/security$/)
})
