// SPDX-License-Identifier: Apache-2.0

import { denyFirstWrite, expectCopied, expectSelected } from './clipboard'
import AxeBuilder from '@axe-core/playwright'
import { checkDownload, longFile } from './download'
import { expect, test, type Page, type Route } from '@playwright/test'
import { pageChunk } from './page-chunk'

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
  const before = (await state(page)).calls.open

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
  expect((await state(reader)).calls.open).toBe(before)

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('the launch code is 1234')
  expect((await state(reader)).calls.open).toBe(before + 1)
  // The key is gone from the address bar.
  expect(reader.url()).not.toContain('#')
  // The server redirected to the address with a slash. The router then writes the address of its
  // route, without one, a moment after the reveal.
  await expect(reader).toHaveURL(/\/en-US\/s$/)
  expect(appPaths.length).toBeGreaterThan(0)
  for (const path of appPaths) expect(path).not.toContain(id)

  // A reload has no key any more, and the whole link finds nothing on the server.
  await reader.reload()
  await expect(reader.getByText('This link has no usable key.')).toBeVisible()
  const again = await context.newPage()
  await again.goto(link)
  await expect(again.getByText('The link is unknown, expired or was already opened.')).toBeVisible()
  expect((await state(again)).calls.open).toBe(before + 1)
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
  for (const path of ['/de-DE/s/', '/en-US/s/', '/de-DE/r/', '/en-US/r/']) {
    expect(robots.split('\n')).toContain(`Disallow: ${path}`)
  }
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

  await page.getByRole('button', { name: 'Farbmodus' }).click()
  await page.getByRole('menuitemradio', { name: 'Dunkel' }).click()
  await expect(page.locator('html')).toHaveClass(/dark/)
})

