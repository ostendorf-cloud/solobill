// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// A match says which bank transaction a booking belongs to. It is never changed: a new revision
// replaces it, so it can be set and taken back in a closed year too, as it changes no figure.

// Match matches a booking with a transaction of its money account.
func (s *Service) Match(ctx context.Context, businessID, user, bookingID, transactionID uuid.UUID) error {
	return s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		b, err := getBooking(ctx, q, businessID, bookingID)
		if err != nil {
			return err
		}
		if b.ReversesID != nil {
			return conflict(problem.Conflict, "A reversal cannot be matched")
		}
		if b.Reversed {
			return alreadyReversed()
		}
		return match(ctx, q, businessID, user, b, transactionID)
	})
}

// Unmatch takes the match of a booking back and returns the transaction it was matched with. The
// booking stays.
func (s *Service) Unmatch(ctx context.Context, businessID, user, bookingID uuid.UUID) (uuid.UUID, error) {
	var out uuid.UUID
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		if _, err := getBooking(ctx, q, businessID, bookingID); err != nil {
			return err
		}
		revision, transaction, err := newestMatch(ctx, q, businessID, bookingID)
		if err != nil {
			return err
		}
		if transaction == nil {
			return conflict(problem.Conflict, "The booking has no transaction")
		}
		out = *transaction
		return storeMatch(ctx, q, businessID, user, bookingID, revision+1, nil, "booking.unmatched", out)
	})
	return out, err
}

// matchNew matches a booking that the transaction of the database has just written, when the
// person named a bank transaction.
func matchNew(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, b Booking, transactionID *uuid.UUID) error {
	if transactionID == nil {
		return nil
	}
	return match(ctx, q, businessID, user, b, *transactionID)
}

func match(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, b Booking, transactionID uuid.UUID) error {
	t, err := q.GetBankTransaction(ctx, sqlcgen.GetBankTransactionParams{BusinessID: businessID, ID: transactionID})
	if db.IsNoRows(err) {
		return problem.Invalid("bank_transaction_id", "no such transaction")
	}
	if err != nil {
		return fmt.Errorf("read the bank transaction: %w", err)
	}
	if t.MoneyAccountID != b.MoneyAccountID {
		return problem.Invalid("bank_transaction_id", "a transaction of another money account")
	}
	revision, current, err := newestMatch(ctx, q, businessID, b.ID)
	if err != nil {
		return err
	}
	if current != nil {
		return conflict(problem.AlreadyMatched, "The booking has a transaction already")
	}
	return storeMatch(ctx, q, businessID, user, b.ID, revision+1, &transactionID, "booking.matched", transactionID)
}

// newestMatch is the revision and the transaction of a booking, 0 and nil without one.
func newestMatch(ctx context.Context, q *sqlcgen.Queries, businessID, bookingID uuid.UUID) (int32, *uuid.UUID, error) {
	row, err := q.NewestBankMatch(ctx, sqlcgen.NewestBankMatchParams{BusinessID: businessID, BookingID: bookingID})
	if db.IsNoRows(err) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, fmt.Errorf("read the match: %w", err)
	}
	return row.Revision, row.TransactionID, nil
}

func storeMatch(ctx context.Context, q *sqlcgen.Queries, businessID, user, bookingID uuid.UUID, revision int32, transactionID *uuid.UUID, action string, about uuid.UUID) error {
	id, err := newID()
	if err != nil {
		return err
	}
	err = q.InsertBankMatch(ctx, sqlcgen.InsertBankMatchParams{
		ID: id, BusinessID: businessID, BookingID: bookingID, Revision: revision, TransactionID: transactionID, CreatedBy: user,
	})
	if err != nil {
		return fmt.Errorf("store the match: %w", err)
	}
	return audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: action, Entity: "booking", EntityID: bookingID,
		Changes: map[string]any{"bank_transaction_id": about},
	})
}

// OfTransaction returns the bookings that are matched with a transaction, the reversed ones too,
// the newest first. It reads inside the transaction of the caller.
func OfTransaction(ctx context.Context, q *sqlcgen.Queries, businessID, transactionID uuid.UUID) ([]Booking, error) {
	rows, err := q.ListBookingsOfTransaction(ctx, sqlcgen.ListBookingsOfTransactionParams{BusinessID: businessID, TransactionID: transactionID})
	if err != nil {
		return nil, fmt.Errorf("list the bookings of the transaction: %w", err)
	}
	out := make([]Booking, len(rows))
	for i, r := range rows {
		out[i] = booking(sqlcgen.GetBookingRow(r))
	}
	return out, withLines(ctx, q, businessID, out)
}

// unmatchedPage is how many bookings without a transaction are read at a time.
const unmatchedPage = 10_000

// Unmatched returns the bookings without a transaction that the rest of a transaction may stand
// for, at most maxDays apart, the nearest day first, then the newest, and at most 10. A reversal and
// a reversed booking are none. It reads inside the transaction of the caller.
func Unmatched(ctx context.Context, q *sqlcgen.Queries, businessID, transactionID uuid.UUID, maxDays int32) ([]Booking, error) {
	rows, err := q.ListUnmatchedBookings(ctx, sqlcgen.ListUnmatchedBookingsParams{BusinessID: businessID, TransactionID: transactionID, MaxDays: maxDays})
	if err != nil {
		return nil, fmt.Errorf("list the bookings without a transaction: %w", err)
	}
	out := make([]Booking, len(rows))
	for i, r := range rows {
		out[i] = booking(sqlcgen.GetBookingRow(r))
	}
	return out, nil
}

// UnmatchedOfDays returns the bookings that Unmatched chooses from, those paid from the first to the
// last day, the newest first. Each has only its ID, money account, payment date and amount. It reads
// inside the transaction of the caller.
func UnmatchedOfDays(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, first, last time.Time) ([]Booking, error) {
	out := []Booking{}
	before := uuid.Max
	for {
		rows, err := q.ListUnmatchedBookingsOfDays(ctx, sqlcgen.ListUnmatchedBookingsOfDaysParams{
			BusinessID: businessID, Before: before, FirstDay: first, LastDay: last, MaxRows: unmatchedPage,
		})
		if err != nil {
			return nil, fmt.Errorf("list the bookings without a transaction: %w", err)
		}
		for _, r := range rows {
			out = append(out, Booking{ID: r.ID, MoneyAccountID: r.MoneyAccountID, PaymentDate: r.PaymentDate, GrossCents: r.GrossCents})
		}
		if len(rows) < unmatchedPage {
			return out, nil
		}
		before = rows[len(rows)-1].ID
	}
}

// WithLines reads the lines of the bookings. It reads inside the transaction of the caller.
func WithLines(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, bookings []Booking) error {
	return withLines(ctx, q, businessID, bookings)
}
