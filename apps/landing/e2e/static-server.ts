// SPDX-License-Identifier: Elastic-2.0

// Serves the build of the image for the browser tests, like static-server: it writes values into the
// files in place of the placeholders of build/landing/build.env and of the UI library, removes the
// elements of an empty value, redirects a folder without its slash and sends a
// Content-Security-Policy that allows inline scripts and styles only by their hash.
import { createHash } from 'node:crypto'
import { createServer } from 'node:http'
import { readFile, stat } from 'node:fs/promises'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'
import { substitute } from './placeholders.ts'

const port = Number(process.env.E2E_LANDING_PORT)
const root = fileURLToPath(new URL('../.output/public', import.meta.url))

// A second server of the suite runs without legal addresses and without an operator, as a container
// without them does.
const noLegal = process.env.E2E_LANDING_NO_LEGAL === '1'

// Two more servers run with an operator and without the copies at Hetzner, or with the backups only.
const copies = process.env.E2E_LANDING_COPIES ?? 'both'

const values: Record<string, string> = {
  docs_url: process.env.E2E_LANDING_NO_DOCS === '1' ? '' : 'https://docs.example.com',
  repository_url: 'https://git.example.com/solobill',
  ...(noLegal
    ? {}
    : {
        imprint_url: 'https://example.com/imprint',
        privacy_url: 'https://example.com/privacy',
        privacy_self_hosting: 'on',
        ...(copies === 'none' ? {} : { privacy_hetzner_database_backup_days: '30' }),
        ...(copies === 'both' ? { privacy_hetzner_file_lock_days: '4000' } : {}),
        operator_name: 'Erika Beispiel',
        operator_street: 'Beispielweg 1',
        operator_postal_code: '12345',
        operator_city: 'Beispielstadt',
        operator_email: 'mail@example.com',
      }),
}

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.txt': 'text/plain; charset=utf-8',
  '.xml': 'application/xml',
}

async function kind(path: string): Promise<'file' | 'folder' | null> {
  try {
    const found = await stat(path)
    return found.isFile() ? 'file' : found.isDirectory() ? 'folder' : null
  } catch {
    return null
  }
}

function policy(html: string): string {
  const hashes = (tag: string) =>
    [...html.matchAll(new RegExp(`<${tag}(?![^>]*\\ssrc=)([^>]*)>([\\s\\S]*?)</${tag}>`, 'g'))]
      .filter((match) => !match[1]!.includes('application/'))
      .map((match) => `'sha256-${createHash('sha256').update(match[2]!).digest('base64')}'`)
      .join(' ')
  return [
    "default-src 'self'",
    `script-src 'self' ${hashes('script')}`,
    `style-src 'self' ${hashes('style')}`,
    "style-src-attr 'unsafe-inline'",
    "img-src 'self' data:",
    "frame-ancestors 'none'",
  ].join('; ')
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  const clean = normalize(decodeURIComponent(url.pathname)).replace(/^(\.\.[/\\])+/, '')
  let path = join(root, clean)
  let status = 200
  const found = path.startsWith(root) ? await kind(path) : null
  if (found === 'folder' && (await kind(join(path, 'index.html'))) === 'file') {
    if (!url.pathname.endsWith('/')) {
      response.writeHead(301, { Location: `${url.pathname}/${url.search}` }).end()
      return
    }
    path = join(path, 'index.html')
  } else if (found !== 'file') {
    path = join(root, '404.html')
    status = 404
  }
  const suffix = extname(path)
  let content: Buffer | string = await readFile(path)
  if (['.html', '.js', '.css', '.json', '.txt', '.xml'].includes(suffix)) {
    content = substitute(content.toString(), suffix, 'https://solobill.de', values)
  }
  response.writeHead(status, {
    'Content-Type': types[suffix] ?? 'application/octet-stream',
    ...(suffix === '.html' ? { 'Content-Security-Policy': policy(content.toString()) } : {}),
  })
  response.end(content)
}).listen(port, '127.0.0.1', () => {
  console.log(`Landing page on http://127.0.0.1:${port}`)
})
