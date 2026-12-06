/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'

import { FORMALITY } from './site'

// A govue text that differs by register. The German visitor of the site is
// addressed as "Sie", as the German copy is.
const KEY = 'govue.passkey.error.unauthenticated'

describe('FORMALITY', () => {
  it('makes govue address a German visitor with Sie', () => {
    const { language } = createGovueI18n({ locale: 'de', formality: FORMALITY })

    expect(language.t(KEY)).toMatch(/^Sie sind nicht angemeldet/)
  })

  it('differs from govue default, which says du', () => {
    const { language } = createGovueI18n({ locale: 'de' })

    expect(language.t(KEY)).toMatch(/^Du bist nicht angemeldet/)
  })
})
