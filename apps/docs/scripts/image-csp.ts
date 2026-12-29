// SPDX-License-Identifier: Apache-2.0

// Loads the documentation site from a running docs image in Chromium, switches languages, searches
// it, checks the icon link, and fails on a Content-Security-Policy violation, on a page error, on a
// failed request or on a request to another origin. The site must work with no call outside its own
// origin.
//
// Usage: node scripts/image-csp.ts <site url>
import { chromium, expect } from '@playwright/test'

const siteUrl = process.argv[2]
if (!siteUrl) {
  console.error('usage: node scripts/image-csp.ts <site url>')
  process.exit(2)
}
const origin = new URL(siteUrl).origin
// The site may live below a path, such as /docs. The paths below are paths of the site.
const base = new URL(siteUrl).pathname.replace(/\/+$/, '')
const at = (path: string) => new URL(base + path, siteUrl).href

const problems: string[] = []
const browser = await chromium.launch()
try {
  const context = await browser.newContext()
  await context.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`CSP violation: ${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  context.on('console', (message) => {
    if (message.type() !== 'error') return
    problems.push(`console error: ${message.text()}`)
  })
  context.on('weberror', (event) => problems.push(`page error: ${event.error().message}`))
  context.on('requestfailed', (request) => problems.push(`request failed: ${request.url()}`))
  // The console names no address for a status of 404, so the answer is checked here.
  context.on('response', (response) => {
    if (response.status() >= 400) problems.push(`${response.url()} answered ${response.status()}`)
  })
  context.on('request', (request) => {
    const url = request.url()
    if (!url.startsWith('data:') && !url.startsWith('blob:') && new URL(url).origin !== origin) {
      problems.push(`request to another origin: ${url}`)
    }
  })

  const page = await context.newPage()
  // The root of the site and the root of each language lead to the first page of Getting started
  // of their language. The root of the site has no language and leads to the default one.
  const roots: Record<string, string> = {
    '/': '/en-US/getting-started/what-is-burnlink',
    '/en-US': '/en-US/getting-started/what-is-burnlink',
    '/de-DE': '/de-DE/getting-started/what-is-burnlink',
  }
  for (const path of [
    '/',
    '/en-US',
    '/de-DE',
    '/en-US/guides/use-a-passphrase',
    '/de-DE/reference/errors',
    '/en-US/api/secrets/createsecret',
  ]) {
    const response = await page.goto(at(path), { waitUntil: 'networkidle' })
    if (response?.status() !== 200) problems.push(`${path} answered ${response?.status()}`)
    const header = response?.headers()['content-security-policy'] ?? ''
    const target = roots[path]
    // A page has hashes for its inline scripts. The redirect page of a root has no script at all.
    const wanted = target
      ? "script-src 'self' 'wasm-unsafe-eval'"
      : "script-src 'self' 'wasm-unsafe-eval' 'sha256-"
    if (!header.includes(wanted)) problems.push(`${path}: the policy lacks ${wanted}`)
    if (target) {
      // static-server 0.2.0 sends a page without a trailing slash to the folder address.
      await page.waitForURL(`**${base}${target}{,/}`, { timeout: 10_000 })
      await page.waitForLoadState('networkidle')
    }
  }

  // The links to the imprint and the privacy policy come from the settings of the running image.
  // The file server writes them into the HTML, and the footer shows them without a script.
  const html = await browser.newPage({ javaScriptEnabled: false })
  for (const locale of ['de-DE', 'en-US']) {
    const url = at(`/${locale}/guides/use-a-passphrase`)
    for (const view of [html, page]) {
      await view.goto(url, { waitUntil: 'networkidle' })
      const footer = view.locator('footer')
      const version = process.env.VERSION
      const release = footer.getByRole('link', { name: `Version ${version}`, exact: true })
      await expect(release).toHaveAttribute(
        'href',
        `https://github.com/ostendorf-cloud/burnlink/releases/tag/v${version}`,
      )
      await expect(footer.getByText(`v${version}`, { exact: true }).filter({ visible: true })).toHaveCount(1)
      for (const href of [process.env.IMPRINT_URL, process.env.PRIVACY_URL]) {
        if (href) await expect(footer.locator(`a[href="${href}"]`)).toBeVisible()
      }
    }
  }

  // The icon link has to carry the base path. Below /docs, the address /favicon.svg answers 200 with
  // the icon of the landing page, so the address is compared and not only the status.
  const icons = await page
    .locator('link[rel="icon"]')
    .evaluateAll((links) => links.map((link) => link.getAttribute('href')))
  if (icons.length !== 1) {
    problems.push(`the page has ${icons.length} icon links`)
  } else {
    const href = icons[0] ?? ''
    const wanted = `${base}/favicon.svg`
    if (href !== wanted) {
      problems.push(`the icon link points to ${href}, not ${wanted}`)
    } else {
      const address = new URL(href, siteUrl).href
      const icon = await page.request.get(address)
      const type = icon.headers()['content-type'] ?? ''
      if (icon.status() !== 200 || !type.startsWith('image/svg+xml')) {
        problems.push(`the icon ${address} answered ${icon.status()} with the type ${type}`)
      }
    }
  }

  // The API reference has no client that sends a request: the API refuses another origin.
  await page.goto(at('/en-US/api/secrets/createsecret'), { waitUntil: 'networkidle' })
  if ((await page.getByRole('button', { name: /try it|send request/i }).count()) > 0) {
    problems.push('the API reference has a try-it button')
  }

  // The search runs SQLite as WebAssembly in the page. It has to find a page.
  await page.goto(at('/en-US/guides/use-a-passphrase'), { waitUntil: 'networkidle' })
  await page.keyboard.press('Control+k')
  await page.keyboard.type('passphrase')
  await page
    .getByRole('dialog')
    .getByText(/passphrase/i)
    .first()
    .waitFor({ timeout: 10_000 })

  // A switch of the language keeps the page and changes the sidebar, the breadcrumb and the links to
  // the pages before and after, without a page load. A stale sidebar shows up only on some switches,
  // so the check goes back and forth several times.
  const article = '/getting-started/send-a-secret'
  const languages = {
    'en-US': {
      switch: 'Change language',
      name: 'English (US)',
      sidebar: 'Documentation',
      breadcrumb: 'Breadcrumb',
      pages: 'Page navigation',
      section: 'Getting started',
      titles: ['What is Burnlink', 'Send a secret', 'Open a secret'],
    },
    'de-DE': {
      switch: 'Sprache wechseln',
      name: 'Deutsch',
      sidebar: 'Dokumentation',
      breadcrumb: 'Navigationspfad',
      pages: 'Seitennavigation',
      section: 'Erste Schritte',
      titles: ['Was ist Burnlink', 'Ein Geheimnis senden', 'Ein Geheimnis öffnen'],
    },
  }
  const slugs = ['what-is-burnlink', 'send-a-secret', 'open-a-secret']
  // Keep the search tab open while it downloads SQLite and the search index.
  const articlePage = await context.newPage()
  await articlePage.goto(at(`/en-US${article}`), { waitUntil: 'networkidle' })
  await articlePage.evaluate(() => Object.assign(window, { sameDocument: true }))
  for (let round = 0; round < 5; round++) {
    for (const [from, to] of [
      ['en-US', 'de-DE'],
      ['de-DE', 'en-US'],
    ] as const) {
      const text = languages[to]
      await articlePage.getByRole('button', { name: languages[from].switch }).click()
      await articlePage.getByRole('menuitem', { name: text.name }).click()
      await expect(articlePage).toHaveURL(new RegExp(`${base}/${to}${article}/?$`))
      const sidebar = articlePage.getByRole('navigation', { name: text.sidebar, exact: true })
      const pages = articlePage.getByRole('navigation', { name: text.pages, exact: true })
      const breadcrumb = articlePage.getByRole('navigation', { name: text.breadcrumb, exact: true })
      for (const [index, title] of text.titles.entries()) {
        const href = new RegExp(`^${base}/${to}/getting-started/${slugs[index]}/?$`)
        await expect(sidebar.getByRole('link', { name: title, exact: true })).toHaveAttribute('href', href)
        // The page itself is not among the links to the pages before and after.
        if (index !== 1) await expect(pages.getByRole('link', { name: title })).toHaveAttribute('href', href)
      }
      await expect(breadcrumb).toContainText(text.section)
      await expect(breadcrumb).toContainText(text.titles[1]!)
      if (!(await articlePage.evaluate(() => 'sameDocument' in window))) {
        problems.push(`the switch to ${to} loaded the page again`)
      }
    }
  }

  // The site sets no cookie, also not for the language.
  const cookies = await context.cookies()
  if (cookies.length > 0) problems.push(`cookies were set: ${cookies.map((c) => c.name).join(', ')}`)
} catch (error) {
  problems.push(`the check failed: ${error instanceof Error ? error.message : String(error)}`)
} finally {
  await browser.close()
}

if (problems.length > 0) {
  for (const problem of new Set(problems)) console.error(`image-csp: ${problem}`)
  process.exit(1)
}
console.log('image-csp: no policy violation, no failed request and no request to another origin')
