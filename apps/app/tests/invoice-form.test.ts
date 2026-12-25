// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { emptyInvoice, emptyLine, toInvoiceInput, type InvoiceValues } from '../app/utils/invoice-form'
import { pdfFileName } from '../app/utils/pdf-name'
import { businessValues, toBusinessInput } from '../app/utils/business-form'

function filled(): InvoiceValues {
  const values = emptyInvoice('de-DE')
  values.customerId = 'c1'
  values.lines = [
    { ...emptyLine(), description: ' Consulting ', quantity: '2,5', price: '1.000,10', rate: '700' },
  ]
  return values
}

describe('toInvoiceInput', () => {
  it('turns text into cents and thousandths', () => {
    const { input } = toInvoiceInput(filled(), 'standard', 'de-DE')
    expect(input?.lines).toEqual([
      {
        description: 'Consulting',
        quantity_thousandths: 2500,
        unit: 'hour',
        unit_price_cents: 100010,
        vat_rate_permyriad: 700,
      },
    ])
    expect(input).not.toHaveProperty('due_date')
  })

  it('sends both days of a service on a single day', () => {
    const values = filled()
    values.serviceFrom = '2026-12-20'
    expect(toInvoiceInput(values, 'standard', 'de-DE').input).toMatchObject({
      service_date_from: '2026-12-20',
      service_date_to: '2026-12-20',
    })
  })

  it('charges no VAT for a kleinunternehmer', () => {
    expect(toInvoiceInput(filled(), 'kleinunternehmer', 'de-DE').input?.lines[0]?.vat_rate_permyriad).toBe(0)
  })

  it('names the fields that are wrong', () => {
    const values = filled()
    values.customerId = ''
    values.lines[0]!.quantity = '0'
    values.lines[0]!.price = '1.5'
    expect(Object.keys(toInvoiceInput(values, 'standard', 'de-DE').errors ?? {})).toEqual([
      'customer_id',
      'lines[0].quantity_thousandths',
      'lines[0].unit_price_cents',
    ])
  })
})

describe('pdfFileName', () => {
  it('takes the name of the header', () => {
    expect(pdfFileName('attachment; filename="RE-20260001.pdf"', 'x')).toBe('RE-20260001.pdf')
    expect(pdfFileName("attachment; filename*=UTF-8''R%C3%A9.pdf", 'x')).toBe('Ré.pdf')
  })

  it('builds a name when the header is not readable', () => {
    expect(pdfFileName(null, 'RE/2026/1')).toBe('RE-2026-1.pdf')
  })
})

describe('toBusinessInput', () => {
  it('leaves the number format out when it is empty and writes the country in capitals', () => {
    const values = { ...businessValues(), legal_name: ' A ', country_code: 'de', invoice_number_format: '' }
    const input = toBusinessInput(values)
    expect(input).toMatchObject({ legal_name: 'A', country_code: 'DE' })
    expect(input).not.toHaveProperty('invoice_number_format')
  })
})
