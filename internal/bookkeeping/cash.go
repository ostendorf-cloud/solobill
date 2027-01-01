// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/money"
)

// Cash is what was paid in a period, gross. A refund lowers the side it belongs to, so both can be
// below 0.
type Cash struct {
	Income, Expense money.Cents
}

// CashOfYear sums the bookings of the four calendar quarters of a year by their payment date. The
// purchase of an asset counts in full. The tax year of a booking, depreciation, write-offs and
// amounts entered for the tax form play no part. It reads inside the transaction of the caller.
func CashOfYear(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) ([4]Cash, error) {
	var out [4]Cash
	rows, err := q.SumCashByQuarter(ctx, sqlcgen.SumCashByQuarterParams{
		BusinessID: businessID,
		FirstDay:   time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC), LastDay: time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return out, fmt.Errorf("sum the bookings of the quarters: %w", err)
	}
	for _, r := range rows {
		c, ok := category.Find(r.Category)
		if !ok {
			return out, fmt.Errorf("no category %q", r.Category)
		}
		quarter := &out[r.Quarter-1]
		if c.Kind == category.Income {
			quarter.Income += money.Cents(r.GrossCents)
		} else {
			quarter.Expense -= money.Cents(r.GrossCents)
		}
	}
	return out, nil
}
