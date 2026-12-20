// SPDX-License-Identifier: Apache-2.0

// A stand-in for the API with the same behavior in the points the browser tests depend on: a
// secret is stored once, and opening takes it. Every refusal is the same 404. GET /__state shows
// how often each call ran, so a test can check that loading a page opens nothing.
import { createServer } from 'node:http'
import { randomBytes } from 'node:crypto'

const port = Number(process.env.E2E_API_PORT ?? 8787)
const appOrigin = process.env.E2E_APP_ORIGIN ?? 'http://127.0.0.1:4173'

const secrets = new Map<string, string>()
const calls = { create: 0, check: 0, open: 0 }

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
  if (url.pathname === '/__state') return send(200, { calls, stored: secrets.size })
  if (url.pathname === '/api/v1/config' && request.method === 'GET') return send(200, limits)

  if (url.pathname === '/api/v1/secrets' && request.method === 'POST') {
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

  const match = /^\/api\/v1\/secrets\/([^/]+)(\/open)?$/.exec(url.pathname)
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
