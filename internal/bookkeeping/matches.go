// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"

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

// Unmatched returns, for each transaction, the bookings without a transaction that its rest may
// stand for, at most maxDays apart, the nearest day first. A reversal and a reversed booking are
// none. It reads inside the transaction of the caller and takes at most 200 transactions.
func Unmatched(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, transactionIDs []uuid.UUID, maxDays int32) (map[uuid.UUID][]Booking, error) {
	rows, err := q.ListUnmatchedBookings(ctx, sqlcgen.ListUnmatchedBookingsParams{BusinessID: businessID, TransactionIds: transactionIDs, MaxDays: maxDays})
	if err != nil {
		return nil, fmt.Errorf("list the bookings without a transaction: %w", err)
	}
	out := map[uuid.UUID][]Booking{}
	for _, r := range rows {
		out[r.TransactionID] = append(out[r.TransactionID], booking(sqlcgen.GetBookingRow{
			ID: r.ID, Kind: r.Kind, DocumentID: r.DocumentID, MoneyAccountID: r.MoneyAccountID, PaymentDate: r.PaymentDate,
			ServiceDateFrom: r.ServiceDateFrom, ServiceDateTo: r.ServiceDateTo, GrossCents: r.GrossCents, Description: r.Description,
			ReversesID: r.ReversesID, CreatedAt: r.CreatedAt, ReceiptID: r.ReceiptID, Reversed: r.Reversed,
		}))
	}
	return out, nil
}

// WithLines reads the lines of the bookings. It reads inside the transaction of the caller.
func WithLines(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, bookings []Booking) error {
	return withLines(ctx, q, businessID, bookings)
}
