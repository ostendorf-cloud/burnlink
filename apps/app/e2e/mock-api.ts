// SPDX-License-Identifier: Apache-2.0

// A stand-in for the API with the same behavior in the points the browser tests depend on: a
// secret is stored once, and opening takes it. A request takes one reply, which its token opens
// once. Every refusal is the same 404. GET /__state shows how often each call ran, so a test can
// check that loading a page opens nothing.
//
// It answers below /v1, as an API on a host of its own, and below /api/v1, as one that a proxy shows
// on the host of the page. GET /__state counts the calls of each base, so a test can check that a
// page uses only the one it was given.
import { createServer } from 'node:http'
import { randomBytes } from 'node:crypto'

const port = Number(process.env.E2E_API_PORT ?? 8787)
const appOrigin = process.env.E2E_APP_ORIGIN ?? 'http://127.0.0.1:4173'

const secrets = new Map<string, string>()
const calls = { create: 0, check: 0, open: 0 }
const requests = new Map<string, { token: string; reply?: string; used: boolean }>()
const bases = { own: 0, shared: 0 }
const requestCalls = { create: 0, check: 0, reply: 0, replyCheck: 0, open: 0 }

const limits = {
  maxCiphertextBytes: 1048576,
  lifetime: { minSeconds: 60, maxSeconds: 604800, defaultSeconds: 86400 },
}
const notAvailable = {
  type: 'about:blank',
  title: 'The secret is not available',
  status: 404,
  code: 'not_found',
}

const headers = {
  'Cache-Control': 'no-store',
  'Referrer-Policy': 'no-referrer',
  'Access-Control-Allow-Origin': appOrigin,
  'Access-Control-Allow-Headers': 'Content-Type',
  'Access-Control-Allow-Methods': 'GET, HEAD, POST, OPTIONS',
}

async function body(request: import('node:http').IncomingMessage): Promise<string> {
  const chunks: Buffer[] = []
  for await (const chunk of request) chunks.push(chunk as Buffer)
  return Buffer.concat(chunks).toString('utf8')
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  const send = (status: number, value?: unknown, type = 'application/json') => {
    response.writeHead(status, { ...headers, 'Content-Type': type })
    response.end(value === undefined || request.method === 'HEAD' ? undefined : JSON.stringify(value))
  }

  if (request.method === 'OPTIONS') return send(204)
  if (url.pathname === '/health') return send(200, { ok: true })
  if (url.pathname === '/__state') return send(200, { calls, requestCalls, bases, stored: secrets.size })

  const path = url.pathname.replace(/^\/api(?=\/v1\/)/, '')
  if (path.startsWith('/v1/')) bases[path === url.pathname ? 'own' : 'shared']++
  if (path === '/v1/config' && request.method === 'GET') return send(200, limits)

  if (path === '/v1/secrets' && request.method === 'POST') {
    calls.create++
    const parsed = JSON.parse(await body(request)) as { ciphertext?: string; lifetimeSeconds?: number }
    if (typeof parsed.ciphertext !== 'string' || parsed.ciphertext === '') {
      return send(
        400,
        { type: 'about:blank', title: 'Invalid', status: 400, code: 'validation_failed' },
        'application/problem+json',
      )
    }
    const id = randomBytes(16).toString('base64url')
    secrets.set(id, parsed.ciphertext)
    const expiresAt = new Date(Date.now() + (parsed.lifetimeSeconds ?? limits.lifetime.defaultSeconds) * 1000)
    return send(201, { id, expiresAt: expiresAt.toISOString() })
  }

  if (path === '/v1/requests' && request.method === 'POST') {
    requestCalls.create++
    const parsed = JSON.parse(await body(request)) as { lifetimeSeconds?: number }
    const id = randomBytes(16).toString('base64url')
    const token = randomBytes(16).toString('base64url')
    requests.set(id, { token, used: false })
    const expiresAt = new Date(Date.now() + (parsed.lifetimeSeconds ?? limits.lifetime.defaultSeconds) * 1000)
    return send(201, { id, token, expiresAt: expiresAt.toISOString() })
  }

  const inbox = /^\/v1\/requests\/([^/]+)(\/reply(?:\/check|\/open)?)?$/.exec(path)
  if (inbox) {
    const entry = requests.get(inbox[1]!)
    const refuse = () => send(404, notAvailable, 'application/problem+json')
    if (inbox[2] === undefined && request.method === 'HEAD') {
      requestCalls.check++
      return entry && !entry.used ? send(200) : refuse()
    }
    if (request.method !== 'POST') return refuse()
    const parsed = JSON.parse(await body(request)) as { ciphertext?: string; token?: string }
    if (inbox[2] === '/reply') {
      requestCalls.reply++
      if (!entry || entry.used) return refuse()
      entry.used = true
      entry.reply = parsed.ciphertext
      return send(204)
    }
    if (inbox[2] === '/reply/check') {
      requestCalls.replyCheck++
      if (entry && !entry.used) return send(200, { state: 'waiting' })
      return entry?.reply !== undefined && entry.token === parsed.token
        ? send(200, { state: 'ready' })
        : refuse()
    }
    requestCalls.open++
    if (entry?.reply === undefined || entry.token !== parsed.token) return refuse()
    const ciphertext = entry.reply
    delete entry.reply
    return send(200, { ciphertext })
  }

  const match = /^\/v1\/secrets\/([^/]+)(\/open)?$/.exec(path)
  if (match && match[2] === undefined && request.method === 'HEAD') {
    calls.check++
    return secrets.has(match[1]!) ? send(200) : send(404, notAvailable, 'application/problem+json')
  }
  if (match && match[2] === '/open' && request.method === 'POST') {
    calls.open++
    const ciphertext = secrets.get(match[1]!)
    if (ciphertext === undefined) return send(404, notAvailable, 'application/problem+json')
    secrets.delete(match[1]!)
    return send(200, { ciphertext })
  }
  return send(404, notAvailable, 'application/problem+json')
}).listen(port, '127.0.0.1', () => {
  console.log(`Mock API on http://127.0.0.1:${port}`)
})
