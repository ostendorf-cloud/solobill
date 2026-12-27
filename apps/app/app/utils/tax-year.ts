// SPDX-License-Identifier: Elastic-2.0

import {
  expenseCategories,
  incomeCategories,
  manualAmountKeys,
  type ManualAmount,
  type ManualAmountKey,
  type AssetScheduleRow,
  type FiledComparisonRow,
  type TaxYearRow,
} from '@solobill/api-client'
import { parseDecimal } from './decimal'
import { messageKey } from './message-key'

/** The year of the address, or null when it is none that the API takes. */
export function parseTaxYear(value: unknown): number | null {
  const year = Number(value)
  return Number.isInteger(year) && year >= 2000 && year <= 2999 ? year : null
}

/**
 * The lines of Anlage EÜR that no amount of solobill goes into. `after` is the line with the sum of
 * expenses: solobill fills nothing below it. The form of 2026 has one line more than the one before.
 */
export function linesNotCovered(year: number): { lines: string; after: number } {
  return year >= 2026
    ? { lines: '13, 14, 22, 24–27, 32, 35, 36, 43, 60, 75', after: 76 }
    : { lines: '13, 14, 22, 24–26, 31, 34, 35, 42, 59, 74', after: 75 }
}

/**
 * The lines of Anlage AVEÜR that solobill does not fill in. The form of 2024 has no line 47, the
 * question about an electric vehicle, so its later lines are one lower.
 */
export function assetLinesNotFilled(year: number): { lines: string; vehicleQuestion: number | null } {
  return year === 2024
    ? { lines: '4–33, 43, 50, 57, 61, 82–95', vehicleQuestion: null }
    : { lines: '4–33, 43, 51, 58, 62, 83–96', vehicleQuestion: 47 }
}

export interface AssetSection {
  id: string
  section: AssetScheduleRow['section']
  /** The year of purchase of a pool, 0 for another section. */
  poolYear: number
  rows: AssetScheduleRow[]
}

/** The sections of the asset schedule that have an amount, each with all its lines. */
export function assetSections(rows: readonly AssetScheduleRow[]): AssetSection[] {
  const sections = new Map<string, AssetSection>()
  for (const row of rows) {
    const id = `${row.section}-${row.pool_year}`
    const section = sections.get(id) ?? { id, section: row.section, poolYear: row.pool_year, rows: [] }
    section.rows.push(row)
    sections.set(id, section)
  }
  return [...sections.values()].filter((section) => section.rows.some((row) => row.amount_cents !== 0))
}

/** The message key of the title of a section. */
export function assetSectionKey(section: AssetScheduleRow['section']): string {
  if (section === 'movable_total' || section === 'pool' || section === 'pool_total')
    return `assetSchedule.section.${section}`
  return `assetGroup.${section}`
}

/** The message key of the name of a line. A pool is released, not depreciated. */
export function assetItemKey(row: Pick<AssetScheduleRow, 'section' | 'item'>): string {
  const released = row.item === 'depreciation' && (row.section === 'pool' || row.section === 'pool_total')
  return `assetSchedule.item.${released ? 'release' : row.item}`
}

export function isManualKey(key: string): key is ManualAmountKey {
  return (manualAmountKeys as readonly string[]).includes(key)
}

/** The keys whose amount comes from bookings, which the API can list. */
export function hasEntries(key: string): boolean {
  return (
    key === 'vat_received' ||
    key === 'input_vat' ||
    (incomeCategories as readonly string[]).includes(key) ||
    ((expenseCategories as readonly string[]).includes(key) && key !== 'asset_purchase')
  )
}

/** The message key of the name of what a row holds. */
export function rowNameKey(key: string): string {
  if (isManualKey(key)) return `manualKey.${key}`
  if (key === 'vat_received' || key === 'input_vat') return `taxRow.${key}`
  if ((incomeCategories as readonly string[]).includes(key)) return `incomeCategory.${key}`
  if ((expenseCategories as readonly string[]).includes(key)) return `expenseCategory.${key}`
  return `depreciationCategory.${key}`
}

/** The rows of one side that have an amount. */
export function rowsOf(rows: readonly TaxYearRow[], side: TaxYearRow['side']): TaxYearRow[] {
  return rows.filter((row) => row.side === side && row.amount_cents !== 0)
}

/** The newest revision of each amount entered by hand. */
export function newestAmounts(
  items: readonly ManualAmount[],
): Partial<Record<ManualAmountKey, ManualAmount>> {
  const newest: Partial<Record<ManualAmountKey, ManualAmount>> = {}
  for (const item of items) if ((newest[item.key]?.revision ?? 0) < item.revision) newest[item.key] = item
  return newest
}

/** The rows of the comparison that hold an amount on one of the two sides, and the totals. */
export function comparedRows(rows: readonly FiledComparisonRow[]): FiledComparisonRow[] {
  return rows.filter((row) => row.total || row.amount_cents !== 0 || row.filed_cents !== undefined)
}

export interface FiledEntry {
  code: string
  amount: string
}

/**
 * Reads the inputs of the filed figures. An empty amount is not entered. Returns the amounts, or
 * the message keys of what is wrong by the index of the input.
 */
export function filedAmounts(
  entries: readonly FiledEntry[],
  locale: string,
): { amounts: { code: string; amount_cents: number }[]; errors: Record<number, string> } {
  const amounts: { code: string; amount_cents: number }[] = []
  const errors: Record<number, string> = {}
  const seen = new Set<string>()
  entries.forEach((entry, index) => {
    const code = entry.code.trim()
    if (!entry.amount.trim()) return
    const cents = parseDecimal(entry.amount, locale, 2)
    if (!/^[0-9]{3}$/.test(code)) errors[index] = messageKey('taxYear.filed.codeInvalid')
    else if (seen.has(code)) errors[index] = messageKey('taxYear.filed.codeTwice')
    else if (cents === null) errors[index] = messageKey('form.price')
    else amounts.push({ code, amount_cents: cents })
    seen.add(code)
  })
  return { amounts, errors }
}
