// SPDX-License-Identifier: Elastic-2.0

import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: 'e2e-images',
  workers: 1,
  retries: 0,
  timeout: 60000,
  reporter: './e2e-images/reporter.ts',
  preserveOutput: 'never',
  outputDir: process.env.IMAGE_TEST_DIR ? process.env.IMAGE_TEST_DIR + '/results' : 'test-results',
  use: { browserName: 'chromium', trace: 'off' },
})
