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
  expect(link).toMatch(/\/en-US\/s#[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}$/)
  return link
}

test('a secret is created, revealed once and then gone', async ({ page, context }) => {
  const link = await share(page, 'the launch code is 1234')

  const id = link.split('#')[1]!.split('.')[0]!
  const reader = await context.newPage()
  // Every request to the app itself, outside /api/, must have a path without the id.
  const appPaths: string[] = []
  reader.on('request', (request) => {
    const url = new URL(request.url())
    if (url.origin === new URL(link).origin && !url.pathname.startsWith('/api/')) {
      appPaths.push(url.pathname + url.search)
    }
  })
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  // Loading the page only checked the secret.
  expect((await state(reader)).calls.open).toBe(0)

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('the launch code is 1234')
  expect((await state(reader)).calls.open).toBe(1)
  // The key is gone from the address bar.
  expect(reader.url()).not.toContain('#')
  expect(new URL(reader.url()).pathname).toBe('/en-US/s')
  expect(appPaths.length).toBeGreaterThan(0)
  for (const path of appPaths) expect(path).not.toContain(id)

  // A reload has no key any more, and the whole link finds nothing on the server.
  await reader.reload()
  await expect(reader.getByText('This link has no usable key.')).toBeVisible()
  const again = await context.newPage()
  await again.goto(link)
  await expect(again.getByText('The link is unknown, expired or was already opened.')).toBeVisible()
  expect((await state(again)).calls.open).toBe(1)
})

test('a second link opened in the same tab replaces the first', async ({ page, context }) => {
  const first = await share(page, 'first secret')
  const second = await share(page, 'second secret')

  const reader = await context.newPage()
  await reader.goto('/en-US/s')
  await expect(reader.getByText('This link has no usable key.')).toBeVisible()
  const before = (await state(reader)).calls

  // Only the fragment changes, so the page is not loaded again.
  await reader.evaluate((url) => {
    window.location.href = url
  }, second)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  expect((await state(reader)).calls.check).toBe(before.check + 1)

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('second secret')

  // After a reveal, another link in the same tab shows its own secret.
  await reader.evaluate((url) => {
    window.location.href = url
  }, first)
  await expect(reader.getByRole('button', { name: 'Reveal the secret' })).toBeVisible()
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('first secret')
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
  await page.goto('/en-US/s')
  await expect(page.getByText('This link has no usable key.')).toBeVisible()
  expect((await state(page)).calls).toEqual(before)
  // An id alone is no link either. A fresh load: a change of the fragment alone would not load
  // the page again.
  await page.goto('/en-US/security')
  await page.goto('/en-US/s#AAAAAAAAAAAAAAAAAAAAAA')
  await expect(page.getByText('This link has no usable key.')).toBeVisible()
  expect((await state(page)).calls).toEqual(before)
})

test('the page of a secret asks search engines to stay away', async ({ page }) => {
  await page.goto('/en-US/s#x')
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex, nofollow')
  const robots = await (await page.request.get('/robots.txt')).text()
  expect(robots).toContain('Disallow: /de-DE/s$')
  expect(robots).toContain('Disallow: /en-US/s$')
  // A plain prefix rule would also block the security page.
  expect(robots).not.toContain('/de-DE/security')
  expect(robots.split('\n')).not.toContain('Disallow: /de-DE/s')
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
    'https://legal.example/imprint',
  )
  await expect(footer.getByRole('link', { name: /^Privacy/ })).toHaveAttribute(
    'href',
    'https://legal.example/privacy',
  )
  await expect(footer.getByRole('link', { name: /^Docs/ })).toHaveAttribute(
    'href',
    'https://docs.example.com',
  )
})

test('an address of the old site is not found', async ({ page }) => {
  // Nuxt logs the unknown route as a console error, which is right for this page.
  page.removeAllListeners('console')
  await page.goto('/en/security')
  await expect(page.getByRole('heading', { name: 'This page does not exist' })).toBeVisible()
})

test('without addresses the footer leaves out the legal links', async ({ page }) => {
  await page.route('**/config.json', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '{}' }),
  )
  await page.goto('/en-US/security')
  const footer = page.getByRole('navigation', { name: 'Footer' })
  await expect(footer.getByRole('link', { name: /^How it works/ })).toBeVisible()
  await expect(footer.getByRole('link', { name: /^Source on GitHub/ })).toBeVisible()
  await expect(footer.getByRole('link', { name: /^Imprint/ })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: /^Privacy/ })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: /^Docs/ })).toHaveCount(0)
})

async function open(page: Page, link: string): Promise<Page> {
  const reader = await page.context().newPage()
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  return reader
}

test('the skip link moves the focus and keeps the secret', async ({ page }) => {
  const reader = await open(page, await share(page, 'kept after a skip', 'correct horse'))
  const skip = async () => {
    await reader.getByRole('link', { name: 'Skip to the content' }).press('Enter')
    await expect(reader.locator('#main')).toBeFocused()
  }

  const address = reader.url()
  await skip()
  expect(reader.url()).toBe(address)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByRole('heading', { name: 'Passphrase needed' })).toBeVisible()
  await skip()
  await expect(reader.getByRole('heading', { name: 'Passphrase needed' })).toBeVisible()

  await reader.getByLabel('Passphrase', { exact: true }).fill('correct horse')
  await reader.getByRole('button', { name: 'Open' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('kept after a skip')
  await skip()
  await expect(reader.getByTestId('revealed-text')).toHaveText('kept after a skip')
})
