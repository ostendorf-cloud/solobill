// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// openPage is how many documents are read at a time: SumsOf takes no more invoices at once.
const openPage = 200

// OpenInvoice is an issued invoice with something to pay or to refund.
type OpenInvoice struct {
	// ID is the document that counts, the original or its newest correction.
	ID           uuid.UUID
	Number       string
	CustomerName string
	// Numbers are the number of the invoice and those of its corrections.
	Numbers []string
	// OpenCents is above 0 for money to receive and below 0 for a refund that is due.
	OpenCents int64
	// DueDate is nil for an invoice without one. OverdueDays is 0 until the day after it, and for a
	// refund.
	DueDate     *time.Time
	OverdueDays int
}

const day = 24 * time.Hour

// Open returns the invoices of a business with an open amount, the newest first. It reads inside
// the transaction of the caller.
func Open(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, today time.Time) ([]OpenInvoice, error) {
	out := []OpenInvoice{}
	roots := []uuid.UUID{}
	numbers := map[uuid.UUID][]string{}
	before := uuid.Max
	for {
		rows, err := q.ListDocuments(ctx, sqlcgen.ListDocumentsParams{BusinessID: business, Types: Invoices.types(), Before: before, MaxRows: openPage})
		if err != nil {
			return nil, fmt.Errorf("list the documents: %w", err)
		}
		issued := make([]sqlcgen.ListDocumentsRow, 0, len(rows))
		for _, r := range rows {
			if r.State == StateIssued {
				issued = append(issued, r)
			}
		}
		found, err := summaries(ctx, q, business, Invoices, issued, today)
		if err != nil {
			return nil, err
		}
		for i, d := range found {
			root := rootOf(d.ID, issued[i].CorrectsID)
			numbers[root] = append(numbers[root], d.Number)
			if s := d.Settlement; s != nil && s.Status != "" && s.OpenCents != 0 {
				o := OpenInvoice{ID: d.ID, Number: d.Number, CustomerName: d.CustomerName, OpenCents: s.OpenCents, DueDate: d.DueDate}
				if s.Status == StatusOverdue {
					o.OverdueDays = int(today.Sub(*d.DueDate) / day)
				}
				out = append(out, o)
				roots = append(roots, root)
			}
		}
		if len(rows) < openPage {
			break
		}
		before = rows[len(rows)-1].ID
	}
	for i := range out {
		out[i].Numbers = numbers[roots[i]]
	}
	return out, nil
}
