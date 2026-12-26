// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { expenseRates, taxFits, taxInGross } from '../app/utils/expense'

describe('the rates of an expense', () => {
  it('has tax only under the standard regime and where input VAT is deductible', () => {
    expect(expenseRates('standard', 'goods')).toEqual([1900, 700, 0])
    expect(expenseRates('standard', 'meals_non_deductible')).toEqual([1900, 700, 0])
    expect(expenseRates('standard', 'gifts_non_deductible')).toEqual([0])
    expect(expenseRates('standard', 'vat_payment')).toEqual([0])
    expect(expenseRates('kleinunternehmer', 'goods')).toEqual([0])
  })
})

describe('the tax in a gross amount', () => {
  it.each([
    [11900, 1900, 1900],
    [1070, 700, 70],
    [100, 1900, 16],
    [1, 1900, 0],
    [999999999999, 1900, 159663865546],
    [500, 0, 0],
  ])('of %i at %i is %i', (gross, rate, tax) => {
    expect(taxInGross(gross, rate)).toBe(tax)
  })

  it('may be entered up to 5 cents apart', () => {
    expect(taxFits(11900, 1900, 1905)).toBe(true)
    expect(taxFits(11900, 1900, 1895)).toBe(true)
    expect(taxFits(11900, 1900, 1906)).toBe(false)
    expect(taxFits(11900, 1900, 1894)).toBe(false)
    expect(taxFits(2, 1900, 3)).toBe(false)
    expect(taxFits(100, 0, 1)).toBe(false)
  })
})
