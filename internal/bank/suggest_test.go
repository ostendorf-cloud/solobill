// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	gocmp "github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/overview"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

func transaction(cents int64, name, purpose string) bank.Row {
	return bank.Row{
		Transaction: bank.Transaction{AmountCents: cents, CounterpartyName: name, Purpose: purpose},
		RestCents:   cents, State: bank.StateOpen,
	}
}

func open(number, customer string, cents int64, more ...string) invoice.OpenInvoice {
	return invoice.OpenInvoice{Number: number, CustomerName: customer, OpenCents: cents, Numbers: append([]string{number}, more...)}
}

// shown is "number reasons amount" of each suggestion.
func shown(found []bank.Suggestion) []string {
	out := []string{}
	for _, s := range found {
		name := "booking"
		if s.Invoice != nil {
			name = s.Invoice.Number
		}
		out = append(out, name+" "+strings.Join(s.Reasons, ","))
	}
	return out
}

func TestNumbersInThePurpose(t *testing.T) {
	t.Parallel()
	for purpose, want := range map[string]bool{
		"RE-20260001":            true,
		"re 2026 0001":           true,
		"Zahlung RE2026/0001.":   true,
		"KORREKTUR RE-20260007":  true,
		"RE-202600011":           false,
		"XRE-20260001":           false,
		"RE-2026":                false,
		"20260001":               false,
		"R E - 2 0 2 6 0 0 0 1 ": true,
		"RE   20260001":          true,
		"RE    20260001":         false,
		"RE-20260001²":           false,
		"ARE 1, RE-20260001":     true,
	} {
		got := bank.Rank(transaction(1, "", purpose), []invoice.OpenInvoice{open("RE-20260001", "", 999, "RE-20260007")}, nil)
		if (len(got) == 1) != want {
			t.Errorf("%q: %v", purpose, shown(got))
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		customer, other string
		want            bool
	}{
		{"Beispiel GmbH", "BEISPIEL GMBH", true},
		{"Beispiel", "Beispiel GmbH & Co. KG", true},
		{"Erika Muster IT", "Erika Muster", true},
		{"Abc", "Abc GmbH", false},
		{"Beispiel GmbH", "", false},
		{"Muster", "Beispiel", false},
	} {
		got := bank.Rank(transaction(1, tc.other, ""), []invoice.OpenInvoice{open("1", tc.customer, 999)}, nil)
		if (len(got) == 1) != tc.want {
			t.Errorf("%q and %q: %v", tc.customer, tc.other, shown(got))
		}
	}
}

func TestOrderOfSuggestions(t *testing.T) {
	t.Parallel()
	invoices := []invoice.OpenInvoice{
		open("N", "Beispiel", 5000),
		open("A", "Other", 1000),
		open("AN", "Beispiel", 1000),
		open("NR", "Other", 7000),
		open("NRA", "Other", 1000),
		open("none", "Other", 3000),
		open("refund", "Beispiel", -1000),
	}
	got := bank.Rank(transaction(1000, "Beispiel", "NR NRA"), invoices, []bookkeeping.Booking{{GrossCents: 1000}})
	want := []string{"NRA number,amount", "NR number", "booking amount", "AN amount,name", "A amount", "N name"}
	if diff := gocmp.Diff(want, shown(got)); diff != "" {
		t.Error(diff)
	}
	// The proposed amount is the smaller of the open amount and the rest.
	if got[1].AmountCents != 1000 || got[5].AmountCents != 1000 {
		t.Errorf("amounts %d %d", got[1].AmountCents, got[5].AmountCents)
	}
	// Money that went out meets refunds only.
	out := bank.Rank(transaction(-1000, "Beispiel", ""), invoices, nil)
	if diff := gocmp.Diff([]string{"refund amount,name"}, shown(out)); diff != "" {
		t.Error(diff)
	}
	many := []invoice.OpenInvoice{}
	for range 15 {
		many = append(many, open("x", "", 1000))
	}
	if n := len(bank.Rank(transaction(1000, "", ""), many, nil)); n != 10 {
		t.Errorf("%d suggestions", n)
	}
}

// TestAnInvoiceRanksTheSameAmongOthers compares the lookup among many invoices with the answer for
// each invoice alone, which no other invoice can change.
func TestAnInvoiceRanksTheSameAmongOthers(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // The same data in every run.
	pick := func(from ...string) string { return from[random.IntN(len(from))] }
	name := func() string {
		return strings.TrimSpace(pick("", "Muster", "Mustermann", "Übergröße", "abc") + pick("", " ", "-") + pick("", "GmbH", "Muster", "1", "12"))
	}
	number := func() string {
		return pick("RE-", "re", "", "²") + pick("1", "12", "2026 1", "2026-12") + pick("", "", "/1")
	}
	places := map[string]int{"number,amount": 0, "number,amount,name": 0, "number": 1, "number,name": 1, "booking": 2, "amount,name": 3, "amount": 4, "name": 5}
	for range 3000 {
		invoices := []invoice.OpenInvoice{}
		for n := range random.IntN(25) {
			i := open(number(), name(), []int64{100, 200, 300, -100, -200}[random.IntN(5)], number())
			i.ID = uuid.UUID{byte(n + 1)}
			invoices = append(invoices, i)
		}
		row := transaction([]int64{100, 200, -100}[random.IntN(3)], name(), pick("", "x ", "x")+number()+pick("", " ", ", ", "    ")+number())
		bookings := make([]bookkeeping.Booking, random.IntN(3))
		for n := range bookings {
			bookings[n] = bookkeeping.Booking{ID: uuid.UUID{byte(9 - n)}, GrossCents: row.RestCents}
		}

		type placed struct {
			place int
			bank.Suggestion
		}
		alone := []placed{}
		for _, s := range bank.Rank(row, nil, bookings) {
			alone = append(alone, placed{places["booking"], s})
		}
		for _, i := range invoices {
			for _, s := range bank.Rank(row, []invoice.OpenInvoice{i}, nil) {
				alone = append(alone, placed{places[strings.Join(s.Reasons, ",")], s})
			}
		}
		slices.SortStableFunc(alone, func(a, b placed) int { return cmp.Compare(a.place, b.place) })
		want := []bank.Suggestion{}
		for _, p := range alone[:min(len(alone), 10)] {
			want = append(want, p.Suggestion)
		}
		if diff := gocmp.Diff(want, bank.Rank(row, invoices, bookings)); diff != "" {
			t.Fatalf("%+v among %+v (-alone +together):\n%s", row, invoices, diff)
		}
		leads, err := bank.OpenTransactions{Rows: []bank.Row{row}, Bookings: bookings}.Leads(t.Context(), invoices)
		if err != nil {
			t.Fatal(err)
		}
		switch first := leads[0].First; {
		case first == nil && len(want) > 0, first != nil && len(want) == 0, first != nil && gocmp.Diff(want[0], *first) != "":
			t.Fatalf("the first of %+v is %+v", want, first)
		}
	}
}

// shape is transactions and invoices that a comparison of each pair would be slow for.
type shape struct {
	transaction func(n int) bank.Row
	invoice     func(n int) invoice.OpenInvoice
	// booking is nil for a shape without bookings.
	booking func(n int) bookkeeping.Booking
	// want is the invoice that comes first for a transaction, -1 for none.
	want func(n int) int
	// many is how many of both there are, 30,000 when it is 0.
	many int
}

// filler makes a purpose as long as real ones.
const filler = " our thanks for the good work in the last month and we look forward to the next one"

// beginning is the same long beginning of many names. No part of 10 letters is in it twice.
const beginning = "association of the friends and sponsors of the public library, the open air theater and " +
	"the botanical garden in the old harbor quarter, registered office next to the town hall bridge"

var shapes = map[string]shape{
	"numbers": {
		transaction: func(n int) bank.Row {
			return transaction(1, "", fmt.Sprintf("Invoice RE-2026%05d,", n)+filler)
		},
		invoice: func(n int) invoice.OpenInvoice { return open(fmt.Sprintf("RE-2026%05d", n), "", 999) },
		want:    func(n int) int { return n },
	},
	"names that begin the same": {
		transaction: func(n int) bank.Row { return transaction(1, fmt.Sprintf("Customer number %05d", n), filler) },
		invoice:     func(n int) invoice.OpenInvoice { return open("", fmt.Sprintf("Customer number %05d GmbH", n), 999) },
		want:        func(n int) int { return n },
	},
	"one amount of many customers": {
		transaction: func(n int) bank.Row { return transaction(999, fmt.Sprintf("Customer number %05d", n), filler) },
		invoice:     func(n int) invoice.OpenInvoice { return open("", fmt.Sprintf("Customer number %05d GmbH", n), 999) },
		want:        func(n int) int { return n },
	},
	"many amounts of one customer": {
		transaction: func(n int) bank.Row { return transaction(int64(n+1), "Customer", filler) },
		invoice:     func(n int) invoice.OpenInvoice { return open("", "Customer GmbH", int64(n+1)) },
		want:        func(n int) int { return n },
	},
	"one amount of one customer": {
		transaction: func(int) bank.Row { return transaction(999, "Customer", filler) },
		invoice:     func(int) invoice.OpenInvoice { return open("", "Customer GmbH", 999) },
		want:        func(int) int { return 0 },
	},
	"nothing in common": {
		transaction: func(n int) bank.Row {
			return transaction(1, fmt.Sprintf("Payer %05d", n), fmt.Sprintf("order %05d", n)+filler)
		},
		invoice: func(n int) invoice.OpenInvoice {
			return open(fmt.Sprintf("RE-%05d", n), fmt.Sprintf("Customer %05d", n), 999)
		},
		want: func(int) int { return -1 },
	},
	"payers with more than the name of the customer": {
		transaction: func(n int) bank.Row { return transaction(1, fmt.Sprintf("Anna %05d", n), filler) },
		invoice:     func(n int) invoice.OpenInvoice { return open("", "Anna", int64(n+2)) },
		want:        func(int) int { return 0 },
	},
	"payers with different parts of one long beginning": {
		transaction: func(n int) bank.Row {
			start, length := n%80, 10+n/80%90
			return transaction(1, beginning[start:start+length], filler)
		},
		invoice: func(n int) invoice.OpenInvoice { return open("", fmt.Sprintf("%s %05d", beginning, n), 999) },
		want:    func(int) int { return 0 },
		many:    10_000,
	},
	"amount and name of different invoices": {
		transaction: func(int) bank.Row { return transaction(999, "Customer", filler) },
		invoice: func(n int) invoice.OpenInvoice {
			if n%2 == 0 {
				return open("", "Customer", int64(n+1000))
			}
			return open("", fmt.Sprintf("Other %05d", n), 999)
		},
		want: func(int) int { return 1 },
		many: 80_000,
	},
	"one number in many spellings that is named often": {
		transaction: func(int) bank.Row { return transaction(1, "", strings.Repeat("7 ", 500)) },
		invoice: func(n int) invoice.OpenInvoice {
			return open("7"+strings.NewReplacer("0", "-", "1", "/").Replace(fmt.Sprintf("%017b", n)), "", 999)
		},
		want: func(int) int { return 0 },
	},
	"bookings with one amount on near days": {
		transaction: func(n int) bank.Row {
			row := transaction(999, "Customer", filler)
			row.BookingDate = firstDay.AddDate(0, 0, n%20)
			return row
		},
		invoice: func(int) invoice.OpenInvoice { return open("", "Customer", 999) },
		booking: func(n int) bookkeeping.Booking {
			return bookkeeping.Booking{GrossCents: 999, PaymentDate: firstDay.AddDate(0, 0, n%20)}
		},
		want: func(int) int { return -1 },
	},
}

var firstDay = time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC)

