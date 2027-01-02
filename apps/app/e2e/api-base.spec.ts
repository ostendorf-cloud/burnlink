// SPDX-License-Identifier: Apache-2.0

// Where the page calls the API: on the host its settings name, or below /api on its own host. Both
// run against the static build and the policy static-server sends.
import { expect, test, type Page } from '@playwright/test'

const api = `http://127.0.0.1:${process.env.E2E_API_PORT ?? '8787'}`
const modes = [
  {
    name: 'an API on a host of its own',
    page: `http://127.0.0.1:${process.env.E2E_APP_PORT ?? '4173'}`,
    base: `${api}/v1`,
    settings: { api_url: api },
    used: 'own',
    unused: 'shared',
  },
  {
    name: 'an API on the host of the page',
    page: `http://127.0.0.1:${process.env.E2E_SHARED_PORT ?? '4174'}`,
    base: `http://127.0.0.1:${process.env.E2E_SHARED_PORT ?? '4174'}/api/v1`,
    settings: {},
    used: 'shared',
    unused: 'own',
  },
] as const

async function bases(page: Page): Promise<Record<'own' | 'shared', number>> {
  const response = await page.request.get(`${api}/__state`)
  return ((await response.json()) as { bases: Record<'own' | 'shared', number> }).bases
}

for (const mode of modes) {
  test.describe(mode.name, () => {
    test('has the address in the settings and in the policy', async ({ page }) => {
      const settings = await page.request.get(`${mode.page}/config.json`)
      expect(settings.status()).toBe(200)
      const fields = (await settings.json()) as Record<string, string>
      expect(fields.api_url ?? '').toBe('api_url' in mode.settings ? mode.settings.api_url : '')

      const shell = await page.request.get(`${mode.page}/en-US/`)
      const policy = shell.headers()['content-security-policy'] ?? ''
      const connect = policy.split(';').find((part) => part.trim().startsWith('connect-src')) ?? ''
      // static-server adds the same host for a WebSocket.
      const sources = connect.trim().split(/\s+/).slice(1)
      expect(sources.filter((source) => !source.startsWith('ws'))).toEqual(
        'api_url' in mode.settings ? ["'self'", mode.settings.api_url] : ["'self'"],
      )
    })

    test('creates and opens a secret and answers a request there only', async ({ page }) => {
      const context = page.context()
      const errors: string[] = []
      const calls: string[] = []
      context.on('console', (message) => {
        if (message.type() === 'error') errors.push(message.text())
      })
      context.on('request', (request) => {
        const url = request.url()
        if (/\/v1\//.test(url)) calls.push(`${request.method()} ${url.replace(/[\w-]{22}/, '{id}')}`)
      })
      // The proxy in front of one host: it forwards /api with the path unchanged.
      await context.route(`${mode.page}/api/**`, async (route) => {
        const response = await route.fetch({ url: route.request().url().replace(mode.page, api) })
        await route.fulfill({ response })
      })
      const before = await bases(page)

      await page.goto(`${mode.page}/en-US/`)
      await page.getByLabel('Secret text').fill('for one base')
      await page.getByRole('button', { name: 'Create link' }).click()
      const link = await page.getByLabel('Secret link').inputValue()
      expect(link.startsWith(`${mode.page}/en-US/s#`)).toBe(true)
      const reader = await context.newPage()
      await reader.goto(link)
      await reader.getByRole('button', { name: 'Reveal the secret' }).click()
      await expect(reader.getByTestId('revealed-text')).toHaveText('for one base')

      await page.goto(`${mode.page}/en-US/request`)
      await page.getByRole('button', { name: 'Create request link' }).click()
      const requestLink = await page.getByLabel('Request link', { exact: true }).first().inputValue()
      const writer = await context.newPage()
      await writer.goto(requestLink)
      await writer.getByLabel('Secret text').fill('a reply')
      await writer.getByRole('button', { name: 'Send secret' }).click()
      await expect(writer.getByRole('heading', { name: 'Secret sent' })).toBeVisible()
      await page.getByRole('button', { name: 'Check for a reply' }).click()
      await page.getByRole('button', { name: 'Open reply' }).click()
      await expect(page.getByText('a reply', { exact: true })).toBeVisible()

      for (const call of [
        `GET ${mode.base}/config`,
        `POST ${mode.base}/secrets`,
        `HEAD ${mode.base}/secrets/{id}`,
        `POST ${mode.base}/secrets/{id}/open`,
        `POST ${mode.base}/requests`,
        `HEAD ${mode.base}/requests/{id}`,
        `POST ${mode.base}/requests/{id}/reply`,
        `POST ${mode.base}/requests/{id}/reply/check`,
        `POST ${mode.base}/requests/{id}/reply/open`,
      ]) {
        expect(calls).toContain(call)
      }
      expect(calls.filter((call) => !call.includes(` ${mode.base}/`))).toEqual([])
      const after = await bases(page)
      expect(after[mode.used]).toBeGreaterThan(before[mode.used])
      expect(after[mode.unused]).toBe(before[mode.unused])
      expect(errors).toEqual([])
    })
  })
}
