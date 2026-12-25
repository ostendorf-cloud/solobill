// SPDX-License-Identifier: Elastic-2.0

import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

// The license is ELv2: the source is available, and the product is never called open source.
const forbidden = /open[\s\p{Pd}_]*source|quell[\s\p{Pd}_]*offen/iu

describe('the texts of the landing page', () => {
  it.each(['en-US', 'de-DE'])('never call the product open source (%s)', (locale) => {
    const text = readFileSync(new URL(`../i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    expect(text).not.toMatch(forbidden)
  })

  it('finds every spelling', () => {
    for (const phrase of ['Open Source', 'open-source', 'OpenSource', 'quelloffene', 'Quell-offen']) {
      expect(phrase).toMatch(forbidden)
    }
  })
})
