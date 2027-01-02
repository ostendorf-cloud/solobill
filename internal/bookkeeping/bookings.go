// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The kinds of a booking.
const (
	KindPayment     = "payment"
	KindOtherIncome = "other_income"
	KindExpense     = "expense"
)

// Line is the part of a booking in one category at one VAT rate.
type Line struct {
	Description *string
	// Position is the place in the booking, from 1.
	Position                       int32
	Category                       string
	VATRatePermyriad               int32
	NetCents, VATCents, GrossCents int64
}

// Booking is one movement of money. A refund, an expense and a reversal of income have negative
// amounts.
type Booking struct {
	Payee *string
	ID    uuid.UUID
	Kind  string
	// DocumentID is the original invoice of a payment.
	DocumentID     *uuid.UUID
	MoneyAccountID uuid.UUID
	// ReceiptID is the current file of an expense or other income.
	ReceiptID              *uuid.UUID
	PaymentDate            time.Time
	ServiceFrom, ServiceTo *time.Time
	GrossCents             int64
	Description            string
	ReversesID             *uuid.UUID
	Reversed               bool
	CreatedAt              time.Time
	Lines                  []Line
}

// booking turns a row into a Booking without lines. Every query of bookings has these columns.
func booking(r sqlcgen.GetBookingRow) Booking {
	return Booking{
		ID: r.ID, Kind: r.Kind, DocumentID: r.DocumentID, MoneyAccountID: r.MoneyAccountID, PaymentDate: r.PaymentDate,
		ServiceFrom: r.ServiceDateFrom, ServiceTo: r.ServiceDateTo, GrossCents: r.GrossCents, Payee: r.Payee, Description: r.Description,
		ReversesID: r.ReversesID, Reversed: r.Reversed, CreatedAt: r.CreatedAt, ReceiptID: r.ReceiptID,
	}
}

// withLines reads the lines of the bookings in one query.
func withLines(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, bookings []Booking) error {
	if len(bookings) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(bookings))
	at := map[uuid.UUID]int{}
	for i, b := range bookings {
		ids[i], at[b.ID] = b.ID, i
		bookings[i].Lines = []Line{}
	}
	rows, err := q.ListLinesOfBookings(ctx, sqlcgen.ListLinesOfBookingsParams{BusinessID: businessID, BookingIds: ids})
	if err != nil {
		return fmt.Errorf("list the lines of the bookings: %w", err)
	}
	for _, l := range rows {
		b := &bookings[at[l.BookingID]]
		if l.Description == nil && l.Position == 1 && b.Kind == KindExpense {
			l.Description = &b.Description
		}
		b.Lines = append(b.Lines, Line{
			Position: l.Position, Description: l.Description, Category: l.Category, VATRatePermyriad: l.VatRatePermyriad,
			NetCents: l.NetCents, VATCents: l.VatCents, GrossCents: l.GrossCents,
		})
	}
	return nil
}

func getBooking(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Booking, error) {
	r, err := q.GetBooking(ctx, sqlcgen.GetBookingParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return Booking{}, problem.NotFoundError()
	}
	if err != nil {
		return Booking{}, fmt.Errorf("read the booking: %w", err)
	}
	out := []Booking{booking(r)}
	if err := withLines(ctx, q, businessID, out); err != nil {
		return Booking{}, err
	}
	return out[0], nil
}

// errReversed is a booking that another one reverses already.
var errReversed = errors.New("the booking is reversed already")

// insert writes a booking with its lines and the event of it, and reads it back.
func insert(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, action string, b Booking) (Booking, error) {
	id, err := insertBooking(ctx, q, businessID, user, action, b)
	if err != nil {
		return Booking{}, err
	}
	return getBooking(ctx, q, businessID, id)
}

