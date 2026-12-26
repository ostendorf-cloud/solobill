// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

func booked(day, amount, name string) enablebanking.Transaction {
	return enablebanking.Transaction{
		BookingDate: day, Amount: amount, Currency: "EUR", CounterpartyName: name, Purpose: "p",
		Raw: json.RawMessage(`{"name":"` + name + `"}`),
	}
}

func fetch(entries ...enablebanking.Transaction) bank.Fetch {
	return bank.Fetch{IBAN: "DE89 3704 0044 0532 0130 00", BankName: "Bank / Branch", At: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC), Entries: entries}
}

func statements(t *testing.T, f bank.Fetch) []bank.Statement {
	t.Helper()
	out, err := f.Statements()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFetchedEntriesBecomeAStatement(t *testing.T) {
	t.Parallel()
	debit := booked("2026-05-02", "-12.5", "Shop")
	debit.ValueDate, debit.Reference, debit.CounterpartyIBAN, debit.BankCode = "2026-05-03", "ref", "de02 1005", "PMNT"
	got := statements(t, fetch(debit, booked("2026-05-01", "1000.10", "<A & B>"), booked("2026-05-02", "0.00", "Nothing")))
	if len(got) != 1 {
		t.Fatalf("%d statements", len(got))
	}
	st := got[0]
	if st.Source != bank.SourceEnableBanking || st.AccountIdentifier != "DE89370400440532013000" || st.Name != "Bank   Branch" ||
		st.Skipped != 1 || st.Opening != nil || st.Closing != nil {
		t.Errorf("statement = %+v", st)
	}
	lines := []string{}
	for _, r := range st.Transactions {
		lines = append(lines, r.BookingDate.Format(time.DateOnly)+" "+strconv.FormatInt(r.AmountCents, 10)+" "+r.CounterpartyName+" "+r.CounterpartyIdentifier+" "+r.BankReference)
	}
	if diff := cmp.Diff([]string{"2026-05-01 100010 <A & B>  ", "2026-05-02 -1250 Shop DE021005 ref"}, lines); diff != "" {
		t.Error(diff)
	}
	if v := st.Transactions[1].ValueDate; v == nil || v.Format(time.DateOnly) != "2026-05-03" {
		t.Errorf("value date = %v", v)
	}
	// The entries are kept as they came, the one of 0.00 too.
	for _, want := range []string{`"fetched_at":"2026-06-01T12:00:00Z"`, `"part":1`, `{"name":"<A & B>"}`, `{"name":"Nothing"}`} {
		if !strings.Contains(string(st.Content), want) {
			t.Errorf("the content lacks %s: %s", want, st.Content)
		}
	}
}

func TestFetchedEntriesThatCannotBeStored(t *testing.T) {
	t.Parallel()
	dollars := booked("2026-05-01", "1.00", "a")
	dollars.Currency = "USD"
	many := make([]enablebanking.Transaction, 50001)
	for name, f := range map[string]bank.Fetch{
		"another currency":         fetch(dollars),
		"three decimal places":     fetch(booked("2026-05-01", "1.001", "a")),
		"an amount that is no one": fetch(booked("2026-05-01", "1,00", "a")),
		"too many":                 fetch(many...),
	} {
		if _, err := f.Statements(); !errors.Is(err, bank.ErrFetched) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// days makes n entries of a day.
func days(day string, n int) []enablebanking.Transaction {
	out := make([]enablebanking.Transaction, n)
	for i := range out {
		out[i] = booked(day, "-1.00", "same")
	}
	return out
}

func TestManyFetchedEntriesAreSplitBetweenTwoDays(t *testing.T) {
	t.Parallel()
	entries := append(days("2026-05-01", 4000), append(days("2026-05-02", 1500), days("2026-05-03", 10)...)...)
	got := statements(t, fetch(entries...))
	sizes := []int{}
	for _, st := range got {
		sizes = append(sizes, len(st.Transactions))
	}
	if diff := cmp.Diff([]int{5500, 10}, sizes); diff != "" {
		t.Error(diff)
	}
	if string(got[0].Content) == string(got[1].Content) {
		t.Error("two parts have the same content")
	}
}

// addFetched stores a fetch as the worker does.
func (b books) addFetched(f bank.Fetch) int {
	b.t.Helper()
	list := statements(b.t, f)
	added := 0
	err := db.InBusinessTx(b.t.Context(), b.service.Pool, business, func(q *sqlcgen.Queries) (err error) {
		added, err = bank.AddFetched(b.t.Context(), q, business, person, account, list)
		return err
	})
	if err != nil {
		b.t.Fatal(err)
	}
	return added
}

// Equal payments stay apart, and a later read that holds them again adds nothing and stores no import.
func TestFetchedEntriesAreStoredOnce(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	referenced := booked("2026-05-01", "-3.95", "Cafe")
	referenced.Reference = "r1"
	first := fetch(referenced, referenced, booked("2026-05-02", "-1.00", "No reference"), booked("2026-05-02", "-1.00", "No reference"))
	if got := b.addFetched(first); got != 4 {
		t.Errorf("first read added %d", got)
	}
	first.At = first.At.Add(time.Hour)
	if got := b.addFetched(first); got != 0 {
		t.Errorf("second read added %d", got)
	}
	// The bank shows a third equal payment on a later read.
	first.Entries = append(first.Entries, booked("2026-05-02", "-1.00", "No reference"))
	if got := b.addFetched(first); got != 1 {
		t.Errorf("third read added %d", got)
	}
	imports, err := b.service.Imports(t.Context(), business, person, uuid.Max, 10)
	if err != nil || len(imports) != 2 {
		t.Fatalf("%d imports, %v", len(imports), err)
	}
	if len(b.rows()) != 5 {
		t.Errorf("%d transactions", len(b.rows()))
	}
}
