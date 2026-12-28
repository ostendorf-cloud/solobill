// SPDX-License-Identifier: Elastic-2.0

import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { describe, expect, it } from 'vitest'
import texts from '../public/push-texts.json'
import {
  keyToBytes,
  madeWithKey,
  pushState,
  readStored,
  storageKey,
  subscriptionBody,
  writeStored,
  type PushEnvironment,
} from '../app/utils/push'

const source = readFileSync(new URL('../public/sw.js', import.meta.url), 'utf8')

// The package is a module, so the worker is loaded as the plain script that it is.
const worker = { exports: {} } as {
  exports: {
    buildNotification: (
      payload: unknown,
      texts: unknown,
      base?: string,
    ) => { title: string; options: { body?: string; tag: string; data: { url: string } } }
    findWindow: (windows: { url: string }[], address: string) => { url: string } | null
  }
}
new Function('module', 'require', source)(worker, createRequire(import.meta.url))
const { buildNotification, findWindow } = worker.exports

const able: PushEnvironment = {
  hasServiceWorker: true,
  hasPushManager: true,
  hasNotification: true,
  permission: 'default',
}

describe('the switch', () => {
  it('says why it cannot be used', () => {
    expect(pushState({ ...able, hasPushManager: false }, 'key', false)).toBe('unsupported')
    expect(pushState({ ...able, hasPushManager: false, standalone: false }, 'key', false)).toBe('install')
    expect(pushState(able, null, false)).toBe('unconfigured')
    expect(pushState({ ...able, permission: 'denied' }, 'key', true)).toBe('denied')
  })

  it('is on only with a subscription', () => {
    expect(pushState(able, 'key', false)).toBe('off')
    expect(pushState(able, 'key', true)).toBe('on')
  })

  it('counts a subscription made with another key as off', () => {
    const made = keyToBytes('AQIDBA').buffer
    expect(madeWithKey(made, 'AQIDBA')).toBe(true)
    expect(madeWithKey(made, 'AQIDBQ')).toBe(false)
    expect(madeWithKey(null, 'AQIDBA')).toBe(false)
  })

  it('sends only a complete subscription', () => {
    expect(subscriptionBody({ endpoint: 'https://push.example.com/a' }, 'en-US')).toBeNull()
    expect(
      subscriptionBody({ endpoint: 'https://push.example.com/a', keys: { p256dh: 'p', auth: 'a' } }, 'de-DE'),
    ).toEqual({ endpoint: 'https://push.example.com/a', keys: { p256dh: 'p', auth: 'a' }, locale: 'de-DE' })
  })

  it('works without storage', () => {
    const blocked = {
      getItem: () => {
        throw new Error('blocked')
      },
    }
    expect(readStored(blocked)).toBeNull()
    const values = new Map<string, string>()
    const storage = {
      getItem: (name: string) => values.get(name) ?? null,
      setItem: (name: string, value: string) => void values.set(name, value),
      removeItem: (name: string) => void values.delete(name),
    }
    writeStored(storage, { id: '1', user: '2', locale: 'de-DE' })
    expect(readStored(storage)).toEqual({ id: '1', user: '2', locale: 'de-DE' })
    writeStored(storage, null)
    expect(values.has(storageKey)).toBe(false)
  })
})

describe('the service worker', () => {
  const business = '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e'

  it.each([
    ['consent_ending', 'en-US', 'A bank consent ends soon. Renew it in Solobill.'],
    ['consent_ending', 'de-DE', 'Eine Bank-Zustimmung endet bald. Erneuere sie in Solobill.'],
    ['consent_ended', 'en-US', 'Solobill can no longer read a bank. Renew the consent.'],
    ['consent_ended', 'de-DE', 'Solobill kann eine Bank nicht mehr lesen. Erneuere die Zustimmung.'],
    ['sync_failing', 'en-US', 'A bank sync keeps failing. See what is wrong in Solobill.'],
    ['sync_failing', 'de-DE', 'Ein Bankabruf schlägt wiederholt fehl. Sieh in Solobill nach.'],
  ])('shows %s in %s and opens the bank connection', (kind, locale, body) => {
    for (const base of ['/', '/books/']) {
      const note = buildNotification({ kind, locale, business_id: business }, texts, base)
      expect(note.title).toBe('Solobill')
      expect(note.options).toMatchObject({
        body,
        tag: `${kind}:${business}`,
        data: { url: `${base}${locale}/businesses/${business}/bank/connection` },
      })
    }
  })

  it.each(['budget_reached', 'constructor', ''])('opens the start page for the kind "%s"', (kind) => {
    const note = buildNotification({ kind, locale: 'de-DE', business_id: business }, texts, '/books/')
    expect(note.options.data.url).toBe('/books/de-DE')
  })

  it.each(['', '../../x', `${business}/x`, 7, undefined])(
    'opens the start page for the business ID %s',
    (id) => {
      const note = buildNotification({ kind: 'sync_failing', locale: 'en-US', business_id: id }, texts)
      expect(note.options.data.url).toBe('/en-US')
      expect(note.options.tag).toBe('sync_failing')
    },
  )

  it('says only the name of the app without the texts', () => {
    const note = buildNotification({ kind: 'sync_failing', locale: 'de-DE' }, null)
    expect(note.title).toBe('Solobill')
    expect(note.options.body).toBeUndefined()
    expect(buildNotification({}, null).options.tag).toBe('solobill')
  })

  it('takes over no window that shows something else', () => {
    const target = `https://app.example.com/en-US/businesses/${business}/bank/connection`
    const other = { url: 'https://app.example.com/en-US' }
    const open = { url: `${target}?result=connected` }
    expect(findWindow([other], target)).toBeNull()
    expect(findWindow([other, open], target)).toBe(open)
  })

  it('answers no request and keeps no copy', () => {
    expect(source).not.toMatch(/addEventListener\(\s*['"]fetch['"]/)
    expect(source).not.toMatch(/\bcaches\b/)
  })
})
