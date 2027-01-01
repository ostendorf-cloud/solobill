// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The reasons of a suggestion.
const (
	ReasonNumber = "number"
	ReasonAmount = "amount"
	ReasonName   = "name"
)

const (
	maxSuggestions = 10
	// maxDays is how far the payment date of a booking may be from the day of the bank.
	maxDays = 10
	// openPage is how many open transactions are read at a time.
	openPage = 10_000
)

// Suggestion is an invoice to record a payment or refund for, or a booking to match, for the rest
// of a transaction. It is computed when the transaction is read and never stored.
type Suggestion struct {
	Reasons []string
	// AmountCents is what to book for an invoice, above 0, and the amount of a booking.
	AmountCents int64
	// Invoice or Booking is set.
	Invoice *invoice.OpenInvoice
	Booking *bookkeeping.Booking
}

// comparing bounds how many requests of the process read and compare all open transactions and
// invoices of a business at once. Each one needs a connection while it reads, and pgx may have no
// more than 4 for all businesses.
var comparing = make(chan struct{}, 2)

const compareFor = 10 * time.Second

var errTooLong = errors.New("the comparison of the bank transactions takes too long")

// InTurn must run before opening a transaction so that waiters hold no connection.
// Work must honor the supplied context to release its place on time.
func InTurn(ctx context.Context, work func(context.Context) error) error {
	select {
	case comparing <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait to compare the bank transactions: %w", ctx.Err())
	}
	defer func() { <-comparing }()
	limited, cancel := context.WithTimeoutCause(ctx, compareFor, errTooLong)
	defer cancel()
	err := work(limited)
	if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(limited), errTooLong) {
		late := problem.New(http.StatusServiceUnavailable, problem.Unavailable, "The comparison of the bank transactions takes too long")
		late.RetryAfter = compareFor
		return late
	}
	return err
}

// OpenTransactions is what the suggestions of every open transaction need besides the invoices.
type OpenTransactions struct {
	// Rows are the transactions, the newest first.
	Rows []Row
	// Bookings are those of bookkeeping.UnmatchedOfDays that they may stand for.
	Bookings []bookkeeping.Booking
}

// ReadOpen reads the open transactions of a business inside the transaction of the caller.
func ReadOpen(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID) (OpenTransactions, error) {
	rows, err := openRows(ctx, q, businessID)
	if err != nil {
		return OpenTransactions{}, err
	}
	bookings, err := unmatched(ctx, q, businessID, rows)
	return OpenTransactions{Rows: rows, Bookings: bookings}, err
}

// Lead is an open transaction with the suggestion that is first for its rest.
type Lead struct {
	Row
	// First is nil for a transaction without a suggestion. Its booking has only what
	// bookkeeping.UnmatchedOfDays reads.
	First *Suggestion
}

// Leads returns each transaction with its first suggestion. It compares names only up to maxLetters.
// The invoices are those of invoice.Open. It reads nothing: call it after the transaction of the
// database has ended.
func (o OpenTransactions) Leads(ctx context.Context, open []invoice.OpenInvoice) ([]Lead, error) {
	out := make([]Lead, 0, len(o.Rows))
	candidates, bookings := prepare(open), byDay(o.Bookings)
	for _, t := range o.Rows {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("compare the bank transactions: %w", err)
		}
		l := Lead{Row: t}
		if found := candidates.first(t, bookings.nearest(t)); found != nil {
			l.First = &found.Suggestion
		}
		out = append(out, l)
	}
	return out, nil
}

func openRows(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID) ([]Row, error) {
	out := []Row{}
	before := uuid.Max
	for {
		rows, err := q.ListOpenBankTransactions(ctx, sqlcgen.ListOpenBankTransactionsParams{BusinessID: businessID, Before: before, MaxRows: openPage})
		if err != nil {
			return nil, fmt.Errorf("list the open bank transactions: %w", err)
		}
		for _, r := range rows {
			out = append(out, row(sqlcgen.GetBankTransactionRow(r)))
		}
		if len(rows) < openPage {
			return out, nil
		}
		before = rows[len(rows)-1].ID
	}
}

// unmatched reads the bookings that one of the transactions may stand for.
func unmatched(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, rows []Row) ([]bookkeeping.Booking, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	first, last := rows[0].BookingDate, rows[0].BookingDate
	for _, t := range rows {
		if t.BookingDate.Before(first) {
			first = t.BookingDate
		}
		if t.BookingDate.After(last) {
			last = t.BookingDate
		}
	}
	return bookkeeping.UnmatchedOfDays(ctx, q, businessID, first.AddDate(0, 0, -maxDays), last.AddDate(0, 0, maxDays))
}

