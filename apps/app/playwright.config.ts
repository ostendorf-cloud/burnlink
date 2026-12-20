// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices } from '@playwright/test'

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
    baseURL: 'http://127.0.0.1:4173',
    trace: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    { command: 'node e2e/mock-api.ts', url: 'http://127.0.0.1:8787/health', reuseExistingServer: false },
    {
      command:
        'static-server serve --manifest ../../build/app/static-server.yaml --listen 127.0.0.1:4173 --var api_url=http://127.0.0.1:8787 .output/public',
      url: 'http://127.0.0.1:4173/healthz',
      reuseExistingServer: false,
    },
  ],
})
