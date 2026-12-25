// SPDX-License-Identifier: Elastic-2.0

import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type Page } from '@playwright/test'

// Every test fails on a console error, a page error or a request to another origin.
const test = base.extend({
  page: async ({ page, baseURL }, use) => {
    const problems: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') problems.push(message.text())
    })
    page.on('pageerror', (error) => problems.push(error.message))
    page.on('request', (request) => {
      const url = new URL(request.url())
      // The server without legal addresses is the same build on another port of this machine.
      const own = [new URL(baseURL!).origin, `http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}`]
      if (url.protocol !== 'data:' && !own.includes(url.origin)) {
        problems.push(`request to another origin: ${url.href}`)
      }
    })
    await use(page)
    expect(problems).toEqual([])
  },
})

async function expectAccessible(page: Page) {
  for (const mode of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
    await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
    await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'])
      .analyze()
    expect(result.violations, `axe findings in ${mode} mode`).toEqual([])
  }
}

const pages = [
  { locale: 'en-US', heading: 'Invoices for sole traders in Germany, on your own server' },
  { locale: 'de-DE', heading: 'Rechnungen für Einzelunternehmer in Deutschland, auf deinem eigenen Server' },
]

for (const { locale, heading } of pages) {
  test.describe(locale, () => {
    test('has one heading, the sections and no finding of axe', async ({ page }) => {
      await page.goto(`/${locale}/`)
      await expect(page.locator('html')).toHaveAttribute('lang', locale)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(heading)
      await expect(page.getByRole('heading', { level: 2 })).toHaveCount(5)
      await expect(page.getByRole('heading', { level: 3 })).toHaveCount(9)
      await expectAccessible(page)
    })

    test('has the head that search engines read', async ({ page }) => {
      await page.goto(`/${locale}/`)
      await expect(page.locator('link[rel="canonical"]')).toHaveAttribute(
        'href',
        `https://solobill.de/${locale}/`,
      )
      await expect(page.locator('meta[property="og:image"]')).toHaveAttribute(
        'content',
        `https://solobill.de/og-${locale}.png`,
      )
    })

    test('shows the screenshot of its language and color mode', async ({ page }) => {
      await page.goto(`/${locale}/`)
      for (const mode of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme: mode })
        const shot = page.locator(`img[src$="app-${locale}-${mode}.png"]`)
        await shot.scrollIntoViewIfNeeded()
        await expect(shot).toBeVisible()
        await expect.poll(() => shot.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1920)
      }
    })

    test('fits a phone', async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 800 })
      await page.goto(`/${locale}/`)
      await expect(page.getByRole('tabpanel')).toContainText('mise exec -- task up')
      // The hero hides what is wider than the screen, so the headline is measured on its own.
      const heading = page.getByRole('heading', { level: 1 })
      expect(await heading.evaluate((h1) => h1.scrollWidth - h1.clientWidth)).toBeLessThanOrEqual(0)
      await page.getByRole('tab', { name: 'Helm' }).click()
      await expect(page.getByRole('tabpanel')).toContainText('helm install solobill')
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
      await expectAccessible(page)
    })
  })
}

test('takes its links from the settings', async ({ page }) => {
  await page.goto('/de-DE/')
  const footer = page.getByRole('contentinfo')
  await expect(footer.getByRole('link', { name: /Impressum/ })).toHaveAttribute(
    'href',
    'https://example.com/imprint',
  )
  await expect(footer.getByRole('link', { name: /Datenschutz/ })).toHaveAttribute(
    'href',
    'https://example.com/privacy',
  )
  await expect(page.getByRole('link', { name: 'Dokumentation lesen' }).first()).toHaveAttribute(
    'href',
    'https://docs.example.com/de-DE/getting-started/run-solobill/',
  )
  await expect(
    page.getByRole('link', { name: 'Lies, was eine Steuerberatung prüfen muss.' }),
  ).toHaveAttribute('href', 'https://docs.example.com/de-DE/concepts/what-a-tax-advisor-must-check/')
  await expect(page.getByRole('banner').getByRole('link', { name: 'Quellcode auf GitHub' })).toHaveAttribute(
    'href',
    'https://git.example.com/solobill',
  )
})

test('switches the language and keeps the choice', async ({ page }) => {
  await page.goto('/en-US/')
  await page.getByRole('button', { name: 'Language: English' }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(page).toHaveURL(/\/de-DE\/$/)
  await page.goto('/')
  await expect(page).toHaveURL(/\/de-DE\/$/)
})

test('shows no legal link without the addresses, and no error', async ({ page }) => {
  await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}/de-DE/`)
  const footer = page.getByRole('contentinfo')
  await expect(footer.getByRole('link')).toHaveText(['Dokumentation', 'GitHub', 'Lizenz'])
  // The page is interactive, so a mismatch of the hydration would be on the console by now.
  await page.getByRole('tab', { name: 'Helm' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('helm install solobill')
})
