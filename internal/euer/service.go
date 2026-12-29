// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

const (
	maxAmount = 1_000_000_000_000
	maxText   = 500
	// The window around the turn of the year: from 22 December to 10 January.
	windowFirstDay = 22
	windowLastDay  = 10
)

// Service works on the tax years of the businesses.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// write is tx for a change, with the business locked. What fn reads is the state after the lock.
func (s *Service) write(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	return s.tx(ctx, businessID, user, need, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		return fn(q)
	})
}

func (s *Service) today() time.Time { return invoice.Today(s.Now()) }

func conflict(code, title string) error { return problem.New(http.StatusConflict, code, title) }

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("make an id: %w", err)
	}
	return id, nil
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func checkYear(field string, year int) error {
	if year < 2000 || year > 2999 {
		return problem.Invalid(field, "not a year of this century")
	}
	return nil
}

// Statement is the statement of a year.
type Statement struct {
	Figures FiguresV1
	// ClosedAt is set for a closed year, whose figures are the stored ones.
	ClosedAt *time.Time
}

// Statement returns the stored figures of a closed year, and computes those of an open one.
func (s *Service) Statement(ctx context.Context, businessID, user uuid.UUID, year int) (Statement, error) {
	var out Statement
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		closing, closed, err := openClosing(ctx, q, businessID, year)
		if err != nil {
			return err
		}
		if closed {
			out.ClosedAt = &closing.CreatedAt
			out.Figures, err = Decode(closing.Figures)
			return err
		}
		out.Figures, err = Compute(ctx, q, businessID, year)
		return err
	})
	return out, err
}

// Entry is one booking line behind a sum. The amount is what it adds to the sum.
type Entry struct {
	ID, BookingID    uuid.UUID
	Kind             string
	PaymentDate      time.Time
	Description      string
	DocumentID       *uuid.UUID
	DocumentNumber   *string
	Reversal         bool
	Category         string
	VATRatePermyriad int32
	AmountCents      int64
}

// entrySource says which lines are behind a key, and how much of each counts.
func entrySource(key string) (categories []string, withVAT bool, amount func(net, vat int64) int64, ok bool) {
	ofKind := func(kinds ...category.Kind) []string {
		out := []string{}
		for _, c := range category.All() {
			if slices.Contains(kinds, c.Kind) {
				out = append(out, c.Key)
			}
		}
		return out
	}
	switch key {
	case category.VATReceived:
		return ofKind(category.Income), true, func(_, vat int64) int64 { return vat }, true
	case category.InputVAT:
		return ofKind(category.Expense, category.Asset), true, func(_, vat int64) int64 { return -vat }, true
	}
	c, found := category.Find(key)
	switch {
	case found && c.Kind == category.Income:
		return []string{key}, false, func(net, _ int64) int64 { return net }, true
	case found && c.Kind == category.Expense:
		return []string{key}, false, func(net, _ int64) int64 { return -net }, true
	default:
		return nil, false, nil, false
	}
}

// Entries returns up to limit booking lines behind a key in a year older than before, the newest
// first. The amounts behind a key of the register or an entry by hand are read elsewhere.
func (s *Service) Entries(ctx context.Context, businessID, user uuid.UUID, year int, key string, before uuid.UUID, limit int32) ([]Entry, error) {
	if err := checkYear("year", year); err != nil {
		return nil, err
	}
	categories, withVAT, amount, ok := entrySource(key)
	if !ok {
		return nil, problem.Invalid("category", "no booking holds this category")
	}
	var out []Entry
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListTaxYearEntries(ctx, sqlcgen.ListTaxYearEntriesParams{
			BusinessID: businessID, TaxYear: int32(year), Categories: categories, WithVat: withVAT, Before: before, MaxRows: limit, //nolint:gosec // A year.
		})
		if err != nil {
			return fmt.Errorf("list the entries of the year: %w", err)
		}
		out = make([]Entry, len(rows))
		for i, r := range rows {
			out[i] = Entry{
				ID: r.ID, BookingID: r.BookingID, Kind: r.Kind, PaymentDate: r.PaymentDate, Description: r.Description,
				DocumentID: r.DocumentID, DocumentNumber: r.DisplayNumber, Reversal: r.ReversesID != nil,
				Category: r.Category, VATRatePermyriad: r.VatRatePermyriad, AmountCents: amount(r.NetCents, r.VatCents),
			}
		}
		return nil
	})
	return out, err
}

// TurnEntry is a booking near the turn of a year.
type TurnEntry struct {
	ID             uuid.UUID
	Kind           string
	PaymentDate    time.Time
	Description    string
	GrossCents     int64
	DocumentID     *uuid.UUID
	DocumentNumber *string
	// TaxYear is the year the booking counts in.
	TaxYear int
	// Reviewed says that a person assigned the booking to a year, be it its own.
	Reviewed bool
}

