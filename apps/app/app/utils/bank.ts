// SPDX-License-Identifier: Elastic-2.0

import type {
  BankConnection,
  BankImport,
  BankTransaction,
  InvoiceSummary,
  Receipt,
} from '@solobill/api-client'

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

/** The receipts to choose from: unbooked receipts first. */
export function receiptsToChoose(items: Receipt[]): Receipt[] {
  return [...items].sort((a, b) => Number(a.booked) - Number(b.booked))
}

/** How long before the end of a consent the app warns. */
const consentWarning = 14 * 86_400_000

export type ConsentNotice = 'ending' | 'ended' | 'gone' | 'failed'

/**
 * What a person has to know about a connection: the consent ends within 14 days or has ended, the
 * person who gave it is no longer a member, or the last sync failed.
 */
export function consentNotice(connection: BankConnection, now: number): ConsentNotice | null {
  if (connection.state === 'expired' || connection.state === 'revoked') return 'ended'
  if (connection.state !== 'active') return null
  const left = connection.consent_expires_at
    ? Date.parse(connection.consent_expires_at) - now
    : Number.POSITIVE_INFINITY
  if (left <= 0) return 'ended'
  if (!connection.consent_by_member) return 'gone'
  if (left <= consentWarning) return 'ending'
  return connection.last_sync?.state === 'failed' ? 'failed' : null
}

export function isSyncing(connection: BankConnection): boolean {
  return connection.last_sync?.state === 'queued' || connection.last_sync?.state === 'running'
}

/** The accounts of a consent that can be read and have no money account yet. */
export function unassignedAccounts(connection: BankConnection) {
  return connection.accounts.filter((account) => account.currency === 'EUR' && !account.money_account_id)
}

/**
 * The connection that the return from the bank names, if it has an account to assign. The name is
 * from the address, so one that is not in the list is ignored.
 */
export function justConnected(connections: BankConnection[], id: unknown): BankConnection | undefined {
  const found = connections.find((connection) => connection.id === id && connection.state === 'active')
  return found && unassignedAccounts(found).length > 0 ? found : undefined
}

export type ConsentResult = 'connected' | 'refused' | 'failed'

/** The result that the return from the bank puts into the address. */
export function parseConsentResult(value: unknown): ConsentResult | null {
  return value === 'connected' || value === 'refused' || value === 'failed' ? value : null
}

/** A country as two capital letters, or null. */
export function parseCountry(value: string): string | null {
  const text = value.trim().toUpperCase()
  return /^[A-Z]{2}$/.test(text) ? text : null
}

/** The most characters that the API takes for a private key. */
export const maxKeyLength = 10_000

/** True for a file that can be the private key: a PEM block of a private key. */
export function looksLikePrivateKey(text: string): boolean {
  return text.length <= maxKeyLength && /-----BEGIN [A-Z ]*PRIVATE KEY-----/.test(text)
}

/** The address of a bank, when the browser may open it. */
export function bankAddress(value: string): string | null {
  return /^https?:\/\//i.test(value) ? value : null
}

export function expenseMatches(items: BankTransaction[], date: string, total: number, account: string) {
  if (!date || total <= 0) return []
  return items.filter(
    (item) =>
      item.state === 'open' &&
      item.amount_cents < 0 &&
      item.booking_date === date &&
      item.rest_cents === -total &&
      (!account || item.money_account_id === account),
  )
}
