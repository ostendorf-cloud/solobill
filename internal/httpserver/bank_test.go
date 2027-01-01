// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

const csvColumns = "Booking Date,Value Date,Partner Name,Partner Iban,Type,Payment Reference,Account Name,Amount (EUR),Original Amount,Original Currency,Exchange Rate\n"

// bankLine is a row of a made-up N26 file.
func bankLine(day, amount, name, purpose string) string {
	return fmt.Sprintf("%s,,%s,,Credit Transfer,%s,Main,%s,,,\n", day, name, purpose, amount)
}

// importCSV adds the rows to the account.
func (b books) importCSV(rows ...string) gen.BankImport {
	b.f.t.Helper()
	return call[gen.BankImport](b.person, http.MethodPost, b.base+"/money-accounts/"+b.account+"/bank-imports",
		upload{name: "bank.csv", content: []byte(csvColumns + strings.Join(rows, ""))}, http.StatusCreated)
}

// transaction is the stored transaction with the purpose.
func (b books) transaction(purpose string) gen.BankTransaction {
	b.f.t.Helper()
	for _, t := range call[gen.BankTransactionList](b.person, http.MethodGet, b.base+"/bank-transactions", nil, http.StatusOK).Items {
		if t.Purpose == purpose {
			return t
		}
	}
	b.f.t.Fatalf("no transaction %q", purpose)
	return gen.BankTransaction{}
}

func (b books) detail(t gen.BankTransaction) gen.BankTransactionDetail {
	b.f.t.Helper()
	return call[gen.BankTransactionDetail](b.person, http.MethodGet, b.base+"/bank-transactions/"+t.Id.String(), nil, http.StatusOK)
}

// rest checks the rest and the state of a transaction, as "rest state mark".
func (b books) rest(t gen.BankTransaction, want string) {
	b.f.t.Helper()
	got := b.detail(t).Transaction
	if s := fmt.Sprintf("%d %s %s", got.RestCents, got.State, got.Mark); s != want {
		b.f.t.Errorf("%s is %q, want %q", t.Purpose, s, want)
	}
}

// with is an input that names the transaction.
func with(in object, t gen.BankTransaction) object {
	in["bank_transaction_id"] = t.Id.String()
	return in
}

func (b books) payInto(t gen.BankTransaction, i gen.Invoice, amount int64) gen.Booking {
	b.f.t.Helper()
	return call[gen.Booking](b.person, http.MethodPost, b.path(i)+"/payments", with(b.payment(amount, false), t), http.StatusCreated)
}

func (b books) match(booking gen.Booking, t gen.BankTransaction) gen.BankTransaction {
	b.f.t.Helper()
	return call[gen.BankTransaction](b.person, http.MethodPost, b.base+"/bookings/"+booking.Id.String()+"/match",
		object{"bank_transaction_id": t.Id.String()}, http.StatusOK)
}

// suggested is "number or booking: reasons amount" of each suggestion.
func (b books) suggested(t gen.BankTransaction) []string {
	b.f.t.Helper()
	out := []string{}
	for _, s := range b.detail(t).Suggestions {
		name := string(s.Kind)
		if s.Invoice != nil {
			name = s.Invoice.Number
		}
		reasons := []string{}
		for _, r := range s.Reasons {
			reasons = append(reasons, string(r))
		}
		out = append(out, name+": "+strings.Join(reasons, ",")+" "+strconv.FormatInt(s.AmountCents, 10))
	}
	return out
}

func wantSuggestions(t *testing.T, got []string, want ...string) {
	t.Helper()
	if diff := cmp.Diff(append([]string{}, want...), got); diff != "" {
		t.Errorf("suggestions (-want +got):\n%s", diff)
	}
}