// NeighborYear is the other year a booking of a payment date can be assigned to. It is false
// outside the window.
func NeighborYear(paid time.Time) (int, bool) {
	switch {
	case paid.Month() == time.December && paid.Day() >= windowFirstDay:
		return paid.Year() + 1, true
	case paid.Month() == time.January && paid.Day() <= windowLastDay:
		return paid.Year() - 1, true
	default:
		return 0, false
	}
}

// windows are the two windows that touch a year.
func windows(year int) (firstFrom, firstTo, secondFrom, secondTo time.Time) {
	return date(year-1, time.December, windowFirstDay), date(year, time.January, windowLastDay),
		date(year, time.December, windowFirstDay), date(year+1, time.January, windowLastDay)
}

func turnEntries(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int, before uuid.UUID, limit int32) ([]TurnEntry, error) {
	p := sqlcgen.ListTurnOfYearBookingsParams{BusinessID: businessID, Before: before, MaxRows: limit}
	p.FirstFrom, p.FirstTo, p.SecondFrom, p.SecondTo = windows(year)
	rows, err := q.ListTurnOfYearBookings(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("list the bookings of the turn of the year: %w", err)
	}
	out := make([]TurnEntry, len(rows))
	for i, r := range rows {
		out[i] = TurnEntry{
			ID: r.ID, Kind: r.Kind, PaymentDate: r.PaymentDate, Description: r.Description, GrossCents: r.GrossCents,
			DocumentID: r.DocumentID, DocumentNumber: r.DisplayNumber, TaxYear: int(r.TaxYear), Reviewed: r.Reviewed,
		}
	}
	return out, nil
}

// TurnOfYear returns up to limit bookings of the windows around a year older than before, the
// newest first.
func (s *Service) TurnOfYear(ctx context.Context, businessID, user uuid.UUID, year int, before uuid.UUID, limit int32) ([]TurnEntry, error) {
	if err := checkYear("year", year); err != nil {
		return nil, err
	}
	var out []TurnEntry
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = turnEntries(ctx, q, businessID, year, before, limit)
		return err
	})
	return out, err
}

// Assign sets the year a booking near the turn of the year counts in: the year of its payment
// date, which marks it as reviewed, or the neighbor year of its window.
func (s *Service) Assign(ctx context.Context, businessID, user, bookingID uuid.UUID, year int) (TurnEntry, error) {
	var out TurnEntry
	if err := checkYear("tax_year", year); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		var err error
		out, err = assign(ctx, q, businessID, user, bookingID, year)
		return err
	})
	return out, err
}

// next is the smallest ID above id.
func next(id uuid.UUID) uuid.UUID {
	for i := len(id) - 1; i >= 0; i-- {
		id[i]++
		if id[i] != 0 {
			break
		}
	}
	return id
}

// ManualKeys are the keys a person enters by hand.
func ManualKeys() []string {
	out := []string{}
	for _, c := range category.All() {
		if c.Kind == category.Manual {
			out = append(out, c.Key)
		}
	}
	return out
}

// ManualAmount is one revision of an amount entered by hand. 0 withdraws the entry.
type ManualAmount struct {
	ID          uuid.UUID
	Key         string
	Revision    int32
	AmountCents int64
	Note        string
	CreatedAt   time.Time
	CreatedBy   string
}

// ManualAmounts returns up to limit revisions of the amounts of a year older than before, the
// newest first.
func (s *Service) ManualAmounts(ctx context.Context, businessID, user uuid.UUID, year int, before uuid.UUID, limit int32) ([]ManualAmount, error) {
	if err := checkYear("year", year); err != nil {
		return nil, err
	}
	var out []ManualAmount
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListManualAmounts(ctx, sqlcgen.ListManualAmountsParams{
			BusinessID: businessID, TaxYear: int32(year), Before: before, MaxRows: limit, //nolint:gosec // A year.
		})
		if err != nil {
			return fmt.Errorf("list the amounts entered by hand: %w", err)
		}
		out = make([]ManualAmount, len(rows))
		for i, r := range rows {
			out[i] = ManualAmount{
				ID: r.ID, Key: r.Key, Revision: r.Revision, AmountCents: r.AmountCents, Note: r.Note,
				CreatedAt: r.CreatedAt, CreatedBy: r.CreatedByName,
			}
		}
		return nil
	})
	return out, err
}

