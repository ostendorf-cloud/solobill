import { describe, expect, it } from 'vitest'

import type { TermsItem, TermsNote, TermsSection, TermsText } from './terms'
import { termsDe } from './terms.de'
import { termsEn } from './terms.en'

const texts: Array<[string, TermsText]> = [
  ['German', termsDe],
  ['English', termsEn],
]

/** The strings of one text in reading order, notes included. */
function strings(text: TermsText): string[] {
  const noteTexts = (notes: TermsNote[] | undefined) => (notes ?? []).map((n) => n.text)
  const itemStrings = (item: TermsItem) => [
    item.text,
    ...(item.bullets ?? []),
    ...noteTexts(item.notes),
  ]
  const sectionStrings = (section: TermsSection) => [
    section.title,
    ...noteTexts(section.notes),
    ...section.items.flatMap(itemStrings),
  ]
  return [...text.sections.flatMap(sectionStrings), text.stand.text, ...noteTexts(text.stand.notes)]
}

/** The note kinds of one text in reading order, one entry per note. */
function noteKinds(text: TermsText): string[] {
  return text.sections.flatMap((section) => [
    ...(section.notes ?? []).map((n) => `${section.title.split('.')[0]}:section:${n.kind}`),
    ...section.items.flatMap((item, i) =>
      (item.notes ?? []).map((n) => `${section.title.split('.')[0]}:${i + 1}:${n.kind}`),
    ),
  ])
}

describe('terms text', () => {
  it('has the same sections, paragraphs, bullets and notes in both languages', () => {
    const shape = (text: TermsText) =>
      text.sections.map((s) => ({
        notes: (s.notes ?? []).map((n) => n.kind),
        items: s.items.map((i) => ({
          bullets: (i.bullets ?? []).length,
          notes: (i.notes ?? []).map((n) => n.kind),
        })),
      }))
    expect(shape(termsEn)).toEqual(shape(termsDe))
    expect(noteKinds(termsEn)).toEqual(noteKinds(termsDe))
    expect(termsEn.stand.notes.map((n) => n.kind)).toEqual(termsDe.stand.notes.map((n) => n.kind))
  })

  it('numbers the sections 1 to 12 in order', () => {
    for (const [, text] of texts) {
      expect(text.sections.map((s) => s.title.split('.')[0])).toEqual(
        Array.from({ length: 12 }, (_, i) => String(i + 1)),
      )
    }
  })

  it('marks the open decisions of the owner', () => {
    for (const [, text] of texts) {
      const kinds = new Set(noteKinds(text).map((k) => k.split(':')[2]))
      expect(kinds).toEqual(new Set(['decision', 'unverified']))
    }
    // The pricing section is empty until the owner decides the pricing model.
    expect(termsDe.sections[4]?.items).toEqual([])
    expect(termsDe.sections[4]?.notes?.[0]?.kind).toBe('decision')
  })

  // The owner ruled out a dispute resolution clause. A jurisdiction clause is
  // allowed (section 12), arbitration and a consumer dispute body are not.
  it.each(texts)('has no dispute resolution clause in the %s text', (_name, text) => {
    const all = strings(text).join('\n')
    expect(all).not.toMatch(
      /schlichtung|streitbeilegung|schiedsverfahren|schiedsgericht|verbraucherschlichtung|arbitration|dispute resolution|ec\.europa\.eu\/consumers\/odr|mediation/i,
    )
  })

  it.each(texts)(
    'uses no dash punctuation and no typographic quotes in the %s text',
    (_name, text) => {
      const all = strings(text).join('\n')
      expect(all).not.toMatch(/[–—“”„‘’]/)
      expect(all).not.toMatch(/ - /)
    },
  )

  it('states the duties that stay with the user and the disclaimer in both languages', () => {
    expect(strings(termsDe).join('\n')).toMatch(/keine Steuerberatung/)
    expect(strings(termsEn).join('\n')).toMatch(/not replace tax advice/)
  })
})
