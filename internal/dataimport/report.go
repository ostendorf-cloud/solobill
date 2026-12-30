// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"cmp"
	"slices"
)

// The codes of a problem of a row. The warnings are VATDeviates and FileUnused.
const (
	ColumnMissing      = "column_missing"
	ColumnUnknown      = "column_unknown"
	TableUnknown       = "table_unknown"
	ValueMissing       = "value_missing"
	ValueInvalid       = "value_invalid"
	ReferenceDuplicate = "reference_duplicate"
	ReferenceUnknown   = "reference_unknown"
	DependsOnError     = "depends_on_error"
	ContentChanged     = "content_changed"
	NumberTaken        = "number_taken"
	SequenceMissing    = "sequence_missing"
	TotalsDiffer       = "totals_differ"
	VATPeriodMissing   = "vat_period_missing"
	AccountUnknown     = "account_unknown"
	YearTooEarly       = "year_too_early"
	YearClosed         = "year_closed"
	FileMissing        = "file_missing"
	FileType           = "file_type"
	FileTooLarge       = "file_too_large"
	RuleRefused        = "rule_refused"
	VATDeviates        = "vat_deviates"
	FileUnused         = "file_unused"
)

// The severities of a problem.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// MaxProblems is how many problems a report holds, also while it collects. It counts all of them.
const MaxProblems = 500

// Problem is one thing that is wrong with a row, or worth a look.
type Problem struct {
	Severity string
	// Table is the name of the table, empty for a file no table names.
	Table string
	// Row is the line in the file, 0 for the whole table.
	Row                  int
	Column, Code, Detail string
}

// TableReport is what a check found in one table. The sum is in cents.
type TableReport struct {
	Table            string
	Rows, New, Known int
	SumCents         int64
}

// IncomeMatch identifies another income booking with the same date and amount.
type IncomeMatch struct {
	Payment, BookingID, Description string
	Eligible                        bool
}

// Report describes the result of checking an import.
type Report struct {
	Matches      []IncomeMatch
	Tables       []TableReport
	Problems     []Problem
	ProblemCount int
	errors       int
}

// Errors is how many problems stand against the import.
func (r Report) Errors() int { return r.errors }

// add counts a problem and keeps it when it is among the first MaxProblems of the answer: errors
// before warnings, then by table and row, then as they were found.
func (r *Report) add(p Problem) {
	r.ProblemCount++
	if p.Severity == SeverityError {
		r.errors++
	}
	// Behind every kept problem of the same place.
	i, _ := slices.BinarySearchFunc(r.Problems, p, func(kept, added Problem) int { return cmp.Or(compare(kept, added), -1) })
	if i == MaxProblems {
		return
	}
	r.Problems = slices.Insert(r.Problems[:min(len(r.Problems), MaxProblems-1)], i, p)
}

func compare(a, b Problem) int {
	order := func(table string) int {
		return slices.IndexFunc(Tables, func(t Table) bool { return t.Name == table })
	}
	return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(order(a.Table), order(b.Table)), cmp.Compare(a.Row, b.Row))
}
