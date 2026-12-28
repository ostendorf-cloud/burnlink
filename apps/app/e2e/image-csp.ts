// SPDX-License-Identifier: Apache-2.0

// Loads the app from a running app image in Chromium, together with the API image it is set up
// for, and fails on a Content-Security-Policy violation or a console error. It shares a secret
// and reveals it, so the calls to the API go through the policy of the image as well.
//
// Usage: node e2e/image-csp.ts <app url>
import { chromium, expect } from '@playwright/test'

const appUrl = process.argv[2]
if (!appUrl) {
  console.error('usage: node e2e/image-csp.ts <app url>')
  process.exit(2)
}

const problems: string[] = []
const secret = 'a secret for the image check'
const at = (path: string) => new URL(path, appUrl).href

const browser = await chromium.launch()
try {
  const context = await browser.newContext()
  const checkVersion = async (page: import('@playwright/test').Page) => {
    const legal = page.getByRole('navigation', { name: /^(Legal|Rechtliches)$/ })
    const version = process.env.VERSION
    const release = legal.getByRole('link', { name: `Version ${version}`, exact: true })
    await expect(release).toHaveAttribute(
      'href',
      `https://github.com/ostendorf-cloud/burnlink/releases/tag/v${version}`,
    )
    await expect(legal.getByText(`v${version}`, { exact: true }).filter({ visible: true })).toHaveCount(1)
    for (const href of [process.env.IMPRINT_URL, process.env.PRIVACY_URL]) {
      await expect(legal.locator(`a[href="${href}"]`)).toBeVisible()
    }
  }
  const watch = (page: import('@playwright/test').Page) => {
    page.on('console', (message) => {
      if (message.type() === 'error') problems.push(`console error: ${message.text()}`)
    })
    page.on('pageerror', (error) => problems.push(`page error: ${error.message}`))
  }

  const sender = await context.newPage()
  watch(sender)
  await sender.goto(at('/en-US/'))
  await checkVersion(sender)
  await sender.getByLabel('Secret text').fill(secret)
  await sender.getByRole('button', { name: 'Create link' }).click()
  const link = await sender.getByLabel('Secret link').inputValue()

  const reader = await context.newPage()
  watch(reader)
  await reader.goto(link)
  await reader.getByRole('button', { name: 'Reveal the secret' }).click()
  const shown = await reader.getByTestId('revealed-text').textContent()
  if (shown !== secret) problems.push(`the revealed text is ${JSON.stringify(shown)}`)
  if (reader.url().includes('#')) problems.push('the key is still in the address bar')

  const other = await context.newPage()
  watch(other)
  // The request pages load without a call that changes anything: the image runs with a small burst.
  for (const path of ['/de-DE/', '/en-US/security', '/de-DE/security', '/en-US/request', '/de-DE/request']) {
    await other.goto(at(path))
    await other.getByRole('heading', { level: 1 }).waitFor()
    await checkVersion(other)
  }
  // The legal pages show their text with the made up operator of compose.yaml.
  for (const path of ['/en-US/imprint/', '/de-DE/imprint/', '/en-US/privacy/', '/de-DE/privacy/']) {
    await other.goto(at(path))
    await other.getByText('Example Operator').first().waitFor()
  }
} catch (error) {
  problems.push(String(error))
} finally {
  await browser.close()
}

if (problems.length > 0) {
  for (const problem of problems) console.error(problem)
  process.exit(1)
}
console.log('The app image loads, shares and reveals a secret without a policy violation.')
