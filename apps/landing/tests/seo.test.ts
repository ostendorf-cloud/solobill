// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { buildHead, robotsTxt, sitemapXml, structuredData } from '../shared/seo'
import { readSettings } from '../shared/settings'
import { languageStartPage } from '../shared/start'

// The tests use their own addresses, so they do not depend on the name of the repository.
const settings = readSettings({ SITE_URL: 'https://example.com', DOCS_URL: 'https://docs.example.com' })
const input = {
  productName: 'Solobill',
  settings,
  locale: 'de-DE',
  title: 'Titel',
  description: 'Beschreibung',
}

describe('buildHead', () => {
  it('names the product in Open Graph', () => {
    expect(buildHead(input).meta).toContainEqual({ property: 'og:site_name', content: 'Solobill' })
  })
  it('names the canonical address of the locale', () => {
    const { link } = buildHead(input)
    expect(link).toContainEqual({ rel: 'canonical', href: 'https://example.com/de-DE/' })
  })

  it('lists every language and a default as alternates', () => {
    const { link } = buildHead(input)
    expect(link.filter((item) => item.rel === 'alternate')).toEqual([
      { rel: 'alternate', hreflang: 'en-US', href: 'https://example.com/en-US/' },
      { rel: 'alternate', hreflang: 'de-DE', href: 'https://example.com/de-DE/' },
      { rel: 'alternate', hreflang: 'x-default', href: 'https://example.com/en-US/' },
    ])
  })

  it('sets the language, the title and the Open Graph tags', () => {
    const head = buildHead(input)
    expect(head.htmlAttrs).toEqual({ lang: 'de-DE' })
    expect(head.title).toBe('Titel')
    expect(head.meta).toContainEqual({ name: 'description', content: 'Beschreibung' })
    expect(head.meta).toContainEqual({ property: 'og:locale', content: 'de_DE' })
    expect(head.meta).toContainEqual({ property: 'og:locale:alternate', content: 'en_US' })
    expect(head.meta).toContainEqual({ property: 'og:url', content: 'https://example.com/de-DE/' })
  })

  it('adds the picture of the preview only when there is one', () => {
    expect(buildHead(input).meta.some((item) => 'property' in item && item.property === 'og:image')).toBe(
      false,
    )
    const withImage = buildHead({
      ...input,
      image: { url: 'https://example.com/a.webp', width: 1280, height: 800, alt: 'Alt' },
    })
    expect(withImage.meta).toContainEqual({
      property: 'og:image',
      content: 'https://example.com/a.webp',
    })
    expect(withImage.meta).toContainEqual({ name: 'twitter:card', content: 'summary_large_image' })
  })
})

describe('structured data', () => {
  const image = { url: 'https://example.com/og/og-de-DE.png', width: 1200, height: 630, alt: 'Alt' }

  it('is one data block with the site and the software, with absolute addresses', () => {
    const { script } = buildHead({ ...input, image })
    expect(script).toHaveLength(1)
    expect(script[0]!.type).toBe('application/ld+json')
    const data = JSON.parse(script[0]!.innerHTML)
    expect(data['@context']).toBe('https://schema.org')
    const [site, software] = data['@graph']
    expect(site).toMatchObject({
      '@type': 'WebSite',
      url: 'https://example.com/de-DE/',
      inLanguage: 'de-DE',
    })
    expect(software).toMatchObject({
      '@type': 'SoftwareApplication',
      name: 'Solobill',
      description: 'Beschreibung',
      url: 'https://example.com/de-DE/',
      image: image.url,
    })
  })

  it('has one identifier for each language, so two languages are no one entity with two addresses', () => {
    const ids = (locale: string) =>
      (JSON.parse(structuredData({ ...input, locale }))['@graph'] as { '@id': string; url: string }[]).map(
        (item) => [item['@id'], item.url],
      )
    const [english, german] = [ids('en-US'), ids('de-DE')]
    for (const [index, [id, url]] of english.entries()) {
      expect(id).toContain(url)
      expect(german[index]![0]).not.toBe(id)
    }
  })

  it('names no organization and no rating', () => {
    expect(structuredData(input)).not.toMatch(/Organization|aggregateRating|review/)
  })

  it('follows the base path of the site', () => {
    const below = readSettings({ SITE_URL: 'https://example.com/site' })
    expect(structuredData({ ...input, settings: below })).toContain('"url":"https://example.com/site/de-DE/"')
  })

  it('cannot end the script element', () => {
    const text = structuredData({ ...input, description: 'a </script><b>' })
    expect(text).not.toContain('<')
    expect(JSON.parse(text)['@graph'][1].description).toBe('a </script><b>')
  })
})

describe('robotsTxt and sitemapXml', () => {
  it('points robots.txt to the sitemap of the site', () => {
    expect(robotsTxt(settings)).toContain('Sitemap: https://example.com/sitemap.xml')
  })

  it('disallows nothing and names no other site', () => {
    expect(robotsTxt(settings)).not.toContain('Disallow')
    expect(robotsTxt(settings)).not.toContain('docs')
  })

  it('lists the start page and the legal pages of both languages', () => {
    const xml = sitemapXml(settings)
    expect([...xml.matchAll(/<loc>(.*?)<\/loc>/g)].map((match) => match[1])).toEqual(
      ['', 'imprint/', 'privacy/'].flatMap((path) =>
        ['en-US', 'de-DE'].map((locale) => `https://example.com/${locale}/${path}`),
      ),
    )
    expect(xml).toContain('<loc>https://example.com/de-DE/</loc>')
    expect(xml).toContain('hreflang="x-default" href="https://example.com/en-US/"')
  })

  it('follows another address of the site', () => {
    const other = readSettings({ SITE_URL: 'https://example.com' })
    expect(sitemapXml(other)).toContain('<loc>https://example.com/en-US/</loc>')
  })
})

describe('the head of a legal page', () => {
  it('has addresses that end in a slash, one for each language and the default', () => {
    expect(buildHead({ ...input, path: '/imprint' }).link).toEqual([
      { rel: 'canonical', href: 'https://example.com/de-DE/imprint/' },
      { rel: 'alternate', hreflang: 'en-US', href: 'https://example.com/en-US/imprint/' },
      { rel: 'alternate', hreflang: 'de-DE', href: 'https://example.com/de-DE/imprint/' },
      { rel: 'alternate', hreflang: 'x-default', href: 'https://example.com/en-US/imprint/' },
    ])
  })

  it('has no structured data', () => {
    expect(buildHead({ ...input, path: '/privacy' }).script).toEqual([])
  })
})

describe('the start pages', () => {
  it.each(['/', '/imprint/', '/privacy/'])('link both languages of %s', (path) => {
    const page = languageStartPage(settings, 'Solobill', path)
    for (const locale of ['en-US', 'de-DE']) {
      expect(page).toContain(`href="/${locale}${path}"`)
      expect(page).toContain(`hreflang="${locale}" href="https://example.com/${locale}${path}"`)
    }
  })

  it('carry the base path', () => {
    const page = languageStartPage(readSettings({ BASE_PATH: '/site' }), 'Solobill', '/imprint/')
    expect(page).toContain('href="/site/de-DE/imprint/"')
    expect(page).toContain('href="/site/favicon.svg"')
  })
})
