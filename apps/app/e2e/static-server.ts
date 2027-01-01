// SPDX-License-Identifier: Elastic-2.0

// Serves the static build for the browser tests, like static-server: it writes the base path into
// the files in place of the placeholder of the image, falls back to the app shell, and sends
// /config.json and a Content-Security-Policy that allows inline scripts only by their hash and no
// inline style. So a test fails on what the policy of the image would block. Like the ingress, it
// sends /v1 to the API, here the mock.
// For preview.ts it can do two things more: with E2E_TODAY the pages live on that day, so that the demo
// data reads the same on every day, and with E2E_SIGNED_IN a page signs the browser in at the mock.
import { createHash } from 'node:crypto'
import { createServer, request as forward } from 'node:http'
import { readFile, stat } from 'node:fs/promises'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'

const port = Number(process.env.E2E_APP_PORT)
const apiPort = Number(process.env.E2E_API_PORT)
const root = fileURLToPath(new URL('../.output/public', import.meta.url))

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
  '.png': 'image/png',
  '.txt': 'text/plain; charset=utf-8',
}

async function find(pathname: string): Promise<string | null> {
  const clean = normalize(decodeURIComponent(pathname)).replace(/^(\.\.[/\\])+/, '')
  for (const candidate of [join(root, clean), join(root, clean, 'index.html')]) {
    if (!candidate.startsWith(root)) continue
    try {
      if ((await stat(candidate)).isFile()) return candidate
    } catch {
      // Try the next candidate.
    }
  }
  return null
}

/** Runs before the app and moves its clock to the day of E2E_TODAY. */
function clock(day: string): string {
  const offset = `Date.parse('${day}T12:00:00+01:00') - Date.now()`
  return `<script>{const offset=${offset};globalThis.Date=new Proxy(Date,{construct:(D,a,N)=>Reflect.construct(D,a.length?a:[D.now()+offset],N),apply:(D)=>new D(D.now()+offset).toString(),get:(D,k)=>k==='now'?()=>D.now()+offset:Reflect.get(D,k)})}</script>`
}

/**
 * Gives every canvas its picture as a background too. A saved page has no scripts and would show an
 * empty canvas otherwise.
 */
const canvasPictures = `<script>new MutationObserver((changes)=>{for(const change of changes)for(const node of change.addedNodes){if(node instanceof HTMLCanvasElement&&node.width)node.style.background='url('+node.toDataURL()+') 0 0 / 100% 100%'}}).observe(document,{childList:true,subtree:true})</script>`

/** The policy of a page: the hashes of its inline scripts and styles, and no other origin. */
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
    "img-src 'self' data:",
    "connect-src 'self'",
    "frame-ancestors 'none'",
  ].join('; ')
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  if (/^\/(v1|local-provider)(\/|$)/.test(url.pathname)) {
    const upstream = forward(
      {
        host: '127.0.0.1',
        port: apiPort,
        path: request.url,
        method: request.method,
        headers: request.headers,
      },
      (reply) => {
        response.writeHead(reply.statusCode ?? 502, reply.headers)
        reply.pipe(response)
      },
    )
    upstream.on('error', () => response.writeHead(502).end())
    request.pipe(upstream)
    return
  }
  if (url.pathname === '/config.json') {
    response.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' })
    response.end(
      JSON.stringify({
        imprint_url: 'https://legal.example.com/imprint',
        privacy_url: 'https://legal.example.com/privacy',
      }),
    )
    return
  }
  const file = (await find(url.pathname)) ?? (extname(url.pathname) === '' ? join(root, '200.html') : null)
  if (!file) {
    response.writeHead(404).end()
    return
  }
  let content: Buffer | string = await readFile(file)
  // `task check:web-e2e` tests the build of the image, which has a placeholder as its base path.
  if (['.html', '.js', '.css', '.json'].includes(extname(file))) {
    content = content.toString().replaceAll('/__ss_base__/', '/')
  }
  const html = extname(file) === '.html'
  if (html && process.env.E2E_TODAY)
    content = content.toString().replace('<head>', `<head>${clock(process.env.E2E_TODAY)}${canvasPictures}`)
  response.writeHead(200, {
    'Content-Type': types[extname(file)] ?? 'application/octet-stream',
    ...(html && process.env.E2E_SIGNED_IN
      ? { 'Set-Cookie': ['mock_session=1; Path=/', 'solobill_local_csrf=mock-csrf; Path=/'] }
      : {}),
    ...(html ? { 'Content-Security-Policy': policy(content.toString()) } : {}),
  })
  response.end(content)
}).listen(port, '127.0.0.1', () => {
  console.log(`Static app on http://127.0.0.1:${port}`)
})
