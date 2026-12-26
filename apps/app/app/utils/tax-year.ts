// SPDX-License-Identifier: Elastic-2.0

import {
  expenseCategories,
  incomeCategories,
  manualAmountKeys,
  type ManualAmount,
  type ManualAmountKey,
  type TaxYearRow,
} from '@solobill/api-client'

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
