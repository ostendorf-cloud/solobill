// SPDX-License-Identifier: Elastic-2.0

import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { afterAll, beforeAll, expect, it, vi } from 'vitest'
import { get } from 'node:https'
import { certificate } from '../e2e/https'
import { proxy, secureProxy } from '../../../build/app/local-proxy.mjs'

// The proxy of Compose has to split the addresses like the ingress of an installation.
const servers: Server[] = []
async function listen(server: Server): Promise<string> {
  servers.push(server)
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  return `http://127.0.0.1:${(server.address() as AddressInfo).port}`
}
const received = vi.fn()
let origin = ''

beforeAll(async () => {
  for (const name of ['API', 'APP', 'PROVIDER']) {
    process.env[`PROXY_${name}`] = await listen(
      createServer((request, response) => {
        received(name, request.url, request.headers.host)
        if (request.url === '/account/return?state=demo') {
          response.writeHead(301, {
            Location: '/account/return/?state=demo',
            'Set-Cookie': 'demo=one; Secure',
          })
          response.end()
          return
        }
        response.end('OK')
      }),
    )
  }
  origin = await listen(proxy)
})
afterAll(() => {
  for (const server of servers) server.close()
})

it.each([
  ['/v1/me', 'API', '/v1/me'],
  ['/v1x', 'APP', '/v1x'],
  ['/local-provider/authorize?state=a', 'PROVIDER', '/authorize?state=a'],
  ['/account/return', 'APP', '/account/return'],
])('sends %s on', async (path, upstream, forwardedPath) => {
  received.mockClear()
  const answer = await fetch(origin + path)
  expect(await answer.text()).toBe('OK')
  expect(received).toHaveBeenCalledExactlyOnceWith(upstream, forwardedPath, new URL(origin).host)
})

it('preserves directory redirects, headers and cookies over TLS', async () => {
  const { pem } = certificate()
  const url = (await listen(secureProxy(pem, pem))).replace('http:', 'https:')
  received.mockClear()
  const answer = await new Promise<import('node:http').IncomingMessage>((resolve, reject) => {
    get(url + '/account/return?state=demo', { ca: pem }, resolve).on('error', reject)
  })
  answer.resume()
  expect(answer.statusCode).toBe(301)
  expect(answer.headers.location).toBe('/account/return/?state=demo')
  expect(answer.headers['set-cookie']).toEqual(['demo=one; Secure'])
  expect(received).toHaveBeenCalledExactlyOnceWith('APP', '/account/return?state=demo', new URL(url).host)
})
