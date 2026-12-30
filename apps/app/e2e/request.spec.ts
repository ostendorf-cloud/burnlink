// SPDX-License-Identifier: Apache-2.0

import { denyFirstWrite, expectCopied, expectSelected } from './clipboard'
import AxeBuilder from '@axe-core/playwright'
import { checkDownload, longFile } from './download'
import { expect, test, type BrowserContext, type Page } from '@playwright/test'

const api = `http://127.0.0.1:${process.env.E2E_API_PORT ?? '8787'}`

interface Calls {
  create: number
  check: number
  reply: number
  replyCheck: number
  open: number
}

async function calls(page: Page): Promise<Calls> {
  const state = await (await page.request.get(`${api}/__state`)).json()
  return (state as { requestCalls: Calls }).requestCalls
}

// Fails a test on a console error, which includes a violation of the content security policy.
function watch(page: Page) {
  page.on('console', (message) => {
    if (message.type() === 'error') throw new Error(`console error: ${message.text()}`)
  })
  page.on('pageerror', (error) => {
    throw error
  })
}

test.beforeEach(({ page }) => watch(page))

async function requestLink(page: Page): Promise<string> {
  await page.goto('/en-US/request')
  await page.getByRole('button', { name: 'Create request link' }).click()
  const field = page.getByLabel('Request link', { exact: true }).first()
  await expect(field).toBeVisible()
  const link = await field.inputValue()
  expect(link).toMatch(/\/en-US\/r#[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{87}$/)
  return link
}

// The sender has a browser of their own, with nothing of the owner in it.
async function sender(context: BrowserContext, link: string): Promise<Page> {
  const other = await context.browser()!.newContext()
  const page = await other.newPage()
  watch(page)
  await page.goto(link)
  await expect(page.getByRole('heading', { name: 'Send a secret' })).toBeVisible()
  return page
}

async function send(page: Page, text: string) {
  await page.getByLabel('Secret text').fill(text)
  await page.getByRole('button', { name: 'Send secret' }).click()
  await expect(page.getByRole('heading', { name: 'Secret sent' })).toBeVisible()
}

async function openReply(page: Page) {
  await page.getByRole('button', { name: 'Check for a reply' }).click()
  await page.getByRole('button', { name: 'Open reply' }).click()
  await expect(page.getByRole('heading', { name: 'Reply', exact: true })).toBeFocused()
}

test('a text is sent to a request link and read once', async ({ page, context }) => {
  const link = await requestLink(page)
  await page.getByRole('button', { name: 'Check for a reply' }).click()
  await expect(page.getByText('No reply yet.')).toBeVisible()

  const writer = await sender(context, link)
  await send(writer, 'the reply is 4711')
  expect(writer.url()).not.toContain('#')

  await openReply(page)
  await expect(page.getByTestId('revealed-text')).toHaveText('the reply is 4711')
  await expect(page.getByTestId('request')).toHaveCount(0)
  await page.reload()
  await expect(page.getByText('This browser has no request link yet.')).toBeVisible()
  await expect(page.getByTestId('revealed-text')).toHaveCount(0)
})

test.describe('mobile download', () => {
  test.use({ viewport: { width: 360, height: 800 }, colorScheme: 'dark' })

  test('a file is sent to a request link', async ({ page, context }) => {
    const writer = await sender(context, await requestLink(page))
    await writer.getByLabel('Or attach a file instead').setInputFiles(longFile)
    await writer.getByRole('button', { name: 'Send secret' }).click()
    await expect(writer.getByRole('heading', { name: 'Secret sent' })).toBeVisible()

    await openReply(page)
    await checkDownload(page, `Download ${longFile.name}`)
  })
})

test('a request survives a reload, takes one reply and opens once', async ({ page, context }) => {
  const link = await requestLink(page)
  await page.reload()
  await expect(page.getByLabel('Request link', { exact: true })).toHaveValue(link)

  const first = await sender(context, link)
  const second = await sender(context, link)
  await send(first, 'first')
  // The refused send logs the 404.
  second.removeAllListeners('console')
  await second.getByLabel('Secret text').fill('second')
  await second.getByRole('button', { name: 'Send secret' }).click()
  await expect(second.getByText('The link is unknown, expired or already used.')).toBeVisible()

  // A second tab of the owner still holds the record when the first one has opened the reply.
  const twin = await context.newPage()
  await twin.goto('/en-US/request')
  await twin.getByRole('button', { name: 'Check for a reply' }).click()
  await expect(twin.getByRole('button', { name: 'Open reply' })).toBeVisible()
  await openReply(page)
  await expect(page.getByTestId('revealed-text')).toHaveText('first')
  await twin.getByRole('button', { name: 'Open reply' }).click()
  await expect(twin.getByText('There is no reply to open.')).toBeVisible()
  await expect(twin.getByTestId('revealed-text')).toHaveCount(0)
})

test('the private key cannot be exported', async ({ page }) => {
  await requestLink(page)
  const result = await page.evaluate(async () => {
    const database = await new Promise<IDBDatabase>((resolve) => {
      const open = indexedDB.open('burnlink-requests')
      open.onsuccess = () => resolve(open.result)
    })
    const records = await new Promise<{ privateKey: CryptoKey }[]>((resolve) => {
      const all = database.transaction('requests').objectStore('requests').getAll()
      all.onsuccess = () => resolve(all.result)
    })
    const key = records[0]!.privateKey
    const exported = await Promise.allSettled([
      crypto.subtle.exportKey('pkcs8', key),
      crypto.subtle.exportKey('jwk', key),
    ])
    return { extractable: key.extractable, exported: exported.map((e) => e.status) }
  })
  expect(result).toEqual({ extractable: false, exported: ['rejected', 'rejected'] })
})

test('without a saved key there is no link', async ({ page }) => {
  await page.addInitScript(() => {
    IDBObjectStore.prototype.put = () => {
      throw new DOMException('full', 'QuotaExceededError')
    }
  })
  await page.goto('/en-US/request')
  await page.getByRole('button', { name: 'Create request link' }).click()
  await expect(page.getByText('This browser could not save the private key')).toBeVisible()
  await expect(page.getByLabel('Request link', { exact: true })).toHaveCount(0)
})

test('no address of the app holds the id, and the session storage no link', async ({ page }) => {
  const link = await requestLink(page)
  const [id, key] = link.split('#')[1]!.split('.') as [string, string]
  const writer = await page.context().newPage()
  watch(writer)
  const appPaths: string[] = []
  writer.on('request', (request) => {
    const url = new URL(request.url())
    if (url.origin === new URL(link).origin && !url.pathname.startsWith('/api/')) {
      appPaths.push(url.pathname + url.search)
    }
  })
  const stored = async () => {
    const storage = await writer.evaluate(() => JSON.stringify({ ...window.sessionStorage }))
    expect(storage).not.toContain(id)
    expect(storage).not.toContain(key)
  }
  await writer.goto(link)
  await expect(writer.getByRole('heading', { name: 'Send a secret' })).toBeVisible()
  await writer.getByRole('link', { name: 'How it works' }).click()
  await expect(writer.getByRole('heading', { name: 'How a secret stays secret' })).toBeVisible()
  await stored()
  await writer.goBack()
  await expect(writer.getByRole('heading', { name: 'Send a secret' })).toBeVisible()
  await writer.goto('/healthz')
  await stored()
  expect(appPaths.length).toBeGreaterThan(0)
  for (const path of appPaths) expect(path).not.toContain(id)
})

test('a bad request link never reaches the server', async ({ page }) => {
  await page.goto('/en-US/security')
  const before = await calls(page)
  // No fragment, an id alone, and a key that is not on the curve.
  const offCurve = Buffer.concat([Buffer.from([4]), Buffer.alloc(64, 1)]).toString('base64url')
  for (const fragment of ['', '#AAAAAAAAAAAAAAAAAAAAAA', `#AAAAAAAAAAAAAAAAAAAAAA.${offCurve}`]) {
    await page.goto('/en-US/security')
    await page.goto(`/en-US/r${fragment}`)
    await expect(page.getByText('This link has no usable key.')).toBeVisible()
  }
  expect(await calls(page)).toEqual(before)
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex, nofollow')
  const robots = await (await page.request.get('/robots.txt')).text()
  expect(robots.split('\n')).toEqual(expect.arrayContaining(['Disallow: /de-DE/r$', 'Disallow: /en-US/r$']))
})

test('a language switch keeps the form of the sender', async ({ page, context }) => {
  const writer = await sender(context, await requestLink(page))
  await writer.getByLabel('Secret text').fill('typed before the switch')
  await writer.getByRole('button', { name: /^Language:/ }).click()
  await writer.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(writer.getByRole('heading', { name: 'Ein Geheimnis senden' })).toBeVisible()
  await expect(writer.getByLabel('Geheimer Text')).toHaveValue('typed before the switch')
  await writer.getByRole('button', { name: 'Geheimnis senden' }).click()
  await expect(writer.getByRole('heading', { name: 'Geheimnis gesendet' })).toBeVisible()
  await openReply(page)
  await expect(page.getByTestId('revealed-text')).toHaveText('typed before the switch')
})

test('another request link in the same tab empties the form', async ({ page, context }) => {
  const first = await requestLink(page)
  await page.getByRole('button', { name: 'Create request link' }).click()
  const fields = page.getByLabel('Request link', { exact: true })
  await expect(fields).toHaveCount(2)
  const second = await fields.first().inputValue()
  expect(second).not.toBe(first)

  const writer = await sender(context, first)
  await writer.getByLabel('Secret text').fill('for the first')
  await writer.evaluate((url) => {
    window.location.href = url
  }, second)
  await expect(writer.getByLabel('Secret text')).toHaveValue('')
})

test('the home page shows the feature in the footer only', async ({ page }) => {
  await page.goto('/en-US/')
  const links = page.locator('a[href*="/request"]')
  await expect(links).toHaveCount(1)
  await expect(
    page.getByRole('navigation', { name: 'Footer' }).getByRole('link', { name: 'Request a secret' }),
  ).toBeVisible()
  await expect(page.locator('main').getByText(/request/i)).toHaveCount(0)
})

test('a file the browser cannot read sends nothing and leaves the link unused', async ({ page, context }) => {
  const writer = await sender(context, await requestLink(page))
  await writer.evaluate(() => {
    File.prototype.arrayBuffer = () => Promise.reject(new DOMException('moved', 'NotReadableError'))
  })
  const before = await calls(page)
  await writer
    .getByLabel('Or attach a file instead')
    .setInputFiles({ name: 'note.txt', mimeType: 'text/plain', buffer: Buffer.from('from a file') })
  const button = writer.getByRole('button', { name: 'Send secret' })
  await button.click()
  await expect(writer.getByRole('alert')).toHaveText('The request failed. Try again.')
  await expect(writer.getByText('may be used up')).toHaveCount(0)
  await expect(button).toBeFocused()
  expect((await calls(page)).reply).toBe(before.reply)
})

test('a reply that fails on the way says that the link may be used up', async ({ page, context }) => {
  const writer = await sender(context, await requestLink(page))
  // The aborted call logs a network error.
  writer.removeAllListeners('console')
  await writer.route('**/api/v1/requests/*/reply', (route) => route.abort())
  await writer.getByLabel('Secret text').fill('kept')
  const button = writer.getByRole('button', { name: 'Send secret' })
  await button.click()
  await expect(writer.getByRole('alert')).toContainText('may be used up')
  await expect(writer.getByLabel('Secret text')).toHaveValue('kept')
  await expect(button).toBeFocused()
})

test('the focus goes to what is left when the link is gone', async ({ page, context }) => {
  const link = await requestLink(page)
  const first = await sender(context, link)
  const second = await sender(context, link)
  await send(first, 'first')
  second.removeAllListeners('console')
  await second.getByLabel('Secret text').fill('second')
  await second.getByRole('button', { name: 'Send secret' }).click()
  await expect(second.getByRole('alert')).toBeFocused()
  await second.getByRole('button', { name: 'Check the link again' }).click()
  await expect(second.getByRole('alert')).toBeFocused()
})

test('the focus stays with the owner while creating and checking', async ({ page, context }) => {
  const link = await requestLink(page)
  const field = page.getByLabel('Request link', { exact: true })
  await expect(field).toBeFocused()

  const check = page.getByRole('button', { name: 'Check for a reply' })
  await check.click()
  await expect(page.getByText('No reply yet.')).toBeVisible()
  await expect(check).toBeFocused()

  // The aborted calls log a network error.
  page.removeAllListeners('console')
  await page.route('**/api/v1/requests/*/reply/check', (route) => route.abort())
  await check.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(check).toBeFocused()
  await page.unroute('**/api/v1/requests/*/reply/check')

  await page.route('**/api/v1/requests', (route) => route.abort())
  const create = page.getByRole('button', { name: 'Create request link' })
  await create.click()
  await expect(page.getByText('The request failed. Try again.')).toBeVisible()
  await expect(create).toBeFocused()

  await send(await sender(context, link), 'here')
  await check.click()
  await expect(page.getByRole('button', { name: 'Open reply' })).toBeFocused()
})

test('the focus stays with the owner when a reply does not open', async ({ page, context }) => {
  await send(await sender(context, await requestLink(page)), 'here')
  const check = page.getByRole('button', { name: 'Check for a reply' })
  const open = page.getByRole('button', { name: 'Open reply' })
  await check.click()
  await expect(open).toBeFocused()

  // The aborted call logs a network error.
  page.removeAllListeners('console')
  await page.route('**/api/v1/requests/*/reply/open', (route) => route.abort())
  await open.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(check).toBeFocused()

  // A reply that cannot be decrypted takes its request with it: the focus goes to the reason.
  await page.unroute('**/api/v1/requests/*/reply/open')
  await page.route('**/api/v1/requests/*/reply/open', (route) =>
    route.fulfill({ json: { ciphertext: 'AAAA' }, headers: { 'access-control-allow-origin': '*' } }),
  )
  await check.click()
  await open.click()
  await expect(page.getByTestId('request')).toHaveCount(0)
  await expect(page.getByRole('alert')).toBeFocused()
})

test('denied clipboard access selects only the chosen request link', async ({ page }) => {
  await page.goto('/en-US/request')
  await expect(page.getByText(/This browser has no request link yet/)).toBeVisible()
  const create = page.getByRole('button', { name: 'Create request link' })
  await create.press('Enter')
  const rows = page.getByTestId('request')
  await expect(rows).toHaveCount(1)
  await create.press('Enter')
  await expect(rows).toHaveCount(2)
  await denyFirstWrite(page)
  const row = rows.last()
  const field = row.getByLabel('Request link', { exact: true })
  const copy = row.getByRole('button', { name: 'Copy link' })
  await copy.press('Space')
  await expectSelected(field)
  const status = row.getByRole('status')
  await expect(status).toHaveText('Copy failed. Copy the selected link manually.')
  await expect(rows.first().getByRole('status')).toHaveCount(0)
  await copy.press('Enter')
  await expect(row.getByRole('button', { name: 'Copied' })).toBeVisible()
  await expect(status).toHaveCount(0)
  await expectCopied(field)
  await expect(rows.first().getByRole('button', { name: 'Copy link' })).toBeVisible()
})

test('a language switch clears request copy feedback and ignores a late denial', async ({ page }) => {
  await page.goto('/en-US/request')
  await page.getByRole('button', { name: 'Create request link' }).press('Enter')
  const row = page.getByTestId('request')
  const field = row.getByRole('textbox')
  await expect(field).toBeVisible()
  const original = await field.evaluateHandle((input: HTMLInputElement) => input.value)
  await denyFirstWrite(page)
  const copy = row.getByRole('button', { name: 'Copy link' })
  await copy.press('Enter')
  const status = row.getByRole('status')
  await expect(status).toHaveText('Copy failed. Copy the selected link manually.')

  const deny = await page.evaluateHandle(() => {
    const write = navigator.clipboard.writeText
    let rejectWrite: () => void
    navigator.clipboard.writeText = () =>
      new Promise<void>((_, reject) => {
        navigator.clipboard.writeText = write
        rejectWrite = () => reject(new DOMException('', 'NotAllowedError'))
      })
    return () => rejectWrite()
  })
  await copy.press('Enter')
  await page.getByRole('button', { name: /^Language:/ }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  const retry = row.getByRole('button', { name: 'Link kopieren' })
  await expect(retry).toBeVisible()
  expect(await field.evaluate((input: HTMLInputElement, old) => input.value !== old, original)).toBe(true)
  await expect(status).toHaveCount(0)
  await deny.evaluate((finish) => finish())
  await expect(status).toHaveCount(0)
  await retry.press('Enter')
  await expect(row.getByRole('button', { name: 'Kopiert' })).toBeVisible()
  await expectCopied(field)
})

test('a reply can switch back to text after attaching a file', async ({ page, context }) => {
  const writer = await sender(context, await requestLink(page))
  const text = writer.getByLabel('Secret text')
  const file = writer.getByLabel('Or attach a file instead')
  await text.fill('Inventory received')
  await file.setInputFiles(longFile)
  const remove = writer.getByRole('button', { name: 'Remove file' })
  await expect(remove).toBeVisible()
  const results = await new AxeBuilder({ page: writer }).analyze()
  expect(results.violations).toEqual([])

  await remove.click()
  await expect(file).toHaveValue('')
  await expect(text).toHaveValue('Inventory received')
  await writer.getByRole('button', { name: 'Send secret' }).click()
  await expect(writer.getByRole('heading', { name: 'Secret sent' })).toBeVisible()
  await openReply(page)
  await expect(page.getByTestId('revealed-text')).toHaveText('Inventory received')
})
