// SPDX-License-Identifier: Elastic-2.0

import type { Invoice, InvoiceInput, Language, LineInput, Unit, VatRegime } from '@solobill/api-client'
import { moneyInput, parseDecimal, quantityInput } from './decimal'
import { messageKey } from './message-key'

/** The VAT rates a line can have under the standard regime, in permyriad. */
export const standardRates = [1900, 700] as const

export interface LineValues {
  /** Identifies the row on the page. */
  key: number
  description: string
  quantity: string
  unit: Unit
  price: string
  rate: string
}

export interface InvoiceValues {
  customerId: string
  language: Language
  serviceFrom: string
  serviceTo: string
  dueDate: string
  paymentTerms: string
  notes: string
  customerReference: string
  lines: LineValues[]
}

let nextKey = 0

export function emptyLine(): LineValues {
  return { key: ++nextKey, description: '', quantity: '1', unit: 'hour', price: '', rate: '1900' }
}

export function emptyInvoice(language: Language): InvoiceValues {
  return {
    customerId: '',
    language,
    serviceFrom: '',
    serviceTo: '',
    dueDate: '',
    paymentTerms: '',
    notes: '',
    customerReference: '',
    lines: [emptyLine()],
  }
}

export function invoiceValues(invoice: Invoice, locale: string): InvoiceValues {
  return {
    customerId: invoice.customer_id,
    language: invoice.language ?? 'de-DE',
    serviceFrom: invoice.service_date_from ?? '',
    serviceTo: invoice.service_date_to ?? '',
    dueDate: invoice.due_date ?? '',
    paymentTerms: invoice.payment_terms,
    notes: invoice.notes,
    customerReference: invoice.customer_reference,
    lines: invoice.lines.map((line) => ({
      key: ++nextKey,
      description: line.description,
      quantity: quantityInput(line.quantity_thousandths, locale),
      unit: line.unit,
      price: moneyInput(line.unit_price_cents, locale),
      // A draft that was saved under the other regime has a rate of 0. The person starts at 19 %.
      rate: String(line.vat_rate_permyriad || standardRates[0]),
    })),
  }
}

export type InvoiceFormResult =
  { input: InvoiceInput; errors: null } | { input: null; errors: Record<string, string> }

/**
 * Turns the form into the request. The errors are message keys by the JSON path of the field. A
 * kleinunternehmer charges no VAT, so every line then has the rate 0.
 */
export function toInvoiceInput(values: InvoiceValues, regime: VatRegime, locale: string): InvoiceFormResult {
  const errors: Record<string, string> = {}
  if (!values.customerId) errors.customer_id = messageKey('form.required')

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
      vat_rate_permyriad: regime === 'kleinunternehmer' ? 0 : Number(line.rate),
    }
  })

  if (Object.keys(errors).length > 0) return { input: null, errors }
  return {
    errors: null,
    input: {
      customer_id: values.customerId,
      language: values.language,
      ...(values.serviceFrom ? { service_date_from: values.serviceFrom } : {}),
      // The API takes both days or none. An empty last day means a service on a single day.
      ...(values.serviceTo || values.serviceFrom
        ? { service_date_to: values.serviceTo || values.serviceFrom }
        : {}),
      ...(values.dueDate ? { due_date: values.dueDate } : {}),
      payment_terms: values.paymentTerms.trim(),
      notes: values.notes.trim(),
      customer_reference: values.customerReference.trim(),
      lines,
    },
  }
}