func insertBooking(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, action string, b Booking) (uuid.UUID, error) {
	id, err := newID()
	if err != nil {
		return uuid.Nil, err
	}
	n, err := q.InsertBooking(ctx, sqlcgen.InsertBookingParams{
		ID: id, BusinessID: businessID, Kind: b.Kind, DocumentID: b.DocumentID, MoneyAccountID: b.MoneyAccountID,
		PaymentDate: b.PaymentDate, ServiceDateFrom: b.ServiceFrom, ServiceDateTo: b.ServiceTo, GrossCents: b.GrossCents,
		LineCount: int32(len(b.Lines)), Payee: b.Payee, Description: b.Description, ReversesID: b.ReversesID, CreatedBy: user, //nolint:gosec // A few lines.
		ReceiptID: b.ReceiptID,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("store the booking: %w", err)
	}
	if n == 0 {
		return uuid.Nil, errReversed
	}
	recorded := make([]map[string]any, len(b.Lines))
	for i, l := range b.Lines {
		lineID, err := newID()
		if err != nil {
			return uuid.Nil, err
		}
		err = q.InsertBookingLine(ctx, sqlcgen.InsertBookingLineParams{
			ID: lineID, BusinessID: businessID, BookingID: id, Position: int32(i) + 1, Description: l.Description, Category: l.Category, //nolint:gosec // A few lines.
			VatRatePermyriad: l.VATRatePermyriad, NetCents: l.NetCents, VatCents: l.VATCents, GrossCents: l.GrossCents,
		})
		if err != nil {
			return uuid.Nil, fmt.Errorf("store a line of the booking: %w", err)
		}
		recorded[i] = map[string]any{"category": l.Category, "vat_rate_permyriad": l.VATRatePermyriad, "gross_cents": l.GrossCents}
	}
	changes := map[string]any{
		"payment_date": day(b.PaymentDate), "gross_cents": b.GrossCents, "money_account_id": b.MoneyAccountID, "lines": recorded,
	}
	if b.DocumentID != nil {
		changes["document_id"] = *b.DocumentID
	}
	if b.ReversesID != nil {
		changes["reverses_id"] = *b.ReversesID
	}
	if b.ReceiptID != nil {
		changes["receipt_id"] = *b.ReceiptID
	}
	err = audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: action, Entity: "booking", EntityID: id, Changes: changes})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// reversal negates the head and every line of a booking.
func reversal(b Booking) Booking {
	out := b
	out.ReversesID, out.GrossCents = &b.ID, -b.GrossCents
	out.Lines = make([]Line, len(b.Lines))
	for i, l := range b.Lines {
		out.Lines[i] = Line{
			Position: l.Position, Description: l.Description, Category: l.Category, VATRatePermyriad: l.VATRatePermyriad,
			NetCents: -l.NetCents, VATCents: -l.VATCents, GrossCents: -l.GrossCents,
		}
	}
	return out
}

// Booking reads a saved entry with its current receipt.
func (s *Service) Booking(ctx context.Context, businessID, user, id uuid.UUID) (Booking, error) {
	var b Booking
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		b, err = getBooking(ctx, q, businessID, id)
		return err
	})
	return b, err
}

// SetReceipt appends a link while holding the same lock as reversal and closing.
func (s *Service) SetReceipt(ctx context.Context, businessID, user, id uuid.UUID, receipt *uuid.UUID) (Booking, error) {
	var b Booking
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		var err error
		b, err = getBooking(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if b.Reversed || b.ReversesID != nil || b.Kind == KindPayment {
			return conflict(problem.Conflict, "Only active expenses and other income accept receipts")
		}
		if receipt == nil && b.Kind == KindExpense {
			return problem.Invalid("receipt_id", "an expense requires a receipt")
		}
		if receipt != nil {
			if err := usableReceipt(ctx, q, businessID, *receipt); err != nil {
				return err
			}
		}
		if receipt == b.ReceiptID || receipt != nil && b.ReceiptID != nil && *receipt == *b.ReceiptID {
			return nil
		}
		change, err := newID()
		if err != nil {
			return err
		}
		if err := q.ChangeBookingReceipt(ctx, sqlcgen.ChangeBookingReceiptParams{ID: change, BusinessID: businessID, BookingID: id, ReceiptID: receipt, CreatedBy: user}); err != nil {
			return fmt.Errorf("change the receipt: %w", err)
		}
		changes := map[string]any{"old_receipt_id": b.ReceiptID, "receipt_id": receipt}
		b.ReceiptID = receipt
		return audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: "booking.receipt_changed", Entity: "booking", EntityID: id, Changes: changes})
	})
	return b, err
}
