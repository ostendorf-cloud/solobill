// SPDX-License-Identifier: Elastic-2.0

import { execFileSync } from 'node:child_process'
import { defineConfig, devices } from '@playwright/test'

/** A port that is free now. It is picked once per run; the workers read it from the environment. */
function freePort(): string {
  const script =
    "const s=require('node:net').createServer();s.listen(0,'127.0.0.1',()=>{console.log(s.address().port);s.close()})"
  return execFileSync(process.execPath, ['-e', script], { encoding: 'utf8' }).trim()
}

process.env.E2E_LANDING_PORT ||= freePort()
const site = `http://127.0.0.1:${process.env.E2E_LANDING_PORT}`
process.env.E2E_LANDING_NO_DOCS_PORT ||= freePort()
process.env.E2E_LANDING_NO_LEGAL_PORT ||= freePort()
const noLegal = `http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}`
process.env.E2E_LANDING_NO_COPIES_PORT ||= freePort()
process.env.E2E_LANDING_BACKUPS_ONLY_PORT ||= freePort()

// The suite runs the build of the image. `task check:landing-e2e` builds first.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.spec.ts',
  fullyParallel: true,
  retries: 0,
  reporter: [['list']],
  use: { baseURL: site, locale: 'en-US', trace: 'off' },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    { command: 'node e2e/static-server.ts', url: `${site}/en-US/`, reuseExistingServer: false },
    {
      command: 'node e2e/static-server.ts',
      url: `${noLegal}/en-US/`,
      env: { E2E_LANDING_PORT: process.env.E2E_LANDING_NO_LEGAL_PORT, E2E_LANDING_NO_LEGAL: '1' },
      reuseExistingServer: false,
    },
    {
      command: 'node e2e/static-server.ts',
      url: `http://127.0.0.1:${process.env.E2E_LANDING_NO_DOCS_PORT}/en-US/`,
      env: { E2E_LANDING_PORT: process.env.E2E_LANDING_NO_DOCS_PORT, E2E_LANDING_NO_DOCS: '1' },
      reuseExistingServer: false,
    },
    ...[
      { port: process.env.E2E_LANDING_NO_COPIES_PORT, copies: 'none' },
      { port: process.env.E2E_LANDING_BACKUPS_ONLY_PORT, copies: 'database' },
    ].map(({ port, copies }) => ({
      command: 'node e2e/static-server.ts',
      url: `http://127.0.0.1:${port}/en-US/`,
      env: { E2E_LANDING_PORT: port, E2E_LANDING_COPIES: copies },
      reuseExistingServer: false,
    })),
  ],
})
