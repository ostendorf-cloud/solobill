// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  formatMoney,
  formatQuantity,
  formatRate,
  moneyInput,
  parseDecimal,
  quantityInput,
} from '../app/utils/decimal'

const plain = (text: string) => text.replace(/\s/g, ' ')

describe('parseDecimal', () => {
  it.each([
    ['en-US', '90', 2, 9000],
    ['en-US', '1,234.5', 2, 123450],
    ['en-US', '0.29', 2, 29],
    ['en-US', ' 2.125 ', 3, 2125],
    ['de-DE', '90,00', 2, 9000],
    ['de-DE', '1.234,56', 2, 123456],
    ['de-DE', '1.000', 3, 1_000_000],
    ['de-DE', '2,5', 3, 2500],
    ['de-DE', '100000000,00', 2, 10_000_000_000],
  ])('%s reads %s', (locale, text, decimals, value) => {
    expect(parseDecimal(text, locale, decimals)).toBe(value)
  })

  it.each([
    ['de-DE', '1.5'],
    ['de-DE', '1,234'],
    ['en-US', '1,5'],
    ['en-US', '1.234'],
    ['en-US', '-1'],
    ['en-US', ''],
    ['en-US', '1e3'],
    ['en-US', 'ten'],
  ])('%s refuses %s with two decimals', (locale, text) => {
    expect(parseDecimal(text, locale, 2)).toBeNull()
  })

  it('refuses a number that an integer cannot hold', () => {
    expect(parseDecimal('9'.repeat(20), 'en-US', 2)).toBeNull()
  })
})

describe('format', () => {
  it('writes money in the locale', () => {
    expect(formatMoney(123456, 'en-US')).toBe('€1,234.56')
    expect(plain(formatMoney(123456, 'de-DE'))).toBe('1.234,56 €')
    expect(formatMoney(5, 'en-US')).toBe('€0.05')
  })

  it('writes a quantity without needless zeros', () => {
    expect(formatQuantity(2500, 'de-DE')).toBe('2,5')
    expect(formatQuantity(1_000_000, 'en-US')).toBe('1,000')
    expect(formatQuantity(1, 'en-US')).toBe('0.001')
  })

  it('writes a rate', () => {
    expect(plain(formatRate(1900, 'de-DE'))).toBe('19 %')
    expect(formatRate(700, 'en-US')).toBe('7%')
  })

  it('round trips through the input fields', () => {
    for (const locale of ['en-US', 'de-DE']) {
      for (const cents of [0, 1, 29, 100, 9000, 123456789, 10_000_000_000]) {
        expect(parseDecimal(moneyInput(cents, locale), locale, 2)).toBe(cents)
      }
      for (const thousandths of [1, 10, 2500, 1_000_000_000]) {
        expect(parseDecimal(quantityInput(thousandths, locale), locale, 3)).toBe(thousandths)
      }
    }
  })
})
