// SPDX-License-Identifier: Elastic-2.0

// `task preview:web`: serves the built web app with the mock API and invented data, and prints an
// address for every page. `--save <folder>` writes the pages as HTML files instead. README.md beside
// this file says how to use it.
import { access, mkdir, readFile, writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { chromium, type Page } from '@playwright/test'
import { savedPage } from './saved-page.ts'
import { startServers } from './servers.ts'

const { values } = parseArgs({
  options: {
    save: { type: 'string' },
    today: { type: 'string', default: '2026-12-31' },
    port: { type: 'string', default: '3300' },
  },
})
if (!/^\d{4}-\d{2}-\d{2}$/.test(values.today)) throw new Error('--today needs a day such as 2026-12-31')
const build = fileURLToPath(new URL('../.output/public', import.meta.url))
await access(join(build, '200.html')).catch(() => {
  throw new Error('The build is missing. Run `task preview:web`, which builds first.')
})

const { api, app, stop } = await startServers(
  { app: values.port, api: String(Number(values.port) + 1) },
  { E2E_TODAY: values.today, E2E_SIGNED_IN: '1' },
)
process.on('SIGINT', () => (stop(), process.exit(0)))
process.on('SIGTERM', () => (stop(), process.exit(0)))

const ids = (await (await fetch(`${api}/__mock/demo`, { method: 'POST' })).json()) as Record<string, string>
const business = `businesses/${ids.business}`
const year = Number(values.today.slice(0, 4))
const pages: [string, string][] = [
  ['overview', business],
  ['invoices', `${business}/invoices`],
  ['invoices-drafts', `${business}/invoices?state=draft`],
  ['invoice-open', `${business}/invoices?invoice=${ids.invoice}`],
  ['draft-open', `${business}/invoices?invoice=${ids.draft}`],
  ['invoice-page', `${business}/invoices/${ids.invoice}`],
  ['draft-page', `${business}/invoices/${ids.saved}`],
  ['draft-preview', `${business}/invoices/${ids.saved}?view=preview`],
  ['correction', `${business}/invoices/${ids.correction}`],
  ['cancellation', `${business}/invoices/${ids.cancellation}`],
  ['invoice-new', `${business}/invoices/new`],
  ['import-pdfs', `${business}/import-pdfs?from=invoices`],
  ['quotes', `${business}/quotes`],
  ['quote-new', `${business}/quotes/new`],
  ['quote-draft', `${business}/quotes/${ids.proposal}`],
  ['customers', `${business}/customers`],
  ['bank', `${business}/bank`],
  ['bank-match', `${business}/bank/${ids.transaction}`],
  ['expense-new', `${business}/expenses/new?transaction=${ids.expense}`],
  ['expense-plain', `${business}/expenses/new?receipt=${ids.plain}`],
  ['expense-xml', `${business}/expenses/new?receipt=${ids.readable}`],
  ['expense-match', `${business}/expenses/new?receipt=${ids.electronic}`],
  ['expenses', `${business}/expenses`],
  ['other-income', `${business}/other-income`],
  ['assets', `${business}/assets`],
  ['tax-year', `${business}/tax-years/${year - 1}`],
  ['settings', `${business}/settings`],
  ['businesses', ''],
  ['account', 'account'],
]
const locales = ['de-DE', 'en-US']
const address = (locale: string, path: string) => `${app}/${locale}${path && `/${path}`}`

/** The styles with their fonts inside, and without motion, which a page would repeat when it opens. */
async function styles(href: string): Promise<string> {
  // A style that the page loaded later has its whole address.
  let css = await readFile(join(build, new URL(href, app).pathname), 'utf8')
  for (const url of new Set(
    [...css.matchAll(/url\(["']?([^"')]+\.woff2)["']?\)/g)].map((match) => match[1]!),
  )) {
    const { pathname } = new URL(url, `${app}${href}`)
    const font = await readFile(join(build, pathname), 'base64')
    css = css.replaceAll(url, `data:font/woff2;base64,${font}`)
  }
  return `${css}*{animation:none!important;transition:none!important}`
}

/** The page as the browser shows it, without its scripts and with its styles inside. */
async function rendered(page: Page, url: string, name: string): Promise<string> {
  await page.goto(url, { waitUntil: 'networkidle' })
  // PDF.js draws after the response arrives. A saved draft needs the finished page.
  if (
    [
      'draft-page',
      'draft-preview',
      'correction',
      'cancellation',
      'quote-draft',
      'expense-plain',
      'expense-match',
    ].includes(name)
  ) {
    await page.locator('canvas').waitFor()
  }
  if (name === 'expense-xml') {
    await page.getByRole('heading', { name: /^(From the e-invoice|Aus der E-Rechnung)$/ }).waitFor()
  }
  if (name === 'expense-match') {
    const paid = new Date(Date.parse(values.today) - 3 * 86400000).toISOString().slice(0, 10)
    await page.locator('input[type=date]').first().fill(paid)
    await page.locator('select').nth(1).selectOption('it_costs')
    await page.getByRole('button', { name: /^(Assign|Zuordnen)$/ }).waitFor()
  }
  await page.evaluate(() => {
    for (const field of document.querySelectorAll('input')) field.defaultValue = field.value
    for (const field of document.querySelectorAll('textarea')) field.defaultValue = field.value
    for (const option of document.querySelectorAll('option')) option.defaultSelected = option.selected
    // HTML has no place for what a canvas shows, so a picture stands there.
    for (const canvas of document.querySelectorAll('canvas')) {
      const image = new Image()
      image.src = canvas.toDataURL()
      image.className = canvas.className
      image.style.cssText = canvas.style.cssText
      canvas.replaceWith(image)
    }
  })
  return savedPage(page, await page.content(), styles)
}

if (values.save) {
  const folder = resolve(values.save)
  await mkdir(folder, { recursive: true })
  const browser = await chromium.launch()
  const jobs = locales.flatMap((locale) =>
    pages.map(([name, path]) => async (page: Page) => {
      const file = join(folder, `${name}-${locale}.html`)
      await writeFile(file, await rendered(page, address(locale, path), name))
      console.log(file)
    }),
  )
  const workers = Array.from({ length: 4 }, async () => {
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } })
    for (let job = jobs.shift(); job; job = jobs.shift()) await job(page)
  })
  await Promise.all(workers)
    .finally(() => browser.close())
    .finally(stop)
} else {
  for (const locale of locales) {
    console.log(`\n${locale}`)
    for (const [name, path] of pages) console.log(`  ${name.padEnd(16)} ${address(locale, path)}`)
  }
  console.log(`\nThe pages live on ${values.today}. \`curl -X POST ${api}/__mock/demo\` starts again.`)
  console.log('Ctrl+C ends the preview.')
}
