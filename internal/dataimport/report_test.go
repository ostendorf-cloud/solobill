// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"cmp"
	"slices"
	"strconv"
	"testing"

	gocmp "github.com/google/go-cmp/cmp"
)

// A report never holds more than its limit, and what it holds is the start of the whole answer.
func TestReportIsBoundedWhileItCollects(t *testing.T) {
	t.Parallel()
	report := &Report{}
	all := []Problem{}
	// Warnings first and the tables backwards, so that later problems push out earlier ones.
	for _, severity := range []string{SeverityWarning, SeverityError} {
		for i := len(Tables) - 1; i >= 0; i-- {
			for n := range 200 {
				p := Problem{Severity: severity, Table: Tables[i].Name, Row: n % 70, Detail: strconv.Itoa(n)}
				report.add(p)
				all = append(all, p)
				if len(report.Problems) > MaxProblems {
					t.Fatalf("%d problems are held", len(report.Problems))
				}
			}
		}
	}
	slices.SortStableFunc(all, func(a, b Problem) int {
		order := func(table string) int {
			return slices.IndexFunc(Tables, func(t Table) bool { return t.Name == table })
		}
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(order(a.Table), order(b.Table)), cmp.Compare(a.Row, b.Row))
	})
	if diff := gocmp.Diff(all[:MaxProblems], report.Problems); diff != "" {
		t.Errorf("kept (-want +got):\n%s", diff)
	}
	if report.ProblemCount != len(all) || report.Errors() != len(all)/2 {
		t.Errorf("%d problems, %d errors", report.ProblemCount, report.Errors())
	}
}
