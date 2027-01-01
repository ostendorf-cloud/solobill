// SPDX-License-Identifier: Elastic-2.0

import type { InvoiceSummary, Settlement } from '@solobill/api-client'
import { describe, expect, it } from 'vitest'
import {
  compareInvoices,
  daysBetween,
  groupInvoices,
  initials,
  inYear,
  invoiceDisplay,
  issueYears,
  matchesFilter,
  matchesSearch,
  openTotals,
  readListQuery,
} from '../app/utils/invoice-list'
import { formatDaysAgo, formatLongDay, formatMonth, formatPeriod } from '../app/utils/dates'

const today = '2026-12-31'
const settlement = (status: Settlement['status'], open: number): Settlement => ({
  status,
  open_cents: open,
  paid_cents: 0,
  written_off_cents: 0,
})
let count = 0
const invoice = (fields: Partial<InvoiceSummary> = {}): InvoiceSummary => ({
  id: `id-${String(++count).padStart(3, '0')}`,
  type: 'invoice',
  state: 'issued',
  cancellation: false,
  superseded: false,
  imported: false,
  number: 'RE-20260001',
  customer_id: 'customer',
  customer_name: 'Beispiel GmbH',
  subject: 'Webseite',
  gross_cents: 10000,
  created_at: '2026-12-01T09:00:00Z',
  updated_at: '2026-12-01T09:00:00Z',
  issue_date: '2026-12-01',
  settlement: settlement('open', 10000),
  ...fields,
})

describe('invoiceDisplay', () => {
  // Each row removes what the row before it was decided by.
  const everything: Partial<InvoiceSummary> = {
    state: 'draft',
    superseded: true,
    settlement: settlement('refund_due', -500),
    cancellation: true,
    due_date: '2026-12-14',
    suggested_transaction_id: 'transaction',
  }
  it.each<[string, Partial<InvoiceSummary>, unknown]>([
    ['a draft', {}, { key: 'draft' }],
    ['a superseded document', { state: 'issued' }, { key: 'superseded' }],
    ['a refund, also of a canceled invoice', { superseded: false }, { key: 'refundDue', cents: 500 }],
    ['a cancellation', { settlement: settlement('paid', 0) }, { key: 'canceled' }],
    [
      'a rest written off',
      { cancellation: false, settlement: settlement('written_off', 0) },
      { key: 'writtenOff' },
    ],
    ['a paid one', { settlement: settlement('paid', 0) }, { key: 'paid' }],
    [
      'a payment that was found, before the days',
      { settlement: settlement('overdue', 10000) },
      { key: 'paymentFound' },
    ],
    ['an overdue one', { suggested_transaction_id: undefined }, { key: 'overdue', days: 17 }],
    [
      'a partly paid one that is not overdue',
      { due_date: '2027-01-05', settlement: settlement('partly_paid', 4000) },
      { key: 'partlyPaid', cents: 4000 },
    ],
    ['one with a due date', { settlement: settlement('open', 10000) }, { key: 'due', days: 5 }],
    ['one without a due date', { due_date: undefined }, { key: 'open' }],
  ])('names %s', (_, change, expected) => {
    Object.assign(everything, change)
    expect(invoiceDisplay(invoice(everything), today)).toEqual(expected)
  })

  it('is due on the day itself and overdue from the next one', () => {
    expect(invoiceDisplay(invoice({ due_date: today }), today)).toEqual({ key: 'due', days: 0 })
    expect(invoiceDisplay(invoice({ due_date: today }), '2027-01-01')).toEqual({ key: 'overdue', days: 1 })
  })

  it('says overdue for a partly paid invoice that is late', () => {
    const late = invoice({ due_date: '2026-12-30', settlement: settlement('overdue', 4000) })
    expect(invoiceDisplay(late, today)).toEqual({ key: 'overdue', days: 1 })
  })
})

describe('the filters', () => {
  const draft = invoice({ state: 'draft', number: '', issue_date: undefined, settlement: undefined })
  const found = invoice({ suggested_transaction_id: 'transaction' })
  const late = invoice({ due_date: '2026-12-14', settlement: settlement('overdue', 6000) })
  const paid = invoice({ settlement: settlement('paid', 0) })
  const written = invoice({ settlement: settlement('written_off', 0) })
  const refund = invoice({ settlement: settlement('refund_due', -100) })
  const replaced = invoice({ superseded: true })
  const canceled = invoice({ cancellation: true, settlement: settlement('paid', 0) })
  const all = [draft, found, late, paid, written, refund, replaced, canceled]

  it('sorts every document into its filters', () => {
    const shown = (filter: 'all' | 'draft' | 'open' | 'paid') =>
      all.filter((item) => matchesFilter(item, filter))
    expect(shown('all')).toEqual(all)
    expect(shown('draft')).toEqual([draft])
    expect(shown('open')).toEqual([found, late])
    expect(shown('paid')).toEqual([paid, canceled])
  })

  it('counts a found payment as open until it is booked', () => {
    expect(openTotals(all, today)).toEqual({ open: 16000, overdue: 6000 })
    expect(openTotals([invoice({ ...found, due_date: '2026-12-14' })], today).overdue).toBe(10000)
  })

  it('searches number, customer and subject without case and accents', () => {
    const bakery = invoice({ customer_name: 'Testbäckerei Mustermann', subject: 'Neue Kasse' })
    for (const text of ['', 're-2026', 'TESTBACK', 'kasse', 'mustermann  neue'])
      expect(matchesSearch(bakery, text), text).toBe(true)
    expect(matchesSearch(bakery, 'kasse beispiel')).toBe(false)
  })

  it('keeps drafts in every year', () => {
    const old = invoice({ issue_date: '2024-02-29' })
    expect(issueYears([draft, old, paid])).toEqual([2026, 2024])
    expect(inYear(draft, 2024)).toBe(true)
    expect(inYear(paid, 2024)).toBe(false)
    expect(inYear(paid, 'all')).toBe(true)
  })
})

