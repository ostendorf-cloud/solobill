// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { canImport, problemPlace, reviewedDocument } from '../app/utils/data-import'

const problem = {
  severity: 'error',
  table: 'invoices',
  row: 3,
  column: 'gross',
  code: 'totals_differ',
  detail: '',
} as const

describe('problemPlace', () => {
  it('names as much of the place as there is', () => {
    expect(problemPlace(problem)?.key).toBe('dataImport.place.cell')
    expect(problemPlace({ ...problem, column: '' })?.key).toBe('dataImport.place.row')
    expect(problemPlace({ ...problem, row: 0, table: 'notes.csv' })?.values.file).toBe('notes.csv')
    expect(problemPlace({ ...problem, table: '' })).toBeNull()
  })
})

describe('canImport', () => {
  const table = { table: 'invoices', rows: 1, new: 1, known: 0, sum_cents: 1 } as const
  const report = { tables: [table], problems: [], problem_count: 0, error_count: 0 }
  it('needs a report without errors and with something new', () => {
    expect(canImport(report)).toBe(true)
    expect(canImport({ ...report, error_count: 1 })).toBe(false)
    expect(canImport({ ...report, tables: [{ ...table, new: 0, known: 1 }] })).toBe(false)
    expect(canImport(null)).toBe(false)
  })
})

it('switching to a quote excludes payments without losing the invoice edits', () => {
  const d = {
    id: 'a',
    kind: 'quote',
    fields: { customer: 'new', due_date: '2025-03-01', status: 'open' },
    customer: { reference: 'C1' },
    payments: [{ reference: ' P1 ', amount: '20' }],
    warnings: [],
    sources: {},
    confirmed: true,
  }
  expect(reviewedDocument(d)).toMatchObject({ fields: { customer: 'C1', status: 'open' }, payments: [] })
  expect(reviewedDocument(d).fields.due_date).toBeUndefined()
  d.kind = 'invoice'
  expect(reviewedDocument(d).fields.status).toBeUndefined()
  expect(reviewedDocument(d).payments).toEqual([{ reference: 'P1', amount: '20' }])
})