func (s shape) make(many int) (bank.OpenTransactions, []invoice.OpenInvoice) {
	in, invoices := bank.OpenTransactions{Rows: make([]bank.Row, many)}, make([]invoice.OpenInvoice, many)
	for n := range many {
		in.Rows[n], invoices[n] = s.transaction(n), s.invoice(n)
		if s.booking != nil {
			in.Bookings = append(in.Bookings, s.booking(n))
		}
	}
	return in, invoices
}

// TestTheNearestBookingIsFirst has bookings around one day, the newest first as the database gives
// them.
func TestTheNearestBookingIsFirst(t *testing.T) {
	t.Parallel()
	account, other := uuid.UUID{1}, uuid.UUID{2}
	booking := func(id byte, account uuid.UUID, cents int64, days int) bookkeeping.Booking {
		return bookkeeping.Booking{ID: uuid.UUID{id}, MoneyAccountID: account, GrossCents: cents, PaymentDate: firstDay.AddDate(0, 0, days)}
	}
	for name, tc := range map[string]struct {
		bookings []bookkeeping.Booking
		// want is the first byte of the ID, 0 for none.
		want byte
	}{
		"no booking":                       {nil, 0},
		"another account":                  {[]bookkeeping.Booking{booking(9, other, 100, 0)}, 0},
		"another amount":                   {[]bookkeeping.Booking{booking(9, account, 101, 0), booking(8, account, -100, 0)}, 0},
		"the last day before":              {[]bookkeeping.Booking{booking(9, account, 100, -10)}, 9},
		"the last day after":               {[]bookkeeping.Booking{booking(9, account, 100, 10)}, 9},
		"too far apart":                    {[]bookkeeping.Booking{booking(9, account, 100, -11), booking(8, account, 100, 11)}, 0},
		"nearer before newer":              {[]bookkeeping.Booking{booking(9, account, 100, 2), booking(8, account, 100, -1)}, 8},
		"the newest of one day":            {[]bookkeeping.Booking{booking(9, account, 100, 1), booking(8, account, 100, 1)}, 9},
		"as far before as after, newer":    {[]bookkeeping.Booking{booking(9, account, 100, -3), booking(8, account, 100, 3)}, 9},
		"as far after as before, newer":    {[]bookkeeping.Booking{booking(9, account, 100, 3), booking(8, account, 100, -3)}, 9},
		"the rest and not the full amount": {[]bookkeeping.Booking{booking(9, account, 150, 0), booking(8, account, 100, 5)}, 8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := transaction(150, "", "")
			row.MoneyAccountID, row.BookingDate, row.RestCents = account, firstDay, 100
			leads, err := bank.OpenTransactions{Rows: []bank.Row{row}, Bookings: tc.bookings}.Leads(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			var got byte
			if leads[0].First != nil {
				got = leads[0].First.Booking.ID[0]
			}
			if got != tc.want {
				t.Errorf("booking %d, want %d", got, tc.want)
			}
		})
	}
}

