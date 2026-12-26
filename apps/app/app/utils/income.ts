// SPDX-License-Identifier: Elastic-2.0

import type { IncomeCategory, VatRegime, VatRegimePeriod } from '@solobill/api-client'

/**
 * The regime that applies on a day: the newest period that has begun and that no other one replaces.
 * Of two with the same day, the later entry wins. Undefined when no period covers the day.
 */
export function regimeOn(periods: VatRegimePeriod[], day: string): VatRegime | undefined {
  return periods
    .filter((period) => !period.superseded && period.valid_from <= day)
    .sort((a, b) => b.valid_from.localeCompare(a.valid_from) || b.id.localeCompare(a.id))[0]?.regime
}

// The categories of income each regime takes, with their VAT rates. The API checks the same table.
const rates: Record<VatRegime, Partial<Record<IncomeCategory, number[]>>> = {
  kleinunternehmer: { small_business_income: [0], vat_refund: [0], asset_sale: [0] },
  standard: {
    taxable_income: [1900, 700],
    tax_free_income: [0],
    vat_refund: [0],
    asset_sale: [1900, 700, 0],
  },
}

export function incomeCategoriesOf(regime: VatRegime): IncomeCategory[] {
  return Object.keys(rates[regime]) as IncomeCategory[]
}

export function incomeRates(regime: VatRegime, category: IncomeCategory): number[] {
  return rates[regime][category] ?? []
}
