// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import * as legal from '../app/legal/text'

// The German text is the binding one, so the English one has to say the same: the same sections and
// paragraphs with the same names of cookies and of what the browser stores.
const names = (paragraphs: readonly string[]) =>
  paragraphs.map((text) =>
    [
      ...text.matchAll(
        /[„"]((?:__Host-|solobill-|solobill_|sidebar_|duxt|nuxt|content_|ui-|accounts:)[A-Za-z0-9_:/-]*)[“"]/g,
      ),
    ]
      .map((match) => match[1])
      .sort(),
  )
const privacySections = legal.privacySections('Solobill')
const browserStorage = legal.browserStorage('Solobill')
const copiesText = legal.copiesText('Solobill')
const german = privacySections['de-DE']
const english = privacySections['en-US']

describe('the own text of the privacy page', () => {
  it('names the product in both languages', () => {
    for (const sections of [english, german]) expect(sections[0]?.paragraphs[0]).toContain('Solobill')
  })
  it('has the same sections in both languages', () => {
    expect(english.map((section) => section.id)).toEqual(german.map((section) => section.id))
  })

  it('has the same paragraphs and names in each section', () => {
    for (const [index, section] of german.entries()) {
      expect(english[index]!.paragraphs, section.id).toHaveLength(section.paragraphs.length)
      expect(names(english[index]!.paragraphs), section.id).toEqual(names(section.paragraphs))
    }
  })

  it('has the same paragraphs and names on the browser storage', () => {
    expect(browserStorage['en-US']).toHaveLength(browserStorage['de-DE'].length)
    expect(names(browserStorage['en-US'])).toEqual(names(browserStorage['de-DE']))
  })

  it('names every cookie and key of the web app and the documentation', () => {
    const all = [...german.flatMap((section) => section.paragraphs), ...browserStorage['de-DE']]
    expect(new Set(names(all).flat())).toEqual(
      new Set([
        '__Host-solobill_session',
        '__Host-solobill_csrf',
        '__Host-solobill_oidc',
        '__Host-solobill_passkey',
        'accounts:provider:/v1',
        'solobill_locale',
        'sidebar_state',
        'duxt_locale',
        'duxt-request-sample',
        'duxt-request-body-view',
        'ui-locale',
        'solobill-push-subscription',
        'nuxt-color-mode',
        'duxt:recent-pages',
        'duxt:announcements',
        'content_',
      ]),
    )
  })

  it('explains the profile, the download, the deletion and what stays', () => {
    for (const [sections, words] of [
      [
        german,
        [
          'Anzeigenamen',
          'Bild',
          'ZIP-Datei',
          'Konto löschen',
          'Kennung',
          'Mailserver des Betreibers',
          'Sicherungen',
          '7 Tagen',
        ],
      ],
      [
        english,
        [
          'display name',
          'picture',
          'ZIP file',
          'delete your account',
          'account ID',
          'mail server',
          'Backups',
          '7 days',
        ],
      ],
    ] as const) {
      const text = sections.find((section) => section.id === 'account')!.paragraphs.join(' ')
      for (const word of words) expect(text).toContain(word)
    }
  })

  it('names the section on the first lock in the own text on the copies', () => {
    for (const language of ['de-DE', 'en-US'] as const) {
      const text = copiesText[language]
      const business = privacySections[language].find((section) => section.id === 'business')!
      expect(text.files).toContain(business.title)
    }
  })
})

it('explains who archives outgoing correspondence and when live history expires', () => {
  for (const sections of [german, english]) {
    const text = sections.find((section) => section.id === 'mail')?.paragraphs.join(' ')
    expect(text).toContain('90')
    expect(text).toMatch(/Archiv|archive/)
    expect(text).toMatch(/Blindkopie|blind copy/)
  }
})
