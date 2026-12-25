// SPDX-License-Identifier: Elastic-2.0

// Money is integer cents and a quantity integer thousandths. Text is read and written digit by
// digit, so no floating point number ever holds a fraction of an amount.

function separators(locale: string): { group: string; decimal: string } {
  const parts = new Intl.NumberFormat(locale).formatToParts(1234567.8)
  return {
    group: parts.find((part) => part.type === 'group')?.value ?? ',',
    decimal: parts.find((part) => part.type === 'decimal')?.value ?? '.',
  }
}

const escape = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * Reads a non-negative number as the person of the locale writes it and returns it as an integer
 * with `decimals` implied decimal places. A grouping mark counts only between groups of three, so
 * `1.5` is refused in German instead of being read as 15. Returns null for anything else.
 */
export function parseDecimal(input: string, locale: string, decimals: number): number | null {
  const { group, decimal } = separators(locale)
  const pattern = new RegExp(
    `^(\\d{1,3}(?:${escape(group)}\\d{3})+|\\d+)(?:${escape(decimal)}(\\d{1,${decimals}}))?$`,
  )
  const match = pattern.exec(input.trim())
  if (!match) return null
  const digits = match[1]!.split(group).join('') + (match[2] ?? '').padEnd(decimals, '0')
  const value = Number(digits)
  return Number.isSafeInteger(value) ? value : null
}

/** An integer with `decimals` implied places as exact decimal text with a point, for `Intl`. */
function exact(value: number, decimals: number, minDecimals: number): { text: string; places: number } {
  const digits = String(Math.abs(value)).padStart(decimals + 1, '0')
  const whole = digits.slice(0, digits.length - decimals)
  let fraction = digits.slice(digits.length - decimals)
  while (fraction.length > minDecimals && fraction.endsWith('0')) fraction = fraction.slice(0, -1)
  const sign = value < 0 ? '-' : ''
  return { text: `${sign}${whole}${fraction ? `.${fraction}` : ''}`, places: fraction.length }
}

function format(
  value: number,
  locale: string,
  decimals: number,
  minDecimals: number,
  options: Intl.NumberFormatOptions,
): string {
  const { text, places } = exact(value, decimals, minDecimals)
  const formatter = new Intl.NumberFormat(locale, {
    ...options,
    minimumFractionDigits: places,
    maximumFractionDigits: places,
  })
  // `Intl` reads a decimal string exactly. The type of TypeScript 5 does not know that yet.
  return formatter.format(text as unknown as number)
}

export function formatMoney(cents: number, locale: string): string {
  return format(cents, locale, 2, 2, { style: 'currency', currency: 'EUR' })
}

export function formatQuantity(thousandths: number, locale: string): string {
  return format(thousandths, locale, 3, 0, {})
}

/** 1900 is 19 %. */
export function formatRate(permyriad: number, locale: string): string {
  return format(permyriad, locale, 2, 0, { style: 'unit', unit: 'percent' })
}

/** The text of an input field: no grouping marks. */
export function moneyInput(cents: number, locale: string): string {
  return format(cents, locale, 2, 2, { useGrouping: false })
}

export function quantityInput(thousandths: number, locale: string): string {
  return format(thousandths, locale, 3, 0, { useGrouping: false })
}
