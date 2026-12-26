// SPDX-License-Identifier: Elastic-2.0

import type { ExpenseCategory, VatRegime } from '@solobill/api-client'

/** How far the tax of a receipt may be from the computed one, in cents. The API checks the same. */
export const taxTolerance = 5

// Their input VAT cannot be deducted, so they have no tax of their own (section 15 (1a) UStG).
const noInputVat: ExpenseCategory[] = ['vat_payment', 'gifts_non_deductible', 'other_limited_non_deductible']

/** The VAT rates of a category under a regime, the usual one first. */
export function expenseRates(regime: VatRegime, category: ExpenseCategory): number[] {
  return regime === 'standard' && !noInputVat.includes(category) ? [1900, 700, 0] : [0]
}

/** The tax that a gross amount holds at a rate, rounded half up. Both are positive integers. */
export function taxInGross(grossCents: number, permyriad: number): number {
  return Math.round((grossCents * permyriad) / (10_000 + permyriad))
}

/** Whether the API takes an entered tax: close to the computed one and none at a rate of zero. */
export function taxFits(grossCents: number, permyriad: number, taxCents: number): boolean {
  const allowed = permyriad === 0 ? 0 : taxTolerance
  return taxCents <= grossCents && Math.abs(taxCents - taxInGross(grossCents, permyriad)) <= allowed
}
