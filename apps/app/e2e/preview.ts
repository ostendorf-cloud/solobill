// SPDX-License-Identifier: Elastic-2.0

// `task preview:web`: serves the built web app with the mock API and invented data, and prints an
// address for every page. `--save <folder>` writes the pages as HTML files instead. README.md beside
// this file says how to use it.
import { execFile } from 'node:child_process'
import { access, mkdir, readFile, writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs, promisify } from 'node:util'
import { chromium } from '@playwright/test'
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
  ['draft-page', `${business}/invoices/${ids.draft}`],
  ['invoice-new', `${business}/invoices/new`],
  ['import-pdfs', `${business}/import-pdfs?from=invoices`],
  ['quotes', `${business}/quotes`],
  ['customers', `${business}/customers`],
  ['bank', `${business}/bank`],
  ['bank-match', `${business}/bank/${ids.transaction}`],
  ['expense-new', `${business}/expenses/new?transaction=${ids.expense}`],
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
  let css = await readFile(join(build, href), 'utf8')
  for (const url of new Set(
    [...css.matchAll(/url\(["']?([^"')]+\.woff2)["']?\)/g)].map((match) => match[1]!),
  )) {
    const { pathname } = new URL(url, `${app}${href}`)
    const font = await readFile(join(build, pathname), 'base64')
    css = css.replaceAll(url, `data:font/woff2;base64,${font}`)
  }
  return `<style>${css}*{animation:none!important;transition:none!important}</style>`
}

/** The page as the browser shows it, without its scripts and with its styles inside. */
async function rendered(url: string): Promise<string> {
  const { stdout } = await promisify(execFile)(
    chromium.executablePath(),
    [
      '--headless',
      '--no-sandbox',
      '--window-size=1440,1000',
      '--virtual-time-budget=10000',
      '--dump-dom',
      url,
    ],
    { maxBuffer: 64 * 1024 * 1024 },
  )
  let html = stdout.replace(/<script\b[^>]*>[\s\S]*?<\/script>/g, '')
  for (const [tag, href] of html.matchAll(/<link\b[^>]*\bhref="([^"]+)"[^>]*>/g)) {
    const style = /\brel="stylesheet"/.test(tag) ? await styles(href!) : ''
    html = html.replace(tag, () => style)
  }
  return html
}

if (values.save) {
  const folder = resolve(values.save)
  await mkdir(folder, { recursive: true })
  const jobs = locales.flatMap((locale) =>
    pages.map(([name, path]) => async () => {
      const file = join(folder, `${name}-${locale}.html`)
      await writeFile(file, await rendered(address(locale, path)))
      console.log(file)
    }),
  )
  const workers = Array.from({ length: 4 }, async () => {
    for (let job = jobs.shift(); job; job = jobs.shift()) await job()
  })
  await Promise.all(workers).finally(stop)
} else {
  for (const locale of locales) {
    console.log(`\n${locale}`)
    for (const [name, path] of pages) console.log(`  ${name.padEnd(16)} ${address(locale, path)}`)
  }
  console.log(`\nThe pages live on ${values.today}. \`curl -X POST ${api}/__mock/demo\` starts again.`)
  console.log('Ctrl+C ends the preview.')
}
