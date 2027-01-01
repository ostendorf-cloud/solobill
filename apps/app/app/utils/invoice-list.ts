// SPDX-License-Identifier: Elastic-2.0

import type { InvoiceSummary, Settlement } from '@solobill/api-client'

// What the list and the side panel say about an invoice. Both use the one rule of `invoiceDisplay`.

/** What the rule needs. A summary has it, and so has an invoice with `superseded` added. */
export interface Displayed {
  state: 'draft' | 'issued'
  superseded: boolean
  cancellation: boolean
  settlement?: Settlement
  due_date?: string
  suggested_transaction_id?: string
}

export type InvoiceDisplay =
  | { key: 'draft' | 'superseded' | 'canceled' | 'writtenOff' | 'paid' | 'paymentFound' | 'open' }
  | { key: 'refundDue'; cents: number }
  | { key: 'partlyPaid'; cents: number }
  | { key: 'overdue' | 'due'; days: number }

const dayNumber = (value: string) => Math.floor(Date.parse(`${value}T00:00:00Z`) / 86_400_000)

/** The calendar days from one day to another, below 0 when the other one is earlier. */
export function daysBetween(from: string, to: string): number {
  return dayNumber(to) - dayNumber(from)
}

/**
 * The one state of an invoice: what ended it comes first, then what is paid, then what is left to do.
 * A payment that was only found at the bank changes no amount and nothing of what is overdue.
 */
export function invoiceDisplay(invoice: Displayed, today: string): InvoiceDisplay {
  if (invoice.state === 'draft') return { key: 'draft' }
  if (invoice.superseded) return { key: 'superseded' }
  const open = invoice.settlement?.open_cents ?? 0
  if (open < 0) return { key: 'refundDue', cents: -open }
  if (invoice.cancellation) return { key: 'canceled' }
  const status = invoice.settlement?.status
  if (status === 'written_off') return { key: 'writtenOff' }
  if (status === 'paid') return { key: 'paid' }
  if (invoice.suggested_transaction_id) return { key: 'paymentFound' }
  const days = invoice.due_date ? daysBetween(today, invoice.due_date) : undefined
  if (days !== undefined && days < 0) return { key: 'overdue', days: -days }
  if (status === 'partly_paid') return { key: 'partlyPaid', cents: open }
  return days === undefined ? { key: 'open' } : { key: 'due', days }
}

export const displayTone: Record<InvoiceDisplay['key'], string> = {
  draft: 'text-muted-foreground',
  superseded: 'text-muted-foreground',
  canceled: 'text-muted-foreground',
  writtenOff: 'text-muted-foreground',
  open: 'text-muted-foreground',
  refundDue: 'text-severity-high',
  partlyPaid: 'text-severity-high',
  due: 'text-severity-high',
  overdue: 'text-destructive',
  paymentFound: 'text-success',
  paid: 'text-success',
}

export const invoiceFilters = ['all', 'draft', 'open', 'paid'] as const
export type InvoiceFilter = (typeof invoiceFilters)[number]

/** An invoice that still waits for money, also one that is overdue or whose payment was found. */
export function isOpen(invoice: InvoiceSummary): boolean {
  return (
    invoice.state === 'issued' &&
    !invoice.superseded &&
    !invoice.cancellation &&
    (invoice.settlement?.open_cents ?? 0) > 0
  )
}

export function matchesFilter(invoice: InvoiceSummary, filter: InvoiceFilter): boolean {
  if (filter === 'draft') return invoice.state === 'draft'
  if (filter === 'open') return isOpen(invoice)
  if (filter === 'paid')
    return invoice.state === 'issued' && !invoice.superseded && invoice.settlement?.status === 'paid'
  return true
}

const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('de-DE')

/** Every word of the search is in the number, the customer or the subject. */
export function matchesSearch(invoice: InvoiceSummary, search: string): boolean {
  const text = plain([invoice.number, invoice.customer_name, invoice.subject].join(' '))
  return plain(search)
    .split(/\s+/)
    .every((word) => text.includes(word))
}

const yearOf = (invoice: InvoiceSummary) => Number(invoice.issue_date?.slice(0, 4) ?? 0)

/** The years with an issued document, the newest first. */
export function issueYears(invoices: InvoiceSummary[]): number[] {
  return [...new Set(invoices.filter((item) => item.state === 'issued').map(yearOf))]
    .filter(Boolean)
    .sort((a, b) => b - a)
}

/** A draft has no year yet, so it stays in every one. */
export function inYear(invoice: InvoiceSummary, year: number | 'all'): boolean {
  return year === 'all' || invoice.state === 'draft' || yearOf(invoice) === year
}

const descending = (a: string, b: string) => (a === b ? 0 : a < b ? 1 : -1)
const numberOrder = new Intl.Collator('en', { numeric: true })

/** Drafts by their last edit, then the issued ones by date. Equal ones keep a fixed order. */
export function compareInvoices(a: InvoiceSummary, b: InvoiceSummary): number {
  if (a.state !== b.state) return a.state === 'draft' ? -1 : 1
  if (a.state === 'draft') return descending(a.updated_at, b.updated_at) || descending(a.id, b.id)
  return (
    descending(a.issue_date ?? '', b.issue_date ?? '') ||
    numberOrder.compare(b.number, a.number) ||
    descending(a.id, b.id)
  )
}

export interface InvoiceGroup {
  /** `drafts` or a month such as `2026-12`. */
  key: string
  items: InvoiceSummary[]
}

export function groupInvoices(invoices: InvoiceSummary[]): InvoiceGroup[] {
  const groups: InvoiceGroup[] = []
  for (const item of [...invoices].sort(compareInvoices)) {
    const key = item.state === 'draft' ? 'drafts' : (item.issue_date ?? '').slice(0, 7)
    const last = groups.at(-1)
    if (last?.key === key) last.items.push(item)
    else groups.push({ key, items: [item] })
  }
  return groups
}

/** What is open and what of it is overdue, over all years. */
export function openTotals(invoices: InvoiceSummary[], today: string) {
  const open = invoices.filter(isOpen)
  const sum = (items: InvoiceSummary[]) =>
    items.reduce((total, item) => total + (item.settlement?.open_cents ?? 0), 0)
  return {
    open: sum(open),
    overdue: sum(open.filter((item) => item.due_date && daysBetween(today, item.due_date) < 0)),
  }
}

/** The filters in the address. A value that is none falls back to the default. */
export function readListQuery(query: Record<string, unknown>, years: number[]) {
  const text = (value: unknown) => (typeof value === 'string' ? value : '')
  const filter = invoiceFilters.find((item) => item === query.state) ?? 'all'
  const wanted = text(query.year)
  const year: number | 'all' =
    wanted === 'all' ? 'all' : (years.find((item) => String(item) === wanted) ?? years[0] ?? 'all')
  const id = text(query.invoice)
  const selected = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(id) ? id : ''
  return { search: text(query.q), filter, year, selected }
}

/** Two letters for the mark of a name: of its first and its last word. */
export function initials(name: string): string {
  const words = name.split(/\s+/).filter((word) => /^[\p{L}\p{N}]/u.test(word))
  const letters = words.length > 1 ? [words[0]!, words.at(-1)!] : words
  return letters.map((word) => [...word][0]!.toUpperCase()).join('') || '–'
}
