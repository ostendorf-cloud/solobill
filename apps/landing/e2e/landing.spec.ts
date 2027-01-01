// SPDX-License-Identifier: Elastic-2.0

import { hasDeveloperInstructions } from '../../app/scripts/i18n-check-lib.ts'
import { expectVersion } from '../../app/e2e/version.ts'
import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type Locator, type Page } from '@playwright/test'

// Every test fails on a console error, a page error or a request to another origin.
const test = base.extend({
  page: async ({ page, baseURL }, use) => {
    const problems: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'error' || /hydration/i.test(message.text())) problems.push(message.text())
    })
    page.on('pageerror', (error) => problems.push(error.message))
    page.on('request', (request) => {
      const url = new URL(request.url())
      // The other servers are the same build on other ports of this machine.
      const own = [
        new URL(baseURL!).origin,
        ...[
          process.env.E2E_LANDING_NO_DOCS_PORT,
          process.env.E2E_LANDING_NO_LEGAL_PORT,
          process.env.E2E_LANDING_NO_COPIES_PORT,
          process.env.E2E_LANDING_BACKUPS_ONLY_PORT,
        ].map((port) => `http://127.0.0.1:${port}`),
      ]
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

test('keeps developer instructions off every page', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ baseURL, javaScriptEnabled: false })
  for (const path of [
    '/',
    '/en-US/',
    '/de-DE/',
    '/en-US/privacy/',
    '/de-DE/privacy/',
    '/en-US/imprint/',
    '/de-DE/imprint/',
  ]) {
    await page.goto(path)
    await expect(page).toHaveTitle(/Solobill/)
    const text = await page.locator('body').innerText()
    expect(hasDeveloperInstructions(text), path).toBe(false)
    expect(text).not.toMatch(/\b(docker|podman)\b/i)
  }
  await page.close()
})

const pages = [
  { locale: 'en-US', heading: 'Invoices for sole traders in Germany' },
  { locale: 'de-DE', heading: 'Rechnungen für Einzelunternehmer in Deutschland' },
]

for (const { locale, heading } of pages) {
  test.describe(locale, () => {
    test('has one heading, the sections and no finding of axe', async ({ page }) => {
      await page.goto(`/${locale}/`)
      await expect(page.locator('html')).toHaveAttribute('lang', locale)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText([heading])
      await expect(page.getByRole('heading', { level: 2 })).toHaveCount(4)
      await expect(page.getByRole('heading', { level: 3 })).toHaveCount(18)
      const german = locale === 'de-DE'
      await expect(
        page.getByText(
          /What it leaves out|Was Solobill nicht kann|tax advice|Steuerberatung|certifies|Zertifikat|reviewed Solobill/i,
        ),
      ).toHaveCount(0)
      const figures = page.getByRole('listitem').filter({ has: page.getByRole('heading', { name: /AVEÜR/ }) })
      await expect(figures).toContainText(
        german
          ? 'Solobill übermittelt nichts an das Finanzamt.'
          : 'Solobill sends nothing to the tax office.',
      )
      const scope = page.locator('a[href*="what-a-tax-advisor-must-check"]')
      await expect(scope).toHaveCount(1)
      await expect(
        page
          .getByRole('region', { name: german ? 'Solobill lokal ausprobieren' : 'Try Solobill locally' })
          .getByRole('link', { name: german ? /was Solobill abdeckt/ : /what Solobill covers/ }),
      ).toHaveAttribute(
        'href',
        `https://docs.example.com${german ? '/de-DE' : ''}/concepts/what-a-tax-advisor-must-check/`,
      )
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
        const german = locale === 'de-DE'
        for (const [view, alt] of [
          ['app', german ? /^Rechnungsliste in Solobill/ : /^Drafts and issued invoices/],
          ['draft', german ? /^Rechnungsentwurf in Solobill/ : /^Draft invoice in Solobill/],
        ] as const) {
          const shot = page.getByRole('img', { name: alt })
          await expect(shot).toHaveAttribute('src', `/${view}-${locale}-${mode}.png`)
          await expect(shot).toHaveAttribute('width', '1920')
          await expect(shot).toHaveAttribute('height', '1200')
          await shot.scrollIntoViewIfNeeded()
          await expect(shot).toBeVisible()
          await expect
            .poll(() => shot.evaluate((img: HTMLImageElement) => [img.naturalWidth, img.naturalHeight]))
            .toEqual([1920, 1200])
        }
        await expect(page.locator('figure img:visible')).toHaveCount(2)
      }
    })

    test('fits a phone', async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 800 })
      await page.goto(`/${locale}/`)
      await expect(page.locator('pre code')).toContainText(
        'helm install solobill oci://ghcr.io/ostendorf-cloud/charts/solobill',
      )
      const docs = 'https://docs.example.com/' + (locale === 'de-DE' ? 'de-DE/' : '') + 'getting-started/'
      await expect(page.locator('a[href$="/install-with-helm/"]')).toHaveAttribute(
        'href',
        docs + 'install-with-helm/',
      )
      await expect(page.locator('a[href$="/run-solobill/"]')).toHaveCount(2)
      await expect(page.locator('a[href$="/run-solobill/"]').first()).toHaveAttribute(
        'href',
        docs + 'run-solobill/',
      )
      // The hero hides what is wider than the screen, so the headline is measured on its own.
      const heading = page.getByRole('heading', { level: 1 })
      expect(await heading.evaluate((h1) => h1.scrollWidth - h1.clientWidth)).toBeLessThanOrEqual(0)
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
  await expect(page.getByRole('banner').getByRole('link', { name: 'Quellcode auf GitHub' })).toHaveAttribute(
    'href',
    'https://git.example.com/solobill',
  )
})

