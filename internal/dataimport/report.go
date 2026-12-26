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

// MaxProblems is how many problems a report holds. It counts all of them.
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

// Report is the result of a check.
type Report struct {
	Tables       []TableReport
	Problems     []Problem
	ProblemCount int
	errors       int
}

// Errors is how many problems stand against the import.
func (r Report) Errors() int { return r.errors }

func (r *Report) add(p Problem) {
	if p.Severity == SeverityError {
		r.errors++
	}
	r.Problems = append(r.Problems, p)
}

// finish puts the problems in the order of the tables and their rows, errors first, and cuts the
// list.
func (r *Report) finish() {
	order := func(table string) int {
		return slices.IndexFunc(Tables, func(t Table) bool { return t.Name == table })
	}
	slices.SortStableFunc(r.Problems, func(a, b Problem) int {
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(order(a.Table), order(b.Table)), cmp.Compare(a.Row, b.Row))
	})
	r.ProblemCount = len(r.Problems)
	r.Problems = r.Problems[:min(len(r.Problems), MaxProblems)]
}
