// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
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
	// minName is the shortest name that says anything.
	minName = 4
	// batch is how many transactions are read at a time.
	batch = 200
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

func suggest(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, t Row, today time.Time) ([]Suggestion, error) {
	if t.State != StateOpen {
		return []Suggestion{}, nil
	}
	var open []invoice.OpenInvoice
	if concernsInvoices(t) {
		var err error
		if open, err = invoice.Open(ctx, q, businessID, today); err != nil {
			return nil, err
		}
	}
	found, err := bookkeeping.Unmatched(ctx, q, businessID, []uuid.UUID{t.ID}, maxDays)
	if err != nil {
		return nil, err
	}
	bookings := found[t.ID]
	if err := bookkeeping.WithLines(ctx, q, businessID, bookings); err != nil {
		return nil, err
	}
	out := []Suggestion{}
	for _, r := range rank(t, prepare(open), bookings) {
		out = append(out, r.Suggestion)
	}
	return out, nil
}

// Lead is an open transaction with the suggestion that is first for its rest.
type Lead struct {
	Row
	// First is nil for a transaction without a suggestion. Its booking has no lines.
	First *Suggestion
	// place is the rank of First, the best one 0.
	place int
}

// Leads returns every open transaction of a business, the newest first, with its first suggestion.
// The invoices are those of invoice.Open. It reads inside the transaction of the caller.
func Leads(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, open []invoice.OpenInvoice) ([]Lead, error) {
	rows, err := openRows(ctx, q, businessID)
	if err != nil {
		return nil, err
	}
	return lead(ctx, q, businessID, rows, open)
}

func openRows(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID) ([]Row, error) {
	out := []Row{}
	before := uuid.Max
	for {
		rows, err := q.ListBankTransactions(ctx, sqlcgen.ListBankTransactionsParams{BusinessID: businessID, State: StateOpen, Before: before, MaxRows: batch})
		if err != nil {
			return nil, fmt.Errorf("list the open bank transactions: %w", err)
		}
		for _, r := range rows {
			out = append(out, row(sqlcgen.GetBankTransactionRow(r)))
		}
		if len(rows) < batch {
			return out, nil
		}
		before = rows[len(rows)-1].ID
	}
}

func lead(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, rows []Row, open []invoice.OpenInvoice) ([]Lead, error) {
	out := make([]Lead, 0, len(rows))
	candidates := prepare(open)
	for part := range slices.Chunk(rows, batch) {
		ids := make([]uuid.UUID, len(part))
		for i, t := range part {
			ids[i] = t.ID
		}
		bookings, err := bookkeeping.Unmatched(ctx, q, businessID, ids, maxDays)
		if err != nil {
			return nil, err
		}
		for _, t := range part {
			l := Lead{Row: t}
			if found := rank(t, candidates, bookings[t.ID]); len(found) > 0 {
				l.First, l.place = &found[0].Suggestion, found[0].place
			}
			out = append(out, l)
		}
	}
	return out, nil
}

// SuggestedPayments names, for each invoice to be paid, the open transaction whose first suggestion
// it is. Of several the one with the better reason wins, then the newest. It is an
// invoice.PaymentFinder.
func SuggestedPayments(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, today time.Time) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := openRows(ctx, q, businessID)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(t Row) bool { return t.RestCents < 0 || !concernsInvoices(t) })
	if len(rows) == 0 {
		return map[uuid.UUID]uuid.UUID{}, nil
	}
	open, err := invoice.Open(ctx, q, businessID, today)
	if err != nil {
		return nil, err
	}
	leads, err := lead(ctx, q, businessID, rows, open)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(leads, func(a, b Lead) int { return cmp.Compare(a.place, b.place) })
	out := map[uuid.UUID]uuid.UUID{}
	for _, l := range leads {
		if l.First == nil || l.First.Invoice == nil {
			continue
		}
		if _, ok := out[l.First.Invoice.ID]; !ok {
			out[l.First.Invoice.ID] = l.ID
		}
	}
	return out, nil
}

// concernsInvoices reports whether the rest of a transaction can belong to an invoice. Money that
// came in pays invoices, money that went out refunds them. A rest of the other sign, such as a fee
// that is not booked yet, belongs to none.
func concernsInvoices(t Row) bool { return (t.RestCents > 0) == (t.AmountCents > 0) }