// TestTheWorkDoesNotGrowWithTheProduct compares more transactions and invoices than one import may
// bring. Comparing each pair does not end before the deadline, which then is the error.
func TestTheWorkDoesNotGrowWithTheProduct(t *testing.T) {
	t.Parallel()
	for name, s := range shapes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			in, invoices := s.make(cmp.Or(s.many, 30_000))
			leads, err := in.Leads(ctx, invoices)
			if err != nil {
				t.Fatal(err)
			}
			for n, l := range leads {
				var want *invoice.OpenInvoice
				if i := s.want(n); i >= 0 {
					want = &invoices[i]
				}
				var got *invoice.OpenInvoice
				if l.First != nil {
					got = l.First.Invoice
				}
				if got != want || (l.First != nil && l.First.Booking != nil) != (s.booking != nil) {
					t.Fatalf("transaction %d has %+v, want %+v", n, l.First, want)
				}
			}
		})
	}
}

// TestTheMemoryDoesNotGrowWithTheProduct counts all that is allocated, which is never less than what
// is held at once. Other tests would count too, so it does not run beside them.
func TestTheMemoryDoesNotGrowWithTheProduct(t *testing.T) {
	for name, s := range shapes {
		t.Run(name, func(t *testing.T) {
			allocated := func(many int) uint64 {
				in, invoices := s.make(many)
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				if _, err := in.Leads(t.Context(), invoices); err != nil {
					t.Fatal(err)
				}
				runtime.ReadMemStats(&after)
				return after.TotalAlloc - before.TotalAlloc
			}
			once, twice := allocated(3500), allocated(7000)
			if twice > 3*once {
				t.Errorf("%d bytes, and %d for twice as many", once, twice)
			}
		})
	}
}