func TestOneTransactionPaysTwoInvoicesAndOneInvoiceGetsTwo(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	first, second := s.issued(s.twoRates(1900)), s.issued(s.twoRates(1900))
	today := f.today()
	got := s.importCSV(
		bankLine(today, "238.00", "Beispiel GmbH", first.Number+" "+second.Number),
		bankLine(today, "50.00", "Someone", "part one"),
		bankLine(today, "69.00", "Someone", "part two"),
	)
	if got.AddedCount != 3 || got.ClosingBalanceCents != nil || got.DifferenceCents != nil {
		t.Errorf("import = %+v", got)
	}
	both := s.transaction(first.Number + " " + second.Number)
	wantSuggestions(t, s.suggested(both),
		second.Number+": number,name 11900", first.Number+": number,name 11900")
	s.payInto(both, first, 11900)
	s.rest(both, "11900 open none")
	wantSuggestions(t, s.suggested(both), second.Number+": number,amount,name 11900")
	payment := s.payInto(both, second, 11900)
	s.rest(both, "0 settled none")
	wantSuggestions(t, s.suggested(both))
	s.is(first, "paid 11900 0 0")
	s.is(second, "paid 11900 0 0")

	// A reversal opens the transaction again, and the reversed booking stays on it.
	s.reverse(payment)
	s.rest(both, "11900 open none")
	if d := s.detail(both); len(d.Bookings) != 2 || !slices.ContainsFunc(d.Bookings, func(b gen.Booking) bool { return b.Reversed }) {
		t.Errorf("bookings = %+v", d.Bookings)
	}

	third := s.issued(s.twoRates(1900))
	one, two := s.transaction("part one"), s.transaction("part two")
	s.payInto(one, third, 5000)
	s.payInto(two, third, 6900)
	s.is(third, "paid 11900 0 0")
	s.rest(one, "0 settled none")
	s.rest(two, "0 settled none")

	open := call[gen.BankTransactionList](s.person, http.MethodGet, s.base+"/bank-transactions?state=open", nil, http.StatusOK)
	settled := call[gen.BankTransactionList](s.person, http.MethodGet, s.base+"/bank-transactions?state=settled", nil, http.StatusOK)
	if len(open.Items) != 1 || len(settled.Items) != 2 {
		t.Errorf("%d open, %d settled", len(open.Items), len(settled.Items))
	}
}

