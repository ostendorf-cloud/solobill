// SPDX-License-Identifier: Elastic-2.0

import { execFileSync } from 'node:child_process'
import { createHash, X509Certificate } from 'node:crypto'
import { request } from 'node:http'
import { createServer } from 'node:https'
import type { Page } from '@playwright/test'

export function certificate() {
  const pem = execFileSync(
    'openssl',
    [
      ...'req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes'.split(' '),
      ...'-subj /CN=localhost -addext subjectAltName=IP:127.0.0.1,DNS:local-proxy -days 1 -keyout - -out -'.split(
        ' ',
      ),
    ],
    { stdio: ['ignore', 'pipe', 'ignore'] },
  )
  const key = new X509Certificate(pem).publicKey.export({ type: 'spki', format: 'der' })
  const pin = createHash('sha256').update(key).digest('base64')
  return { pem, pin }
}

/**
 * Runs a test over HTTPS, the way an installation serves the app: the cookies have the prefix
 * __Host-, and a sign-in leaves the page. The certificate is made for this run, and only this
 * browser trusts it.
 */
export async function secureApp(app: string, run: (page: Page) => Promise<void>) {
  const { pem, pin } = certificate()
  const server = createServer({ key: pem, cert: pem }, (incoming, outgoing) => {
    const upstream = request(
      app + (incoming.url ?? '/'),
      {
        method: incoming.method,
        headers: {
          ...incoming.headers,
          'x-app-host': incoming.headers.host,
          cookie: (incoming.headers.cookie ?? '')
            .replaceAll('__Host-solobill_session', 'mock_session')
            .replaceAll('__Host-solobill_csrf', 'solobill_local_csrf'),
        },
      },
      (reply) => {
        const cookies = reply.headers['set-cookie']?.map((value) =>
          value
            .replace('mock_session', '__Host-solobill_session')
            .replace('solobill_local_csrf', '__Host-solobill_csrf')
            .concat('; Secure'),
        )
        outgoing.writeHead(reply.statusCode ?? 502, {
          ...reply.headers,
          ...(cookies ? { 'set-cookie': cookies } : {}),
        })
        reply.pipe(outgoing)
      },
    )
    upstream.on('error', () => outgoing.writeHead(502).end())
    incoming.pipe(upstream)
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const address = server.address()
  if (!address || typeof address === 'string') throw new Error('The test server has no port')
  const { chromium } = await import('@playwright/test')
  const browser = await chromium.launch({ args: [`--ignore-certificate-errors-spki-list=${pin}`] })
  try {
    const context = await browser.newContext({
      baseURL: `https://127.0.0.1:${address.port}`,
      locale: 'en-US',
    })
    await run(await context.newPage())
  } finally {
    await browser.close()
    server.closeAllConnections()
    server.close()
  }
}
