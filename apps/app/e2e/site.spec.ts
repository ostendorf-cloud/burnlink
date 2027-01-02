// SPDX-License-Identifier: Apache-2.0

// The app as a site: the start pages, the redirect to the address with a slash, the not-found page
// and the two legal pages.
import { expect, test, type Page } from '@playwright/test'

const languages = [
  {
    code: 'en-US',
    imprint: 'Imprint',
    disputeResolution: 'dispute resolution proceedings',
    privacy: 'Privacy policy',
    docsTheme: /ui-color-mode.*only after you choose/i,
    missing: 'This installation has no operator details set.',
    notFound: 'This page does not exist',
    hosting: 'Hosting on our own hardware',
    cloudflareContract: 'A data processing agreement is in place with Cloudflare.',
    sections: [
      'Storage in the browser',
      'Link and key in the browser',
      'Encrypted secrets',
      'Notification when a secret is opened',
      'Limit on requests',
      'Documentation',
    ],
  },
  {
    code: 'de-DE',
    imprint: 'Impressum',
    disputeResolution: 'Streitbeilegungsverfahren',
    privacy: 'Datenschutzerklärung',
    docsTheme: /ui-color-mode.*erst wenn Sie.*wählen/i,
    missing: 'Für diese Installation sind keine Angaben zum Betreiber hinterlegt.',
    notFound: 'Diese Seite gibt es nicht',
    hosting: 'Hosting auf eigener Hardware',
    cloudflareContract: 'Mit Cloudflare besteht ein Vertrag über Auftragsverarbeitung.',
    sections: [
      'Speicher im Browser',
      'Link und Schlüssel im Browser',
      'Verschlüsselte Geheimnisse',
      'Benachrichtigung beim Öffnen',
      'Begrenzung der Anfragen',
      'Dokumentation',
    ],
  },
]

// Changes /config.json of the server for one test.
async function withSettings(page: Page, change: (settings: Record<string, string>) => object) {
  await page.route('**/config.json', async (route) => {
    const response = await route.fetch()
    const settings = (await response.json()) as Record<string, string>
    await route.fulfill({ response, json: change(settings) })
  })
}

test('a link without the slash opens its secret after the redirect', async ({ page }) => {
  await page.goto('/en-US/')
  await page.getByLabel('Secret text').fill('behind a redirect')
  await page.getByRole('button', { name: 'Create link' }).click()
  const link = await page.getByLabel('Secret link').inputValue()
  const [id, key] = link.split('#')[1]!.split('.') as [string, string]
  expect(link).toContain('/en-US/s#')

  const reader = await page.context().newPage()
  const sent: string[] = []
  const redirects: string[] = []
  reader.on('request', (request) => sent.push(request.url()))
  reader.on('response', (response) => {
    if (response.status() === 301) redirects.push(response.headers()['location'] ?? '')
  })
  await reader.goto(link)
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  await expect(reader.getByTestId('revealed-text')).toHaveText('behind a redirect')

  expect(redirects).toHaveLength(1)
  expect(redirects[0]).toMatch(/\/en-US\/s\/$/)
  for (const url of sent) {
    expect(url).not.toContain(key)
    // Only a call of the API holds the id.
    if (!new URL(url).pathname.startsWith('/v1/')) expect(url).not.toContain(id)
  }
})

test.describe('an address without a language', () => {
  test.use({ locale: 'de-DE' })

  for (const [path, served] of [
    ['/', '/'],
    ['/imprint', '/imprint/'],
    ['/privacy', '/privacy/'],
  ] as const) {
    test(`${path} leads to the language of the browser, then to the stored one`, async ({ page }) => {
      const tail = '?from=test#part'
      const at = (code: string) => (url: URL) =>
        url.pathname.replace(/\/$/, '') === `/${code}${served}`.replace(/\/$/, '') &&
        url.search + url.hash === tail

      await page.goto(path + tail)
      await page.waitForURL(at('de-DE'))
      await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')

      await page.evaluate(() => window.localStorage.setItem('ui-locale', 'en-US'))
      await page.goto(path + tail)
      await page.waitForURL(at('en-US'))
      await expect(page.locator('html')).toHaveAttribute('lang', 'en-US')
    })
  }
})

const setup = /\b(mise|task)\b|from (the )?source|aus (dem )?quell(code|text|en)/i

test('the language selector names the product', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ javaScriptEnabled: false, baseURL })
  await page.goto('/')
  await expect(page).toHaveTitle('Burnlink')
  await expect(page.getByRole('heading')).toHaveText('Burnlink')
  await expect(page.locator('body')).not.toContainText(setup)
  await page.close()
})

