// SPDX-License-Identifier: Elastic-2.0

import { expenseCategories, manualAmountKeys, toApiError, type ManualAmount } from '@solobill/api-client'
import { describe, expect, it } from 'vitest'
import { errorMessageKey, errorMessageParams } from '../app/utils/errors'
import {
  hasEntries,
  linesNotCovered,
  newestAmounts,
  parseTaxYear,
  rowNameKey,
  rowsOf,
} from '../app/utils/tax-year'
import en from '../i18n/locales/en-US.json'

const row = (key: string, side: 'income' | 'expense', amount: number) => ({
  key,
  side,
  amount_cents: amount,
  line: 1,
  code: '',
  label: '',
  sign: 1,
})

const amount = (key: ManualAmount['key'], revision: number, cents: number): ManualAmount => ({
  id: String(revision),
  key,
  revision,
  amount_cents: cents,
  note: 'n',
  created_at: '2026-01-05T09:00:00Z',
  created_by: 'Erika',
})

describe('parseTaxYear', () => {
  it('takes the years of the API', () => {
    expect(parseTaxYear('2025')).toBe(2025)
    for (const value of ['1999', '3000', 'last', '2025.5', undefined]) expect(parseTaxYear(value)).toBeNull()
  })
})

describe('linesNotCovered', () => {
  it('follows the form of the year', () => {
    expect(linesNotCovered(2025).after).toBe(75)
    expect(linesNotCovered(2026)).toEqual({ lines: '13, 14, 22, 24–27, 32, 35, 36, 43, 60, 75', after: 76 })
  })
})

describe('rows', () => {
  it('shows the rows of a side with an amount', () => {
    const rows = [row('goods', 'expense', 1), row('travel', 'expense', 0), row('asset_sale', 'income', 2)]
    expect(rowsOf(rows, 'expense').map((item) => item.key)).toEqual(['goods'])
  })

  it('names every key a row may hold', () => {
    const keys = [
      ...manualAmountKeys,
      ...expenseCategories.filter((key) => key !== 'asset_purchase'),
      'vat_received',
      'input_vat',
      'taxable_income',
      'pool_release',
    ]
    for (const key of keys) {
      const [family, name] = rowNameKey(key).split('.') as [keyof typeof en, string]
      expect(en[family], key).toHaveProperty(name)
    }
  })

  it('lists bookings only for amounts that come from them', () => {
    expect(hasEntries('input_vat')).toBe(true)
    expect(hasEntries('goods')).toBe(true)
    expect(hasEntries('commute_costs')).toBe(false)
    expect(hasEntries('pool_release')).toBe(false)
  })
})

describe('newestAmounts', () => {
  it('keeps the newest revision of each key', () => {
    const newest = newestAmounts([
      amount('commute_costs', 2, 300),
      amount('commute_costs', 1, 500),
      amount('meal_allowances', 1, 100),
    ])
    expect(newest.commute_costs?.amount_cents).toBe(300)
    expect(newest.meal_allowances?.amount_cents).toBe(100)
  })
})

describe('a closed year', () => {
  it('is named in the message', () => {
    const error = toApiError(409, {
      title: 't',
      status: 409,
      code: 'year_closed',
      detail: 'The year 2025 is closed. An owner can open it again.',
    })
    expect(errorMessageKey(error)).toBe('errors.code.yearClosed')
    expect(errorMessageParams(error)).toEqual({ year: '2025' })
    expect(errorMessageParams(new Error('x'))).toEqual({})
  })
})
