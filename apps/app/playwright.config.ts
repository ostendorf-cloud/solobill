// SPDX-License-Identifier: Elastic-2.0

import { execFileSync } from 'node:child_process'
import { defineConfig, devices } from '@playwright/test'

/** A port that is free now. It is picked once per run; the workers read it from the environment. */
function freePort(): string {
  const script =
    "const s=require('node:net').createServer();s.listen(0,'127.0.0.1',()=>{console.log(s.address().port);s.close()})"
  return execFileSync(process.execPath, ['-e', script], { encoding: 'utf8' }).trim()
}

process.env.E2E_API_PORT ||= freePort()
process.env.E2E_APP_PORT ||= freePort()
const api = `http://127.0.0.1:${process.env.E2E_API_PORT}`
const app = `http://127.0.0.1:${process.env.E2E_APP_PORT}`

// The suite runs the static build against a small mock API. `task check:web-e2e` builds first.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.spec.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  // Multi-step flows scan each page and dialog with axe in both themes.
  timeout: 120_000,
  reporter: [['list']],
  use: { baseURL: app, locale: 'en-US', trace: 'off', actionTimeout: 30_000 },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone', use: { ...devices['Desktop Chrome'], viewport: { width: 360, height: 740 } } },
  ],
  webServer: [
    { command: 'node e2e/mock-api.ts', url: `${api}/health`, reuseExistingServer: false },
    { command: 'node e2e/static-server.ts', url: `${app}/config.json`, reuseExistingServer: false },
  ],
})
