// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { canImport, problemPlace } from '../app/utils/data-import'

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
