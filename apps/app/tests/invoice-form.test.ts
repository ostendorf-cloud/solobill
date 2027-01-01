// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  emptyInvoice,
  expandTerms,
  dueDay,
  emptyLine,
  emptyQuote,
  addMonths,
  invoiceValues,
  missingToPrint,
  wholeMonth,
  toInvoiceInput,
  toQuoteInput,
  taxCasesFor,
  type InvoiceValues,
} from '../app/utils/invoice-form'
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

describe('tax cases', () => {
  it('sends no rate outside the domestic case, and the reason only when exempt', () => {
    const values = filled()
    Object.assign(values, { taxCase: 'reverse_charge', taxExemptionReason: 'x', buyerReference: ' PO-7 ' })
    const { input } = toInvoiceInput(values, 'standard', 'de-DE')
    expect(input).toMatchObject({ tax_case: 'reverse_charge', buyer_reference: 'PO-7' })
    expect(input?.lines[0]?.vat_rate_permyriad).toBe(0)
    expect(input).not.toHaveProperty('tax_exemption_reason')
    values.taxCase = 'exempt'
    expect(toInvoiceInput(values, 'standard', 'de-DE').input?.tax_exemption_reason).toBe('x')
  })

  it('leaves a case that the regime does not allow', () => {
    const values = filled()
    values.taxCase = 'reverse_charge'
    expect(toInvoiceInput(values, 'kleinunternehmer', 'de-DE').input?.tax_case).toBe('domestic')
    expect(taxCasesFor('kleinunternehmer')).toEqual(['domestic', 'eu_service', 'third_country_service'])
  })
})

describe('discounts', () => {
  it('reads a percentage and an amount of a line and of the document', () => {
    const values = filled()
    Object.assign(values.lines[0]!, { discountKind: 'percent', discount: '2,5' })
    Object.assign(values, { discountKind: 'amount', discount: '10' })
    const { input } = toInvoiceInput(values, 'standard', 'de-DE')
    expect(input?.lines[0]?.discount).toEqual({ percent_permyriad: 250 })
    expect(input?.discount).toEqual({ amount_cents: 1000 })
  })

  it.each([
    ['percent', '100,01'],
    ['percent', '0'],
    ['amount', ''],
    ['amount', '1.5'],
  ] as const)('refuses the %s %j', (discountKind, discount) => {
    const values = filled()
    Object.assign(values, { discountKind, discount })
    expect(Object.keys(toInvoiceInput(values, 'standard', 'de-DE').errors ?? {})).toEqual(['discount'])
  })

  it('writes a saved discount back into the fields', () => {
    const line = {
      position: 1,
      description: 'x',
      quantity_thousandths: 1000,
      unit: 'hour',
      unit_price_cents: 100,
      vat_rate_permyriad: 1900,
      net_cents: 98,
      discount: { percent_permyriad: 250 },
    } as const
    const saved = { lines: [line], discount: { amount_cents: 1050 } } as unknown as Parameters<
      typeof invoiceValues
    >[0]
    const values = invoiceValues({ ...saved, lines: [line] }, 'de-DE')
    expect(values).toMatchObject({ discountKind: 'amount', discount: '10,50' })
    expect(values.lines[0]).toMatchObject({ discountKind: 'percent', discount: '2,5' })
  })
})

describe('toQuoteInput', () => {
  it('keeps reasons on quotes and drops them when removing a discount', () => {
    const values = {
      ...emptyQuote('de-DE'),
      customerId: 'c1',
      discountKind: 'percent' as const,
      discount: '10',
      discountReason: ' Volume ',
    }
    Object.assign(values.lines[0]!, {
      price: '100',
      discountKind: 'amount',
      discount: '2',
      discountReason: 'Service',
    })
    const saved = toQuoteInput(values, 'standard', 'de-DE').input
    expect(saved?.discount).toEqual({ percent_permyriad: 1000, reason: 'Volume' })
    expect(saved?.lines[0]?.discount).toEqual({ amount_cents: 200, reason: 'Service' })
    values.lines[0]!.discountKind = 'none'
    expect(toQuoteInput(values, 'standard', 'de-DE').input?.lines[0]).not.toHaveProperty('discount')
  })
  it('sends the validity date and no service period', () => {
    const values = { ...emptyQuote('de-DE'), customerId: 'c1', validUntil: '2026-12-31' }
    values.lines[0]!.price = '1'
    const { input } = toQuoteInput(values, 'standard', 'de-DE')
    expect(input).toMatchObject({ valid_until: '2026-12-31' })
    expect(input).not.toHaveProperty('service_date_from')
    expect(input).not.toHaveProperty('discount')
  })
})

