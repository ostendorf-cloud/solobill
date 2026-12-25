// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type ErrorCode, type FieldError } from '@solobill/api-client'
import { messageKey } from './message-key'

// The keys are declared with messageKey, so that the i18n check can see them. The type makes sure
// that every code of the contract has one.
const byCode: Record<ErrorCode, string> = {
  invalid_request: messageKey('errors.code.invalidRequest'),
  unauthenticated: messageKey('errors.code.unauthenticated'),
  forbidden: messageKey('errors.code.forbidden'),
  not_found: messageKey('errors.code.notFound'),
  method_not_allowed: messageKey('errors.code.server'),
  conflict: messageKey('errors.code.conflict'),
  too_large: messageKey('errors.code.tooLarge'),
  rate_limited: messageKey('errors.code.rateLimited'),
  unavailable: messageKey('errors.code.unavailable'),
  internal: messageKey('errors.code.server'),
  vat_regime_missing: messageKey('errors.code.vatRegimeMissing'),
  vat_regime_mismatch: messageKey('errors.code.vatRegimeMismatch'),
  draft_changed: messageKey('errors.code.draftChanged'),
  not_draft: messageKey('errors.code.notDraft'),
  validation_failed: messageKey('errors.code.validationFailed'),
  last_owner: messageKey('errors.code.lastOwner'),
  already_member: messageKey('errors.code.alreadyMember'),
  already_invited: messageKey('errors.code.alreadyInvited'),
  number_series_locked: messageKey('errors.code.numberSeriesLocked'),
  number_series_lower: messageKey('errors.code.numberSeriesLower'),
  number_format_locked: messageKey('errors.code.numberFormatLocked'),
  number_taken: messageKey('errors.code.numberTaken'),
  archived: messageKey('errors.code.archived'),
  not_issued: messageKey('errors.code.notIssued'),
  invoice_canceled: messageKey('errors.code.invoiceCanceled'),
  correction_base_changed: messageKey('errors.code.correctionBaseChanged'),
}

/** The message key of a failed request: one text per code, a generic one for an unknown code. */
export function errorMessageKey(error: unknown): string {
  if (error instanceof ApiError) {
    const texts: Record<string, string> = byCode
    return (error.code && Object.hasOwn(texts, error.code) && texts[error.code]) || 'errors.code.server'
  }
  return messageKey('errors.network')
}

const fieldNames: Record<string, string> = {
  legal_name: messageKey('fields.legalName'),
  name: messageKey('fields.name'),
  name_line2: messageKey('fields.nameLine2'),
  address: messageKey('fields.address'),
  street: messageKey('fields.street'),
  line2: messageKey('fields.line2'),
  postal_code: messageKey('fields.postalCode'),
  city: messageKey('fields.city'),
  country_code: messageKey('fields.countryCode'),
  tax_number: messageKey('fields.taxNumber'),
  vat_id: messageKey('fields.vatId'),
  kleinunternehmer_id: messageKey('fields.kleinunternehmerId'),
  bank_name: messageKey('fields.bankName'),
  iban: messageKey('fields.iban'),
  bic: messageKey('fields.bic'),
  email: messageKey('fields.email'),
  phone: messageKey('fields.phone'),
  website: messageKey('fields.website'),
  footer_text: messageKey('fields.footerText'),
  lines: messageKey('fields.lines'),
  description: messageKey('fields.description'),
  quantity_thousandths: messageKey('fields.quantity'),
  unit: messageKey('fields.unit'),
  unit_price_cents: messageKey('fields.unitPrice'),
  vat_rate_permyriad: messageKey('fields.vatRate'),
  customer_id: messageKey('fields.customer'),
  language: messageKey('fields.invoiceLanguage'),
  service_period: messageKey('fields.servicePeriod'),
  service_date_from: messageKey('fields.serviceFrom'),
  service_date_to: messageKey('fields.serviceTo'),
  due_date: messageKey('fields.dueDate'),
  payment_terms: messageKey('fields.paymentTerms'),
  notes: messageKey('fields.notes'),
  customer_reference: messageKey('fields.customerReference'),
  invoice_number: messageKey('fields.invoiceNumber'),
  valid_until: messageKey('fields.validUntil'),
  quote_number_format: messageKey('fields.quoteNumberFormat'),
  discount: messageKey('fields.discount'),
  amount_cents: messageKey('fields.discount'),
  percent_permyriad: messageKey('fields.discount'),
}

/** Where the person fixes a field: the business settings, the customer or the invoice itself. */
export type FieldPlace = 'seller' | 'customer' | 'invoice'

export interface FieldProblem {
  path: string
  place: FieldPlace
  /** Message key of the name of the field. */
  nameKey: string
  /** The number of the line, counted from 1. */
  line: number | null
  /** Message key of what is wrong. */
  codeKey: string
}

const codeKeys: Record<FieldError['code'], string> = {
  required: messageKey('fieldError.required'),
  invalid: messageKey('fieldError.invalid'),
  not_printable: messageKey('fieldError.not_printable'),
}

/** Reads the JSON path of a field, for example `seller.address.street` or `lines[0].description`. */
export function describeField(error: FieldError): FieldProblem {
  // The names the form and the request use.
  const path = error.field
    .replace(/^service_period\.(from|to)$/, 'service_date_$1')
    .replace(/^number$/, 'invoice_number')
  const line = /^lines\[(\d+)\]\.?/.exec(path)
  const parts = path.slice(line?.[0].length ?? 0).split('.')
  // The number is made from the format in the business settings.
  const place: FieldPlace =
    path === 'invoice_number'
      ? 'seller'
      : parts[0] === 'seller' || parts[0] === 'customer'
        ? parts[0]
        : 'invoice'
  const last = parts.at(-1) || 'lines'
  return {
    path,
    place: parts.length > 1 || path === 'invoice_number' ? place : 'invoice',
    nameKey:
      fieldNames[parts.length === 1 && last === 'customer' ? 'customer_id' : last] ??
      messageKey('fields.other'),
    line: line ? Number(line[1]) + 1 : null,
    codeKey: codeKeys[error.code] ?? codeKeys.invalid,
  }
}
