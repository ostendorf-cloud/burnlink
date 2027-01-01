// SPDX-License-Identifier: Apache-2.0
import { checkLayout, checkLayoutCoverage } from '@ostendorf-cloud/ui/scripts/layout.mjs'
import { expect, test, type Page, type TestInfo } from '@playwright/test'
import en from '../i18n/locales/en-US.json' with { type: 'json' }
import de from '../i18n/locales/de-DE.json' with { type: 'json' }

const languages = { 'en-US': en, 'de-DE': de }
type Locale = keyof typeof languages
type Theme = 'light' | 'dark'

const cases = [
  ['share', 'index.vue', '/'],
  ['validation', 'index.vue', '/'],
  ['attachment', 'index.vue', '/'],
  ['result', 'index.vue', '/'],
  ['request', 'request.vue', '/request'],
  ['reveal', 's/index.vue', '/s'],
  ['missing-key', 's/index.vue', '/s'],
  ['reply', 'r/index.vue', '/r'],
  ['cli', 'cli.vue', '/cli'],
  ['security', 'security.vue', '/security'],
  ['imprint', 'imprint.vue', '/imprint'],
  ['privacy', 'privacy.vue', '/privacy'],
  ['error', null, '/nope'],
] as const
type Label = (typeof cases)[number][0]

async function createLink(page: Page, request: boolean) {
  if (request) {
    await page.getByRole('heading', { level: 2 }).first().waitFor()
    await page.locator('#secret-lifetime').selectOption('3600')
  } else await page.locator('#secret-text').fill('Example text')
  const links = page.locator('input[readonly]')
  await page.locator('form button[type=submit]').click()
  await expect(links).toHaveCount(1)
  await expect(links).toBeFocused()
  return links.first().inputValue()
}

async function prepare(page: Page, locale: Locale, label: Label, theme: Theme) {
  const words = languages[locale]
  const text = page.locator('#secret-text')
  const heading = page.getByRole('heading', { level: 1 })
  switch (label) {
    case 'share':
      await text.fill('Example text')
      break
    case 'validation':
      await text.fill('Example text')
      await page.getByRole('button', { name: words.share.notify.advanced }).click()
      await page.locator('#notify-channel').selectOption('webhook')
      await page.locator('form button[type=submit]').click()
      await expect(page.locator('#notify-url-error')).toBeVisible()
      // The focus follows the error a frame later and scrolls the page under the sticky header.
      await expect(page.locator('#notify-url')).toBeFocused()
      break
    case 'attachment':
      await page.locator('#secret-file').setInputFiles({
        name: 'example'.repeat(24) + '.txt',
        mimeType: 'text/plain',
        buffer: Buffer.from('Example'),
      })
      await expect(text).toBeDisabled()
      break
    case 'request':
    case 'result':
      await createLink(page, label === 'request')
      break
    case 'reveal':
    case 'reply': {
      const request = label === 'reply'
      await page.goto('/' + locale + (request ? '/request' : '/'))
      const link = await createLink(page, request)
      await page.evaluate((url) => location.assign(url), link)
      if (request) {
        await text.fill('Example reply')
        await expect(heading).toHaveText(words.reply.title)
      } else {
        await page.getByRole('button', { name: words.reveal.ready.action }).click()
        await expect(page.getByTestId('revealed-text')).toBeVisible()
        await expect(heading).toBeFocused()
      }
      break
    }
    case 'missing-key':
      await expect(page.getByRole('alert')).toBeVisible()
      break
    case 'imprint':
    case 'privacy':
      await expect(page.getByText('Example Street 1').first()).toBeVisible()
      break
    case 'security':
    case 'cli':
      await expect(page.locator('main pre').first()).toBeVisible()
      break
    case 'error':
      await expect(heading).toHaveText(words.errors.page.title)
      break
  }
  if (label !== 'missing-key') await expect(heading).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  await expect(page.locator('html')).toHaveClass(new RegExp('\\b' + theme + '\\b'))
  await page.evaluate(() => document.fonts.ready)
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: 'instant' }))
}

async function capture(page: Page, path: string) {
  await page.screenshot({
    path,
    fullPage: true,
    animations: 'disabled',
    mask: [
      page.locator(
        'input[readonly], textarea, input[type=password], input[type=url], [data-testid=revealed-text]',
      ),
    ],
    maskColor: '#888888',
  })
}

