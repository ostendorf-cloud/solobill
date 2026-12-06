/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createClient } from '@ostendorf-cloud/govue'
import { describe, expect, it, vi } from 'vitest'

import { postToken, TOKEN_INVALID } from './waitlist'

function clientAnswering(response: Response | Error) {
  const fetch = vi.fn<typeof globalThis.fetch>(() =>
    response instanceof Error ? Promise.reject(response) : Promise.resolve(response),
  )
  return { fetch, client: createClient({ baseUrl: '/api/v1', credentials: 'omit', fetch }) }
}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('postToken', () => {
  it.each(['confirm', 'unsubscribe'] as const)(
    'posts the token of %s to its API route, without a cookie',
    async (action) => {
      const { fetch, client } = clientAnswering(json(200, { ok: true }))

      await expect(postToken(client, action, 'abc')).resolves.toBe('done')

      expect(fetch).toHaveBeenCalledTimes(1)
      const [url, init] = fetch.mock.calls[0] ?? []
      expect(url).toBe(`/api/v1/waitlist/${action}`)
      expect(init?.method).toBe('POST')
      expect(init?.credentials).toBe('omit')
      expect(JSON.parse(init?.body as string)).toEqual({ token: 'abc' })
    },
  )

  it.each([null, ''])('sends nothing for the token %j', async (token) => {
    const { fetch, client } = clientAnswering(json(200, { ok: true }))

    await expect(postToken(client, 'confirm', token)).resolves.toBe('invalid')
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reports a token the API refuses as invalid', async () => {
    const { client } = clientAnswering(
      json(400, { error: { code: TOKEN_INVALID, message: 'the link is not valid' } }),
    )

    await expect(postToken(client, 'confirm', 'used')).resolves.toBe('invalid')
  })

  it('reports another refusal as a failure', async () => {
    const { client } = clientAnswering(
      json(429, { error: { code: 'too_many_requests', message: 'slow down' } }),
    )

    await expect(postToken(client, 'confirm', 'abc')).resolves.toBe('failed')
  })

  it('reports an unreachable API as a failure', async () => {
    const { client } = clientAnswering(new TypeError('network'))

    await expect(postToken(client, 'unsubscribe', 'abc')).resolves.toBe('failed')
  })
})
