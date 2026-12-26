// SPDX-License-Identifier: Elastic-2.0

import type { BankImport, BankTransaction, InvoiceSummary, Receipt } from '@solobill/api-client'

export const bankFilters = ['open', 'settled', 'all'] as const
export type BankFilter = (typeof bankFilters)[number]

/** The filter of the address. Without a known one, the open transactions are shown. */
export function parseBankFilter(value: unknown): BankFilter {
  return bankFilters.find((filter) => filter === value) ?? 'open'
}

/** The transactions of a filter by booking date, the newest first. */
export function shownTransactions(items: BankTransaction[], filter: BankFilter): BankTransaction[] {
  return items
    .filter((item) => filter === 'all' || item.state === filter)
    .sort((a, b) => b.booking_date.localeCompare(a.booking_date) || b.id.localeCompare(a.id))
}

/** How the balance of a file compares with the transactions that solobill has. */
export function balanceState(item: BankImport): 'none' | 'unchecked' | 'agrees' | 'differs' {
  if (item.closing_balance_cents === null) return 'none'
  if (item.difference_cents === null) return 'unchecked'
  return item.difference_cents === 0 ? 'agrees' : 'differs'
}

/** Name and purpose as the text of a booking, at most 500 characters. */
export function bookingText(item: BankTransaction): string {
  const text = [item.counterparty_name, item.purpose].filter(Boolean).join(', ')
  return [...text].slice(0, 500).join('')
}

/**
 * What to book for an invoice with a transaction: what is due on the invoice, at most the rest. Without
 * anything due, as for a refund of a paid invoice, the whole rest.
 */
export function proposedCents(openCents: number, restCents: number, refund: boolean): number {
  const due = refund ? -openCents : openCents
  const rest = Math.abs(restCents)
  return due > 0 ? Math.min(due, rest) : rest
}

/** The invoices that money received can pay, or that money paid back can refund. */
export function invoicesFor(items: InvoiceSummary[], restCents: number): InvoiceSummary[] {
  return items.filter((item) => {
    const settlement = item.settlement
    if (!settlement) return false
    if (restCents > 0) return settlement.open_cents > 0
    return settlement.open_cents < 0 || settlement.paid_cents > 0
  })
}

/** The receipts to choose from: the ones without an expense first. */
export function receiptsToChoose(items: Receipt[]): Receipt[] {
  return [...items].sort((a, b) => Number(a.booked) - Number(b.booked))
}
