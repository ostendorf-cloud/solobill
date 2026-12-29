// SPDX-License-Identifier: Elastic-2.0

import type { Business, BusinessInput, Customer, CustomerInput, Language } from '@solobill/api-client'

export const businessFields = [
  'legal_name',
  'street',
  'line2',
  'postal_code',
  'city',
  'country_code',
  'tax_number',
  'vat_id',
  'kleinunternehmer_id',
  'bank_name',
  'iban',
  'bic',
  'email',
  'phone',
  'website',
  'owner',
  'contact_name',
  'footer_text',
  'invoice_number_format',
  'quote_number_format',
] as const

export type BusinessValues = Record<(typeof businessFields)[number], string> & { default_language: Language }

export function businessValues(business?: Business, language: Language = 'de-DE'): BusinessValues {
  const values = Object.fromEntries(businessFields.map((name) => [name, business?.[name] ?? ''])) as Record<
    (typeof businessFields)[number],
    string
  >
  if (!business) {
    values.country_code = 'DE'
    values.invoice_number_format = 'RE-{year}{seq:4}'
  }
  return { ...values, default_language: business?.default_language ?? language }
}

export function toBusinessInput(values: BusinessValues): BusinessInput {
  const input = Object.fromEntries(businessFields.map((name) => [name, values[name].trim()])) as Record<
    (typeof businessFields)[number],
    string
  >
  input.country_code = input.country_code.toUpperCase()
  const { invoice_number_format: invoices, quote_number_format: quotes, ...rest } = input
  // A field that is left out takes the default of the API.
  return {
    ...rest,
    default_language: values.default_language,
    ...(invoices ? { invoice_number_format: invoices } : {}),
    ...(quotes ? { quote_number_format: quotes } : {}),
  }
}

export const customerFields = [
  'name',
  'name_line2',
  'street',
  'postal_code',
  'city',
  'country_code',
  'email',
  'vat_id',
  'payment_term_id',
  'buyer_reference',
] as const

export type CustomerValues = Record<(typeof customerFields)[number], string> & { language: Language }

export function customerValues(customer?: Customer, language: Language = 'de-DE'): CustomerValues {
  const values = Object.fromEntries(customerFields.map((name) => [name, customer?.[name] ?? ''])) as Record<
    (typeof customerFields)[number],
    string
  >
  if (!customer) values.country_code = 'DE'
  return { ...values, language: customer?.language ?? language }
}

export function toCustomerInput(values: CustomerValues): CustomerInput {
  const input = Object.fromEntries(customerFields.map((name) => [name, values[name].trim()])) as Record<
    (typeof customerFields)[number],
    string
  >
  return {
    ...input,
    payment_term_id: input.payment_term_id || undefined,
    country_code: input.country_code.toUpperCase(),
    language: values.language,
  }
}

/** A country code is two letters or empty. */
export function isCountryCode(value: string): boolean {
  return /^([A-Za-z]{2})?$/.test(value.trim())
}