test('the security page and the legal links are there', async ({ page }) => {
  await page.goto('/en-US/security')
  await expect(page.getByRole('heading', { name: 'How a secret stays secret' })).toBeVisible()
  await expect(page.getByText('600,000 iterations')).toBeVisible()
  const legal = page.getByRole('navigation', { name: 'Legal' })
  await expect(legal.getByRole('link', { name: 'Imprint' })).toHaveAttribute(
    'href',
    'https://legal.example/imprint',
  )
  await expect(legal.getByRole('link', { name: 'Privacy' })).toHaveAttribute(
    'href',
    'https://legal.example/privacy',
  )
  const footer = page.getByRole('navigation', { name: 'Footer' })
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

test('the unlinked development label follows the language without legal links', async ({ page }) => {
  await page.route('**/config.json', (route) => route.fulfill({ json: { api_url: api } }))
  await page.goto('/en-US/')
  const footer = page.getByRole('contentinfo')
  await expect(footer.locator('[aria-hidden="true"]').filter({ hasText: /^Development$/ })).toBeVisible()
  await expect(footer.getByRole('link', { name: 'Development' })).toHaveCount(0)
  await toGerman(page)
  const legal = page.getByRole('navigation', { name: 'Rechtliches' })
  await expect(legal.locator('[aria-hidden="true"]').filter({ hasText: /^Entwicklung$/ })).toBeVisible()
  await expect(legal.getByRole('link')).toHaveCount(0)
})

for (const field of ['imprint_url', 'privacy_url']) {
  test(`only the configured ${field} accompanies the version`, async ({ page }) => {
    const url = 'https://legal.example/page'
    await page.route('**/config.json', (route) => route.fulfill({ json: { [field]: url } }))
    await page.goto('/en-US/security')
    const legal = page.getByRole('navigation', { name: 'Legal' })
    await expect(legal.getByRole('link')).toHaveAttribute('href', url)
    await expect(legal.locator('[aria-hidden="true"]').filter({ hasText: /^Development$/ })).toBeVisible()
  })
}

test('without addresses the footer leaves out the legal links', async ({ page }) => {
  await page.route('**/config.json', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '{}' }),
  )
  await page.goto('/en-US/security')
  const footer = page.getByRole('navigation', { name: 'Footer' })
  await expect(footer.getByRole('link', { name: /^How it works/ })).toBeVisible()
  await expect(footer.getByRole('link', { name: /^Source on GitHub/ })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Legal' }).getByRole('link')).toHaveCount(0)
  await expect(footer.getByRole('link', { name: /^Docs/ })).toHaveCount(0)
})

async function open(page: Page, link: string): Promise<Page> {
  const reader = await page.context().newPage()
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  return reader
}

async function toGerman(page: Page) {
  await page.getByRole('button', { name: /^Language:/ }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  // The old page speaks German before the navigation ends: wait for the address as well.
  await expect(page).toHaveURL(/\/de-DE(\/|$)/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')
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

test('without WebCrypto nothing is taken or sent', async ({ page }) => {
  const link = await share(page, 'not to be spent')
  const before = (await state(page)).calls.open
  await page.context().addInitScript(() => {
    Object.defineProperty(Crypto.prototype, 'subtle', { get: () => undefined })
  })

  const reader = await page.context().newPage()
  await reader.goto(link)
  await expect(reader.getByText('This browser cannot decrypt here')).toBeVisible()
  await expect(reader.getByRole('button', { name: 'Reveal the secret' })).toHaveCount(0)
  expect(reader.url()).toBe(link.replace('/s#', '/s/#'))
  expect((await state(reader)).calls.open).toBe(before)

  await page.goto('/en-US/')
  await expect(page.getByText('This browser cannot encrypt here')).toBeVisible()
  await expect(page.getByLabel('Secret text')).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Create link' })).toBeDisabled()
})

test('the form is locked while a secret is sent', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/v1/secrets', async (route) => {
    if (route.request().method() === 'POST') await held
    await route.continue()
  })
  await page.goto('/en-US/')
  const controls = [
    page.getByLabel('Secret text'),
    page.getByLabel('Or attach a file instead'),
    page.getByLabel('Passphrase (optional)'),
    page.getByLabel('Expires after'),
  ]
  await page.getByLabel('Secret text').fill('sent without a passphrase')
  await page.getByRole('button', { name: 'Create link' }).click()
  for (const control of controls) await expect(control).toBeDisabled()

  // A change behind the back of the lock does not reach what is being sent.
  await page.getByLabel('Passphrase (optional)').evaluate((input: HTMLInputElement) => {
    input.value = 'typed too late'
    input.dispatchEvent(new Event('input'))
  })
  release()
  await expect(page.getByLabel('Secret link')).toBeVisible()
  await expect(page.getByText('The recipient also needs the passphrase')).toHaveCount(0)
  for (const control of controls) await expect(control).toBeEnabled()
})

test('after a failed send the focus returns to the field', async ({ page }) => {
  // The aborted request logs an error, which is expected here.
  page.removeAllListeners('console')
  await page.route('**/v1/secrets', (route) => route.abort())
  await page.goto('/en-US/')
  await page.getByLabel('Secret text').fill('never arrives')
  await page.getByLabel('Passphrase (optional)').fill('correct horse')
  await page.getByLabel('Passphrase (optional)').press('Enter')
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByLabel('Passphrase (optional)')).toBeFocused()
})

test('a rate limited open can be tried again', async ({ page }) => {
  const link = await share(page, 'worth a second press')
  const reader = await open(page, link)
  await reader.route(
    '**/open',
    (route) =>
      route.fulfill({
        status: 429,
        contentType: 'application/problem+json',
        headers: { 'Access-Control-Allow-Origin': new URL(link).origin },
        body: JSON.stringify({ type: 'about:blank', title: 'Slow down', status: 429, code: 'rate_limited' }),
      }),
    { times: 1 },
  )
  const before = (await state(reader)).calls

  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByText('Too many requests.')).toBeVisible()
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('worth a second press')
  const after = (await state(reader)).calls
  expect(after.check).toBe(before.check)
  expect(after.open).toBe(before.open + 1)
})

test('an emptied fragment resets the page', async ({ page }) => {
  const reader = await open(page, await share(page, 'let go'))
  await reader.evaluate(() => {
    window.location.hash = ''
  })
  await expect(reader.getByText('This link has no usable key.')).toBeVisible()
  await expect(reader.getByRole('button', { name: 'Reveal the secret' })).toHaveCount(0)
})

test('a language switch keeps a revealed secret and no fragment', async ({ page }) => {
  const reader = await open(page, await share(page, 'kept in German'))
  const before = (await state(reader)).calls.open
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('kept in German')

  await toGerman(reader)
  await expect(reader.getByRole('heading', { name: 'Dein Geheimnis' })).toBeVisible()
  await expect(reader.getByTestId('revealed-text')).toHaveText('kept in German')
  expect(reader.url()).not.toContain('#')
  await reader.goBack()
  await expect(reader.locator('html')).toHaveAttribute('lang', 'en-US')
  await expect(reader.getByTestId('revealed-text')).toHaveText('kept in German')
  expect(reader.url()).not.toContain('#')
  expect((await state(reader)).calls.open).toBe(before + 1)
})

