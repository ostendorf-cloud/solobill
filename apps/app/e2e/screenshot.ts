// SPDX-License-Identifier: Elastic-2.0

// Writes the screenshots of the list and draft for the landing page, from the built web app against
// the mock API with its example data. Build with the latest release tag first:
// `VERSION=$(git describe --tags --abbrev=0) task build:web`. Then in apps/app run
// `node e2e/screenshot.ts`.
import { spawn } from 'node:child_process'
import { createServer } from 'node:net'
import { fileURLToPath } from 'node:url'
import { chromium, expect, type Browser } from '@playwright/test'

/** A port that is free now, so a run does not collide with another one. */
function freePort(): Promise<string> {
  return new Promise((resolve, reject) => {
    const server = createServer().on('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const address = server.address()
      server.close(() => resolve(String(typeof address === 'object' && address ? address.port : 0)))
    })
  })
}

process.env.E2E_API_PORT = await freePort()
process.env.E2E_APP_PORT = await freePort()
const api = `http://127.0.0.1:${process.env.E2E_API_PORT}`
const app = `http://127.0.0.1:${process.env.E2E_APP_PORT}`
const here = (path: string) => fileURLToPath(new URL(path, import.meta.url))

const servers = ['mock-api.ts', 'static-server.ts'].map((file) =>
  spawn(process.execPath, [here(file)], { stdio: 'ignore' }),
)

async function ready(url: string) {
  for (let attempt = 0; attempt < 50; attempt++) {
    try {
      if ((await fetch(url)).ok) return
    } catch {
      // The server does not listen yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`${url} does not answer`)
}

async function shoot(
  browser: Browser,
  path: string,
  options: { locale: string; mode: 'light' | 'dark'; width: number; height: number; scale: number },
  file: string,
  draftFile?: string,
) {
  const context = await browser.newContext({
    locale: options.locale,
    colorScheme: options.mode,
    viewport: { width: options.width, height: options.height },
    deviceScaleFactor: options.scale,
    reducedMotion: 'reduce',
  })
  await context.addCookies([
    { name: 'mock_session', value: '1', url: api },
    { name: 'solobill_local_csrf', value: 'mock-csrf', url: api },
  ])
  const page = await context.newPage()
  await page.goto(`${app}/${options.locale}/${path}`)
  await page.getByRole('main').getByRole('listitem').first().waitFor()
  await expect(page.locator('a[href*="/solobill/releases/tag/"]:visible').first()).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  await page.waitForTimeout(400)
  await page.screenshot({ path: here(`../../landing/public/${file}`) })
  if (draftFile) {
    await page.getByRole('main').getByRole('listitem').first().getByRole('link').click()
    const name = options.locale === 'de-DE' ? 'Beschreibung' : 'Description'
    await expect(page.getByRole('textbox', { name })).toHaveValue('Consulting')
    await page.evaluate(() => document.fonts.ready)
    await page.screenshot({ path: here(`../../landing/public/${draftFile}`) })
  }
  await context.close()
}

try {
  await ready(`${api}/health`)
  await ready(`${app}/config.json`)
  const response = await fetch(`${api}/__mock/example`, { method: 'POST' })
  const { business } = (await response.json()) as { business: string }
  const path = `businesses/${business}/invoices`
  const browser = await chromium.launch()
  for (const locale of ['en-US', 'de-DE']) {
    for (const mode of ['light', 'dark'] as const) {
      // 1920 by 1200 pixels, the size that the landing page reserves.
      const size = { locale, mode, width: 1280, height: 800, scale: 1.5 }
      await shoot(browser, path, size, `app-${locale}-${mode}.png`, `draft-${locale}-${mode}.png`)
    }
    // The picture of a link preview.
    const size = { locale, mode: 'light' as const, width: 1200, height: 630, scale: 1 }
    await shoot(browser, path, size, `og-${locale}.png`)
  }
  await browser.close()
} finally {
  for (const server of servers) server.kill()
}