describe('pdfFileName', () => {
  it('takes the name of the header', () => {
    expect(pdfFileName('attachment; filename="RE-20260001.pdf"', 'x')).toBe('RE-20260001.pdf')
    expect(pdfFileName("attachment; filename*=UTF-8''R%C3%A9.pdf", 'x')).toBe('Ré.pdf')
  })

  it('reads a quoted name to its closing quote', () => {
    expect(pdfFileName('attachment; filename="Rechnung; Mai.pdf"', 'x')).toBe('Rechnung; Mai.pdf')
    expect(pdfFileName('attachment; filename="a \\"b\\".pdf"', 'x')).toBe('a "b".pdf')
    expect(pdfFileName('attachment; filename=invoice.pdf', 'x')).toBe('invoice.pdf')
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
    expect(input).not.toHaveProperty('quote_number_format')
  })

  it('sends both number formats', () => {
    const values = { ...businessValues(), quote_number_format: ' AN-{year}{seq} ' }
    expect(toBusinessInput(values)).toMatchObject({
      invoice_number_format: 'RE-{year}{seq:4}',
      quote_number_format: 'AN-{year}{seq}',
    })
  })
})

it('previews payment dates across leap day in the document language', () => {
  const day = dueDay('2028-02-28', 2)
  expect(day).toBe('2028-03-01')
  expect(expandTerms('{days} Tage bis {due_date}', 2, day, 'de-DE')).toBe('2 Tage bis 01.03.2028')
  expect(expandTerms('Pay by {due_date}', 2, day, 'en-US')).toBe('Pay by 1 March 2028')
  expect(expandTerms('Cash', undefined, '', 'en-US')).toBe('Cash')
})

describe('the texts around the lines', () => {
  it('sends an empty introduction, which clears the saved one', () => {
    const values = filled()
    expect(toInvoiceInput(values, 'standard', 'de-DE').input).toMatchObject({ introduction: '', notes: '' })
    values.introduction = ' Hallo '
    values.notes = ' Danke '
    expect(toInvoiceInput(values, 'standard', 'de-DE').input).toMatchObject({
      introduction: 'Hallo',
      notes: 'Danke',
    })
  })
})

describe('missingToPrint', () => {
  it('names what a page needs, by the kind of document', () => {
    const values = { ...filled(), validUntil: '' }
    expect(Object.keys(missingToPrint(values, 'invoice'))).toEqual(['service_period'])
    expect(Object.keys(missingToPrint(values, 'quote'))).toEqual(['valid_until'])
    values.serviceFrom = '2026-12-01'
    values.lines.push(emptyLine())
    expect(Object.keys(missingToPrint(values, 'invoice'))).toEqual([
      'lines[1].description',
      'lines[1].unit_price_cents',
    ])
    values.lines = []
    expect(Object.keys(missingToPrint(values, 'invoice'))).toEqual(['lines'])
    expect(missingToPrint({ lines: [] }, 'cancellation')).toEqual({})
  })
})

describe('the months of a service', () => {
  it('knows a whole month from other days', () => {
    expect(wholeMonth('2028-02-01', '2028-02-29')).toBe('2028-02')
    expect(wholeMonth('2026-02-01', '2026-02-27')).toBeNull()
    expect(wholeMonth('2026-01-01', '2026-02-28')).toBeNull()
    expect(wholeMonth('', '')).toBeNull()
    expect(addMonths('2026-12', 1)).toBe('2027-01')
    expect(addMonths('2027-01', -2)).toBe('2026-11')
  })
})
