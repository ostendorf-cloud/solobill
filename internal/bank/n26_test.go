// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

const columns = `"Booking Date","Value Date","Partner Name","Partner Iban","Type","Payment Reference","Account Name","Amount (EUR)","Original Amount","Original Currency","Exchange Rate"` + "\n"

// n26 is a made-up export with the rows.
func n26(rows ...string) []byte { return []byte(columns + strings.Join(rows, "\n") + "\n") }

const (
	transfer = `2026-01-15,2026-01-15,Beispiel GmbH,DE02 1203 0000 0000 2020 51,Credit Transfer,RE-20260001,Main,100.00,,,`
	card     = `2026-01-16,2026-01-17,Muster Markt,,Presentment,,Main,-12.5,,,`
	foreign  = `2026-01-18,,Sample Shop,,Presentment,"Order 7, books",Main,-9.21,-10.00,USD,0.921`
)

func TestN26(t *testing.T) {
	t.Parallel()
	got, err := read(t, append([]byte("\xef\xbb\xbf"), n26(transfer, card, foreign, `2026-01-19,,Zero,,Presentment,,Main,0.00,,,`)...))
	if err != nil {
		t.Fatal(err)
	}
	day15, day17 := date("2026-01-15"), date("2026-01-17")
	want := []bank.Transaction{
		{
			BookingDate: day15, ValueDate: &day15, AmountCents: 10000, CounterpartyName: "Beispiel GmbH",
			CounterpartyIdentifier: other, Purpose: "RE-20260001", BankCode: "Credit Transfer",
		},
		{BookingDate: date("2026-01-16"), ValueDate: &day17, AmountCents: -1250, CounterpartyName: "Muster Markt", BankCode: "Presentment"},
		{BookingDate: date("2026-01-18"), AmountCents: -921, CounterpartyName: "Sample Shop", Purpose: "Order 7, books", BankCode: "Presentment"},
	}
	if diff := cmp.Diff(want, got.Transactions, ignore); diff != "" {
		t.Error(diff)
	}
	if got.Source != bank.SourceN26 || got.Skipped != 1 || got.AccountIdentifier != "" || got.Opening != nil || got.Closing != nil {
		t.Errorf("got %s, %d skipped, %q, %v %v", got.Source, got.Skipped, got.AccountIdentifier, got.Opening, got.Closing)
	}
}

func TestN26ColumnsInAnyOrder(t *testing.T) {
	t.Parallel()
	got, err := read(t, []byte("Amount (EUR),Booking Date,Value Date,Partner Name,Partner Iban,Type,Payment Reference,Account Name,Original Amount,Original Currency,Exchange Rate\n5,2026-01-02,,A,,T,P,M,,,\n"))
	if err != nil || len(got.Transactions) != 1 || got.Transactions[0].AmountCents != 500 || got.Transactions[0].Purpose != "P" {
		t.Errorf("%v %+v", err, got.Transactions)
	}
}

// fields are "code field" of the errors of an answer.
func fields(err error) []string {
	var p *problem.Error
	out := []string{}
	if errors.As(err, &p) {
		for _, f := range p.Fields {
			out = append(out, f.Code+" "+f.Field)
		}
	}
	return out
}

func TestN26Columns(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		header string
		want   []string
	}{
		"renamed":  {strings.Replace(columns, "Partner Name", "Payee", 1), []string{"invalid Payee", "required Partner Name"}},
		"missing":  {strings.Replace(columns, `,"Exchange Rate"`, "", 1), []string{"required Exchange Rate"}},
		"repeated": {strings.Replace(columns, `"Type"`, `"Type","Type"`, 1), []string{"invalid Type"}},
		"a long name with a control character": {
			strings.Replace(columns, `"Exchange Rate"`, `"Exchange Rate","`+"\x1b"+strings.Repeat("x", 80)+`"`, 1),
			[]string{"invalid " + strings.Repeat("x", 60)},
		},
	} {
		_, err := read(t, []byte(tc.header))
		if code(err) != problem.BankFileColumns || !slices.Equal(fields(err), tc.want) {
			t.Errorf("%s: %v %q", name, err, fields(err))
		}
	}
	// At most 20 unknown names, and the 11 that are missing.
	_, err := read(t, []byte(strings.Repeat("x,", 100)+"x\n"))
	if n := len(fields(err)); n != 31 {
		t.Errorf("%d fields", n)
	}
}

func TestN26Refused(t *testing.T) {
	t.Parallel()
	whole := string(n26(transfer, card))
	for name, tc := range map[string]struct {
		data []byte
		code string
		row  []string
	}{
		"a broken date":   {n26(transfer, strings.Replace(card, "2026-01-16", "16.01.2026", 1)), problem.BankFileUnreadable, []string{"invalid rows[3]"}},
		"a comma amount":  {n26(strings.Replace(transfer, "100.00", `"100,00"`, 1)), problem.BankFileUnreadable, []string{"invalid rows[2]"}},
		"no amount":       {n26(strings.Replace(transfer, "100.00", "", 1)), problem.BankFileUnreadable, []string{"invalid rows[2]"}},
		"a broken value":  {n26(strings.Replace(card, "2026-01-17", "soon", 1)), problem.BankFileUnreadable, []string{"invalid rows[2]"}},
		"cut off":         {[]byte(whole[:len(whole)-12]), problem.BankFileUnreadable, []string{"invalid rows[3]"}},
		"an open quote":   {n26(`2026-01-15,"`), problem.BankFileUnreadable, []string{"invalid rows[2]"}},
		"not UTF-8":       {n26(strings.Replace(card, "Markt", "M\xe4rkt", 1)), problem.BankFileUnreadable, []string{}},
		"a ZIP file":      {[]byte("PK\x03\x04\x00\x00"), problem.BankFileUnreadable, []string{}},
		"only white text": {[]byte("\n\n"), problem.BankFileUnreadable, []string{}},
		"too many rows":   {n26(strings.Split(strings.Repeat(card+"\n", bank.MaxTransactions+1), "\n")...), problem.TooLarge, []string{}},
	} {
		_, err := read(t, tc.data)
		if code(err) != tc.code || !slices.Equal(fields(err), tc.row) {
			t.Errorf("%s: %v %q", name, err, fields(err))
		}
	}
}

// A line is split into all its fields before the header or the number of columns is looked at, so a
// file with very many commas is refused before that.
func TestN26Commas(t *testing.T) {
	t.Parallel()
	const limit = 200000
	for name, tc := range map[string]struct {
		data []byte
		code string
	}{
		"a header at the limit": {[]byte(strings.Repeat(",", limit) + "\n"), problem.BankFileColumns},
		"a header above it":     {[]byte(strings.Repeat(",", limit+1) + "\n"), problem.BankFileUnreadable},
		"a row above it":        {n26(strings.Repeat(",", limit)), problem.BankFileUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := read(t, tc.data)
			if code(err) != tc.code || (tc.code == problem.BankFileUnreadable && len(fields(err)) != 0) {
				t.Errorf("%s with %d fields", code(err), len(fields(err)))
			}
		})
	}
}

func FuzzN26(f *testing.F) {
	f.Add(n26(transfer, card, foreign))
	f.Add([]byte("a,b\n\"c"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, err := read(t, data)
		refusal(t, err)
		_, err = read(t, append([]byte(columns), data...))
		refusal(t, err)
	})
}
