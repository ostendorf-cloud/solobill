/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { LocaleCode } from '@ostendorf-cloud/govue'

import de from './de.json'
import en from './en.json'

// The marketing copy of the start page, one JSON file per language. `de` is
// the shape: a key missing from `en`, or one that differs in kind, fails the
// typecheck, and locales.test.ts also compares the key paths and the wording.

export type Messages = typeof de

export const messages: Record<LocaleCode, Messages> = { de, en }

export function messagesFor(locale: LocaleCode): Messages {
  return messages[locale]
}