// TestNamesBeyondTheLimit has names that share all their parts and are still different. They use up
// what one request compares, and then only the names stop to count.
func TestNamesBeyondTheLimit(t *testing.T) {
	t.Parallel()
	// name spells a number with two words. Its last word makes the count of "otto" even, or odd.
	name := func(n int, odd bool) string {
		words := []string{}
		for bit := range 16 {
			words = append(words, []string{"anna", "otto"}[n>>bit&1])
			odd = odd != (n>>bit&1 == 1)
		}
		return strings.Join(append(words, map[bool]string{false: "anna", true: "otto"}[odd]), " ")
	}
	const many = 4_000
	rows, invoices := []bank.Row{}, []invoice.OpenInvoice{}
	for n := range many {
		rows = append(rows, transaction(1, name(n, true), ""))
		invoices = append(invoices, open(fmt.Sprintf("RE-%05d", n), name(n, false), 999))
	}
	last := many - 1
	byName := transaction(1, name(last, false), "")
	rows = append(rows, byName, transaction(1, "", invoices[last].Number), transaction(999, name(last, false), ""))
	leads, err := bank.OpenTransactions{Rows: rows}.Leads(t.Context(), invoices)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, l := range leads[many:] {
		if l.First == nil {
			got = append(got, "none")
			continue
		}
		got = append(got, shown([]bank.Suggestion{*l.First})...)
	}
	if diff := gocmp.Diff([]string{"none", "RE-03999 number", "RE-00000 amount"}, got); diff != "" {
		t.Error(diff)
	}
	// The detail of the same transaction still finds the name.
	if diff := gocmp.Diff([]string{"RE-03999 name"}, shown(bank.Rank(byName, invoices, nil))); diff != "" {
		t.Error(diff)
	}
}

