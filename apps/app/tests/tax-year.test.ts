// SPDX-License-Identifier: Elastic-2.0

import {
  assetGroups,
  expenseCategories,
  manualAmountKeys,
  toApiError,
  type AssetScheduleRow,
  type ManualAmount,
} from '@solobill/api-client'
import { describe, expect, it } from 'vitest'
import { errorMessageKey, errorMessageParams } from '../app/utils/errors'
import {
  assetItemKey,
  assetLinesNotFilled,
  assetSectionKey,
  assetSections,
  comparedRows,
  filedAmounts,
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

const assetRow = (
  section: AssetScheduleRow['section'],
  item: AssetScheduleRow['item'],
  cents: number,
  poolYear = 0,
): AssetScheduleRow => ({
  section,
  item,
  pool_year: poolYear,
  line: 1,
  code: '',
  label: '',
  amount_cents: cents,
})

describe('the asset schedule', () => {
  it('names the lines that stay empty on the form of the year', () => {
    expect(assetLinesNotFilled(2024)).toEqual({
      lines: '4–33, 43, 50, 57, 61, 82–95',
      vehicleQuestion: null,
    })
    expect(assetLinesNotFilled(2025)).toEqual({
      lines: '4–33, 43, 51, 58, 62, 83–96',
      vehicleQuestion: 47,
    })
    expect(assetLinesNotFilled(2026)).toEqual(assetLinesNotFilled(2025))
  })

  it('shows a section with an amount with all its lines, and a pool per year of purchase', () => {
    const sections = assetSections([
      assetRow('vehicle', 'cost', 5),
      assetRow('vehicle', 'additions', 0),
      assetRow('intangible', 'cost', 0),
      assetRow('pool', 'additions', 1, 2025),
      assetRow('pool', 'cost', 2, 2024),
    ])
    expect(sections.map((section) => [section.section, section.poolYear, section.rows.length])).toEqual([
      ['vehicle', 0, 2],
      ['pool', 2025, 1],
      ['pool', 2024, 1],
    ])
  })

  it('names every section and line', () => {
    const sections = [...assetGroups, 'movable_total', 'pool', 'pool_total'] as const
    for (const section of sections) {
      for (const item of ['cost', 'opening', 'additions', 'depreciation', 'disposals', 'closing'] as const) {
        for (const key of [assetSectionKey(section), assetItemKey({ section, item })]) {
          const found = key
            .split('.')
            .reduce<unknown>((value, part) => (value as Record<string, unknown>)?.[part], en)
          expect(found, key).toBeTypeOf('string')
        }
      }
    }
    expect(assetItemKey({ section: 'pool', item: 'depreciation' })).toBe('assetSchedule.item.release')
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

describe('filedAmounts', () => {
  it('reads what is entered and leaves out what is empty', () => {
    const entries = [
      { code: '112', amount: '1.234,50' },
      { code: '159', amount: ' ' },
      { code: '', amount: '' },
    ]
    expect(filedAmounts(entries, 'de-DE')).toEqual({
      amounts: [{ code: '112', amount_cents: 123450 }],
      errors: {},
    })
  })

  it('says what is wrong by input', () => {
    const entries = [
      { code: '12', amount: '1' },
      { code: '112', amount: 'x' },
      { code: '112', amount: '2' },
    ]
    expect(filedAmounts(entries, 'en-US').errors).toEqual({
      0: 'taxYear.filed.codeInvalid',
      1: 'form.price',
      2: 'taxYear.filed.codeTwice',
    })
  })
})

describe('comparedRows', () => {
  it('keeps the totals and the rows with an amount on one side', () => {
    const row = { code: '112', line: 15, label: '', amount_cents: 0, difference_cents: 0 }
    const rows = [
      row,
      { ...row, amount_cents: 1 },
      { ...row, filed_cents: 0 },
      { ...row, total: 'income' as const },
    ]
    expect(comparedRows(rows)).toEqual(rows.slice(1))
  })
})