for (const path of ['/', '/imprint', '/privacy']) {
  const target = path === '/' ? '/' : `${path}/`

  test(`leads ${path} to the language of the browser, else to English`, async ({ browser, baseURL }) => {
    for (const [locale, expected] of [
      ['de-DE', 'de-DE'],
      ['fr-FR', 'en-US'],
    ] as const) {
      const context = await browser.newContext({ locale })
      const page = await context.newPage()
      await page.goto(`${baseURL}${path}`)
      await expect(page).toHaveURL(new RegExp(`/${expected}${target}$`))
      expect(await context.cookies()).toEqual([])
      await context.close()
    }
  })

  test(`leads ${path} to the stored language`, async ({ page, context }) => {
    await page.goto('/en-US/')
    await page.getByRole('button', { name: 'Language: English' }).click()
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(/\/de-DE\/$/)
    await page.goto(path)
    await expect(page).toHaveURL(new RegExp(`/de-DE${target}$`))
    expect(await context.cookies()).toEqual([])
  })
}

const legalPages = [
  {
    locale: 'en-US',
    missing: 'No details about the operator are set for this website.',
    titles: ['Imprint', 'Privacy policy'],
    dispute: 'dispute resolution proceedings',
  },
  {
    locale: 'de-DE',
    missing: 'Für diese Website sind keine Angaben zum Betreiber hinterlegt.',
    titles: ['Impressum', 'Datenschutzerklärung'],
    dispute: 'Streitbeilegungsverfahren',
  },
]

for (const { locale, missing, titles, dispute } of legalPages) {
  for (const [index, path] of ['imprint', 'privacy'].entries()) {
    test(`shows the operator on ${locale}/${path}, accessible and as narrow as a phone`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 800 })
      await page.goto(`/${locale}/${path}/`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(titles[index]!)
      await expect(page.getByRole('main')).toContainText('Erika Beispiel')
      await expect(page.getByRole('main')).not.toContainText(missing)
      if (path === 'imprint') await expect(page.getByRole('main')).toContainText(dispute)
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
      await expectAccessible(page)
    })

    test(`shows the title and one sentence on ${locale}/${path} without an operator`, async ({ page }) => {
      await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}/${locale}/${path}/`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(titles[index]!)
      await expect(page.getByRole('main')).toContainText(missing)
      await expect(page.getByRole('main').getByRole('heading')).toHaveCount(1)
    })
  }
}

test('shows no legal link without the addresses, and no error', async ({ page }) => {
  await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}/de-DE/`)
  await page.getByRole('button', { name: 'Sprache: Deutsch' }).click()
  await expect(page.getByRole('menuitemradio', { name: 'English' })).toBeVisible()
  await expect(page.getByRole('contentinfo').locator('a[href*="imprint"], a[href*="privacy"]')).toHaveCount(0)
  await expect(page.locator('pre code')).toContainText('helm install solobill')
})

// The shared block on the copies is followed by what only Solobill says on them.
const copiesPages = [
  {
    locale: 'en-US',
    backups: 'up to 30 days',
    lock: 'for 4000 days',
    word: 'receipts and logos',
    database: 'imported bank files',
    business: 'Data of a business',
  },
  {
    locale: 'de-DE',
    backups: 'bis zu 30 Tage',
    lock: 'für 4000 Tage',
    word: 'Belege und Logos',
    database: 'importierte Bankdateien',
    business: 'Daten eines Unternehmens',
  },
]

for (const { locale, backups, lock, word, database, business } of copiesPages) {
  test(`names both kinds of copies on ${locale}/privacy`, async ({ page }) => {
    await page.goto(`/${locale}/privacy/`, { waitUntil: 'networkidle' })
    const shared = page.locator('#copies-at-hetzner')
    await expect(shared.getByRole('paragraph')).toHaveCount(4)
    await expect(shared).toContainText(backups)
    await expect(shared).toContainText(lock)
    await expect(shared).toContainText(word)
    const own = page.locator('#copies')
    await expect(own.getByRole('paragraph')).toHaveCount(2)
    await expect(own).toContainText(database)
    await expect(own).toContainText(business)
  })

  test(`names only the backups on ${locale}/privacy without the lock`, async ({ page }) => {
    await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_BACKUPS_ONLY_PORT}/${locale}/privacy/`, {
      waitUntil: 'networkidle',
    })
    const shared = page.locator('#copies-at-hetzner')
    await expect(shared.getByRole('paragraph')).toHaveCount(3)
    await expect(shared).toContainText(backups)
    await expect(shared).not.toContainText(word)
    const own = page.locator('#copies')
    await expect(own.getByRole('paragraph')).toHaveCount(1)
    await expect(own).toContainText(database)
  })

  test(`names no copies on ${locale}/privacy without the settings`, async ({ page }) => {
    await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_NO_COPIES_PORT}/${locale}/privacy/`, {
      waitUntil: 'networkidle',
    })
    await expect(page.locator('#business')).toBeVisible()
    await expect(page.locator('#copies-at-hetzner')).toHaveCount(0)
    await expect(page.locator('#copies')).toHaveCount(0)
    await expect(page.getByRole('main')).not.toContainText('Hetzner')
  })
}

