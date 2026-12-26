// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { methodsFor, needsLife, netOf } from '../app/utils/asset'

const bought = { group: 'other_movable' as const, day: '2026-03-01', net: 50_000, older: false }

describe('methodsFor', () => {
  it('offers what the day and the net price allow', () => {
    expect(methodsFor(bought)).toEqual(['linear', 'degressive', 'low_value', 'pool', 'one_year'])
    expect(methodsFor({ ...bought, net: 25_000 })).toEqual(['linear', 'degressive', 'low_value', 'one_year'])
    expect(methodsFor({ ...bought, net: 80_001 })).toEqual(['linear', 'degressive', 'pool', 'one_year'])
    expect(methodsFor({ ...bought, net: 100_001 })).toEqual(['linear', 'degressive', 'one_year'])
  })

  it('offers degressive only in the windows of the law', () => {
    const offered = (day: string) => methodsFor({ ...bought, day }).includes('degressive')
    expect(['2020-01-01', '2022-12-31', '2024-04-01', '2024-12-31', '2025-07-01'].every(offered)).toBe(true)
    expect(
      ['2019-12-31', '2023-01-01', '2024-03-31', '2025-01-01', '2025-06-30', '2028-01-01'].some(offered),
    ).toBe(false)
  })

  it('spreads or deducts an intangible asset', () => {
    expect(methodsFor({ ...bought, group: 'intangible' })).toEqual(['linear', 'one_year'])
  })

  it('checks no limit for an older asset', () => {
    expect(methodsFor({ ...bought, day: '2023-05-01', net: 500_000, older: true })).toEqual([
      'linear',
      'low_value',
      'pool',
      'one_year',
    ])
  })

  it('asks the useful life for linear and degressive', () => {
    expect(['linear', 'degressive', 'pool'].map(needsLife)).toEqual([true, true, false])
  })
})

describe('netOf', () => {
  // 952.01 at 19 % holds 152.00, but the receipt and so the line can say 152.01.
  const entry = { gross: 95_201, ratePermyriad: 1900, enteredVat: 0 }

  it('takes the VAT that is left for the entry that uses up the line', () => {
    const net = netOf({ ...entry, remaining: { cents: 95_201, vatCents: 15_201 } })
    expect(net).toBe(80_000)
    expect(methodsFor({ ...bought, net })).toContain('low_value')
  })

  it('computes the VAT of a part of the line', () => {
    expect(netOf({ ...entry, remaining: { cents: 100_000, vatCents: 15_966 } })).toBe(80_001)
  })

  it('takes the entered VAT of a line without a rate', () => {
    expect(netOf({ gross: 95_200, ratePermyriad: 0, enteredVat: 15_200 })).toBe(80_000)
  })
})