func TestTheComparisonEndsWithTheRequest(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (bank.OpenTransactions{Rows: []bank.Row{transaction(1, "", "")}}).Leads(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

// TestOnlySoManyCompareAtOnce has no database, so a request that does not wait for its turn before
// it takes a connection panics.
func TestOnlySoManyCompareAtOnce(t *testing.T) {
	ready := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 2)
	t.Cleanup(func() {
		close(release)
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	})
	for range 2 {
		go func() {
			done <- bank.InTurn(t.Context(), func(context.Context) error {
				ready <- struct{}{}
				<-release
				return nil
			})
		}()
		<-ready
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (&bank.Service{}).SuggestedPayments(ctx, uuid.Nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("payments: %v", err)
	}
	if _, err := (&overview.Service{Now: time.Now}).Read(ctx, uuid.Nil, uuid.Nil, 1, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("overview: %v", err)
	}
}

func TestAComparisonPastTheDeadlineGivesItsPlaceBack(t *testing.T) {
	for name, run := range map[string]func(context.Context, *pgxpool.Pool) error{
		"SuggestedPayments": func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := (&bank.Service{Pool: pool, Now: time.Now}).SuggestedPayments(ctx, uuid.Nil, nil, nil)
			return err
		},
		"overview.Service.Read": func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := (&overview.Service{Pool: pool, Now: time.Now}).Read(ctx, uuid.Nil, uuid.Nil, 1, "")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				config, err := pgxpool.ParseConfig("host=127.0.0.1 sslmode=disable")
				if err != nil {
					t.Fatal(err)
				}
				config.ConnConfig.DialFunc = func(ctx context.Context, _, _ string) (net.Conn, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				}
				pool, err := pgxpool.NewWithConfig(t.Context(), config)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(pool.Close)
				var p *problem.Error
				for range 3 {
					start := time.Now()
					err := run(t.Context(), pool)
					if elapsed := time.Since(start); elapsed != 10*time.Second || !errors.As(err, &p) || p.Status != http.StatusServiceUnavailable || p.Code != problem.Unavailable || p.RetryAfter <= 0 {
						t.Fatalf("after %v: %#v", elapsed, err)
					}
				}
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				if err := run(ctx, pool); !errors.Is(err, context.DeadlineExceeded) || errors.As(err, &p) {
					t.Fatalf("request deadline: %v", err)
				}
			})
		})
	}
}
