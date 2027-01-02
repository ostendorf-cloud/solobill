// SPDX-License-Identifier: Elastic-2.0

import type {
  Discount,
  Schemas,
  Invoice,
  InvoiceInput,
  Language,
  LineInput,
  Quote,
  QuoteInput,
  TaxCase,
  Unit,
  VatRegime,
} from '@solobill/api-client'
import { moneyInput, parseDecimal, quantityInput } from './decimal'
import { messageKey } from './message-key'

/** The VAT rates a line can have under the standard regime, in permyriad. */
export const standardRates = [1900, 700] as const

// Without the standard regime nothing is exempt and a reverse charge in Germany needs no case.
const smallBusinessTaxCases: TaxCase[] = ['domestic', 'eu_service', 'third_country_service']

/** The tax cases a document can have under a regime. */
export function taxCasesFor(regime: VatRegime | null): readonly TaxCase[] {
  return regime === 'kleinunternehmer'
    ? smallBusinessTaxCases
    : ['domestic', 'reverse_charge', 'eu_service', 'third_country_service', 'exempt']
}

/** The case that applies: a stored one that the regime no longer allows counts as domestic. */
export function taxCaseUnder(regime: VatRegime | null, taxCase: TaxCase): TaxCase {
  return taxCasesFor(regime).includes(taxCase) ? taxCase : 'domestic'
}

/** The kinds of discount a line or a whole document can have. */
export const discountKinds = ['none', 'percent', 'amount'] as const
export type DiscountKind = (typeof discountKinds)[number]

export interface DiscountValues {
  discountKind: DiscountKind
  /** The percentage or the amount, as the person writes it. */
  discount: string
  discountReason: string
}

export interface LineValues extends DiscountValues {
  /** Identifies the row on the page. */
  key: number
  description: string
  quantity: string
  unit: Unit
  price: string
  rate: string
}

interface DocumentValues extends DiscountValues {
  customerId: string
  language: Language
  introduction: string
  /** The closing text below the lines. */
  notes: string
  subject: string
  customerReference: string
  taxCase: TaxCase
  taxExemptionReason: string
  lines: LineValues[]
}

export interface InvoiceValues extends DocumentValues {
  serviceFrom: string
  serviceTo: string
  dueDate: string
  paymentTermId: string
  paymentDate: string
  cashAccountId: string
  paymentDays?: number
  paymentTemplate: string
  textOverride: boolean
  dateOverride: boolean
  reselect: boolean
  paymentTerms: string
  buyerReference: string
}

export interface QuoteValues extends DocumentValues {
  validUntil: string
}

let nextKey = 0

const noDiscount = (): DiscountValues => ({ discountKind: 'none', discount: '', discountReason: '' })

export function emptyLine(): LineValues {
  return {
    key: ++nextKey,
    description: '',
    quantity: '1',
    unit: 'hour',
    price: '',
    rate: '1900',
    ...noDiscount(),
  }
}

function emptyDocument(language: Language): DocumentValues {
  return {
    customerId: '',
    language,
    introduction: '',
    notes: '',
    subject: '',
    customerReference: '',
    taxCase: 'domestic',
    taxExemptionReason: '',
    lines: [emptyLine()],
    ...noDiscount(),
  }
}

export function emptyInvoice(language: Language): InvoiceValues {
  return {
    ...emptyDocument(language),
    serviceFrom: '',
    serviceTo: '',
    dueDate: '',
    paymentTermId: '',
    paymentDate: '',
    cashAccountId: '',
    paymentDays: undefined,
    paymentTemplate: '',
    textOverride: false,
    dateOverride: false,
    reselect: false,
    paymentTerms: '',
    buyerReference: '',
  }
}

export function emptyQuote(language: Language): QuoteValues {
  return { ...emptyDocument(language), validUntil: '' }
}

// A percentage has two decimals as an amount does: 250 is 2.5 % or 2.50 EUR.
function discountValues(discount: Schemas['QuoteDiscount'] | undefined, locale: string): DiscountValues {
  if (discount?.percent_permyriad) {
    return {
      discountReason: discount.reason ?? '',
      discountKind: 'percent',
      discount: quantityInput(discount.percent_permyriad * 10, locale),
    }
  }
  if (discount?.amount_cents) {
    return {
      discountReason: discount.reason ?? '',
      discountKind: 'amount',
      discount: moneyInput(discount.amount_cents, locale),
    }
  }
  return noDiscount()
}

