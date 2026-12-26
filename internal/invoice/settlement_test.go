// SPDX-License-Identifier: Elastic-2.0

package invoice_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/invoice"
)

func TestSettle(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1)
	sums := func(paid, written int64) invoice.Sums { return invoice.Sums{PaidCents: paid, WrittenOffCents: written} }
	want := func(status string, paid, written, open int64) invoice.Settlement {
		return invoice.Settlement{Status: status, PaidCents: paid, WrittenOffCents: written, OpenCents: open}
	}
	for name, tt := range map[string]struct {
		total        int64
		cancellation bool
		due          *time.Time
		sums         invoice.Sums
		want         invoice.Settlement
	}{
		"open":                        {total: 100, due: &today, want: want("open", 0, 0, 100)},
		"without a due date":          {total: 100, want: want("open", 0, 0, 100)},
		"due today, partly paid":      {total: 100, due: &today, sums: sums(40, 0), want: want("partly_paid", 40, 0, 60)},
		"due yesterday":               {total: 100, due: &yesterday, want: want("overdue", 0, 0, 100)},
		"overdue and partly paid":     {total: 100, due: &yesterday, sums: sums(40, 0), want: want("overdue", 40, 0, 60)},
		"paid":                        {total: 100, due: &yesterday, sums: sums(100, 0), want: want("paid", 100, 0, 0)},
		"a free invoice":              {total: 0, want: want("paid", 0, 0, 0)},
		"paid too much":               {total: 100, sums: sums(120, 0), want: want("refund_due", 120, 0, -20)},
		"written off":                 {total: 100, due: &yesterday, sums: sums(40, 60), want: want("written_off", 40, 60, 0)},
		"a payment after a write-off": {total: 100, sums: sums(100, 60), want: want("paid", 100, 0, 0)},
		"part paid after a write-off": {total: 100, sums: sums(70, 60), want: want("written_off", 70, 30, 0)},
		"lower after a write-off":     {total: 30, sums: sums(40, 60), want: want("refund_due", 40, 0, -10)},
		"canceled":                    {cancellation: true, due: &yesterday, want: want("", 0, 0, 0)},
		"canceled after a write-off":  {cancellation: true, sums: sums(0, 100), want: want("", 0, 0, 0)},
		"canceled after a payment":    {cancellation: true, sums: sums(100, 0), want: want("refund_due", 100, 0, -100)},
	} {
		got := invoice.Settle(tt.total, tt.cancellation, tt.due, tt.sums, today)
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
	}
}
