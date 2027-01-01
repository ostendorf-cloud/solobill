// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type ErrorCode, type FieldError } from '@solobill/api-client'
import { messageKey } from './message-key'

// The keys are declared with messageKey, so that the i18n check can see them. The type makes sure
// that every code of the contract has one.
const byCode: Record<ErrorCode | 'fresh_authentication_required', string> = {
  fresh_authentication_required: messageKey('account.problems.freshAuthenticationRequired'),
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
  idempotency_conflict: messageKey('errors.code.idempotencyConflict'),
  quote_gone: messageKey('errors.code.quoteGone'),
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
  not_an_e_invoice: messageKey('errors.code.notAnEInvoice'),
  invoice_canceled: messageKey('errors.code.invoiceCanceled'),
  correction_base_changed: messageKey('errors.code.correctionBaseChanged'),
  already_reversed: messageKey('errors.code.alreadyReversed'),
  year_closed: messageKey('errors.code.yearClosed'),
  year_not_closable: messageKey('errors.code.yearNotClosable'),
  figures_changed: messageKey('errors.code.figuresChanged'),
  refund_too_high: messageKey('errors.code.refundTooHigh'),
  open_amount_changed: messageKey('errors.code.openAmountChanged'),
  file_store_unavailable: messageKey('errors.code.fileStoreUnavailable'),
  logo_unreadable: messageKey('errors.code.logoUnreadable'),
  logo_not_printable: messageKey('errors.code.logoNotPrintable'),
  logo_too_many_pixels: messageKey('errors.code.logoTooManyPixels'),
  file_type_not_allowed: messageKey('errors.code.fileTypeNotAllowed'),
  pool_mixed: messageKey('errors.code.poolMixed'),
  asset_exists: messageKey('errors.code.assetExists'),
  asset_disposed: messageKey('errors.code.assetDisposed'),
  asset_limit_reached: messageKey('errors.code.assetLimitReached'),
  bank_file_unreadable: messageKey('errors.code.bankFileUnreadable'),
  bank_file_columns: messageKey('errors.code.bankFileColumns'),
  bank_file_account: messageKey('errors.code.bankFileAccount'),
  bank_file_currency: messageKey('errors.code.bankFileCurrency'),
  already_imported: messageKey('errors.code.alreadyImported'),
  already_matched: messageKey('errors.code.alreadyMatched'),
  import_refused: messageKey('errors.code.importRefused'),
  import_unreadable: messageKey('errors.code.importUnreadable'),
  filed_figures_differ: messageKey('errors.code.filedFiguresDiffer'),
  bank_connection_off: messageKey('errors.code.bankConnectionOff'),
  bank_application_missing: messageKey('errors.code.bankApplicationMissing'),
  bank_application_exists: messageKey('errors.code.bankApplicationExists'),
  bank_application_in_use: messageKey('errors.code.bankApplicationInUse'),
  bank_application_rejected: messageKey('errors.code.bankApplicationRejected'),
  bank_application_unreadable: messageKey('errors.code.bankApplicationUnreadable'),
  bank_unknown: messageKey('errors.code.bankUnknown'),
  bank_unavailable: messageKey('errors.code.bankUnavailable'),
  bank_rate_limited: messageKey('errors.code.bankRateLimited'),
  bank_connection_not_active: messageKey('errors.code.bankConnectionNotActive'),
  bank_account_mismatch: messageKey('errors.code.bankAccountMismatch'),
  bank_sync_limit: messageKey('errors.code.bankSyncLimit'),
  push_off: messageKey('errors.code.pushOff'),
}

/** The line of a file of the bank that the API could not read, or empty when it named none. */
function badRow(error: ApiError): string {
  if (error.code !== 'bank_file_unreadable') return ''
  return /^rows\[(\d+)\]$/.exec(error.fields[0]?.field ?? '')?.[1] ?? ''
}

/** The columns of a refused CSV file: the unknown or repeated ones and the missing ones. */
function badColumns(error: ApiError): { unknown: string; missing: string } {
  const named = (code: FieldError['code']) =>
    error.fields
      .filter((field) => field.code === code)
      .map((field) => field.field)
      .join(', ')
  return { unknown: named('invalid'), missing: named('required') }
}

/** The errors whose fields are part of a file and not of a form. Their text names them. */
export function logoErrorKey(error: unknown) {
  if (error instanceof ApiError) {
    if (error.code === 'too_large') return messageKey('logo.tooLarge')
    if (error.code === 'file_type_not_allowed') return messageKey('logo.wrongType')
  }
  return null
}

export function namesFields(error: unknown): boolean {
  return !(error instanceof ApiError && (badRow(error) || error.code === 'bank_file_columns'))
}

/** The message key of a failed request: one text per code, a generic one for an unknown code. */
export function errorMessageKey(error: unknown): string {
  if (error instanceof Error && 'code' in error && error.code === 'oidc_stale')
    return messageKey('account.problems.freshAuthenticationRequired')
  if (error instanceof ApiError && error.status === 401) return messageKey('errors.code.unauthenticated')
  if (error instanceof ApiError) {
    if (badRow(error)) return messageKey('errors.code.bankFileRow')
    if (error.code === 'bank_file_columns') {
      const { unknown, missing } = badColumns(error)
      if (unknown && !missing) return messageKey('errors.code.bankFileColumnsUnknown')
      if (missing && !unknown) return messageKey('errors.code.bankFileColumnsMissing')
    }
    const texts: Record<string, string> = byCode
    return (error.code && Object.hasOwn(texts, error.code) && texts[error.code]) || 'errors.code.server'
  }
  return messageKey('errors.network')
}