describe('groupInvoices', () => {
  it('shows drafts by their last edit, then months and days from the newest', () => {
    const draft = (updated: string) =>
      invoice({ state: 'draft', number: '', issue_date: undefined, updated_at: updated })
    const [older, newer] = [draft('2026-12-01T08:00:00Z'), draft('2026-12-30T08:00:00Z')]
    const ninth = invoice({ issue_date: '2026-11-30', number: 'RE-9' })
    const tenth = invoice({ issue_date: '2026-11-30', number: 'RE-10' })
    const november = invoice({ issue_date: '2026-11-02' })
    const december = invoice({ issue_date: '2026-12-18' })
    const before = invoice({ issue_date: '2025-12-18' })
    const input = [november, before, older, ninth, december, newer, tenth]
    const expected = [
      { key: 'drafts', items: [newer, older] },
      { key: '2026-12', items: [december] },
      { key: '2026-11', items: [tenth, ninth, november] },
      { key: '2025-12', items: [before] },
    ]
    expect(groupInvoices(input)).toEqual(expected)
    expect(groupInvoices(input.toReversed())).toEqual(expected)
  })

  it('has a fixed order for equal documents', () => {
    const first = invoice()
    const second = invoice()
    expect(compareInvoices(first, second)).toBe(-compareInvoices(second, first))
    expect(compareInvoices(first, second)).not.toBe(0)
  })
})

describe('readListQuery', () => {
  const id = '018f34ef-98ab-7abc-9123-456789abcdef'

  it('keeps an uppercase invoice UUID', () => {
    const invoice = id.toUpperCase()
    expect(readListQuery({ invoice }, []).selected).toBe(invoice)
  })

  it.each(['abc', `before${id}`, `${id}after`])('ignores an invalid invoice ID %s', (invoice) => {
    expect(readListQuery({ invoice }, []).selected).toBe('')
  })

  it('restores the filters of an address', () => {
    expect(readListQuery({ q: 'kasse', state: 'open', year: '2025', invoice: id }, [2026, 2025])).toEqual({
      search: 'kasse',
      filter: 'open',
      year: 2025,
      selected: id,
    })
    expect(readListQuery({ year: 'all' }, [2026]).year).toBe('all')
  })

  it('falls back to the newest year and to all states', () => {
    const fallback = { search: '', filter: 'all', year: 2026, selected: '' }
    expect(readListQuery({}, [2026, 2025])).toEqual(fallback)
    expect(readListQuery({ q: ['a', 'b'], state: 'lost', year: '1999', invoice: null }, [2026])).toEqual(
      fallback,
    )
    expect(readListQuery({}, []).year).toBe('all')
  })
})

describe('the words of a day', () => {
  it('counts calendar days over the change of the year and of the clock', () => {
    expect(daysBetween('2026-12-31', '2027-01-01')).toBe(1)
    expect(daysBetween('2026-03-28', '2026-03-30')).toBe(2)
    expect(daysBetween('2026-12-31', '2026-12-14')).toBe(-17)
  })

  it('names days, periods and months in both languages', () => {
    expect(formatLongDay('2026-12-14', 'de-DE', today)).toBe('14. Dezember')
    expect(formatLongDay('2026-12-14', 'en-US', '2027-01-01')).toBe('December 14, 2026')
    expect(formatPeriod('2026-11-02', '2026-11-02', 'de-DE')).toBe('2. November 2026')
    expect(formatPeriod('2026-11-02', '2026-11-27', 'de-DE')).toMatch(/^2\.\s?–\s?27\. November 2026$/)
    expect(formatMonth('2026-12', 'de-DE', false)).toBe('Dezember')
    expect(formatMonth('2026-12', 'en-US', true)).toBe('December 2026')
    expect(formatDaysAgo(0, 'de-DE')).toBe('heute')
    expect(formatDaysAgo(1, 'en-US')).toBe('yesterday')
    expect(formatDaysAgo(3, 'en-US')).toBe('3 days ago')
  })
})

it('takes the letters of a mark from the first and the last word', () => {
  expect(initials('Beispielverein e. V.')).toBe('BV')
  expect(initials('Muster & Partner')).toBe('MP')
  expect(initials('émile')).toBe('É')
  expect(initials('– –')).toBe('–')
})
