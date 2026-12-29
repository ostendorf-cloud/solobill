// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { loadSettings, parseSettings } from '../app/utils/runtime-settings'

describe('parseSettings', () => {
  it('reads the legal addresses and leaves an empty one out', () => {
    const settings = parseSettings({
      imprint_url: 'https://example.com/imprint',
      privacy_url: '',
    })
    expect(settings.imprint_url).toBe('https://example.com/imprint')
    expect(settings.privacy_url).toBeNull()
  })

  it.each([
    null,
    'text',
    { imprint_url: 'not a url' },
    { privacy_url: 'ftp://x.test' },
    { imprint_url: 'javascript:alert(1)' },
  ])('refuses %j', (value) => {
    expect(() => parseSettings(value)).toThrow()
  })
})

describe('loadSettings', () => {
  it('reads config.json below the base path without a cache', async () => {
    const calls: [string, RequestInit | undefined][] = []
    const fetchMock = (async (url: string, init?: RequestInit) => {
      calls.push([url, init])
      return Response.json({ imprint_url: 'https://example.com/imprint' })
    }) as unknown as typeof fetch
    expect(await loadSettings(fetchMock, '/app/')).toMatchObject({
      imprint_url: 'https://example.com/imprint',
    })
    expect(calls).toEqual([['/app/config.json', { cache: 'no-store' }]])
  })

  it('fails when the file is not there', async () => {
    const fetchMock = (async () => new Response('', { status: 404 })) as unknown as typeof fetch
    await expect(loadSettings(fetchMock)).rejects.toThrow('status 404')
  })
})
