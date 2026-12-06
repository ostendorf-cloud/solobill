/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { describe, expect, it } from 'vitest'

import { blockNotes, textStrings, type LegalBlock, type LegalText } from './document'
import { privacyDe } from './privacy.de'
import { privacyEn } from './privacy.en'
import { avvDe } from './avv.de'
import { avvEn } from './avv.en'
import { toLegalText } from './terms'
import { termsDe } from './terms.de'
import { termsEn } from './terms.en'

// One entry per legal text of the service, German and English side by side.
const documents: Array<{ name: string; de: LegalText; en: LegalText }> = [
  { name: 'privacy notice', de: privacyDe, en: privacyEn },
  { name: 'data processing agreement', de: avvDe, en: avvEn },
  { name: 'terms', de: toLegalText(termsDe), en: toLegalText(termsEn) },
]

/** The structure of one block without its words: type, size and note kinds. */
function blockShape(block: LegalBlock): string {
  const kinds = blockNotes(block)
    .map((n) => n.kind)
    .join(',')
  switch (block.type) {
    case 'ul':
    case 'ol':
      return `${block.type}:${block.items.length}:${block.items
        .map((i) => `${(i.bullets ?? []).length}b${(i.notes ?? []).map((n) => n.kind).join('+')}`)
        .join('|')}`
    case 'table':
      return `table:${block.head.length}x${block.rows.length}:${kinds}`
    case 'lines':
      return `lines:${block.lines.length}`
    default:
      return `${block.type}:${kinds}`
  }
}

function shape(text: LegalText): string[][] {
  return [
    text.intro.map(blockShape),
    ...text.sections.map((s) => s.blocks.map(blockShape)),
    [text.stand.notes.map((n) => n.kind).join(',')],
  ]
}

describe.each(documents)('$name', ({ de, en }) => {
  const texts: Array<[string, LegalText]> = [
    ['German', de],
    ['English', en],
  ]

  it('has the same sections, blocks and notes in both languages', () => {
    expect(shape(en)).toEqual(shape(de))
  })

  it('has the same table dimensions and no empty table cell in both languages', () => {
    for (const [, text] of texts) {
      for (const block of text.sections.flatMap((s) => s.blocks)) {
        if (block.type !== 'table') {
          continue
        }
        for (const row of block.rows) {
          expect(row).toHaveLength(block.head.length)
          expect(row.every((cell) => cell.trim() !== '')).toBe(true)
        }
      }
    }
  })

  it('marks the open decisions and the unverified statements', () => {
    for (const [, text] of texts) {
      const kinds = new Set(
        [...text.sections.flatMap((s) => s.blocks), ...text.intro]
          .flatMap(blockNotes)
          .map((n) => n.kind),
      )
      expect(kinds).toEqual(new Set(['decision', 'unverified']))
    }
  })

  it.each(texts)('has no empty section in the %s text', (_name, text) => {
    for (const section of text.sections) {
      expect(section.blocks.length, section.title).toBeGreaterThan(0)
    }
  })

  // The owner ruled out a dispute resolution clause.
  it.each(texts)('has no dispute resolution clause in the %s text', (_name, text) => {
    expect(textStrings(text).join('\n')).not.toMatch(
      /schlichtung|streitbeilegung|schiedsverfahren|schiedsgericht|verbraucherschlichtung|arbitration|dispute resolution|ec\.europa\.eu\/consumers\/odr|mediation/i,
    )
  })

  it.each(texts)(
    'uses no dash punctuation, typographic quotes or leftover marker in the %s text',
    (_name, text) => {
      const all = textStrings(text).join('\n')
      expect(all).not.toMatch(/[–—“”„‘’]/)
      expect(all).not.toMatch(/ - /)
      expect(all).not.toMatch(/\[(OFFEN|OPEN|NICHT GEPRÜFT|NOT VERIFIED)/)
    },
  )
})

describe('data processing agreement', () => {
  it('has the parties, the clauses 1 to 12 and the annexes 1 to 3 in both languages', () => {
    for (const [text, party, annex] of [
      [avvDe, 'Parteien', 'Anlage'],
      [avvEn, 'Parties', 'Annex'],
    ] as const) {
      const titles = text.sections.map((s) => s.title)
      expect(titles[0]).toBe(party)
      const clauses = titles.filter((t) => /^\d+\./.test(t)).map((t) => t.split('.')[0])
      expect(clauses).toEqual(Array.from({ length: 12 }, (_, i) => String(i + 1)))
      const annexes = titles.filter((t) => t.startsWith(annex)).map((t) => t.split(':')[0])
      expect(annexes).toEqual([1, 2, 3].map((n) => `${annex} ${n}`))
    }
  })

  it('names no sub-processor in annex 3 as a present fact', () => {
    // The owner has not confirmed any provider yet, so the annex must stay a decision.
    for (const text of [avvDe, avvEn]) {
      const annex = text.sections[text.sections.length - 1]
      const notes = annex.blocks.flatMap(blockNotes)
      expect(notes.some((n) => n.kind === 'decision')).toBe(true)
    }
  })
})

describe('terms', () => {
  const converted = [toLegalText(termsDe), toLegalText(termsEn)]

  it('numbers the sections 1 to 12 in order', () => {
    for (const text of converted) {
      expect(text.sections.map((s) => s.title.split('.')[0])).toEqual(
        Array.from({ length: 12 }, (_, i) => String(i + 1)),
      )
    }
  })

  it('keeps the pricing section as a note until the owner decides the pricing model', () => {
    for (const text of converted) {
      const blocks = text.sections[4]?.blocks ?? []
      expect(blocks.length).toBeGreaterThan(0)
      expect(blocks.every((b) => b.type === 'note')).toBe(true)
    }
  })

  it('keeps every paragraph, bullet and note of the source text', () => {
    for (const source of [termsDe, termsEn]) {
      const text = toLegalText(source)
      const expected = [
        source.title,
        ...source.sections.flatMap((s) => [
          s.title,
          ...(s.notes ?? []).map((n) => n.text),
          ...s.items.flatMap((i) => [
            i.text,
            ...(i.bullets ?? []),
            ...(i.notes ?? []).map((n) => n.text),
          ]),
        ]),
        source.stand.text,
        ...source.stand.notes.map((n) => n.text),
      ]
      expect(textStrings(text)).toEqual(expected)
    }
  })

  it('states the disclaimer that the service is no tax advice in both languages', () => {
    expect(textStrings(toLegalText(termsDe)).join('\n')).toMatch(/keine Steuerberatung/)
    expect(textStrings(toLegalText(termsEn)).join('\n')).toMatch(/not replace tax advice/)
  })
})

describe('privacy notice', () => {
  it('numbers the sections 1 to 10 in both languages', () => {
    for (const text of [privacyDe, privacyEn]) {
      expect(text.sections.map((s) => s.title.split('.')[0])).toEqual(
        Array.from({ length: 10 }, (_, i) => String(i + 1)),
      )
    }
  })

  it('names the five cookies the code sets, in both languages', () => {
    for (const text of [privacyDe, privacyEn]) {
      const cookies = text.sections
        .flatMap((s) => s.blocks)
        .flatMap((b) => (b.type === 'table' ? b.rows.map((r) => r[0]) : []))
      expect(cookies).toEqual([
        '__Host-session',
        '__Host-login',
        'solobill_invite_oidc',
        '__Host-govue-passkey',
        '__Host-solobill_invite',
      ])
    }
  })
})
