// SPDX-License-Identifier: Elastic-2.0

import { depreciationMethods, type AssetGroup, type DepreciationMethod } from '@solobill/api-client'
import { taxInGross } from './expense'

// The windows and limits of the law, only to offer the methods that can apply. The API decides.
const degressive: [string, string][] = [
  ['2020-01-01', '2022-12-31'],
  ['2024-04-01', '2024-12-31'],
  ['2025-07-01', '2027-12-31'],
]
const lowValueMaxNet = 80_000
const poolAboveNet = 25_000
const poolMaxNet = 100_000

export interface MethodQuestion {
  group: AssetGroup
  /** The day of purchase, or empty while it is not entered. */
  day: string
  /** The price without VAT in cents, or null while it is not entered. */
  net: number | null
  /** Bought before the books: the method was chosen then, so no limit of today applies. */
  older: boolean
}

export function methodsFor({ group, day, net, older }: MethodQuestion): DepreciationMethod[] {
  const from = (first: string) => older || !day || day >= first
  const allowed: Record<DepreciationMethod, boolean> = {
    linear: true,
    degressive: !day || degressive.some(([first, last]) => day >= first && day <= last),
    low_value: from('2018-01-01') && (older || net === null || net <= lowValueMaxNet),
    pool: from('2018-01-01') && (older || net === null || (net > poolAboveNet && net <= poolMaxNet)),
    one_year: from('2021-01-01'),
  }
  return depreciationMethods.filter(
    (method) => allowed[method] && (group !== 'intangible' || method === 'linear' || method === 'one_year'),
  )
}

/** Only these methods spread the price over a useful life. */
export function needsLife(method: string): boolean {
  return method === 'linear' || method === 'degressive'
}

export interface NetQuestion {
  /** The price of the entry in cents. */
  gross: number
  /** The VAT rate of the line, 0 without one. */
  ratePermyriad: number
  /** What the line of the purchase has without an entry, and the VAT of it. */
  remaining?: { cents: number; vatCents: number }
  /** The VAT a person entered, for a line without a rate. */
  enteredVat: number
}

/** The price without VAT as the API computes it, which the limits are compared with. */
export function netOf({ gross, ratePermyriad, remaining, enteredVat }: NetQuestion): number {
  if (ratePermyriad === 0) return gross - enteredVat
  // The entry that uses up the line takes the VAT that is left, which can differ by some cents.
  if (gross === remaining?.cents) return gross - Math.min(Math.max(remaining.vatCents, 0), gross - 1)
  return gross - taxInGross(gross, ratePermyriad)
}
