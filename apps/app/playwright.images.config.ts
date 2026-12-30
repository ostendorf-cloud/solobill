// SPDX-License-Identifier: Elastic-2.0

import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: 'e2e-images',
  workers: 1,
  retries: 0,
  reporter: 'list',
  use: { browserName: 'chromium', trace: 'off' },
})
