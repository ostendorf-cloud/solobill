// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	gocmp "github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/overview"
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
		leads, err := bank.OpenTransactions{Rows: []bank.Row{row}, Bookings: map[uuid.UUID][]bookkeeping.Booking{row.ID: bookings}}.Leads(t.Context(), invoices)
		if err != nil {
			t.Fatal(err)
		}
		switch first := leads[0].First; {
		case first == nil && len(want) > 0, first != nil && len(want) == 0, first != nil && gocmp.Diff(want[0], *first) != "":
			t.Fatalf("the first of %+v is %+v", want, first)
		}
	}
}

// TestTheWorkDoesNotGrowWithTheProduct compares three times as many transactions and invoices as one
// import may bring. Comparing each pair does not end before the deadline, which then is the error.
func TestTheWorkDoesNotGrowWithTheProduct(t *testing.T) {
	t.Parallel()
	const many = 30_000
	// Real purposes are long.
	const filler = " our thanks for the good work in the last month and we look forward to the next one"
	for shape, tc := range map[string]struct {
		transaction func(n int) bank.Row
		invoice     func(n int) invoice.OpenInvoice
		// want is the invoice that comes first for a transaction, -1 for none.
		want func(n int) int
	}{
		"numbers": {
			func(n int) bank.Row {
				return transaction(1, "", fmt.Sprintf("Invoice RE-2026%05d,", n)+filler)
			},
			func(n int) invoice.OpenInvoice { return open(fmt.Sprintf("RE-2026%05d", n), "", 999) },
			func(n int) int { return n },
		},
		"names that begin the same": {
			func(n int) bank.Row { return transaction(1, fmt.Sprintf("Customer number %05d", n), filler) },
			func(n int) invoice.OpenInvoice { return open("", fmt.Sprintf("Customer number %05d GmbH", n), 999) },
			func(n int) int { return n },
		},
		"one amount of many customers": {
			func(n int) bank.Row { return transaction(999, fmt.Sprintf("Customer number %05d", n), filler) },
			func(n int) invoice.OpenInvoice { return open("", fmt.Sprintf("Customer number %05d GmbH", n), 999) },
			func(n int) int { return n },
		},
		"many amounts of one customer": {
			func(n int) bank.Row { return transaction(int64(n+1), "Customer", filler) },
			func(n int) invoice.OpenInvoice { return open("", "Customer GmbH", int64(n+1)) },
			func(n int) int { return n },
		},
		"one amount of one customer": {
			func(int) bank.Row { return transaction(999, "Customer", filler) },
			func(int) invoice.OpenInvoice { return open("", "Customer GmbH", 999) },
			func(int) int { return 0 },
		},
		"nothing in common": {
			func(n int) bank.Row {
				return transaction(1, fmt.Sprintf("Payer %05d", n), fmt.Sprintf("order %05d", n)+filler)
			},
			func(n int) invoice.OpenInvoice {
				return open(fmt.Sprintf("RE-%05d", n), fmt.Sprintf("Customer %05d", n), 999)
			},
			func(int) int { return -1 },
		},
	} {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			rows, invoices := make([]bank.Row, many), make([]invoice.OpenInvoice, many)
			for n := range many {
				rows[n], invoices[n] = tc.transaction(n), tc.invoice(n)
			}
			leads, err := bank.OpenTransactions{Rows: rows}.Leads(ctx, invoices)
			if err != nil {
				t.Fatal(err)
			}
			for n, l := range leads {
				var want *invoice.OpenInvoice
				if i := tc.want(n); i >= 0 {
					want = &invoices[i]
				}
				if (l.First == nil) != (want == nil) || (want != nil && l.First.Invoice != want) {
					t.Fatalf("transaction %d has %+v, want %+v", n, l.First, want)
				}
			}
		})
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
	for range 2 {
		done, err := bank.Turn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(done)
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
