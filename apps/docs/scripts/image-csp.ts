// SPDX-License-Identifier: Apache-2.0

// Loads the documentation site from a running docs image in Chromium, in both languages, searches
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
  const page = await browser.newPage()
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`CSP violation: ${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  page.on('console', (message) => {
    if (message.type() !== 'error') return
    problems.push(`console error: ${message.text()}`)
  })
  page.on('pageerror', (error) => problems.push(`page error: ${error.message}`))
  page.on('requestfailed', (request) => problems.push(`request failed: ${request.url()}`))
  // The console names no address for a status of 404, so the answer is checked here.
  page.on('response', (response) => {
    if (response.status() >= 400) problems.push(`${response.url()} answered ${response.status()}`)
  })
  page.on('request', (request) => {
    const url = request.url()
    if (!url.startsWith('data:') && !url.startsWith('blob:') && new URL(url).origin !== origin) {
      problems.push(`request to another origin: ${url}`)
    }
  })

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

  // The site sets no cookie, also not for the language.
  const cookies = await page.context().cookies()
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
