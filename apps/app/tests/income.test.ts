// SPDX-License-Identifier: Elastic-2.0

import type { VatRegimePeriod } from '@solobill/api-client'
import { describe, expect, it } from 'vitest'
import { todayInBerlin } from '../app/utils/dates'
import { incomeCategoriesOf, incomeRates, regimeOn } from '../app/utils/income'

const period = (id: string, valid_from: string, regime: VatRegimePeriod['regime'], superseded = false) => ({
  id,
  valid_from,
  regime,
  superseded,
  note: '',
  created_at: '2026-01-01T00:00:00Z',
})

describe('regimeOn', () => {
  const periods = [
    period('1', '2025-01-01', 'kleinunternehmer'),
    period('2', '2026-01-01', 'kleinunternehmer', true),
    period('3', '2026-01-01', 'standard'),
  ]

  it('takes the newest period that has begun and that is not replaced', () => {
    expect(regimeOn(periods, '2025-12-31')).toBe('kleinunternehmer')
    expect(regimeOn(periods, '2026-01-01')).toBe('standard')
    expect(regimeOn(periods, '2024-12-31')).toBeUndefined()
  })
})

describe('other income', () => {
  it('offers the categories and rates of the regime', () => {
    expect(incomeCategoriesOf('kleinunternehmer')).not.toContain('taxable_income')
    expect(incomeRates('standard', 'taxable_income')).toEqual([1900, 700])
    expect(incomeRates('kleinunternehmer', 'asset_sale')).toEqual([0])
    expect(incomeRates('standard', 'small_business_income')).toEqual([])
  })
})

describe('todayInBerlin', () => {
  it('is the day in Germany, not the one in UTC', () => {
    expect(todayInBerlin(new Date('2026-12-31T23:30:00Z'))).toBe('2027-01-01')
    expect(todayInBerlin(new Date('2026-07-01T21:30:00Z'))).toBe('2026-07-01')
  })
})
