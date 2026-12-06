/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { LegalBlock, LegalItem, LegalNote, LegalText } from './document'

// The shape of the terms text (issue 164), moved here from the app with the
// terms page (issue 206). The text itself is site content, written for this
// service in both languages (terms.de.ts, terms.en.ts). It is a list of
// numbered paragraphs per section, so it has a shape of its own, and
// toLegalText turns it into the LegalText every page of the site renders.

/** One numbered paragraph of a section. */
export interface TermsItem {
  text: string
  bullets?: string[]
  notes?: LegalNote[]
}

export interface TermsSection {
  title: string
  /** Notes before the numbered paragraphs, for a section the owner has to
   *  decide as a whole. */
  notes?: LegalNote[]
  items: TermsItem[]
}

export interface TermsText {
  /** The h1 of the page. */
  title: string
  sections: TermsSection[]
  /** The last line: the date and version of the terms. */
  stand: { text: string; notes: LegalNote[] }
}

function toBlocks(section: TermsSection): LegalBlock[] {
  const blocks: LegalBlock[] = (section.notes ?? []).map((note) => ({ type: 'note', note }))
  if (section.items.length > 0) {
    const items: LegalItem[] = section.items.map((item) => ({
      text: item.text,
      ...(item.bullets === undefined ? {} : { bullets: item.bullets }),
      ...(item.notes === undefined ? {} : { notes: item.notes }),
    }))
    blocks.push({ type: 'ol', items })
  }
  return blocks
}

/** The terms as a LegalText, with the paragraphs of a section as one numbered list. */
export function toLegalText(text: TermsText): LegalText {
  return {
    title: text.title,
    intro: [],
    sections: text.sections.map((section) => ({ title: section.title, blocks: toBlocks(section) })),
    stand: text.stand,
  }
}
