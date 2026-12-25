// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { toApiError } from '../../../packages/api-client/src/index'
import { describeField, errorMessageKey } from '../app/utils/errors'
import en from '../i18n/locales/en-US.json'

const problem = (code: string) => toApiError(409, { title: code, status: 409, code })

describe('errorMessageKey', () => {
  it('names the text of a code', () => {
    expect(errorMessageKey(problem('vat_regime_mismatch'))).toBe('errors.code.vatRegimeMismatch')
    expect(errorMessageKey(problem('last_owner'))).toBe('errors.code.lastOwner')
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
    ['number', 'invoice', 'fields.invoiceNumber', null],
    ['due_date', 'invoice', 'fields.dueDate', null],
    ['notes', 'invoice', 'fields.notes', null],
    ['customer', 'invoice', 'fields.customer', null],
    ['seller.shoe_size', 'seller', 'fields.other', null],
  ])('reads %s', (field, place, nameKey, line) => {
    expect(describeField({ field, code: 'required' })).toMatchObject({ place, nameKey, line })
  })

  it('has a text for every name', () => {
    const names = Object.keys(en.fields)
    for (const field of ['seller.iban', 'customer.name', 'payment_terms', 'lines[1].unit_price_cents']) {
      expect(names).toContain(describeField({ field, code: 'invalid' }).nameKey.split('.')[1])
    }
  })
})
