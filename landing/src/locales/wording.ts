/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { LocaleCode } from '@ostendorf-cloud/govue'

// The wording check behind the UWG paragraph 5 rule of issue #156: the page
// describes a product in development, so a sentence about a capability must say
// it is planned and must not claim it exists. The word lists are the check, so a
// reviewer can read and extend them. A sentence that passes is not a legal
// clearance, the owner still reads the copy.

/** A sentence about a capability needs one of these words. */
const PLANNED: Record<LocaleCode, RegExp> = {
  de: /\b(geplant|geplante|soll|sollen|später|künftig)\b/i,
  en: /\b(planned|should|will|later)\b/i,
}

/**
 * A sentence about a capability must not use these present tense claims. The
 * match is case sensitive on purpose: "Offers" at the start of a sentence is
 * the noun, "offers" is the verb.
 */
const PRESENT_CLAIMS: Record<LocaleCode, RegExp> = {
  de: /\b(bietet|ermöglicht|erstellt|berechnet|erzeugt|ist verfügbar|sind verfügbar|können Sie|kannst)\b/,
  en: /\b(offers|enables|allows|creates|calculates|generates|is available|are available|you can)\b/,
}

/** The sentences of a text, split after a full stop, question or exclamation mark. */
export function sentences(text: string): string[] {
  return text
    .split(/(?<=[.!?])\s+/)
    .map((s) => s.trim())
    .filter((s) => s !== '')
}

/** What is wrong with one sentence that describes a capability, empty when nothing. */
export function plannedProblems(sentence: string, locale: LocaleCode): string[] {
  const problems: string[] = []
  if (!PLANNED[locale].test(sentence)) {
    problems.push('has no word that marks it as planned')
  }
  const claim = PRESENT_CLAIMS[locale].exec(sentence)
  if (claim !== null) {
    problems.push(`claims "${claim[0]}" in the present tense`)
  }
  return problems
}