async function measure(page: Page, label: Label, width: number) {
  await page.setViewportSize({ width, height: 900 })
  return page.evaluate((view) => {
    const main = document.querySelector('main')!
    const available = main.clientWidth - 2 * parseFloat(getComputedStyle(main).paddingLeft)
    const expected = Math.min(1280, available)
    const viewport = document.documentElement.clientWidth
    const faults: string[] = []
    for (const selector of [
      'main [data-layout-frame=full]',
      ...(view === 'error' ? [] : ['header > div', 'footer > div']),
    ]) {
      const box = document.querySelector(selector)?.getBoundingClientRect()
      if (!box || Math.abs(box.width - expected) > 1 || Math.abs(box.left - (viewport - box.right)) > 1)
        faults.push(selector + ' misaligned')
    }
    if (document.documentElement.scrollWidth > viewport) faults.push('horizontal overflow')
    if (innerWidth === 1440) {
      if (view === 'cli' || view === 'missing-key') {
        const prose = main.querySelector(view === 'cli' ? 'h1 + p' : '[data-slot=alert-description]')
        if (!prose || prose.clientWidth > 672) faults.push('running text exceeds the previous page limit')
      }
      for (const element of document.querySelectorAll('main *, header *, footer *')) {
        const style = getComputedStyle(element)
        if (element.matches('input, textarea') || style.clipPath !== 'none') continue
        if (
          (['hidden', 'clip'].includes(style.overflowX) && element.scrollWidth > element.clientWidth + 1) ||
          (['hidden', 'clip'].includes(style.overflowY) && element.scrollHeight > element.clientHeight + 1)
        )
          faults.push(element.localName + ' clipped')
      }
    }
    return faults
  }, label)
}

async function report(page: Page, info: TestInfo, locale: Locale, label: Label, url: string, error: Error) {
  const seen = new Set<string>()
  for (const [, size, theme] of error.message.matchAll(/ (\d+)px (light|dark) /g)) {
    const name = ['layout', label, locale, theme, size].join('-') + '.png'
    if (seen.has(name)) continue
    seen.add(name)
    try {
      await page.emulateMedia({ colorScheme: theme as Theme, reducedMotion: 'reduce' })
      await page.setViewportSize({ width: Number(size), height: 900 })
      await page.goto(url)
      await prepare(page, locale, label, theme as Theme)
      await capture(page, info.outputPath(name))
    } catch {
      info.annotations.push({ type: 'capture failed', description: name })
    }
  }
  await page.close().catch(() => {})
  throw error
}

for (const locale of ['en-US', 'de-DE'] as const) {
  const visits = cases.map(([label, file, path]) => ({ label, file, url: '/' + locale + path }))
  const urls = visits.map((visit) => visit.url)
  const routes = Object.fromEntries(visits.filter((v) => v.file).map((v) => [v.file, v.url]))
  test(locale + ' layout coverage', () => {
    checkLayoutCoverage('app/pages', urls, { routes })
    expect(() =>
      checkLayoutCoverage(
        'app/pages',
        urls.filter((url) => url !== routes['cli.vue']),
        { routes },
      ),
    ).toThrow('Missing measured page')
    expect(() => checkLayoutCoverage('app/pages', urls, { routes, exceptions: { 'cli.vue': ' ' } })).toThrow(
      'Missing layout exception reason',
    )
  })

  for (const { label, url } of visits) {
    test(locale + ' layout ' + label, async ({ page }, info) => {
      test.setTimeout(90000)
      if (label === 'request' || label === 'reply') {
        // Queue deletion before the app opens IndexedDB so a new visit has no previous links.
        await page.addInitScript(() => {
          indexedDB.deleteDatabase('burnlink-requests')
        })
      }
      if (label === 'validation') {
        await page.route('**/api/v1/config', async (route) => {
          const response = await route.fetch()
          await route.fulfill({
            response,
            json: { ...(await response.json()), notify: { webhook: true, mail: true } },
          })
        })
      }
      const faults: string[] = []
      let failure: Error | undefined
      try {
        await checkLayout(page, [url], async (page, url, theme) => {
          await prepare(page, locale, label, theme)
          expect(new URL(page.url()).pathname.replace(/\/$/, '')).toBe(url.replace(/\/$/, ''))
          for (const width of [1440, 1280, 1920, 2560, 390]) {
            for (const fault of await measure(page, label, width))
              faults.push(url + ' ' + width + 'px ' + theme + ' ' + fault)
            // Set LAYOUT_PICTURES to a directory for masked review screenshots outside the test results.
            if (process.env.LAYOUT_PICTURES && locale === 'en-US' && width !== 1280)
              await capture(
                page,
                process.env.LAYOUT_PICTURES + '/' + [label, locale, theme, width].join('-') + '.png',
              )
          }
        })
      } catch (error) {
        if (!(error instanceof Error)) throw error
        failure = error
        const redact = (value: string) =>
          value.replace(/#request-[\w-]+/g, '#request').replace(/#[\w-]{22}\.[\w-]+/g, '#redacted')
        failure.message = redact(failure.message)
        if (failure.stack) failure.stack = redact(failure.stack)
      }
      if (failure || faults.length) {
        const error = failure ?? new Error()
        error.message = [error.message, ...faults].join('\n')
        await report(page, info, locale, label, url, error)
      }
    })
  }
}
