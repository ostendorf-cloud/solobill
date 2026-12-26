// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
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
	if diff := cmp.Diff(want, shown(got)); diff != "" {
		t.Error(diff)
	}
	// The proposed amount is the smaller of the open amount and the rest.
	if got[1].AmountCents != 1000 || got[5].AmountCents != 1000 {
		t.Errorf("amounts %d %d", got[1].AmountCents, got[5].AmountCents)
	}
	// Money that went out meets refunds only.
	out := bank.Rank(transaction(-1000, "Beispiel", ""), invoices, nil)
	if diff := cmp.Diff([]string{"refund amount,name"}, shown(out)); diff != "" {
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