test('a language switch keeps a secret that waits for its passphrase', async ({ page }) => {
  const reader = await open(page, await share(page, 'still waiting', 'correct horse'))
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByRole('heading', { name: 'Passphrase needed' })).toBeVisible()

  await toGerman(reader)
  await expect(reader.getByRole('heading', { name: 'Passphrase eingeben' })).toBeVisible()
  await reader.getByLabel('Passphrase', { exact: true }).fill('correct horse')
  await reader.getByRole('button', { name: 'Öffnen' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('still waiting')
})

test('a language switch before the reveal keeps the link usable', async ({ page }) => {
  const reader = await open(page, await share(page, 'revealed in German'))
  await toGerman(reader)
  await reader.getByRole('button', { name: 'Geheimnis öffnen' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('revealed in German')

  await reader.getByRole('link', { name: 'Burnlink' }).click()
  await expect(reader.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await reader.goBack()
  await expect(reader).toHaveURL(/\/de-DE\/s\/?$/)
})

test('a language switch keeps what was typed and chosen', async ({ page }) => {
  await page.goto('/en-US/')
  await page.getByLabel('Secret text').fill('typed before the switch')
  await page.getByLabel('Passphrase (optional)').fill('correct horse')
  await page.getByLabel('Expires after').selectOption('3600')
  await toGerman(page)
  await expect(page.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await expect(page.getByLabel('Geheimer Text')).toHaveValue('typed before the switch')
  await expect(page.getByLabel('Passphrase (optional)')).toHaveValue('correct horse')
  await expect(page.getByLabel('Läuft ab nach')).toHaveValue('3600')
})

test.describe('mobile download', () => {
  test.use({ viewport: { width: 360, height: 800 }, colorScheme: 'dark' })

  test('a language switch keeps the chosen file', async ({ page }) => {
    await page.goto('/en-US/')
    await page.getByLabel('Or attach a file instead').setInputFiles(longFile)
    await toGerman(page)
    await expect(page.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
    await page.getByRole('button', { name: 'Link erstellen' }).click()
    const reader = await page.context().newPage()
    await reader.goto(await page.getByLabel('Link zum Geheimnis').inputValue())
    await reader.getByRole('button', { name: 'Geheimnis öffnen' }).click()
    await checkDownload(reader, `${longFile.name} herunterladen`)
  })
})

test('a language switch keeps the created link', async ({ page }) => {
  const link = await share(page, 'the link stays')
  await toGerman(page)
  await expect(page.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await expect(page.getByLabel('Link zum Geheimnis')).toHaveValue(link)
})

// Neither part of the link may be in the session storage, under any key.
async function expectNoLinkStored(page: Page, link: string) {
  const stored = await page.evaluate(() => JSON.stringify({ ...window.sessionStorage }))
  for (const part of link.split('#')[1]!.split('.')) expect(stored).not.toContain(part)
}

test('the session storage never holds a link that was not revealed', async ({ page }) => {
  const link = await share(page, 'not in the storage')
  const reader = await open(page, link)
  await toGerman(reader)
  await expectNoLinkStored(reader, link)

  await reader.getByRole('link', { name: 'Burnlink' }).click()
  await expect(reader.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await expectNoLinkStored(reader, link)

  // Back on the secret, then away from the app: the router also saves when the page is hidden.
  await reader.goBack()
  await expect(reader.getByRole('button', { name: 'Geheimnis öffnen' })).toBeVisible()
  await reader.goto('/healthz')
  await expectNoLinkStored(reader, link)
})

test('the session storage holds no link after a reveal', async ({ page }) => {
  const link = await share(page, 'revealed and not stored')
  const reader = await open(page, link)
  await toGerman(reader)
  await reader.getByRole('button', { name: 'Geheimnis öffnen' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('revealed and not stored')
  await expectNoLinkStored(reader, link)

  await reader.getByRole('link', { name: 'Burnlink' }).click()
  await expect(reader.getByRole('heading', { name: 'Ein Geheimnis teilen' })).toBeVisible()
  await expectNoLinkStored(reader, link)
})

test('a new deployment puts no link into the session storage', async ({ page }) => {
  const link = await share(page, 'open during a deployment')
  const reader = await page.context().newPage()
  await reader.clock.install()
  await reader.route('**/_nuxt/builds/latest.json*', (route) =>
    route.fulfill({ json: { id: 'newer', timestamp: 0 } }),
  )
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  // Nuxt looks for a new build once an hour by default.
  await reader.clock.runFor('01:01:00')
  await reader.waitForLoadState('networkidle')
  await toGerman(reader)
  await expect(reader.getByRole('button', { name: 'Geheimnis öffnen' })).toBeVisible()
  await expectNoLinkStored(reader, link)
})

// Opens the link in a new tab in which the chunk of the security page does not arrive. The chunk is
// held back from the start: a prefetch would otherwise load it before the click.
async function openWithoutSecurityChunk(page: Page, link: string, answer: (route: Route) => unknown) {
  const reader = await page.context().newPage()
  await reader.route(`**/_nuxt/${pageChunk('security.title')}`, answer)
  await reader.goto(link)
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  return reader
}

test('leaving while the next page loads puts no link into the session storage', async ({ page }) => {
  const link = await share(page, 'left during a slow load')
  // Never answered, so the navigation inside the app stays pending.
  const reader = await openWithoutSecurityChunk(page, link, () => {})
  await reader.getByRole('link', { name: 'How it works' }).click()
  await expect(reader.getByRole('heading', { name: 'A secret is waiting' })).toBeVisible()
  await reader.goto('/healthz')
  await expectNoLinkStored(reader, link)
})

test('a page that fails to load puts no link into the session storage', async ({ page }) => {
  const link = await share(page, 'next page is gone')
  let missing = true
  const reader = await openWithoutSecurityChunk(page, link, (route) =>
    missing ? route.fulfill({ status: 404 }) : route.fallback(),
  )
  // The app answers the failure with a full load of the target, which then finds its chunk.
  reader.on('request', (request) => {
    if (request.isNavigationRequest()) missing = false
  })
  await reader.getByRole('link', { name: 'How it works' }).click()
  await expect(reader).toHaveURL(/\/en-US\/security\/$/)
  await expect(reader.getByRole('heading', { level: 1 })).toBeVisible()
  await expectNoLinkStored(reader, link)
})

test('the command line page is linked in the footer only, in both languages', async ({ page }) => {
  await page.goto('/en-US/')
  await expect(page.locator('a[href$="/cli"]')).toHaveCount(1)
  await page.getByRole('contentinfo').getByRole('link', { name: 'Command line' }).click()
  await expect(page).toHaveURL(/\/en-US\/cli$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Burnlink on the command line' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Latest release on GitHub' })).toHaveAttribute(
    'href',
    'https://github.com/ostendorf-cloud/burnlink/releases/latest',
  )

  // The narrowest phone width: the page itself never scrolls sideways.
  await page.setViewportSize({ width: 360, height: 800 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)

  await page.goto('/de-DE/cli')
  await expect(page.getByRole('heading', { level: 1, name: 'Burnlink auf der Kommandozeile' })).toBeVisible()
})

// The config of a server with these channels. Without them it is the config of an older server.
async function offer(page: Page, notify?: { webhook: boolean; mail: boolean }) {
  await page.route('**/v1/config', async (route) => {
    const response = await route.fetch()
    const body = (await response.json()) as object
    await route.fulfill({ response, json: notify ? { ...body, notify } : body })
  })
}

test('no channel on the server means no advanced area', async ({ page }) => {
  for (const notify of [undefined, { webhook: false, mail: false }]) {
    await page.unrouteAll()
    await offer(page, notify)
    await page.goto('/en-US/')
    // The lifetime shows once the config arrived.
    await expect(page.getByLabel('Expires after')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Advanced' })).toHaveCount(0)
  }
})

function sentBodies(page: Page): Record<string, unknown>[] {
  const bodies: Record<string, unknown>[] = []
  page.on('request', (request) => {
    if (request.method() === 'POST' && request.url().endsWith('/v1/secrets')) {
      bodies.push(request.postDataJSON() as Record<string, unknown>)
    }
  })
  return bodies
}

test('the advanced area is closed and offers only what is on', async ({ page }) => {
  await offer(page, { webhook: false, mail: true })
  const bodies = sentBodies(page)
  await page.goto('/en-US/')
  const advanced = page.getByRole('button', { name: 'Advanced' })
  await expect(advanced).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByLabel('Notify me when the link is opened')).toHaveCount(0)

  // A secret created without opening the area asks for nothing.
  await page.getByLabel('Secret text').fill('quietly')
  await page.getByRole('button', { name: 'Create link' }).click()
  await expect(page.getByLabel('Secret link')).toBeVisible()
  expect(bodies[0]).not.toHaveProperty('notify')

  await advanced.click()
  const channel = page.getByLabel('Notify me when the link is opened')
  await expect(channel.locator('option')).toHaveText(['Do not notify', 'By mail'])
  await channel.selectOption('mail')
  await page.getByLabel('Mail address').fill('me@example.com')
  await page.getByLabel('Secret text').fill('tell me')
  await page.getByRole('button', { name: 'Create link' }).click()
  await expect(page.getByText('You asked to be notified by mail')).toBeVisible()
  expect(bodies[1]!.notify).toEqual({ mail: { address: 'me@example.com' } })
  // The values are cleared with the rest of the form.
  await expect(advanced).toHaveAttribute('aria-expanded', 'false')
  await advanced.click()
  await expect(channel).toHaveValue('')
})

test('a wrong webhook URL shows its message in an open area', async ({ page }) => {
  await offer(page, { webhook: true, mail: true })
  const bodies = sentBodies(page)
  await page.goto('/en-US/')
  const advanced = page.getByRole('button', { name: 'Advanced' })
  await advanced.click()
  await page.getByLabel('Notify me when the link is opened').selectOption('webhook')
  await page.getByLabel('Webhook URL').fill('http://hooks.example.com/x')
  await page.getByLabel('Label (optional)').fill('Database password')
  await advanced.click()

  await page.getByLabel('Secret text').fill('tell the hook')
  await page.getByRole('button', { name: 'Create link' }).click()
  await expect(page.getByText('Enter an https URL')).toBeVisible()
  await expect(page.getByLabel('Webhook URL')).toBeFocused()
  expect(bodies).toHaveLength(0)

  const results = await new AxeBuilder({ page }).analyze()
  expect(results.violations).toEqual([])

  await page.getByLabel('Webhook URL').fill('https://hooks.example.com/x')
  await page.getByRole('button', { name: 'Create link' }).click()
  await expect(page.getByText('You asked to be notified by webhook')).toBeVisible()
  expect(bodies[0]!.notify).toEqual({
    webhook: { url: 'https://hooks.example.com/x', label: 'Database password' },
  })
})

test('denied clipboard access selects the secret link for manual copying', async ({ page }) => {
  await page.goto('/de-DE/')
  await page.getByLabel('Geheimer Text').fill('example')
  await page.getByRole('button', { name: 'Link erstellen' }).press('Enter')
  const field = page.getByLabel('Link zum Geheimnis')
  await expect(field).toBeFocused()
  await denyFirstWrite(page)
  const copy = page.getByRole('button', { name: 'Link kopieren' })
  await page.keyboard.press('Tab')
  await expect(copy).toBeFocused()
  await page.keyboard.press('Enter')
  await expectSelected(field)
  const status = page.getByRole('status').filter({ hasText: 'Kopieren fehlgeschlagen' })
  await expect(status).toHaveText('Kopieren fehlgeschlagen. Kopiere den markierten Link von Hand.')
  await page.keyboard.press('Tab')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Kopiert' })).toBeVisible()
  await expect(status).toHaveCount(0)
  await expectCopied(field)
})

test('removing an attachment restores the typed secret', async ({ page, context }) => {
  await page.goto('/en-US/')
  const text = page.getByLabel('Secret text')
  const file = page.getByLabel('Or attach a file instead')
  await text.fill('Quarterly inventory draft')
  await file.setInputFiles(longFile)
  await expect(text).toBeDisabled()

  await file.press('Tab')
  const remove = page.getByRole('button', { name: 'Remove file' })
  await expect(remove).toBeFocused()
  const results = await new AxeBuilder({ page }).analyze()
  expect(results.violations).toEqual([])

  await page.keyboard.press('Enter')
  await expect(text).toBeFocused()
  await expect(text).toHaveValue('Quarterly inventory draft')
  await expect(file).toHaveValue('')

  // The chooser must fire a change again when the same file is picked.
  await file.setInputFiles(longFile)
  await expect(text).toBeDisabled()
  await remove.click()
  await page.getByRole('button', { name: 'Create link' }).click()
  const link = page.getByLabel('Secret link')
  await expect(link).toBeVisible()
  const reader = await context.newPage()
  await reader.goto(await link.inputValue())
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('Quarterly inventory draft')
})
