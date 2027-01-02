// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices } from '@playwright/test'

// The ports are 4173 (app), 4174 (app without an API address) and 8787 (mock API). Set E2E_APP_PORT,
// E2E_SHARED_PORT and E2E_API_PORT when another process holds one of them.
const appPort = process.env.E2E_APP_PORT ?? '4173'
const sharedPort = process.env.E2E_SHARED_PORT ?? '4174'
const apiPort = process.env.E2E_API_PORT ?? '8787'
const appOrigin = `http://127.0.0.1:${appPort}`
const sharedOrigin = `http://127.0.0.1:${sharedPort}`
const apiOrigin = `http://127.0.0.1:${apiPort}`

// A made up operator, so the legal pages show their text.
const settings = [
  `api_url=${apiOrigin}`,
  'imprint_url=https://legal.example/imprint',
  'privacy_url=https://legal.example/privacy',
  'docs_url=https://docs.example.com',
  'privacy_self_hosting=on',
  'operator_name=Example Operator',
  'operator_street=Example Street 1',
  'operator_postal_code=12345',
  'operator_city=Example City',
  'operator_email=legal@example.com',
]
  .map((setting) => `--var "${setting}"`)
  .join(' ')

// The suite serves the static build with static-server, the server of the app image, against a
// small mock API. `task check:web-e2e` builds first.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.spec.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: appOrigin,
    trace: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    {
      command: 'node e2e/mock-api.ts',
      url: `${apiOrigin}/health`,
      reuseExistingServer: false,
      env: { E2E_API_PORT: apiPort, E2E_APP_ORIGIN: appOrigin },
    },
    {
      command: `static-server serve --manifest ../../build/app/static-server.yaml --listen 127.0.0.1:${appPort} ${settings} .output/public`,
      url: `${appOrigin}/healthz`,
      reuseExistingServer: false,
    },
    {
      // The same build for an API on the host of the page: no setting names it.
      command: `static-server serve --manifest ../../build/app/static-server.yaml --listen 127.0.0.1:${sharedPort} .output/public`,
      url: `${sharedOrigin}/healthz`,
      reuseExistingServer: false,
    },
  ],
})
