// SPDX-License-Identifier: Elastic-2.0
import { expect, it } from 'vitest'
import { tokenExpiry } from '../app/utils/tokens'

it('expires at the local end of the chosen day across clock changes', () => {
  for (const month of [2, 9]) {
    const now = new Date(2027, month, 1, 16)
    expect(tokenExpiry('30', '', now)).toBe(new Date(2027, month, 31, 23, 59, 59).toISOString())
  }
  expect(tokenExpiry('custom', '2027-03-28', new Date(2027, 2, 28))).toBe(
    new Date(2027, 2, 28, 23, 59, 59).toISOString(),
  )
  expect(tokenExpiry('custom', '2027-02-29', new Date(2027, 1, 1))).toBeUndefined()
})
