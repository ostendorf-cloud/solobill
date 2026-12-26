// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import type { BankImport, BankTransaction, InvoiceSummary } from '../../../packages/api-client/src/index'
import {
  balanceState,
  bookingText,
  invoicesFor,
  parseBankFilter,
  proposedCents,
  shownTransactions,
} from '../app/utils/bank'

const transaction = (id: string, booking_date: string, state: BankTransaction['state']) =>
  ({ id, booking_date, state, counterparty_name: '', purpose: '' }) as BankTransaction

describe('bank transactions', () => {
  it('reads the filter of the address', () => {
    expect(parseBankFilter('settled')).toBe('settled')
    expect(parseBankFilter(undefined)).toBe('open')
    expect(parseBankFilter('other')).toBe('open')
  })

  it('shows the newest first and only what the filter asks for', () => {
    const items = [
      transaction('a', '2026-03-01', 'open'),
      transaction('b', '2026-03-05', 'settled'),
      transaction('c', '2026-03-03', 'open'),
    ]
    expect(shownTransactions(items, 'open').map((item) => item.id)).toEqual(['c', 'a'])
    expect(shownTransactions(items, 'all').map((item) => item.id)).toEqual(['b', 'c', 'a'])
  })

  it('makes the text of a booking from name and purpose', () => {
    const item = { ...transaction('a', '2026-03-01', 'open'), counterparty_name: 'Beispiel GmbH' }
    expect(bookingText(item)).toBe('Beispiel GmbH')
    expect(bookingText({ ...item, purpose: 'RE-20260001' })).toBe('Beispiel GmbH, RE-20260001')
    expect(bookingText({ ...item, purpose: 'ä'.repeat(600) })).toHaveLength(500)
  })
})

describe('balance of an import', () => {
  it.each([
    [null, null, 'none'],
    [100, null, 'unchecked'],
    [100, 0, 'agrees'],
    [100, -5, 'differs'],
  ] as const)('closing %s, difference %s', (closing_balance_cents, difference_cents, expected) => {
    expect(balanceState({ closing_balance_cents, difference_cents } as BankImport)).toBe(expected)
  })
})

describe('the proposed amount of a payment', () => {
  it.each([
    ['open below the rest', 243058, 271618, false, 243058],
    ['open above the rest', 243058, 28560, false, 28560],
    ['refund due below the rest', -500, -2000, true, 500],
    ['refund due above the rest', -5000, -2000, true, 2000],
    ['refund of a paid invoice', 0, -2000, true, 2000],
    ['refund of a partly paid invoice', 700, -2000, true, 2000],
  ])('%s', (_, open, rest, refund, expected) => {
    expect(proposedCents(open, rest, refund)).toBe(expected)
  })
})

describe('invoices for a transaction', () => {
  const invoice = (number: string, open_cents: number, paid_cents: number) =>
    ({ number, settlement: { open_cents, paid_cents, written_off_cents: 0 } }) as InvoiceSummary
  const items = [invoice('open', 100, 0), invoice('paid', 0, 100), invoice('due', -5, 105)]

  it('offers open ones for money received', () => {
    expect(invoicesFor(items, 100).map((item) => item.number)).toEqual(['open'])
  })

  it('offers paid ones for money paid back', () => {
    expect(invoicesFor(items, -100).map((item) => item.number)).toEqual(['paid', 'due'])
  })
})
