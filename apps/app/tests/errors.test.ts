// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { toApiError } from '../../../packages/api-client/src/index'
import {
  describeField,
  errorMessageKey,
  logoErrorKey,
  errorMessageParams,
  fieldErrors,
  namesFields,
} from '../app/utils/errors'
import en from '../i18n/locales/en-US.json'

const problem = (code: string) => toApiError(409, { title: code, status: 409, code })

describe('errorMessageKey', () => {
  it('names the text of a code', () => {
    expect(errorMessageKey(problem('vat_regime_mismatch'))).toBe('errors.code.vatRegimeMismatch')
    expect(errorMessageKey(problem('last_owner'))).toBe('errors.code.lastOwner')
  })

  it('recognizes an account problem without a title', () => {
    const error = toApiError(403, { status: 403, code: 'fresh_authentication_required', detail: 'Forbidden' })
    expect(errorMessageKey(error)).toBe('account.problems.freshAuthenticationRequired')
    expect(error.fields).toEqual([])
  })

  it('names the texts of corrections', () => {
    expect(errorMessageKey(problem('correction_base_changed'))).toBe('errors.code.correctionBaseChanged')
    expect(errorMessageKey(problem('invoice_canceled'))).toBe('errors.code.invoiceCanceled')
    expect(errorMessageKey(problem('not_issued'))).toBe('errors.code.notIssued')
  })

  it('has a generic text for an unknown code and for no problem', () => {
    expect(errorMessageKey(problem('something_new'))).toBe('errors.code.server')
    expect(errorMessageKey(problem('toString'))).toBe('errors.code.server')
    expect(errorMessageKey(toApiError(502, '<html>'))).toBe('errors.code.server')
  })

  it('says that the server does not answer', () => {
    expect(errorMessageKey(new TypeError('fetch failed'))).toBe('errors.network')
  })
})

describe('describeField', () => {
  it.each([
    ['seller.tax_number', 'seller', 'fields.taxNumber', null],
    ['seller.address.street', 'seller', 'fields.street', null],
    ['customer.address.city', 'customer', 'fields.city', null],
    ['lines', 'invoice', 'fields.lines', null],
    ['lines[0].description', 'invoice', 'fields.description', 1],
    ['service_period', 'invoice', 'fields.servicePeriod', null],
    ['service_period.to', 'invoice', 'fields.serviceTo', null],
    ['number', 'seller', 'fields.invoiceNumber', null],
    ['due_date', 'invoice', 'fields.dueDate', null],
    ['notes', 'invoice', 'fields.closingText', null],
    ['customer', 'invoice', 'fields.customer', null],
    ['valid_until', 'invoice', 'fields.validUntil', null],
    ['discount.amount_cents', 'invoice', 'fields.discount', null],
    ['lines[0].discount.amount_cents', 'invoice', 'fields.discount', 1],
    ['seller.shoe_size', 'seller', 'fields.other', null],
  ])('reads %s', (field, place, nameKey, line) => {
    expect(describeField({ field, code: 'required' })).toMatchObject({ place, nameKey, line })
  })

  it('names the number of a quote, not the one of an invoice', () => {
    const field = { field: 'number', code: 'not_printable' } as const
    expect(describeField(field, 'quotes')).toMatchObject({ place: 'seller', nameKey: 'fields.quoteNumber' })
    expect(describeField(field, 'invoices').nameKey).toBe('fields.invoiceNumber')
  })

  it.each([
    ['invoice_number_format', 'business.invoiceNumberFormatRefused'],
    ['quote_number_format', 'business.quoteNumberFormatRefused'],
  ])('says why %s is refused, at the field', (field, codeKey) => {
    const refusal = toApiError(400, {
      title: '',
      status: 400,
      code: 'invalid_request',
      errors: [{ field, code: 'invalid' }],
    })
    expect(fieldErrors(refusal)).toEqual({ [field]: codeKey })
  })

  it('has a text for every name', () => {
    const names = Object.keys(en.fields)
    for (const field of ['seller.iban', 'customer.name', 'payment_terms', 'lines[1].unit_price_cents']) {
      expect(names).toContain(describeField({ field, code: 'invalid' }).nameKey.split('.')[1])
    }
  })
})

describe('errors of a bank file', () => {
  const refused = (code: string, fields: string[]) =>
    toApiError(400, {
      title: code,
      status: 400,
      code,
      errors: fields.map((field) => ({ field, code: 'invalid' })),
    })

  it('names the row that cannot be read', () => {
    const error = refused('bank_file_unreadable', ['rows[7]'])
    expect(errorMessageKey(error)).toBe('errors.code.bankFileRow')
    expect(errorMessageParams(error)).toEqual({ row: '7' })
    expect(namesFields(error)).toBe(false)
    expect(errorMessageKey(refused('bank_file_unreadable', []))).toBe('errors.code.bankFileUnreadable')
  })

  it.each([
    [['Betrag'], ['Amount (EUR)'], 'bankFileColumns'],
    [['Betrag', 'Datum'], [], 'bankFileColumnsUnknown'],
    [[], ['Amount (EUR)'], 'bankFileColumnsMissing'],
  ])('names the unknown columns %j apart from the missing %j', (unknown, missing, key) => {
    const error = toApiError(400, {
      title: '',
      status: 400,
      code: 'bank_file_columns',
      errors: [
        ...unknown.map((field) => ({ field, code: 'invalid' })),
        ...missing.map((field) => ({ field, code: 'required' })),
      ],
    })
    expect(errorMessageKey(error)).toBe(`errors.code.${key}`)
    expect(errorMessageParams(error)).toEqual({ unknown: unknown.join(', '), missing: missing.join(', ') })
    expect(namesFields(error)).toBe(false)
  })
})

it('explains logo limits and formats at the upload', () => {
  expect(logoErrorKey(problem('too_large'))).toBe('logo.tooLarge')
  expect(logoErrorKey(problem('file_type_not_allowed'))).toBe('logo.wrongType')
  expect(errorMessageKey(problem('logo_too_many_pixels'))).toBe('errors.code.logoTooManyPixels')
  expect(errorMessageKey(problem('logo_not_printable'))).toBe('errors.code.logoNotPrintable')
  expect(errorMessageKey(problem('logo_unreadable'))).toBe('errors.code.logoUnreadable')
})
