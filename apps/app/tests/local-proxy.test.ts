// SPDX-License-Identifier: Elastic-2.0

import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { afterAll, beforeAll, expect, it, vi } from 'vitest'
import { proxy } from '../../../build/app/local-proxy.mjs'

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
