// Renders the interface previews of the start page (issue #157), run by
// `task landing:previews`.
//
// The app is the real build in web/dist, served from a local static server.
// Headless Chromium opens each view, and the script answers every /api/v1
// request itself from fixtures.ts, so no backend and no database run and no
// real data exists anywhere. A request without a fixture fails the run.
// The page clock is fixed, the screenshot is a PNG, sharp turns it into WebP
// with fixed settings. The same build and the same browser give the same bytes.
import { createReadStream, existsSync, statSync } from 'node:fs'
import { mkdir, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { extname, join, normalize, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { chromium } from 'playwright-core'
import sharp from 'sharp'

import {
  PREVIEW_DIR,
  PREVIEW_HEIGHT,
  PREVIEW_LOCALES,
  PREVIEW_MAX_BYTES,
  PREVIEW_MODES,
  PREVIEW_VIEWS,
  PREVIEW_WIDTH,
  previewFileName,
} from '../src/previews.ts'
import * as fx from './previews/fixtures.ts'

const landing = fileURLToPath(new URL('..', import.meta.url))
const webDist = resolve(landing, '../web/dist')
const outDir = resolve(landing, PREVIEW_DIR)

const TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.woff2': 'font/woff2',
  '.json': 'application/json',
}

/** Serves web/dist, with index.html for every path that is no file. */
function serve(): Promise<{ origin: string; close: () => void }> {
  const server = createServer((req, res) => {
    const path = normalize(decodeURIComponent(new URL(req.url ?? '/', 'http://x').pathname))
    let file = join(webDist, path)
    if (!file.startsWith(webDist) || !existsSync(file) || !statSync(file).isFile()) {
      file = join(webDist, 'index.html')
    }
    res.setHeader('Content-Type', TYPES[extname(file)] ?? 'application/octet-stream')
    createReadStream(file).pipe(res)
  })
  return new Promise((done) => {
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as AddressInfo
      done({ origin: `http://127.0.0.1:${port}`, close: () => server.close() })
    })
  })
}

/** The fixture for one API path, or undefined. */
function answer(path: string): unknown {
  const id = (prefix: string) => decodeURIComponent(path.slice(prefix.length))
  if (path === '/api/v1/me') return fx.me
  if (path === '/api/v1/status') return fx.status
  if (path === '/api/v1/customers') return { customers: fx.customers }
  if (path.startsWith('/api/v1/customers/')) return fx.customerById(id('/api/v1/customers/'))
  if (path === '/api/v1/documents') return fx.listAnswer()
  if (path.startsWith('/api/v1/documents/') && path.endsWith('/payments')) {
    return fx.paymentsOf(id('/api/v1/documents/').replace(/\/payments$/, ''))
  }
  if (path.startsWith('/api/v1/documents/')) return fx.documentById(id('/api/v1/documents/'))
  if (path === '/api/v1/reports/euer/2026') return fx.euerReport
  if (path === '/api/v1/euer-assignments') return fx.euerAssignments
  return undefined
}

/** A text per view that appears only after its data loaded, the same in both languages. */
const READY: Record<(typeof PREVIEW_VIEWS)[number]['id'], string> = {
  documents: 'RE-2026-0007',
  'document-detail': 'Konzeptpapier',
  customers: 'Nordlicht Medien GmbH',
  euer: '112',
  home: 'erika.beispiel@example.test',
}

const missing = new Set<string>()
const browser = await chromium.launch()
const app = await serve()
let failed = false

try {
  await mkdir(outDir, { recursive: true })
  for (const locale of PREVIEW_LOCALES) {
    for (const mode of PREVIEW_MODES) {
      const context = await browser.newContext({
        viewport: { width: PREVIEW_WIDTH, height: PREVIEW_HEIGHT },
        deviceScaleFactor: 1,
        locale,
        timezoneId: 'Europe/Berlin',
        colorScheme: mode,
        reducedMotion: 'reduce',
      })
      await context.clock.setFixedTime(new Date('2026-11-20T10:00:00+01:00'))
      await context.route('**/api/v1/**', async (route) => {
        const path = new URL(route.request().url()).pathname
        const body = answer(path)
        if (body === undefined) {
          missing.add(path)
          await route.fulfill({ status: 404, json: { code: 'not_found' } })
          return
        }
        await route.fulfill({ json: body })
      })

      for (const view of PREVIEW_VIEWS) {
        const page = await context.newPage()
        await page.goto(`${app.origin}/${locale}${view.path}`)
        await page.waitForLoadState('networkidle')
        // The first row, line or card that only the loaded data can produce.
        await page.getByText(READY[view.id]).first().waitFor()
        await page.evaluate(() => document.fonts.ready)
        const png = await page.screenshot({ animations: 'disabled', caret: 'hide' })
        const webp = await sharp(png)
          .webp({ quality: 78, effort: 6, smartSubsample: true })
          .toBuffer()

        const name = previewFileName(view.id, locale, mode)
        if (webp.length > PREVIEW_MAX_BYTES) {
          console.error(`${name}: ${webp.length} bytes, budget is ${PREVIEW_MAX_BYTES}`)
          failed = true
        }
        await writeFile(join(outDir, name), webp)
        console.log(`${name}: ${webp.length} bytes`)
        await page.close()
      }
      await context.close()
    }
  }
} finally {
  await browser.close()
  app.close()
}

if (missing.size > 0) {
  console.error(`API paths without a fixture: ${[...missing].join(', ')}`)
  failed = true
}
if (failed) process.exit(1)