// RecordManualAmount adds a revision of an amount of a year.
func (s *Service) RecordManualAmount(ctx context.Context, businessID, user uuid.UUID, year int, key string, cents int64, note string) (ManualAmount, error) {
	var out ManualAmount
	note = strings.TrimSpace(note)
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	switch {
	case !slices.Contains(ManualKeys(), key):
		return out, problem.Invalid("key", "not a key that is entered by hand")
	case cents < 0 || cents > maxAmount:
		return out, problem.Invalid("amount_cents", fmt.Sprintf("0 to %d", int64(maxAmount)))
	case note == "":
		return out, problem.Invalid("note", "required")
	}
	if err := problem.Text("note", note, maxText); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		revision, err := q.NextManualRevision(ctx, sqlcgen.NextManualRevisionParams{BusinessID: businessID, TaxYear: int32(year), Key: key}) //nolint:gosec // A year.
		if err != nil {
			return fmt.Errorf("number the amount: %w", err)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		created, err := q.InsertManualAmount(ctx, sqlcgen.InsertManualAmountParams{
			ID: id, BusinessID: businessID, TaxYear: int32(year), Key: key, Revision: revision, AmountCents: cents, Note: note, CreatedBy: user, //nolint:gosec // A year.
		})
		if err != nil {
			return fmt.Errorf("store the amount: %w", err)
		}
		member, err := q.GetMember(ctx, sqlcgen.GetMemberParams{BusinessID: businessID, UserID: user})
		if err != nil {
			return fmt.Errorf("read the member: %w", err)
		}
		out = ManualAmount{ID: id, Key: key, Revision: revision, AmountCents: cents, Note: note, CreatedAt: created, CreatedBy: cmp.Or(member.Name, member.Email)}
		return audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "manual_amount.recorded", Entity: "manual_amount", EntityID: id,
			Changes: map[string]any{"tax_year": year, "key": key, "amount_cents": cents, "revision": revision},
		})
	})
	return out, err
}

// AssignIn is Assign inside a transaction of the caller, which has checked the role and locked the
// business.
func (s *Service) AssignIn(ctx context.Context, q *sqlcgen.Queries, businessID, user, bookingID uuid.UUID, year int) (TurnEntry, error) {
	if err := checkYear("tax_year", year); err != nil {
		return TurnEntry{}, err
	}
	return assign(ctx, q, businessID, user, bookingID, year)
}

func assign(ctx context.Context, q *sqlcgen.Queries, businessID, user, bookingID uuid.UUID, year int) (TurnEntry, error) {
	b, err := q.GetBooking(ctx, sqlcgen.GetBookingParams{BusinessID: businessID, ID: bookingID})
	if db.IsNoRows(err) {
		return TurnEntry{}, problem.NotFoundError()
	}
	if err != nil {
		return TurnEntry{}, fmt.Errorf("read the booking: %w", err)
	}
	if b.ReversesID != nil || b.Reversed {
		return TurnEntry{}, conflict(problem.Conflict, "A reversal and a reversed booking are not assigned")
	}
	neighbor, inWindow := NeighborYear(b.PaymentDate)
	if !inWindow {
		return TurnEntry{}, conflict(problem.Conflict, "The booking is not near the turn of the year")
	}
	if year != b.PaymentDate.Year() && year != neighbor {
		return TurnEntry{}, problem.Invalid("tax_year", fmt.Sprintf("%d or %d", min(neighbor, b.PaymentDate.Year()), max(neighbor, b.PaymentDate.Year())))
	}
	revision, err := q.NextAssignmentRevision(ctx, sqlcgen.NextAssignmentRevisionParams{BusinessID: businessID, BookingID: bookingID})
	if err != nil {
		return TurnEntry{}, fmt.Errorf("number the assignment: %w", err)
	}
	id, err := newID()
	if err != nil {
		return TurnEntry{}, err
	}
	err = q.InsertTaxYearAssignment(ctx, sqlcgen.InsertTaxYearAssignmentParams{
		ID: id, BusinessID: businessID, BookingID: bookingID, Revision: revision, TaxYear: int32(year), CreatedBy: user, //nolint:gosec // A year.
	})
	if err != nil {
		return TurnEntry{}, fmt.Errorf("store the assignment: %w", err)
	}
	err = audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: "booking.tax_year_assigned", Entity: "booking", EntityID: bookingID,
		Changes: map[string]any{"tax_year": year},
	})
	if err != nil {
		return TurnEntry{}, err
	}
	// The booking is in the list of the year of its payment date. The cursor is one past it.
	found, err := turnEntries(ctx, q, businessID, b.PaymentDate.Year(), next(bookingID), 1)
	if err != nil {
		return TurnEntry{}, err
	}
	if len(found) != 1 || found[0].ID != bookingID {
		return TurnEntry{}, fmt.Errorf("the assigned booking %s is not in the list", bookingID)
	}
	return found[0], nil
}