// paid is what a booking has in common with the transaction it stands for, and its day.
type paid struct {
	account    uuid.UUID
	cents, day int64
}

// booked holds the newest booking of each account, amount and day.
type booked map[paid]*bookkeeping.Booking

// byDay prepares bookings, the newest first, once for all the transactions.
func byDay(bookings []bookkeeping.Booking) booked {
	out := booked{}
	for i := range bookings {
		b := &bookings[i]
		key := paid{account: b.MoneyAccountID, cents: b.GrossCents, day: day(b.PaymentDate)}
		if out[key] == nil {
			out[key] = b
		}
	}
	return out
}

// nearest returns the first booking of bookkeeping.Unmatched for a transaction, or nil.
func (b booked) nearest(t Row) *bookkeeping.Booking {
	key := paid{account: t.MoneyAccountID, cents: t.RestCents}
	on := day(t.BookingDate)
	for apart := range int64(maxDays + 1) {
		key.day = on - apart
		found := b[key]
		key.day = on + apart
		if after := b[key]; found == nil || (after != nil && bytes.Compare(after.ID[:], found.ID[:]) > 0) {
			found = after
		}
		if found != nil {
			return found
		}
	}
	return nil
}

// day numbers the days. A date of the database is midnight UTC.
func day(date time.Time) int64 { return date.Unix() / (24 * 60 * 60) }

// SuggestedPayments names, for each of the invoices, the open transaction whose first suggestion it
// is. Of several the one with the better reason wins, then the newest. It is an
// invoice.PaymentFinder.
func (s *Service) SuggestedPayments(ctx context.Context, businessID uuid.UUID, allowed business.Check, invoices []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	var result map[uuid.UUID]uuid.UUID
	err := InTurn(ctx, func(ctx context.Context) error {
		var err error
		result, err = s.suggestedPayments(ctx, businessID, allowed, invoices)
		return err
	})
	return result, err
}

func (s *Service) suggestedPayments(ctx context.Context, businessID uuid.UUID, allowed business.Check, invoices []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	var rows []Row
	var open []invoice.OpenInvoice
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		var err error
		if rows, err = openRows(ctx, q, businessID); err != nil {
			return err
		}
		rows = slices.DeleteFunc(rows, func(t Row) bool { return t.RestCents < 0 || !concernsInvoices(t) })
		if len(rows) > 0 {
			open, err = invoice.Open(ctx, q, businessID, invoice.Today(s.Now()))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	payments, err := payments(ctx, rows, open, invoices)
	if err != nil {
		return nil, err
	}
	// A booking with the amount is a better suggestion than an invoice without its number.
	unsure := []Row{}
	for _, p := range payments {
		if p.place > placeBooking {
			unsure = append(unsure, p.Row)
		}
	}
	var bookings []bookkeeping.Booking
	if len(unsure) > 0 {
		err = db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
			if err := allowed(ctx, q); err != nil {
				return err
			}
			var err error
			bookings, err = unmatched(ctx, q, businessID, unsure)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	out, near := map[uuid.UUID]uuid.UUID{}, byDay(bookings)
	for _, p := range payments {
		if p.place > placeBooking && near.nearest(p.Row) != nil {
			continue
		}
		if _, ok := out[p.invoice]; !ok {
			out[p.invoice] = p.ID
		}
	}
	return out, nil
}

// payment is a transaction with the invoice that comes first for it.
type payment struct {
	Row
	invoice uuid.UUID
	place   int
}

// payments returns the transactions for which one of the wanted invoices comes before every other
// open one, the best reason first. It leaves the bookings out.
func payments(ctx context.Context, rows []Row, open []invoice.OpenInvoice, wanted []uuid.UUID) ([]payment, error) {
	out := []payment{}
	want := map[uuid.UUID]bool{}
	for _, id := range wanted {
		want[id] = true
	}
	candidates := prepare(open)
	for _, t := range rows {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("compare the bank transactions: %w", err)
		}
		if found := candidates.first(t, nil); found != nil && want[found.Invoice.ID] {
			out = append(out, payment{Row: t, invoice: found.Invoice.ID, place: found.place})
		}
	}
	slices.SortStableFunc(out, func(a, b payment) int { return cmp.Compare(a.place, b.place) })
	return out, nil
}

// concernsInvoices reports whether the rest of a transaction can belong to an invoice. Money that
// came in pays invoices, money that went out refunds them. A rest of the other sign, such as a fee
// that is not booked yet, belongs to none.
func concernsInvoices(t Row) bool { return (t.RestCents > 0) == (t.AmountCents > 0) }
