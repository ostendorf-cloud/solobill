// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"cmp"
	"context"
	"regexp"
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
	// Money that came in pays invoices, money that went out refunds them. A rest of the other
	// sign, such as a fee that is not booked yet, belongs to no invoice.
	var open []invoice.OpenInvoice
	if (t.RestCents > 0) == (t.AmountCents > 0) {
		var err error
		if open, err = invoice.Open(ctx, q, businessID, today); err != nil {
			return nil, err
		}
	}
	bookings, err := bookkeeping.Unmatched(ctx, q, sqlcgen.ListUnmatchedBookingsParams{
		BusinessID: businessID, MoneyAccountID: t.MoneyAccountID, GrossCents: t.RestCents,
		FirstDay: t.BookingDate.AddDate(0, 0, -maxDays), LastDay: t.BookingDate.AddDate(0, 0, maxDays), Day: t.BookingDate,
	})
	if err != nil {
		return nil, err
	}
	return rank(t, open, bookings), nil
}

// rank orders the candidates: number with amount, number, booking with the same amount, amount with
// name, amount, name. An invoice without a reason is no suggestion.
func rank(t Row, open []invoice.OpenInvoice, bookings []bookkeeping.Booking) []Suggestion {
	type ranked struct {
		place int
		Suggestion
	}
	found := []ranked{}
	for i := range bookings {
		found = append(found, ranked{place: 2, Suggestion: Suggestion{
			Reasons: []string{ReasonAmount}, AmountCents: bookings[i].GrossCents, Booking: &bookings[i],
		}})
	}
	rest := t.RestCents
	sign := int64(1)
	if rest < 0 {
		rest, sign = -rest, -1
	}
	other := plain(t.CounterpartyName)
	for i := range open {
		amount := sign * open[i].OpenCents
		if amount <= 0 {
			continue
		}
		number := slices.ContainsFunc(open[i].Numbers, func(n string) bool { return names(t.Purpose, n) })
		exact := amount == rest
		name := sameName(plain(open[i].CustomerName), other)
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
		found = append(found, ranked{place: place, Suggestion: Suggestion{Reasons: reasons, AmountCents: min(amount, rest), Invoice: &open[i]}})
	}
	slices.SortStableFunc(found, func(a, b ranked) int { return cmp.Compare(a.place, b.place) })
	out := make([]Suggestion, 0, maxSuggestions)
	for _, f := range found[:min(len(found), maxSuggestions)] {
		out = append(out, f.Suggestion)
	}
	return out
}

// names reports whether the number of a document is in a text: without case, with separators
// between its characters, and with no letter or digit right before or after it.
func names(text, number string) bool {
	parts := []string{}
	for _, r := range number {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			parts = append(parts, regexp.QuoteMeta(string(r)))
		}
	}
	if len(parts) == 0 {
		return false
	}
	pattern := `(?i)(^|[^\p{L}\p{N}])` + strings.Join(parts, `[^\p{L}\p{N}]{0,3}`) + `($|[^\p{L}\p{N}])`
	found, err := regexp.MatchString(pattern, text)
	return err == nil && found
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