func TestMatching(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	invoice := s.issued(s.twoRates(1900))
	today := f.today()
	s.importCSV(
		bankLine(today, "98.00", "Provider", "with fee"),
		bankLine(today, "119.00", "Beispiel GmbH", "by hand"),
		bankLine(today, "-2.00", "Provider", "other"),
	)
	// A payment with a kept fee settles a smaller transaction.
	fee := s.transaction("with fee")
	s.payInto(fee, invoice, 10000)
	s.rest(fee, "-200 open none")
	receipt := s.receipt("fee.pdf", []byte("%PDF-1.7 fee"))
	expense := s.expense(receipt.Id.String(), expenseLine("goods", 0, 200))
	account := call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts", object{"type": "bank", "name": "Second"}, http.StatusCreated)
	expense["money_account_id"] = account.Id
	refused(s.person, http.MethodPost, s.base+"/expenses", with(expense, fee), http.StatusBadRequest, gen.InvalidRequest)
	s.rest(fee, "-200 open none")
	if len(call[gen.BookingList](s.person, http.MethodGet, s.base+"/expenses", nil, http.StatusOK).Items) != 0 {
		t.Fatal("failed match left an expense")
	}
	expense["money_account_id"] = s.account
	booked := call[gen.Booking](s.person, http.MethodPost, s.base+"/expenses", with(expense, fee), http.StatusCreated)
	s.rest(fee, "0 settled none")

	// A booking made by hand is matched, not booked twice.
	other := s.issued(s.twoRates(1900))
	byHand := s.pay(other, 11900)
	hand := s.transaction("by hand")
	// The invoice that the fee left partly open is suggested by the name, behind the booking.
	wantSuggestions(t, s.suggested(hand), "booking: amount 11900", invoice.Number+": name 1900")
	if got := s.match(byHand, hand); got.RestCents != 0 || got.State != "settled" {
		t.Errorf("matched = %+v", got)
	}
	s.is(other, "paid 11900 0 0")

	match := func(booking gen.Booking) string { return s.base + "/bookings/" + booking.Id.String() + "/match" }
	refused(s.person, http.MethodPost, match(byHand), object{"bank_transaction_id": fee.Id}, http.StatusConflict, gen.AlreadyMatched)
	got := call[gen.BankTransaction](s.person, http.MethodPost, s.base+"/bookings/"+byHand.Id.String()+"/unmatch", nil, http.StatusOK)
	if got.Id != hand.Id || got.RestCents != 11900 || got.State != "open" {
		t.Errorf("unmatched = %+v", got)
	}
	refused(s.person, http.MethodPost, s.base+"/bookings/"+byHand.Id.String()+"/unmatch", nil, http.StatusConflict, gen.Conflict)
	s.match(byHand, hand)

	// A reversed booking and its reversal take no match.
	reversal := s.reverse(booked)
	refused(s.person, http.MethodPost, match(reversal), object{"bank_transaction_id": fee.Id}, http.StatusConflict, gen.Conflict)
	free := s.pay(s.issued(s.twoRates(1900)), 100)
	s.reverse(free)
	refused(s.person, http.MethodPost, match(free), object{"bank_transaction_id": fee.Id}, http.StatusConflict, gen.AlreadyReversed)

	// Another money account and another business.

	elsewhere := s.payment(100, false)
	elsewhere["money_account_id"] = account.Id
	refused(s.person, http.MethodPost, s.path(s.issued(s.twoRates(1900)))+"/payments", with(elsewhere, fee), http.StatusBadRequest, gen.InvalidRequest)
	theirs := f.person(bob).taxed()
	theirs.importCSV(bankLine(today, "1.00", "x", "theirs"))
	foreign := theirs.transaction("theirs")
	refused(s.person, http.MethodPost, s.base+"/other-income", with(object{
		"description": "d", "category": "vat_refund", "vat_rate_permyriad": 0, "gross_cents": 100, "payment_date": today, "money_account_id": s.account,
	}, foreign), http.StatusBadRequest, gen.InvalidRequest)
	refused(s.person, http.MethodGet, s.base+"/bank-transactions/"+foreign.Id.String(), nil, http.StatusNotFound, gen.NotFound)
	if list := call[gen.BookingList](s.person, http.MethodGet, s.base+"/other-income", nil, http.StatusOK); len(list.Items) != 0 {
		t.Errorf("a refused match left a booking: %+v", list.Items)
	}
}

func TestMarks(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	s.importCSV(bankLine(f.today(), "-30.00", "Shop", "mixed"))
	mixed := s.transaction("mixed")
	mark := s.base + "/bank-transactions/" + mixed.Id.String() + "/mark"
	for _, step := range []struct{ mark, want string }{
		{"private", "-3000 settled private"},
		{"transfer", "-3000 settled transfer"},
		{"none", "-3000 open none"},
		{"private", "-3000 settled private"},
	} {
		call[gen.BankTransaction](s.person, http.MethodPost, mark, object{"mark": step.mark}, http.StatusOK)
		s.rest(mixed, step.want)
	}
	refused(s.person, http.MethodPost, mark, object{"mark": "gift"}, http.StatusBadRequest, gen.InvalidRequest)
	receipt := s.receipt("r.pdf", []byte("%PDF-1.7 r"))
	call[gen.Booking](s.person, http.MethodPost, s.base+"/expenses",
		with(s.expense(receipt.Id.String(), expenseLine("goods", 0, 3000)), mixed), http.StatusCreated)
	s.rest(mixed, "0 settled private")
	call[gen.BankTransaction](s.person, http.MethodPost, mark, object{"mark": "none"}, http.StatusOK)
	refused(s.person, http.MethodPost, mark, object{"mark": "private"}, http.StatusConflict, gen.Conflict)
}

