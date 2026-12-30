// SPDX-License-Identifier: Elastic-2.0

import { createHash, X509Certificate } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test as base, type BrowserContext } from '@playwright/test'

export const test = base.extend<{ fresh: () => Promise<BrowserContext> }>({
  fresh: async ({ playwright }, use) => {
    const dir = process.env.IMAGE_TEST_DIR
    const port = process.env.WEB_PORT
    if (!dir || !port) throw new Error('Run task check:image-run')
    const cert = new X509Certificate(readFileSync(join(dir, 'proxy.crt')))
    const key = cert.publicKey.export({ type: 'spki', format: 'der' })
    const pin = createHash('sha256').update(key).digest('base64')
    const browser = await playwright.chromium.launch({
      args: ['--ignore-certificate-errors-spki-list=' + pin],
    })
    try {
      await use(() => browser.newContext({ baseURL: 'https://127.0.0.1:' + port, locale: 'en-US' }))
    } finally {
      await browser.close()
    }
  },
})