function position(item: Locator) {
  return item.evaluate((element) => {
    const { left, right, top, height } = element.getBoundingClientRect()
    return { left, right, centerY: top + height / 2 }
  })
}

for (const { locale } of pages) {
  const german = locale === 'de-DE'
  for (const width of [1440, 360]) {
    test(`keeps documentation beside home in ${locale} at ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 800 })
      const banner = page.getByRole('banner')
      const home = banner.getByRole('link', {
        name: german ? 'Solobill, Startseite' : 'Solobill, start page',
      })
      const label = german ? 'Dokumentation' : 'Documentation'
      const docs = banner.getByRole('link', { name: label, exact: true })
      const language = banner.getByRole('button', { name: german ? 'Sprache: Deutsch' : 'Language: English' })
      const theme = banner.getByRole('button', { name: german ? 'Farbschema' : 'Color mode' })
      const repository = banner.getByRole('link', {
        name: german ? 'Quellcode auf GitHub' : 'Source code on GitHub',
      })

      for (const path of ['', 'imprint/', 'privacy/']) {
        await page.goto(`/${locale}/${path}`)
        await expect(home).toHaveAttribute('href', `/${locale}/`)
        await expect(docs).toHaveAttribute(
          'href',
          german ? 'https://docs.example.com/de-DE/' : 'https://docs.example.com/',
        )
        await expect(repository).toHaveAttribute('href', 'https://git.example.com/solobill')
        await page.evaluate(() => document.fonts.ready)
        const [brand, link, lang, mode, repo] = await Promise.all([
          position(home),
          position(docs),
          position(language),
          position(theme),
          position(repository),
        ])
        expect(link.left).toBeGreaterThanOrEqual(brand.right)
        expect(link.left - brand.right).toBeLessThan(lang.left - link.right)
        expect(Math.abs(link.centerY - brand.centerY)).toBeLessThan(2)
        expect(lang.right).toBeLessThanOrEqual(mode.left)
        expect(mode.right).toBeLessThanOrEqual(repo.left)
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
        await expect(docs.getByText(label)).toBeVisible({ visible: width === 1440 })
        if (width === 360) {
          await expect(docs.locator('svg')).toBeVisible()
          await expect(docs).toHaveAttribute('title', label)
        }
        await home.focus()
        for (const item of [docs, language, theme, repository]) {
          await page.keyboard.press('Tab')
          await expect(item).toBeFocused()
        }
      }
    })
  }
}

test('keeps the controls working without documentation after hydration', async ({ page }) => {
  await page.goto(`http://127.0.0.1:${process.env.E2E_LANDING_NO_DOCS_PORT}/en-US/imprint/`)
  const banner = page.getByRole('banner')
  await banner.getByRole('button', { name: 'Color mode' }).click()
  await page.getByRole('menuitemradio', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveClass(/dark/)
  const docs = banner.getByRole('link', { name: /Documentation|Dokumentation/ })
  await expect(docs).toHaveCount(0)
  await banner.getByRole('link', { name: 'Solobill, start page' }).click()
  await expect(page).toHaveURL(/\/en-US\/$/)
  await banner.getByRole('button', { name: 'Language: English' }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(page).toHaveURL(/\/de-DE\/$/)
  await expect(docs).toHaveCount(0)
  await expect(banner.getByRole('link', { name: 'Quellcode auf GitHub' })).toHaveAttribute(
    'href',
    'https://git.example.com/solobill',
  )
})

for (const locale of ['en-US', 'de-DE']) {
  for (const legal of [true, false]) {
    test(`shows one build after the links in ${locale} with legal addresses ${legal}`, async ({ page }) => {
      const german = locale === 'de-DE'
      const origin = legal ? '' : `http://127.0.0.1:${process.env.E2E_LANDING_NO_LEGAL_PORT}`
      await page.goto(`${origin}/${locale}/`, { waitUntil: 'networkidle' })
      const footer = page.getByRole('contentinfo')
      const links = german ? ['Dokumentation', 'GitHub', 'Lizenz'] : ['Documentation', 'GitHub', 'License']
      if (legal)
        links.push(...(german ? ['Impressum', 'Datenschutzerklärung'] : ['Imprint', 'Privacy policy']))
      await expectVersion(footer, german, links)
    })
  }
}
