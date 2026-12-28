// SPDX-License-Identifier: Elastic-2.0

import { createHash } from 'node:crypto'
import { readFile, stat } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, join } from 'node:path'
import { substitute } from '../../landing/e2e/placeholders.ts'

const port = Number(process.env.E2E_DOCS_PORT)
const origin = `http://127.0.0.1:${port}`
const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.xml': 'application/xml',
  '.txt': 'text/plain',
}

// Mirrors build/docs/static-server.yaml: inline scripts and styles by hash, WebAssembly for
// client-side SQLite search, and style attributes written by the theme.
function policy(html: string): string {
  const hashes = (tag: string) =>
    [...html.matchAll(new RegExp(`<${tag}(?![^>]*\\ssrc=)([^>]*)>([\\s\\S]*?)</${tag}>`, 'g'))]
      .filter((match) => !match[1]!.includes('application/'))
      .map((match) => `'sha256-${createHash('sha256').update(match[2]!).digest('base64')}'`)
      .join(' ')
  return [
    "default-src 'self'",
    `script-src 'self' 'wasm-unsafe-eval' ${hashes('script')}`.trim(),
    `style-src 'self' ${hashes('style')}`.trim(),
    "style-src-attr 'unsafe-inline'",
    "img-src 'self' data:",
    "frame-ancestors 'none'",
  ].join('; ')
}

createServer(async (request, response) => {
  const { pathname, search } = new URL(request.url ?? '/', origin)
  const base = pathname.startsWith('/manual/') ? '/manual' : ''
  let file = join('.output/public', pathname.slice(base.length))
  try {
    if ((await stat(file)).isDirectory()) {
      if (!pathname.endsWith('/')) {
        response.writeHead(301, { Location: pathname + '/' + search }).end()
        return
      }
      file = join(file, 'index.html')
    }
    const suffix = extname(file)
    const data = await readFile(file)
    const type = types[suffix]
    if (!type) {
      response.end(data)
      return
    }
    // Fold doubled sitemap placeholders and handle escaped paths in Nuxt payloads.
    let text = data.toString()
    for (const slash of ['/', '\\u002F', '\\/']) {
      const token = slash + '__ss_base__'
      text = text.replaceAll(token + token, token).replaceAll(token, base.replace('/', slash))
    }
    const withBase = /\/(llms(-full)?\.txt|rss\.xml)$/.test(pathname)
    const body = substitute(text, suffix, withBase ? origin + base : origin, {
      imprint_url: 'https://example.com/imprint',
      privacy_url: 'https://example.com/privacy',
    })
    response.writeHead(200, {
      'Content-Type': type,
      ...(suffix === '.html' ? { 'Content-Security-Policy': policy(body) } : {}),
    })
    response.end(body)
  } catch {
    response.writeHead(404).end()
  }
}).listen(port, '127.0.0.1')