func TestMatchingInAClosedYear(t *testing.T) {
	for _, now := range []time.Time{
		time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC),
		time.Date(2027, time.January, 11, 12, 0, 0, 0, time.UTC),
		time.Date(2027, time.December, 31, 12, 0, 0, 0, time.UTC),
		time.Date(2028, time.February, 29, 12, 0, 0, 0, time.UTC),
	} {
		t.Run(now.Format(time.DateOnly), func(t *testing.T) {
			f := newFixtureAt(t, now)
			s := f.person(ada).taxed()
			const day = "2025-06-01"
			income := object{
				"description": "d", "category": "vat_refund", "vat_rate_permyriad": 0, "gross_cents": 100, "payment_date": day, "money_account_id": s.account,
			}
			old := call[gen.Booking](s.person, http.MethodPost, s.base+"/other-income", income, http.StatusCreated)
			s.importCSV(bankLine(day, "1.00", "x", "old"), bankLine(day, "1.00", "x", "again"))
			s.closeYear(2025)
			first, second := s.transaction("old"), s.transaction("again")
			refused(s.person, http.MethodPost, s.base+"/other-income", with(income, first), http.StatusConflict, gen.YearClosed)
			_, secret := s.token("business-full")
			if w := s.bearer(secret, "POST", s.base+"/other-income", income, false); w.Code != 409 || problemCode(w) != "year_closed" {
				t.Errorf("token booking = %d %s", w.Code, problemCode(w))
			}
			s.rest(first, "100 open none")
			if d := s.detail(first); len(d.Bookings) != 0 {
				t.Errorf("bookings = %+v", d.Bookings)
			}
			s.match(old, second)
			s.rest(second, "0 settled none")
		})
	}
}

func TestBankFilesOverHTTP(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	path := s.base + "/money-accounts/" + s.account + "/bank-imports"
	const secret = "Geheimzeile"
	rows := bankLine(f.today(), "1.00", "Secretname", secret)
	s.importCSV(rows)
	refused(s.person, http.MethodPost, path, upload{name: "again.csv", content: []byte(csvColumns + rows)}, http.StatusConflict, gen.AlreadyImported)
	got := refused(s.person, http.MethodPost, path, upload{name: "x.csv", content: []byte(strings.Replace(csvColumns, "Partner Name", "Secretcolumn", 1))},
		http.StatusBadRequest, gen.BankFileColumns)
	if got.Errors == nil || (*got.Errors)[0].Field != "Secretcolumn" {
		t.Errorf("errors = %+v", got.Errors)
	}
	refused(s.person, http.MethodPost, path, upload{name: "x.csv", content: []byte(csvColumns + "soon,,Secretname,,,,,1,,,\n")},
		http.StatusBadRequest, gen.BankFileUnreadable)
	refused(s.person, http.MethodPost, path, upload{name: "big.csv", content: make([]byte, 5<<20+1)}, http.StatusRequestEntityTooLarge, gen.TooLarge)
	refused(s.person, http.MethodPost, path, upload{name: "big.csv", content: make([]byte, 6<<20)}, http.StatusRequestEntityTooLarge, gen.TooLarge)
	cash := call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts", object{"type": "cash", "name": "Till"}, http.StatusCreated)
	refused(s.person, http.MethodPost, s.base+"/money-accounts/"+cash.Id.String()+"/bank-imports",
		upload{name: "a.csv", content: []byte(csvColumns)}, http.StatusBadRequest, gen.InvalidRequest)
	reader := s.join("reader@example.com", "read_only")
	refused(reader, http.MethodPost, path, upload{name: "a.csv", content: []byte(csvColumns)}, http.StatusForbidden, gen.Forbidden)
	if list := call[gen.BankImportList](reader, http.MethodGet, s.base+"/bank-imports", nil, http.StatusOK); len(list.Items) != 1 {
		t.Errorf("imports = %+v", list.Items)
	}

	// No text of the bank and no name of a column is in the log or the audit log.
	conn, err := pgx.Connect(t.Context(), f.database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	var audit string
	if err := conn.QueryRow(t.Context(), "SELECT string_agg(action || changes::text, ' ') FROM audit_events").Scan(&audit); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{secret, "Secretname", "Secretcolumn"} {
		if strings.Contains(f.logs.String(), text) || strings.Contains(audit, text) {
			t.Errorf("%q is logged", text)
		}
	}
	if !strings.Contains(audit, "bank_import.added") {
		t.Error("the import is not recorded")
	}
}
