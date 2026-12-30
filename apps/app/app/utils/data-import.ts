// SPDX-License-Identifier: Elastic-2.0

import type { DataImportProblem, DataImportReport } from '@solobill/api-client'
import { messageKey } from './message-key'

/** The largest ZIP the API takes. */
export const maxImportSize = 90 * 1024 * 1024

export type ImportCode = DataImportProblem['code']

// The keys are declared with messageKey, so that the i18n check can see them. The type makes sure
// that every code of the contract has one.
export const importProblemKeys: Record<ImportCode, string> = {
  column_missing: messageKey('dataImport.problem.columnMissing'),
  column_unknown: messageKey('dataImport.problem.columnUnknown'),
  table_unknown: messageKey('dataImport.problem.tableUnknown'),
  value_missing: messageKey('dataImport.problem.valueMissing'),
  value_invalid: messageKey('dataImport.problem.valueInvalid'),
  reference_duplicate: messageKey('dataImport.problem.referenceDuplicate'),
  reference_unknown: messageKey('dataImport.problem.referenceUnknown'),
  depends_on_error: messageKey('dataImport.problem.dependsOnError'),
  content_changed: messageKey('dataImport.problem.contentChanged'),
  number_taken: messageKey('dataImport.problem.numberTaken'),
  sequence_missing: messageKey('dataImport.problem.sequenceMissing'),
  totals_differ: messageKey('dataImport.problem.totalsDiffer'),
  vat_period_missing: messageKey('dataImport.problem.vatPeriodMissing'),
  account_unknown: messageKey('dataImport.problem.accountUnknown'),
  year_too_early: messageKey('dataImport.problem.yearTooEarly'),
  year_closed: messageKey('dataImport.problem.yearClosed'),
  file_missing: messageKey('dataImport.problem.fileMissing'),
  file_type: messageKey('dataImport.problem.fileType'),
  file_too_large: messageKey('dataImport.problem.fileTooLarge'),
  rule_refused: messageKey('dataImport.problem.ruleRefused'),
  vat_deviates: messageKey('dataImport.problem.vatDeviates'),
  file_unused: messageKey('dataImport.problem.fileUnused'),
}

/** The message key and the values that say where a problem is. Empty for one without a place. */
export function problemPlace(
  problem: DataImportProblem,
): { key: string; values: Record<string, string> } | null {
  if (!problem.table) return null
  const file = problem.table.endsWith('.csv') ? problem.table : `${problem.table}.csv`
  const values = { file, row: String(problem.row), column: problem.column }
  if (!problem.row) return { key: messageKey('dataImport.place.file'), values }
  if (!problem.column) return { key: messageKey('dataImport.place.row'), values }
  return { key: messageKey('dataImport.place.cell'), values }
}

/** An import is offered only for a file whose check found no error and something new. */
export function canImport(report: DataImportReport | null): boolean {
  return !!report && report.error_count === 0 && report.tables.some((table) => table.new > 0)
}

/** Keep edits for both kinds in the form. Send only fields of the selected kind. */
export function reviewedDocument(d: import('@solobill/api-client').Schemas['PdfReview']) {
  const excluded =
    d.kind === 'quote'
      ? ['source_quote', 'due_date', 'service_from', 'service_to']
      : ['valid_until', 'status']
  const fields = Object.fromEntries(Object.entries(d.fields).filter(([key]) => !excluded.includes(key)))
  const customer = fields.customer === 'new' ? d.customer : {}
  if (fields.customer === 'new') fields.customer = d.customer.reference ?? ''
  const payments =
    d.kind === 'quote' ? [] : d.payments.map((p) => ({ ...p, reference: p.reference?.trim() ?? '' }))
  return { ...d, fields, customer, payments }
}
