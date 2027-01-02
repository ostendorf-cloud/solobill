// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import type {
  BankConnection,
  BankImport,
  BankTransaction,
  InvoiceSummary,
} from '../../../packages/api-client/src/index'
import {
  balanceState,
  expenseMatches,
  bankAddress,
  consentNotice,
  justConnected,
  looksLikePrivateKey,
  parseConsentResult,
  parseCountry,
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

const now = Date.parse('2026-03-01T00:00:00Z')
const connection = (change: Partial<BankConnection>) =>
  ({
    id: 'a',
    state: 'active',
    consent_by_member: true,
    consent_expires_at: '2026-06-01T00:00:00Z',
    accounts: [],
    ...change,
  }) as BankConnection
const failed = { state: 'failed' } as BankConnection['last_sync']

describe('the notice of a connection', () => {
  it.each([
    [{}, null],
    [{ state: 'pending' }, null],
    [{ state: 'expired' }, 'ended'],
    [{ state: 'revoked' }, 'ended'],
    [{ consent_expires_at: '2026-02-28T00:00:00Z' }, 'ended'],
    [{ consent_expires_at: '2026-03-15T00:00:00Z' }, 'ending'],
    [{ consent_expires_at: '2026-03-15T00:00:01Z' }, null],
    [{ consent_by_member: false }, 'gone'],
    [{ last_sync: failed }, 'failed'],
  ] as const)('%o gives %s', (change, expected) => {
    expect(consentNotice(connection(change), now)).toBe(expected)
  })
})

describe('the return from a bank', () => {
  it('offers the connection that the return names, whatever the consents last', () => {
    const account = { currency: 'EUR', money_account_id: null } as BankConnection['accounts'][number]
    const long = connection({ id: 'long', consent_expires_at: '2026-08-28T00:00:00Z', accounts: [account] })
    const short = connection({ id: 'short', consent_expires_at: '2026-05-30T00:00:00Z', accounts: [account] })
    const endless = connection({ id: 'endless', consent_expires_at: null, accounts: [account] })
    expect(justConnected([long, short, endless], 'short')?.id).toBe('short')
    expect(justConnected([long, short, endless], 'endless')?.id).toBe('endless')
  })

  it('offers nothing without an account to assign or a known connection', () => {
    const account = { currency: 'EUR', money_account_id: null } as BankConnection['accounts'][number]
    const open = connection({ id: 'open', accounts: [account] })
    const assigned = connection({ id: 'assigned', accounts: [{ ...account, money_account_id: 'm' }] })
    const foreign = connection({ id: 'foreign', accounts: [{ ...account, currency: 'CHF' }] })
    for (const id of ['assigned', 'foreign', 'unknown', undefined, ['open']])
      expect(justConnected([open, assigned, foreign], id)).toBeUndefined()
  })

  it('reads only known values and addresses', () => {
    expect(parseConsentResult('refused')).toBe('refused')
    expect(parseConsentResult('<script>')).toBeNull()
    expect(parseCountry(' de ')).toBe('DE')
    expect(parseCountry('deu')).toBeNull()
    expect(bankAddress('https://bank.example.com')).not.toBeNull()
    expect(bankAddress('javascript:alert(1)')).toBeNull()
    expect(looksLikePrivateKey('-----BEGIN RSA PRIVATE KEY-----')).toBe(true)
    expect(looksLikePrivateKey('-----BEGIN CERTIFICATE-----')).toBe(false)
  })
})

it('offers only open debits with the signed remainder on the payment day', () => {
  const date = '2026-03-04'
  const debit = {
    ...transaction('one', date, 'open'),
    amount_cents: -500,
    rest_cents: -200,
    money_account_id: 'a',
  }
  const other = { ...debit, id: 'two', money_account_id: 'b' }
  const items = [
    debit,
    other,
    { ...debit, amount_cents: 500 },
    { ...debit, state: 'settled' as const },
    { ...debit, booking_date: '2026-03-03' },
    { ...debit, rest_cents: 200 },
  ]
  expect(expenseMatches(items, date, 200, '')).toEqual([debit, other])
  expect(expenseMatches(items, date, 200, 'a')).toEqual([debit])
  expect(expenseMatches(items, date, 500, 'a')).toEqual([])
})