// candidate is an open invoice with its texts prepared once for all the transactions.
type candidate struct {
	*invoice.OpenInvoice
	numbers [][]letter
	name    string
}

func prepare(open []invoice.OpenInvoice) []candidate {
	out := make([]candidate, len(open))
	for i := range open {
		out[i] = candidate{OpenInvoice: &open[i], name: plain(open[i].CustomerName)}
		for _, n := range open[i].Numbers {
			out[i].numbers = append(out[i].numbers, numberLetters(n))
		}
	}
	return out
}

type ranked struct {
	place int
	Suggestion
}

// rank orders the candidates: number with amount, number, booking with the same amount, amount with
// name, amount, name. An invoice without a reason is no suggestion.
func rank(t Row, open []candidate, bookings []bookkeeping.Booking) []ranked {
	found := []ranked{}
	for i := range bookings {
		found = append(found, ranked{place: 2, Suggestion: Suggestion{
			Reasons: []string{ReasonAmount}, AmountCents: bookings[i].GrossCents, Booking: &bookings[i],
		}})
	}
	if !concernsInvoices(t) {
		open = nil
	}
	rest := t.RestCents
	sign := int64(1)
	if rest < 0 {
		rest, sign = -rest, -1
	}
	other, purpose := plain(t.CounterpartyName), letters(t.Purpose)
	for i := range open {
		amount := sign * open[i].OpenCents
		if amount <= 0 {
			continue
		}
		number := slices.ContainsFunc(open[i].numbers, func(n []letter) bool { return names(purpose, n) })
		exact := amount == rest
		name := sameName(open[i].name, other)
		reasons := []string{}
		if number {
			reasons = append(reasons, ReasonNumber)
		}
		if exact {
			reasons = append(reasons, ReasonAmount)
		}
		if name {
			reasons = append(reasons, ReasonName)
		}
		var place int
		switch {
		case number && exact:
			place = 0
		case number:
			place = 1
		case exact && name:
			place = 3
		case exact:
			place = 4
		case name:
			place = 5
		default:
			continue
		}
		found = append(found, ranked{place: place, Suggestion: Suggestion{Reasons: reasons, AmountCents: min(amount, rest), Invoice: open[i].OpenInvoice}})
	}
	slices.SortStableFunc(found, func(a, b ranked) int { return cmp.Compare(a.place, b.place) })
	return found[:min(len(found), maxSuggestions)]
}

// letter is a letter or digit of a text in one case, with how many other characters are before it.
type letter struct {
	r   rune
	gap int
}

// letters prepares a text once for all the numbers that are searched in it.
func letters(text string) []letter {
	out, gap := []letter{}, 0
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			gap++
			continue
		}
		out = append(out, letter{r: unicode.ToLower(unicode.ToUpper(r)), gap: gap})
		gap = 0
	}
	return out
}

// numberLetters prepares the number of a document for names.
func numberLetters(number string) []letter {
	return slices.DeleteFunc(letters(number), func(l letter) bool { return !unicode.IsLetter(l.r) && !unicode.IsDigit(l.r) })
}

// names reports whether the prepared number of a document is in a text: without case, with
// separators between its characters, and with no letter or digit right before or after it.
func names(text, want []letter) bool {
	if len(want) == 0 {
		return false
	}
	apart := func(i int) bool { return i == 0 || i == len(text) || text[i].gap > 0 }
	for start := 0; start+len(want) <= len(text); start++ {
		if apart(start) && apart(start+len(want)) && spells(text[start:start+len(want)], want) {
			return true
		}
	}
	return false
}

// spells reports whether the letters are the wanted ones, at most 3 separators between two.
func spells(text, want []letter) bool {
	for i := range want {
		if text[i].r != want[i].r || (i > 0 && text[i].gap > 3) {
			return false
		}
	}
	return true
}

// plain is a name in small letters without punctuation, its words separated by one space.
func plain(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(words, " ")
}

// sameName reports whether one plain name holds the other one.
func sameName(a, b string) bool {
	if len([]rune(a)) > len([]rune(b)) {
		a, b = b, a
	}
	return len([]rune(a)) >= minName && strings.Contains(b, a)
}