/** The values the text of a failed request names: the closed year, or the columns or the row of a file. */
export function errorMessageParams(error: unknown): Record<string, string> {
  if (!(error instanceof ApiError)) return {}
  if (badRow(error)) return { row: badRow(error) }
  if (error.code === 'bank_file_columns') return badColumns(error)
  if (error.code !== 'year_closed') return {}
  return { year: /\d{4}/.exec(error.problem?.detail ?? '')?.[0] ?? '' }
}

const syncErrors: Record<string, string> = {
  consent_expired: messageKey('bankConnection.syncError.consentExpired'),
  consent_revoked: messageKey('bankConnection.syncError.consentRevoked'),
  consent_renewed: messageKey('bankConnection.syncError.consentRenewed'),
  bank_rate_limited: messageKey('bankConnection.syncError.rateLimited'),
  bank_unavailable: messageKey('bankConnection.syncError.unavailable'),
  bank_data_unreadable: messageKey('bankConnection.syncError.unreadable'),
  application_unreadable: messageKey('bankConnection.syncError.application'),
}

/** The message key of the reason of a failed sync. */
export function syncErrorKey(code: string | null): string {
  return (code && syncErrors[code]) || messageKey('bankConnection.syncError.internal')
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
  owner: messageKey('fields.owner'),
  subject: messageKey('fields.documentSubject'),
  payment_term_id: messageKey('terms.choice'),
  cash_account_id: messageKey('fields.moneyAccount'),
  contact_name: messageKey('fields.contactName'),
  buyer_reference: messageKey('fields.buyerReference'),
  tax_case: messageKey('fields.taxCase'),
  tax_exemption_reason: messageKey('fields.taxExemptionReason'),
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
  introduction: messageKey('fields.introduction'),
  notes: messageKey('fields.closingText'),
  customer_reference: messageKey('fields.customerReference'),
  invoice_number: messageKey('fields.invoiceNumber'),
  valid_until: messageKey('fields.validUntil'),
  quote_number: messageKey('fields.quoteNumber'),
  invoice_number_format: messageKey('fields.numberFormat'),
  quote_number_format: messageKey('fields.quoteNumberFormat'),
  discount: messageKey('fields.discount'),
  amount_cents: messageKey('fields.discount'),
  percent_permyriad: messageKey('fields.discount'),
  type: messageKey('fields.accountType'),
  payment_date: messageKey('fields.paymentDate'),
  money_account_id: messageKey('fields.moneyAccount'),
  note: messageKey('fields.note'),
  reason: messageKey('fields.reason'),
  category: messageKey('fields.category'),
  gross_cents: messageKey('fields.amount'),
  vat_cents: messageKey('fields.tax'),
  receipt_id: messageKey('fields.receipt'),
  file: messageKey('fields.file'),
  bank_transaction_id: messageKey('fields.bankTransaction'),
  mark: messageKey('fields.bankMark'),
  asset_group: messageKey('fields.assetGroup'),
  method: messageKey('fields.method'),
  acquired_on: messageKey('fields.acquiredOn'),
  useful_life_months: messageKey('fields.usefulLife'),
  cost_cents: messageKey('fields.cost'),
  opening_year: messageKey('fields.openingYear'),
  opening_value_cents: messageKey('fields.openingValue'),
  disposed_on: messageKey('fields.disposedOn'),
  value_cents: messageKey('fields.value'),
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

// The API says only that a number format is invalid, so the text states the rules of a format. An overlap
// with the other format is always reported on the quote format.
const formatKeys: Record<string, string> = {
  invoice_number_format: messageKey('business.invoiceNumberFormatRefused'),
  quote_number_format: messageKey('business.quoteNumberFormatRefused'),
}

/** The message key per field of a refused request, to show it at the input. */
export function fieldErrors(error: unknown): Record<string, string> {
  if (!(error instanceof ApiError)) return {}
  return Object.fromEntries(
    error.fields.map((field) => {
      const { path, codeKey } = describeField(field)
      return [path, codeKey]
    }),
  )
}

/**
 * Reads the JSON path of a field, for example `seller.address.street` or `lines[0].description`.
 * The draft it belongs to decides which number `number` is.
 */
export function describeField(error: FieldError, draft?: 'invoices' | 'quotes'): FieldProblem {
  // The names the form and the request use.
  const path = error.field
    .replace(/^service_period\.(from|to)$/, 'service_date_$1')
    .replace(/^number$/, draft === 'quotes' ? 'quote_number' : 'invoice_number')
  const line = /^lines\[(\d+)\]\.?/.exec(path)
  const parts = path.slice(line?.[0].length ?? 0).split('.')
  // The number is made from the format in the business settings.
  const isNumber = path === 'invoice_number' || path === 'quote_number'
  const place: FieldPlace = isNumber
    ? 'seller'
    : parts[0] === 'seller' || parts[0] === 'customer'
      ? parts[0]
      : 'invoice'
  const last = parts.at(-1) || 'lines'
  return {
    path,
    place: parts.length > 1 || isNumber ? place : 'invoice',
    // The amount of a payment or a write-off has the same name in the request as the one of a discount.
    nameKey:
      path === 'amount_cents'
        ? messageKey('fields.amount')
        : (fieldNames[parts.length === 1 && last === 'customer' ? 'customer_id' : last] ??
          messageKey('fields.other')),
    line: line ? Number(line[1]) + 1 : null,
    codeKey: (error.code === 'invalid' && formatKeys[path]) || (codeKeys[error.code] ?? codeKeys.invalid),
  }
}
