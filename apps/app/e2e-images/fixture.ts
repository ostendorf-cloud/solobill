// SPDX-License-Identifier: Elastic-2.0

import { execFileSync } from 'node:child_process'
import { X509Certificate, createPrivateKey, randomUUID } from 'node:crypto'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { test as base, type BrowserContext } from '@playwright/test'
import { certificate } from '../e2e/https.ts'

async function freePort() {
  const server = createServer()
  await new Promise<void>((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  const address = server.address()
  server.close()
  if (!address || typeof address === 'string') throw new Error('Missing loopback port')
  return address.port
}

export const test = base.extend<{ fresh: () => Promise<BrowserContext> }>({
  fresh: [
    async ({ playwright }, use) => {
      const project = 'signin-' + randomUUID()
      const port = await freePort()
      const origin = 'https://127.0.0.1:' + port
      const issuer = 'https://local-proxy:8080/local-provider'
      const { pem, pin } = certificate()
      const dir = mkdtempSync(join(tmpdir(), 'solobill-'))
      // Plain HTTP discovery is only allowed with an HTTP app. Use the same TLS proxy for discovery and the browser.
      const override = `services:
  postgres:
    ports: !reset []
  bank-stub:
    ports: !reset []
    image: ${project}-bank
  migrate:
    image: ${project}-api
  oidc-stub:
    ports: !reset []
    image: ${project}-oidc
    environment:
      STUB_ISSUER: ${issuer}
      STUB_BROWSER_URL: ${origin}/local-provider
      STUB_REDIRECT_URLS: ${origin}/v1/oidc/oidc/callback
  api:
    image: ${project}-api
    ports: !reset []
    depends_on:
      local-proxy:
        condition: service_healthy
    volumes:
      - "${dir}/proxy.crt:/proxy.crt:ro"
    environment:
      SOLOBILL_APP_URL: ${origin}
      SOLOBILL_ALLOWED_HOSTS: 127.0.0.1:${port}
      SOLOBILL_OIDC_ISSUER: ${issuer}
      SOLOBILL_OIDC_PLAIN_HTTP: "false"
      SOLOBILL_ENABLEBANKING_URL: https://bank-stub:8091
      SSL_CERT_FILE: /proxy.crt
  web:
    image: ${project}-web
  local-proxy:
    user: "${process.getuid!()}:${process.getgid!()}"
    depends_on: !override
      oidc-stub:
        condition: service_healthy
    environment:
      PROXY_TLS: "true"
    volumes:
      - "${dir}/proxy.crt:/proxy.crt:ro"
      - "${dir}/proxy.key:/proxy.key:ro"
`
      function compose(args: string[], timeout: number) {
        execFileSync(
          'docker',
          ['compose', '-p', project, '-f', 'compose.yaml', '-f', '-', '--profile', 'app', ...args],
          {
            cwd: fileURLToPath(new URL('../../../', import.meta.url)),
            input: override,
            env: { ...process.env, WEB_PORT: String(port) },
            stdio: ['pipe', 'inherit', 'inherit'],
            timeout,
          },
        )
      }
      try {
        writeFileSync(join(dir, 'proxy.crt'), new X509Certificate(pem).toString(), { mode: 0o644 })
        writeFileSync(
          join(dir, 'proxy.key'),
          createPrivateKey(pem).export({ format: 'pem', type: 'pkcs8' }),
          { mode: 0o600 },
        )
        compose(['up', '--build', '--wait', '--wait-timeout', '150', 'web'], 900000)
        const browser = await playwright.chromium.launch({
          args: ['--ignore-certificate-errors-spki-list=' + pin],
        })
        try {
          await use(() => browser.newContext({ baseURL: origin, locale: 'en-US' }))
        } finally {
          await browser.close()
        }
      } finally {
        try {
          compose(['down', '--volumes', '--remove-orphans'], 60000)
        } finally {
          rmSync(dir, { recursive: true, force: true })
        }
      }
    },
    { timeout: 1000000 },
  ],
})