function documentValues(document: Invoice | Quote, locale: string): DocumentValues {
  return {
    customerId: document.customer_id,
    language: document.language ?? 'de-DE',
    introduction: document.introduction ?? '',
    notes: document.notes,
    subject: document.subject ?? '',
    customerReference: document.customer_reference,
    taxCase: document.tax_case,
    taxExemptionReason: document.tax_exemption_reason,
    ...discountValues(document.discount, locale),
    lines: document.lines.map((line) => ({
      key: ++nextKey,
      description: line.description,
      quantity: quantityInput(line.quantity_thousandths, locale),
      unit: line.unit,
      price: moneyInput(line.unit_price_cents, locale),
      // A draft that was saved under the other regime has a rate of 0. The person starts at 19 %.
      rate: String(line.vat_rate_permyriad || standardRates[0]),
      ...discountValues(line.discount, locale),
    })),
  }
}

export function invoiceValues(invoice: Invoice, locale: string): InvoiceValues {
  return {
    ...documentValues(invoice, locale),
    serviceFrom: invoice.service_date_from ?? '',
    serviceTo: invoice.service_date_to ?? '',
    dueDate: invoice.due_date ?? '',
    paymentTermId: invoice.payment_term_id ?? '',
    paymentDate: invoice.payment_date ?? '',
    cashAccountId: invoice.cash_account_id ?? '',
    paymentDays: invoice.payment_days,
    paymentTemplate: invoice.payment_template ?? '',
    textOverride: invoice.payment_text_override ?? false,
    dateOverride: invoice.payment_date_override ?? false,
    reselect: false,
    paymentTerms: invoice.payment_terms,
    buyerReference: invoice.buyer_reference,
  }
}

export function quoteValues(quote: Quote, locale: string): QuoteValues {
  return { ...documentValues(quote, locale), validUntil: quote.valid_until ?? '' }
}

export type FormResult<T> = { input: T; errors: null } | { input: null; errors: Record<string, string> }

/** The discount of the request, nothing for none. A wrong value adds an error under `path`. */
function readDiscount(
  values: DiscountValues,
  path: string,
  locale: string,
  errors: Record<string, string>,
): { discount?: Discount } {
  if (values.discountKind === 'none') return {}
  const value = parseDecimal(values.discount, locale, 2)
  const percent = values.discountKind === 'percent'
  if (value === null || value < 1 || value > (percent ? 10_000 : 10_000_000_000)) {
    errors[path] = percent ? messageKey('form.percent') : messageKey('form.discountAmount')
    return {}
  }
  return { discount: percent ? { percent_permyriad: value } : { amount_cents: value } }
}

/** What invoices and quotes send alike. A kleinunternehmer charges no VAT: every rate is then 0. */
function readDocument(
  values: DocumentValues,
  regime: VatRegime,
  locale: string,
  errors: Record<string, string>,
) {
  if (!values.customerId) errors.customer_id = messageKey('form.required')
  const taxCase = taxCaseUnder(regime, values.taxCase)

  const lines = values.lines.map((line, index): LineInput => {
    const quantity = parseDecimal(line.quantity, locale, 3)
    if (quantity === null || quantity < 1 || quantity > 1_000_000_000) {
      errors[`lines[${index}].quantity_thousandths`] = messageKey('form.quantity')
    }
    const price = parseDecimal(line.price, locale, 2)
    if (price === null || price > 10_000_000_000) {
      errors[`lines[${index}].unit_price_cents`] = messageKey('form.price')
    }
    return {
      description: line.description.trim(),
      quantity_thousandths: quantity ?? 0,
      unit: line.unit,
      unit_price_cents: price ?? 0,
      vat_rate_permyriad: regime === 'standard' && taxCase === 'domestic' ? Number(line.rate) : 0,
      ...readDiscount(line, `lines[${index}].discount`, locale, errors),
    }
  })

  return {
    customer_id: values.customerId,
    language: values.language,
    introduction: values.introduction.trim(),
    notes: values.notes.trim(),
    subject: values.subject.trim(),
    customer_reference: values.customerReference.trim(),
    tax_case: taxCase,
    ...(taxCase === 'exempt' ? { tax_exemption_reason: values.taxExemptionReason.trim() } : {}),
    lines,
    ...readDiscount(values, 'discount', locale, errors),
  }
}

const result = <T>(input: T, errors: Record<string, string>): FormResult<T> =>
  Object.keys(errors).length > 0 ? { input: null, errors } : { input, errors: null }