async function expectBrand(page: Page) {
  const home = page.getByRole('link', { name: 'Burnlink', exact: true })
  await expect(home).toBeVisible()
  await expect(home).toHaveText('Burnlink')
  await expect(page.locator('footer')).toContainText(/© \d{4} Burnlink/)
}

for (const language of languages) {
  test(`the ${language.code} home and CLI guide distinguish the service and executable`, async ({ page }) => {
    await page.goto(`/${language.code}/`)
    const title = language.code === 'en-US' ? 'Share a secret' : 'Ein Geheimnis teilen'
    await expect(page).toHaveTitle(title + ' - Burnlink')
    await expectBrand(page)
    await expect(page.locator('body')).not.toContainText(setup)
    await page.goto(`/${language.code}/cli`)
    await expect(page.locator('main p code').first()).toHaveText('burnlink')
  })
  test(`${language.code}: an unknown path answers 404 with the not-found page`, async ({ page }) => {
    const response = await page.goto(`/${language.code}/nope`)
    expect(response?.status()).toBe(404)
    await expect(page.getByRole('heading', { name: language.notFound })).toBeVisible()
  })

  test(`${language.code}: the legal pages show the operator and every own section`, async ({ page }) => {
    await page.goto(`/${language.code}/imprint`)
    await expectBrand(page)
    await expect(page.getByRole('heading', { level: 1, name: language.imprint })).toBeVisible()
    await expect(page.getByText('Example Street 1').first()).toBeVisible()
    await expect(page.getByText(language.disputeResolution)).toBeVisible()

    await page.goto(`/${language.code}/privacy`)
    await expectBrand(page)
    await expect(page.getByRole('heading', { level: 1, name: language.privacy })).toBeVisible()
    await expect(page.getByText('Example Street 1').first()).toBeVisible()
    await expect(page.locator('#docs').getByText(language.docsTheme)).toBeVisible()
    await expect(page.locator('#docs')).toContainText('Burnlink')
    for (const name of language.sections) {
      await expect(page.getByRole('heading', { level: 2, name, exact: true })).toBeVisible()
    }
    await expect(page.getByRole('heading', { name: language.hosting })).toBeVisible()
  })

  test(`${language.code}: the hosting block needs its setting`, async ({ page }) => {
    await withSettings(page, ({ privacy_self_hosting: _, ...rest }) => rest)
    await page.goto(`/${language.code}/privacy`)
    await expect(page.getByRole('heading', { name: language.sections[0]!, exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: language.hosting })).toHaveCount(0)
  })

  test(`${language.code}: the Cloudflare contract needs its setting`, async ({ page }) => {
    await page.goto(`/${language.code}/privacy`)
    await expect(page.getByRole('heading', { name: language.sections[0]!, exact: true })).toBeVisible()
    await expect(page.locator('#cloudflare')).toHaveCount(0)
    await expect(page.getByText(language.cloudflareContract)).toHaveCount(0)

    await withSettings(page, (settings) => ({ ...settings, privacy_cloudflare: 'on' }))
    await page.reload()
    await expect(page.locator('#cloudflare').getByText(language.cloudflareContract)).toBeVisible()
  })

  test(`${language.code}: without an operator the legal pages have no text`, async ({ page }) => {
    await withSettings(page, () => ({}))
    for (const [path, title] of [
      ['imprint', language.imprint],
      ['privacy', language.privacy],
    ] as const) {
      await page.goto(`/${language.code}/${path}`)
      await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible()
      await expect(page.getByText(language.missing)).toBeVisible()
      await expect(page.getByRole('heading', { level: 2 })).toHaveCount(0)
    }
  })
}

for (const width of [360, 768, 1280, 1440]) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`at ${width} pixels, ${scheme}: no sideways scrolling and a silent console`, async ({ page }) => {
      const messages: string[] = []
      page.on('console', (message) => messages.push(message.text()))
      page.on('pageerror', (error) => messages.push(error.message))
      await page.addInitScript(() => {
        document.addEventListener('securitypolicyviolation', (event) => {
          console.error(`CSP violation: ${event.violatedDirective}`)
        })
      })
      await page.emulateMedia({ colorScheme: scheme })
      await page.setViewportSize({ width, height: 800 })
      for (const { code } of languages) {
        for (const path of ['', '/cli', '/security', '/imprint', '/privacy']) {
          await page.goto(`/${code}${path}`)
          await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
          if (path === '/privacy') await expect(page.getByRole('heading', { level: 2 }).last()).toBeVisible()
          await page.waitForLoadState('networkidle')
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth)
          expect(overflow, `${code}${path}`).toBeLessThanOrEqual(width)
        }
      }
      expect(messages).toEqual([])
    })
  }
}
