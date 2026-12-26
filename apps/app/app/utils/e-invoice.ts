// SPDX-License-Identifier: Elastic-2.0

import { describeField, type FieldPlace } from './errors'

export interface MissingEntry {
  path: string
  /** The code of a rule of the format, empty for a field. */
  rule: string
  place: FieldPlace
  nameKey: string
}

/** What the API names as missing for a format: a field by its path, or the code of a rule. */
export function missingEntry(path: string): MissingEntry {
  if (/^([A-Z]{2,}-|xml$)/.test(path)) return { path, rule: path, place: 'invoice', nameKey: '' }
  const { place, nameKey } = describeField({ field: path, code: 'required' })
  return { path, rule: '', place, nameKey }
}
