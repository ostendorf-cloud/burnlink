// SPDX-License-Identifier: Apache-2.0

import { expect, test, type Page } from '@playwright/test'
import { pageChunk } from './page-chunk'

// What the browser keeps, without the empty scroll positions of vue-router, which hold nothing of the
// visit.
async function kept(page: Page) {
  const { local, session } = await page.evaluate(() => ({
    local: { ...window.localStorage } as Record<string, string>,
    session: { ...window.sessionStorage } as Record<string, string>,
  }))
  if (session['vue-router:scroll'] === '{}') delete session['vue-router:scroll']
  return { local, session, cookies: await page.context().cookies() }
}
const nothing = { local: {}, session: {}, cookies: [] }

async function secretLink(page: Page): Promise<string> {
  await page.goto('/en-US/')
  await page.getByLabel('Secret text').fill('still here')
  await page.getByRole('button', { name: 'Create link' }).click()
  return page.getByLabel('Secret link').inputValue()
}

async function requestLink(page: Page): Promise<string> {
  await page.goto('/en-US/request')
  await page.getByRole('button', { name: 'Create request link' }).click()
  return page.getByLabel('Request link', { exact: true }).first().inputValue()
}

const pages = [
  { path: '/s', key: 'reveal.ready.title', heading: 'A secret is waiting', address: secretLink },
  { path: '/r', key: 'reply.lead', heading: 'Send a secret', address: requestLink },
  {
    path: '/request',
    key: 'request.list.title',
    heading: 'Request a secret',
    address: async (page: Page) => (await requestLink(page)).replace(/\/r#.*/, '/request'),
  },
]

// The server redirects the address of a page to the one with a slash. The browser keeps the fragment.
const withSlash = (url: string) => url.replace(/\/(s|r|request)(?=#|$)/, '/$1/')

for (const { path, key, heading, address } of pages) {
  test(`${path}: the first page does not load, and a reload brings it back`, async ({ page }) => {
    const target = await address(page)
    const served = withSlash(target)
    const reader = await page.context().newPage()
    const chunk = `**/_nuxt/${pageChunk(key)}`
    await reader.route(chunk, (route) => route.fulfill({ status: 404 }))
    await reader.goto(target)
    await expect(reader.getByRole('heading', { name: 'This page did not load' })).toBeVisible()
    await reader.waitForLoadState('networkidle')
    expect(reader.url()).toBe(served)
    expect(await kept(reader)).toEqual(nothing)
    await expect(reader.getByRole('button', { name: /^Language:/ })).toHaveCount(0)

    await reader.unroute(chunk)
    await reader.getByRole('button', { name: 'Reload the page' }).click()
    await expect(reader.getByRole('heading', { name: heading, level: 1 })).toBeVisible()
    expect(reader.url()).toBe(served)
    expect(await kept(reader)).toEqual(nothing)
    if (path === '/s') {
      await reader.getByRole('button', { name: 'Reveal the secret' }).click()
      await expect(reader.getByTestId('revealed-text')).toHaveText('still here')
    }
  })

  test(`${path}: the next page does not load, and the app loads it again`, async ({ page }) => {
    const target = await address(page)
    const reader = await page.context().newPage()
    let missing = true
    await reader.route(`**/_nuxt/${pageChunk('security.title')}`, (route) =>
      missing ? route.fulfill({ status: 404 }) : route.fallback(),
    )
    await reader.goto(target)
    await expect(reader.getByRole('heading', { name: heading, level: 1 })).toBeVisible()
    reader.on('request', (request) => {
      if (request.isNavigationRequest()) missing = false
    })
    await reader.getByRole('link', { name: 'How it works' }).click()
    await expect(reader.getByRole('heading', { name: 'How a secret stays secret' })).toBeVisible()
    expect(missing).toBe(false)
    expect(await kept(reader)).toEqual(nothing)
    await reader.goBack()
    await expect(reader.getByRole('heading', { name: heading, level: 1 })).toBeVisible()
    expect(reader.url()).toBe(withSlash(target))
  })
}

test('the color mode is stored only after a choice', async ({ page }) => {
  await page.goto('/en-US/')
  const mode = page.getByRole('button', { name: 'Color mode' })
  const choose = async (name: string) => {
    await mode.click()
    await page.getByRole('menuitemradio', { name }).click()
  }
  await page.waitForLoadState('networkidle')
  expect(await kept(page)).toEqual(nothing)

  for (const value of ['light', 'dark']) {
    await choose(value === 'light' ? 'Light' : 'Dark')
    await expect.poll(async () => (await kept(page)).local).toEqual({ 'ui-color-mode': value })
  }
  await page.reload()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await choose('System')
  await expect.poll(() => kept(page)).toEqual(nothing)
})

test.describe('a German browser', () => {
  test.use({ locale: 'de-DE' })
  test('the first visit follows the browser and leaves no cookie', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
    await expect(page).toHaveURL(/\/de-DE\/?$/)
    await page.waitForLoadState('networkidle')
    expect(await kept(page)).toEqual(nothing)
  })
  test('a chosen language is kept for the next visit', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: /^Sprache:/ }).click()
    await page.getByRole('menuitemradio', { name: 'English' }).click()
    await expect(page.getByRole('heading', { name: 'Share a secret' })).toBeVisible()
    await expect.poll(() => kept(page)).toEqual({ ...nothing, local: { 'ui-locale': 'en-US' } })
    await page.goto('/')
    await expect(page).toHaveURL(/\/en-US\/?$/)
  })
})
