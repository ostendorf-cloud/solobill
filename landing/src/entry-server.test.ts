/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

// @vitest-environment node
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import { beforeAll, describe, expect, it } from 'vitest'

import { files } from './entry-server'
import { messages } from './locales'

// The prerender entry is what govue-prerender --out-dir calls. These tests run
// it against the real index.html template, so the pages, the sitemap and the
// 404 page of each language are the ones the Go server then has to find.

const template = readFileSync(fileURLToPath(new URL('../index.html', import.meta.url)), 'utf-8')

let output: Map<string, string>

beforeAll(async () => {
  const list = await files(template)
  output = new Map(list.map((f) => [f.path, f.content]))
})

describe('files', () => {
  it('writes every route in every language, the sitemap and a 404 page per language', () => {
    expect([...output.keys()].sort()).toEqual([
      'de/404.html',
      'de/agreement/index.html',
      'de/imprint/index.html',
      'de/index.html',
      'de/privacy/index.html',
      'de/terms/index.html',
      'de/waitlist/check-inbox/index.html',
      'de/waitlist/confirm/index.html',
      'de/waitlist/expired/index.html',
      'de/waitlist/unsubscribe/index.html',
      'en/404.html',
      'en/agreement/index.html',
      'en/imprint/index.html',
      'en/index.html',
      'en/privacy/index.html',
      'en/terms/index.html',
      'en/waitlist/check-inbox/index.html',
      'en/waitlist/confirm/index.html',
      'en/waitlist/expired/index.html',
      'en/waitlist/unsubscribe/index.html',
      'sitemap.xml',
    ])
  })

  // govue's frontend server mounts /terms and /agb when the build has the terms
  // in every language, and the app host redirects its own /terms there.
  it('writes the terms page in both languages', () => {
    expect([...output.keys()].filter((p) => p.includes('terms')).sort()).toEqual([
      'de/terms/index.html',
      'en/terms/index.html',
    ])
  })

  it('lists each page of the sitemap without a trailing slash except the language root', () => {
    const locs = [...(output.get('sitemap.xml') ?? '').matchAll(/<loc>([^<]+)<\/loc>/g)].map(
      (m) => m[1],
    )
    expect(locs).toEqual([
      'https://solobill.de/de/',
      'https://solobill.de/en/',
      'https://solobill.de/de/waitlist/check-inbox',
      'https://solobill.de/en/waitlist/check-inbox',
      'https://solobill.de/de/waitlist/confirm',
      'https://solobill.de/en/waitlist/confirm',
      'https://solobill.de/de/waitlist/unsubscribe',
      'https://solobill.de/en/waitlist/unsubscribe',
      'https://solobill.de/de/waitlist/expired',
      'https://solobill.de/en/waitlist/expired',
      'https://solobill.de/de/imprint',
      'https://solobill.de/en/imprint',
      'https://solobill.de/de/privacy',
      'https://solobill.de/en/privacy',
      'https://solobill.de/de/terms',
      'https://solobill.de/en/terms',
      'https://solobill.de/de/agreement',
      'https://solobill.de/en/agreement',
    ])
  })

  it.each([
    ['de/index.html', 'de'],
    ['en/index.html', 'en'],
    ['de/imprint/index.html', 'de'],
    ['en/privacy/index.html', 'en'],
    ['de/404.html', 'de'],
    ['en/404.html', 'en'],
  ])('sets the language of %s', (path, lang) => {
    expect(output.get(path)).toContain(`<html lang="${lang}"`)
  })

  it.each([
    ['de/index.html', 'de'],
    ['en/index.html', 'en'],
    ['de/imprint/index.html', 'de'],
    ['de/privacy/index.html', 'de'],
    ['en/terms/index.html', 'en'],
    ['en/agreement/index.html', 'en'],
    ['de/404.html', 'de'],
    ['en/404.html', 'en'],
  ])('links the legal pages in the footer of %s', (path, code) => {
    const html = output.get(path) ?? ''
    for (const page of ['imprint', 'privacy', 'terms', 'agreement']) {
      expect(html, `${path} links ${page}`).toContain(`href="/${code}/${page}"`)
    }
  })

  it.each([
    ['de/privacy/index.html', 'Datenschutzerklärung'],
    ['en/privacy/index.html', 'Privacy notice'],
    ['de/terms/index.html', 'Allgemeine Geschäftsbedingungen'],
    ['en/terms/index.html', 'Terms and conditions'],
    ['de/agreement/index.html', 'Vereinbarung zur Auftragsverarbeitung (AVV)'],
    ['en/agreement/index.html', 'Data processing agreement'],
  ])('writes the text of the document into %s', (path, title) => {
    const html = output.get(path) ?? ''
    expect(html).toContain(`>${title}`)
    expect(html).not.toContain('data-placeholder="legal"')
  })

  it('keeps the 404 page out of an index and gives it no canonical', () => {
    for (const path of ['de/404.html', 'en/404.html']) {
      const html = output.get(path) ?? ''
      expect(html).toContain('<meta name="robots" content="noindex">')
      expect(html).not.toContain('rel="canonical"')
      expect(html).not.toContain('rel="alternate"')
    }
  })

  it.each([
    ['de/index.html', 'Anmelden', 'Registrieren'],
    ['en/index.html', 'Log in', 'Sign up'],
  ])('writes the default login link and no register link in %s', (path, login, register) => {
    const html = output.get(path) ?? ''
    expect(html).toContain(`href="https://app.solobill.de/login"`)
    expect(html).toContain(login)
    // Registration is off by default, so the prerendered page carries no
    // reachable register link and no reserved button. The runtime
    // configuration adds the button when registration is open.
    expect(html).not.toContain('app.solobill.de/register')
    expect(html).not.toContain(`>${register}</a>`)
  })

  it.each([
    ['de/index.html', 'de'],
    ['en/index.html', 'en'],
  ] as const)('gives %s the title and description of its language', (path, code) => {
    const html = output.get(path) ?? ''
    expect(html).toContain(`<title>${messages[code].meta.title}</title>`)
    expect(html).toContain(
      `<meta name="description" content="${messages[code].meta.description}" />`,
    )
    expect(html.match(/<title>/g)).toHaveLength(1)
  })

  it('keeps the brand title on the legal pages and the 404 pages', () => {
    for (const path of ['de/imprint/index.html', 'en/privacy/index.html', 'de/404.html']) {
      const html = output.get(path) ?? ''
      expect(html, path).toContain('<title>solobill</title>')
      expect(html, path).not.toContain('name="description"')
    }
  })

  it.each([
    ['de/index.html', 'In Entwicklung', 'Preise', 'Warteliste'],
    ['en/index.html', 'In development', 'Prices', 'Waitlist'],
  ])('writes the sections of the start page in %s', (path, status, pricing, waitlist) => {
    const html = output.get(path) ?? ''
    expect(html).toContain(status)
    expect(html).toContain(pricing)
    expect(html).toContain(waitlist)
    expect(html).toContain('id="waitlist"')
    expect(html).toContain('name="email"')
  })

  it('writes the result pages of the waitlist in both languages, out of search results', () => {
    const waitlistPages = [...output.keys()].filter((p) => p.includes('/waitlist/'))
    expect(waitlistPages).toHaveLength(8)
    for (const path of waitlistPages) {
      expect(output.get(path), path).toContain('<meta name="robots" content="noindex">')
    }
    expect(output.get('de/index.html')).not.toContain('name="robots"')
  })

  it.each([
    ['de/waitlist/check-inbox/index.html', messages.de.waitlist.pages.checkInbox.title],
    ['en/waitlist/expired/index.html', messages.en.waitlist.pages.expired.title],
    ['de/waitlist/confirm/index.html', messages.de.waitlist.pages.working.title],
    ['en/waitlist/unsubscribe/index.html', messages.en.waitlist.pages.working.title],
  ])('prerenders %s with its first state', (path, title) => {
    expect(output.get(path)).toContain(title)
  })

  it('addresses a German visitor with Sie in the prerendered footer and page', () => {
    const text = (output.get('de/index.html') ?? '').replace(/<[^>]*>/g, ' ')
    expect(text).not.toMatch(/\b(du|dich|dein|deine)\b/i)
  })

  it('leaves no placeholder behind', () => {
    for (const [path, html] of output) {
      if (path === 'sitemap.xml') continue
      expect(html, path).not.toContain('<!--app-html-->')
      expect(html, path).not.toContain('<!--app-head-->')
    }
  })

  it('writes the favicon links and the theme boot script nowhere, the server injects them', () => {
    for (const [path, html] of output) {
      if (path === 'sitemap.xml') continue
      expect(html, path).not.toContain('rel="icon"')
      expect(html, path).not.toContain('name="theme-color"')
    }
  })
})
