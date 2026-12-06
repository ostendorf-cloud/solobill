/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { LocaleCode } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'

import { messages } from './index'
import { plannedProblems, sentences } from './wording'

const codes = Object.keys(messages) as LocaleCode[]

/** Every string of a message tree with its key path, such as `capabilities.items.0.text`. */
function flatten(node: unknown, path = ''): Map<string, string> {
  const out = new Map<string, string>()
  if (typeof node === 'string') {
    out.set(path, node)
  } else if (Array.isArray(node)) {
    node.forEach((item, i) => {
      for (const [k, v] of flatten(item, path === '' ? String(i) : `${path}.${i}`)) out.set(k, v)
    })
  } else if (typeof node === 'object' && node !== null) {
    for (const [key, value] of Object.entries(node)) {
      for (const [k, v] of flatten(value, path === '' ? key : `${path}.${key}`)) out.set(k, v)
    }
  } else {
    throw new Error(`locale value at "${path}" is neither a string, a list nor an object`)
  }
  return out
}

describe('the locale files', () => {
  it('hold the same keys in German and English', () => {
    const de = [...flatten(messages.de).keys()].sort()
    const en = [...flatten(messages.en).keys()].sort()
    expect(
      en.filter((k) => !de.includes(k)),
      'only in en',
    ).toEqual([])
    expect(
      de.filter((k) => !en.includes(k)),
      'only in de',
    ).toEqual([])
  })

  it.each(codes)('hold no empty string in %s', (code) => {
    const empty = [...flatten(messages[code])].filter(([, v]) => v.trim() === '').map(([k]) => k)
    expect(empty).toEqual([])
  })

  it('differ between the languages, so no text is left untranslated', () => {
    const de = flatten(messages.de)
    const en = flatten(messages.en)
    const same = [...de].filter(([k, v]) => en.get(k) === v).map(([k]) => k)
    expect(same).toEqual([])
  })

  it('lists as many problems and capabilities in both languages', () => {
    expect(messages.en.problem.items).toHaveLength(messages.de.problem.items.length)
    expect(messages.en.capabilities.items).toHaveLength(messages.de.capabilities.items.length)
  })
})

describe('the wording of a capability', () => {
  it.each(codes)('is phrased as planned, never as present in %s', (code) => {
    const m = messages[code]
    const found: string[] = []
    for (const item of m.capabilities.items) {
      for (const s of sentences(item.text)) {
        for (const problem of plannedProblems(s, code)) found.push(`${s} ${problem}`)
      }
    }
    expect(found).toEqual([])
  })

  it.each(codes)('is planned in the lead and the meta description in %s', (code) => {
    const m = messages[code]
    for (const text of [m.hero.lead, m.meta.description]) {
      expect(plannedProblems(text, code), text).toEqual([])
    }
  })

  it('flags a sentence that claims a capability in the present tense', () => {
    expect(plannedProblems('Solobill erstellt Rechnungen.', 'de')).toEqual([
      'has no word that marks it as planned',
      'claims "erstellt" in the present tense',
    ])
    expect(plannedProblems('solobill creates invoices.', 'en')).toContain(
      'claims "creates" in the present tense',
    )
  })
})

describe('the page states', () => {
  it.each(codes)('that the product is in development, in %s', (code) => {
    const m = messages[code]
    const pattern = code === 'de' ? /Entwicklung/ : /development/
    expect(m.hero.status).toMatch(pattern)
    expect(m.hero.lead).toMatch(pattern)
    expect(m.status.heading).toMatch(pattern)
    expect(m.status.text).toMatch(pattern)
  })

  it.each(codes)('no price and no promise of free use in %s', (code) => {
    const text = [...flatten(messages[code]).values()].join('\n')
    expect(text).not.toMatch(/[€$£]|\bEUR\b|\d\s?(Euro|€)/)
    expect(text).not.toMatch(code === 'de' ? /kostenlos|gratis|umsonst/i : /\bfree\b|no cost/i)
  })

  it.each(codes)('that prices follow before the start in %s', (code) => {
    const pattern = code === 'de' ? /vor dem Start/ : /before launch/
    expect(messages[code].pricing.text).toMatch(pattern)
  })
})

describe('the German copy', () => {
  it('uses the formal form and never the informal one', () => {
    const informal = /\b(du|dich|dir|dein|deine|deinen|deinem|deiner|euch|euer|eure)\b/i
    const text = [...flatten(messages.de).values()].join('\n')
    expect(informal.exec(text)).toBeNull()
  })

  it('addresses the reader with Sie where it addresses the reader', () => {
    expect(messages.de.status.caution).toMatch(/\bSie\b.*\bIhre\b/)
    expect(messages.de.waitlist.text).toMatch(/\bSie\b/)
  })
})

describe('the waitlist copy', () => {
  it.each(codes)('names the launch notice and product news in the consent in %s', (code) => {
    const pattern = code === 'de' ? /Start.*Produktneuigkeiten/ : /launches.*product news/
    expect(messages[code].waitlist.consent.label).toMatch(pattern)
  })

  it.each(codes)(
    'says what is stored, for how long, on what basis and how to unsubscribe in %s',
    (code) => {
      const text = messages[code].waitlist.privacy.items.map((i) => i.text).join('\n')
      expect(text).toMatch(code === 'de' ? /E-Mail-Adresse/ : /email address/)
      expect(text).toMatch(/48/)
      expect(text).toMatch(/12/)
      expect(text).toMatch(/Art\. 6/)
      expect(text).toMatch(code === 'de' ? /Link zum Abmelden/ : /unsubscribe link/)
    },
  )
})
