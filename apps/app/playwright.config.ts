// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices } from '@playwright/test'

// The ports are 4173 (app) and 8787 (mock API). Set E2E_APP_PORT and E2E_API_PORT when another
// process holds one of them.
const appPort = process.env.E2E_APP_PORT ?? '4173'
const apiPort = process.env.E2E_API_PORT ?? '8787'
const appOrigin = `http://127.0.0.1:${appPort}`
const apiOrigin = `http://127.0.0.1:${apiPort}`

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
      command: `static-server serve --manifest ../../build/app/static-server.yaml --listen 127.0.0.1:${appPort} --var api_url=${apiOrigin} --var imprint_url=https://legal.example/imprint --var privacy_url=https://legal.example/privacy --var docs_url=https://docs.example.com .output/public`,
      url: `${appOrigin}/healthz`,
      reuseExistingServer: false,
    },
  ],
})
