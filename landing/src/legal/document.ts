/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

// The shape of a legal text of the service: the privacy notice and the data
// processing agreement. The text itself is site content, written for this
// service in both languages (privacy.*.ts, avv.*.ts). govue ships the page
// shell only, see components/LegalDocument.vue.

/** A note for the owner or a lawyer inside the draft. Both kinds render
 *  visibly, with the labels "OWNER DECISION:" and "NOT VERIFIED:", until the
 *  owner resolves them and removes the note from the text. */
export interface LegalNote {
  /** decision: a choice or a fact only the owner can supply, or a lawyer
   *  question. unverified: a statement the code or the chart does not prove. */
  kind: 'decision' | 'unverified'
  text: string
}

export interface LegalItem {
  text: string
  /** A bulleted list under the item's text. */
  bullets?: string[]
  notes?: LegalNote[]
}

export type LegalBlock =
  | { type: 'p'; text: string; notes?: LegalNote[] }
  /** Short lines under each other, such as a postal address. */
  | { type: 'lines'; lines: string[] }
  | { type: 'ul'; items: LegalItem[] }
  | { type: 'ol'; items: LegalItem[] }
  /** A heading below the section's h2. */
  | { type: 'h3'; text: string }
  | { type: 'note'; note: LegalNote }
  | { type: 'table'; head: string[]; rows: string[][]; notes?: LegalNote[] }

export interface LegalSection {
  title: string
  blocks: LegalBlock[]
}

export interface LegalText {
  /** The h1 of the page. */
  title: string
  /** Blocks before the first section. */
  intro: LegalBlock[]
  sections: LegalSection[]
  /** The last line: the date and version of the text. */
  stand: { text: string; notes: LegalNote[] }
}

export const decision = (text: string): LegalNote => ({ kind: 'decision', text })
export const unverified = (text: string): LegalNote => ({ kind: 'unverified', text })

/** The notes of one block, in reading order. */
export function blockNotes(block: LegalBlock): LegalNote[] {
  switch (block.type) {
    case 'p':
    case 'table':
      return block.notes ?? []
    case 'note':
      return [block.note]
    case 'ul':
    case 'ol':
      return block.items.flatMap((item) => item.notes ?? [])
    default:
      return []
  }
}

/** The text of one block, one string per visible line. */
export function blockStrings(block: LegalBlock): string[] {
  switch (block.type) {
    case 'p':
      return [block.text, ...(block.notes ?? []).map((n) => n.text)]
    case 'lines':
      return block.lines
    case 'h3':
      return [block.text]
    case 'note':
      return [block.note.text]
    case 'ul':
    case 'ol':
      return block.items.flatMap((item) => [
        item.text,
        ...(item.bullets ?? []),
        ...(item.notes ?? []).map((n) => n.text),
      ])
    case 'table':
      return [...block.head, ...block.rows.flat(), ...(block.notes ?? []).map((n) => n.text)]
  }
}

/** Every visible string of a text, in reading order, notes included. */
export function textStrings(text: LegalText): string[] {
  return [
    text.title,
    ...text.intro.flatMap(blockStrings),
    ...text.sections.flatMap((s) => [s.title, ...s.blocks.flatMap(blockStrings)]),
    text.stand.text,
    ...text.stand.notes.map((n) => n.text),
  ]
}