/** Turns the form into the request. The errors are message keys by the JSON path of the field. */
export function toInvoiceInput(
  values: InvoiceValues,
  regime: VatRegime,
  locale: string,
): FormResult<InvoiceInput> {
  const errors: Record<string, string> = {}
  const input: InvoiceInput = {
    ...readDocument(values, regime, locale, errors),
    ...(values.serviceFrom ? { service_date_from: values.serviceFrom } : {}),
    // The API takes both days or none. An empty last day means a service on a single day.
    ...(values.serviceTo || values.serviceFrom
      ? { service_date_to: values.serviceTo || values.serviceFrom }
      : {}),
    ...(values.dueDate ? { due_date: values.dueDate } : {}),
    ...(values.paymentTermId
      ? {
          payment_term_id: values.paymentTermId,
          reselect_term: values.reselect,
          payment_date_override: values.dateOverride,
          payment_text_override: values.textOverride,
          payment_date: values.paymentDate || undefined,
          cash_account_id: values.cashAccountId || undefined,
        }
      : {}),
    payment_terms: values.paymentTerms.trim(),
    buyer_reference: values.buyerReference.trim(),
  }
  return result(input, errors)
}

export function toQuoteInput(values: QuoteValues, regime: VatRegime, locale: string): FormResult<QuoteInput> {
  const errors: Record<string, string> = {}
  const input: QuoteInput = {
    ...readDocument(values, regime, locale, errors),
    ...(values.validUntil ? { valid_until: values.validUntil } : {}),
  }
  if (input.discount && values.discountReason.trim()) input.discount.reason = values.discountReason.trim()
  input.lines.forEach((line, i) => {
    const reason = values.lines[i]!.discountReason.trim()
    if (line.discount && reason) line.discount.reason = reason
  })
  return result(input, errors)
}

/**
 * What a document still lacks to be printed, as message keys by the JSON path of the field. The API
 * refuses it too. This check spares a request for every key of a line that is being written.
 */
export function missingToPrint(
  values: { customerId?: string; lines: LineValues[]; serviceFrom?: string; validUntil?: string },
  kind: 'invoice' | 'cancellation' | 'quote',
): Record<string, string> {
  const missing: Record<string, string> = {}
  const required = messageKey('fieldError.required')
  if (values.customerId === '') missing.customer_id = required
  if (kind === 'invoice' && !values.serviceFrom) missing.service_period = required
  if (kind === 'quote' && !values.validUntil) missing.valid_until = required
  if (kind !== 'cancellation' && values.lines.length === 0) missing.lines = required
  values.lines.forEach((line, index) => {
    if (!line.description.trim()) missing[`lines[${index}].description`] = required
    if (!line.quantity.trim()) missing[`lines[${index}].quantity_thousandths`] = required
    if (!line.price.trim()) missing[`lines[${index}].unit_price_cents`] = required
  })
  return missing
}

/** The month that the days cover from its first to its last, such as `2026-12`, or null. */
export function wholeMonth(from: string, to: string): string | null {
  const month = from.slice(0, 7)
  return month && from === `${month}-01` && to === lastOfMonth(month) ? month : null
}

/** The last day of a month such as `2026-12`. */
export function lastOfMonth(month: string): string {
  const [year, number] = month.split('-').map(Number) as [number, number]
  return new Date(Date.UTC(year, number, 0)).toISOString().slice(0, 10)
}

/** The month that is `count` months after another one. */
export function addMonths(month: string, count: number): string {
  const [year, number] = month.split('-').map(Number) as [number, number]
  return new Date(Date.UTC(year, number - 1 + count, 1)).toISOString().slice(0, 7)
}

export function dueDay(start: string, days: number) {
  const day = new Date(start + 'T00:00:00Z')
  day.setUTCDate(day.getUTCDate() + days)
  return Number.isNaN(day.getTime()) || day.getUTCFullYear() > 2999 ? '' : day.toISOString().slice(0, 10)
}

export function expandTerms(template: string, days: number | undefined, due: string, language: Language) {
  if (days === undefined) return template
  const date = due
    ? new Intl.DateTimeFormat(language === 'de-DE' ? 'de-DE' : 'en-GB', {
        timeZone: 'UTC',
        day: language === 'de-DE' ? '2-digit' : 'numeric',
        month: language === 'de-DE' ? '2-digit' : 'long',
        year: 'numeric',
      }).format(new Date(due))
    : ''
  return template.replaceAll('{days}', String(days)).replaceAll('{due_date}', date)
}
