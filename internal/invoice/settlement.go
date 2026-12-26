// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// The statuses of an issued invoice. They are computed when it is read and never stored.
const (
	StatusOpen       = "open"
	StatusPartlyPaid = "partly_paid"
	StatusPaid       = "paid"
	StatusOverdue    = "overdue"
	StatusWrittenOff = "written_off"
	StatusRefundDue  = "refund_due"
)

// Settlement is what of an invoice is paid and open.
type Settlement struct {
	// Status is empty for a canceled invoice with nothing paid.
	Status          string
	PaidCents       int64
	WrittenOffCents int64
	OpenCents       int64
}

// Sums is what is booked for an invoice: the payments with refunds and reversals, and the
// write-offs with their reversals.
type Sums struct {
	PaidCents, WrittenOffCents int64
}

// Settle computes the settlement from the newest issued document of an invoice: its total, whether
// it cancels the invoice and its due date. A write-off never makes a refund due, also when a
// payment or a lower correction follows it.
func Settle(total int64, cancellation bool, due *time.Time, sums Sums, today time.Time) Settlement {
	rest := total - sums.PaidCents
	written := min(sums.WrittenOffCents, max(rest, 0))
	out := Settlement{PaidCents: sums.PaidCents, WrittenOffCents: written, OpenCents: rest - written}
	switch {
	case cancellation && sums.PaidCents == 0:
	case out.OpenCents < 0:
		out.Status = StatusRefundDue
	case out.OpenCents == 0 && written > 0:
		out.Status = StatusWrittenOff
	case out.OpenCents == 0:
		out.Status = StatusPaid
	case due != nil && due.Before(today):
		out.Status = StatusOverdue
	case sums.PaidCents > 0:
		out.Status = StatusPartlyPaid
	default:
		out.Status = StatusOpen
	}
	return out
}

// SumsOf reads what is booked for each of the original invoices.
func SumsOf(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, originals []uuid.UUID) (map[uuid.UUID]Sums, error) {
	out := map[uuid.UUID]Sums{}
	if len(originals) == 0 {
		return out, nil
	}
	rows, err := q.InvoiceSums(ctx, sqlcgen.InvoiceSumsParams{BusinessID: business, OriginalIds: originals})
	if err != nil {
		return nil, fmt.Errorf("read what is paid: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = Sums{PaidCents: r.PaidCents, WrittenOffCents: r.WrittenOffCents}
	}
	return out, nil
}
