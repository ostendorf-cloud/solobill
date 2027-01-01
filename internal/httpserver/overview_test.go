// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

func (b books) overview(query string) gen.Overview {
	b.f.t.Helper()
	return call[gen.Overview](b.person, http.MethodGet, b.base+"/overview"+query, nil, http.StatusOK)
}

// overviewFigures shows the sums of an overview as "open count cents", "overdue count cents days".
func overviewFigures(o gen.Overview) []string {
	return []string{
		fmt.Sprintf("open %d %d", o.Open.Count, o.Open.OpenCents),
		fmt.Sprintf("overdue %d %d %d", o.Overdue.Count, o.Overdue.OpenCents, o.OldestOverdueDays),
	}
}

// tasksOf shows each task by its kind and the record it leads to.
func tasksOf(o gen.Overview) []string {
	out := []string{}
	for _, t := range o.Items {
		text := string(t.Kind)
		if t.Transaction != nil {
			text += " " + t.Transaction.CounterpartyName + " " + strconv.FormatInt(t.Transaction.RestCents, 10)
		}
		if t.Invoice != nil {
			text += fmt.Sprintf(" %s %d %d", t.Invoice.Number, t.Invoice.OpenCents, t.Invoice.OverdueDays)
		}
		if t.Drafts != nil {
			text += fmt.Sprintf(" %d %d %v", t.Drafts.Count, t.Drafts.CustomerCount, t.Drafts.CustomerNames)
		}
		out = append(out, text)
	}
	return out
}

// due is the input of an invoice of 100.00 with a due date some days from today, or without one.
func (b books) due(days int) object {
	in := b.twoRates(0)
	in["due_date"] = b.f.clock.Now().AddDate(0, 0, days).Format(time.DateOnly)
	return in
}

func (b books) listed(i gen.Invoice) gen.InvoiceSummary {
	b.f.t.Helper()
	for _, row := range call[gen.InvoiceList](b.person, http.MethodGet, b.base+"/invoices", nil, http.StatusOK).Items {
		if row.Id == i.Id {
			return row
		}
	}
	b.f.t.Fatalf("no invoice %s", i.Id)
	return gen.InvoiceSummary{}
}

func TestTheOverviewOfANewBusiness(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC))
	got := f.person(ada).shop().books().overview("")
	if got.Today.String() != "2026-06-15" || got.Year != 2026 || got.PreviousYear.Year != 2025 || got.PreviousYear.Closed || len(got.Quarters) != 4 {
		t.Errorf("overview = %+v", got)
	}
	if got.TaskCount != 0 || got.Items == nil || len(got.Items) != 0 || got.NextCursor != "" {
		t.Errorf("tasks = %+v", got.Items)
	}
	// Half an hour before midnight in Germany is another day than in UTC.
	f.clock.Advance(time.Date(2026, time.December, 31, 23, 30, 0, 0, time.UTC).Sub(f.clock.Now()))
	got = f.person(ada).shop().books().overview("")
	if got.Today.String() != "2027-01-01" || got.Year != 2027 || got.PreviousYear.Year != 2026 {
		t.Errorf("on New Year's Day = %+v", got)
	}
}

func TestOpenAndOverdueAmounts(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	want := func(rows ...string) {
		t.Helper()
		if diff := cmp.Diff(rows, overviewFigures(s.overview(""))); diff != "" {
			t.Errorf("figures (-want +got):\n%s", diff)
		}
	}
	late, soon, without := s.issued(s.due(3)), s.issued(s.due(10)), s.issued(s.twoRates(0))
	s.draft(0)
	want("open 3 30000", "overdue 0 0 0")

	// The due date itself is not late yet.
	f.clock.Advance(3 * 24 * time.Hour)
	want("open 3 30000", "overdue 0 0 0")
	f.clock.Advance(24 * time.Hour)
	want("open 3 30000", "overdue 1 10000 1")
	f.clock.Advance(8 * 24 * time.Hour)
	want("open 3 30000", "overdue 2 20000 9")

	// A late part payment leaves the rest overdue.
	s.pay(late, 4000)
	want("open 3 26000", "overdue 2 16000 9")

	// A draft of a correction changes nothing, the issued one replaces its original.
	draft := s.follow(soon, "correct")
	want("open 3 26000", "overdue 2 16000 9")
	in := s.due(5)
	in["revision"] = draft.Revision
	in["lines"].([]object)[0]["unit_price_cents"] = 7000
	corrected := s.issue(call[gen.Invoice](s.person, http.MethodPut, s.path(draft), in, http.StatusOK))
	want("open 3 23000", "overdue 1 6000 9")

	// More was paid than a lower correction asks for: a refund is due and nothing is open.
	s.pay(corrected, 7000)
	again := s.follow(corrected, "correct")
	in["revision"] = again.Revision
	in["lines"].([]object)[0]["unit_price_cents"] = 5000
	s.issue(call[gen.Invoice](s.person, http.MethodPut, s.path(again), in, http.StatusOK))
	want("open 2 16000", "overdue 1 6000 9")

	writeOff := call[gen.WriteOff](s.person, http.MethodPost, s.path(late)+"/write-offs", object{"amount_cents": 6000, "reason": "r"}, http.StatusCreated)
	want("open 1 10000", "overdue 0 0 0")
	call[gen.WriteOff](s.person, http.MethodPost, s.base+"/write-offs/"+writeOff.Id.String()+"/reverse", nil, http.StatusCreated)
	want("open 2 16000", "overdue 1 6000 9")

	// A canceled invoice is not open, whether its payment is paid back or not.
	s.pay(without, 1000)
	canceled := s.issue(s.follow(without, "cancel"))
	want("open 1 6000", "overdue 1 6000 9")
	s.refund(canceled, 1000)
	want("open 1 6000", "overdue 1 6000 9")
}

func TestTasksFollowTheBankSuggestions(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	paid, late, later := s.issued(s.due(1)), s.issued(s.due(5)), s.issued(s.due(2))
	refundDue := s.issued(s.twoRates(0, 0))
	s.pay(refundDue, 20000)
	s.issue(s.follow(refundDue, "cancel"))
	f.clock.Advance(10 * 24 * time.Hour)
	today := f.today()
	booked := s.spent(today, "goods", 0, 700)
	s.importCSV(
		bankLine(today, "100.00", "Payer", paid.Number),
		bankLine(today, "55.00", "Nobody", "no reason"),
		bankLine(today, "-89.00", "Shop", "no booking"),
		bankLine(today, "-7.00", "Booked", "has a booking"),
		bankLine(today, "-200.00", "Refund", refundDue.Number),
		bankLine(today, "-3.00", "Private", "private"),
		bankLine(today, "100.00", "Second", paid.Number+" again"),
	)
	call[gen.BankTransaction](s.person, http.MethodPost, s.base+"/bank-transactions/"+s.transaction("private").Id.String()+"/mark",
		object{"mark": "private"}, http.StatusOK)
	s.draft(0)
	s.draft(0)

	got := s.overview("")
	// The invoice with a payment has no second task, and both payments that name it need a look.
	want := []string{
		"match_payment Second 10000 " + paid.Number + " 10000 9", "match_payment Payer 10000 " + paid.Number + " 10000 9",
		"record_expense Shop -8900",
		"overdue_invoice " + later.Number + " 10000 8", "overdue_invoice " + late.Number + " 10000 5",
		"drafts 2 1 [Beispiel GmbH]",
	}
	slices.Sort(want[:2])
	rows := tasksOf(got)
	slices.Sort(rows[:2])
	wantStrings(t, rows, want...)
	if got.OpenBankTransactionCount != 6 || got.TaskCount != 6 {
		t.Errorf("%d transactions, %d tasks", got.OpenBankTransactionCount, got.TaskCount)
	}

	// The first suggestion of the overview is the one the bank transaction shows.
	for _, task := range got.Items {
		if task.Transaction == nil {
			continue
		}
		found := call[gen.BankTransactionDetail](s.person, http.MethodGet, s.base+"/bank-transactions/"+task.Transaction.Id.String(), nil, http.StatusOK).Suggestions
		switch {
		case task.Invoice == nil && len(found) != 0:
			t.Errorf("%s has suggestions %+v", task.Transaction.CounterpartyName, found)
		case task.Invoice != nil && (len(found) == 0 || found[0].Invoice == nil || found[0].Invoice.Id != task.Invoice.Id):
			t.Errorf("%s: %+v, want %s first", task.Transaction.CounterpartyName, found, task.Invoice.Number)
		}
	}

	// A suggestion changes no amount and no status.
	payment := s.transaction(paid.Number)
	row := s.listed(paid)
	if row.SuggestedTransactionId == nil || state(row.Settlement) != "overdue 0 0 10000" {
		t.Errorf("listed = %+v", row)
	}
	if other := s.listed(late); other.SuggestedTransactionId != nil {
		t.Errorf("a suggestion without a reason: %+v", other)
	}
	if got.Overdue != (gen.OverviewBalance{Count: 3, OpenCents: 30000}) {
		t.Errorf("overdue = %+v", got.Overdue)
	}

	// Only the booking changes them.
	s.payInto(payment, paid, 10000)
	s.match(booked, s.transaction("has a booking"))
	got = s.overview("")
	if row := s.listed(paid); row.SuggestedTransactionId != nil || state(row.Settlement) != "paid 10000 0 0" {
		t.Errorf("after the booking = %+v", row)
	}
	// The second payment has the amount of another invoice now.
	if got.Overdue.Count != 2 || got.OpenBankTransactionCount != 4 || tasksOf(got)[1] != "record_expense Shop -8900" {
		t.Errorf("after the booking = %+v %v", got.Overdue, tasksOf(got))
	}
	// The rest of a transaction counts, not its amount.
	part := s.transaction("no booking")
	expense := s.expense(s.receipt("part.pdf", aPDF).Id.String(), expenseLine("goods", 0, 8000))
	call[gen.Booking](s.person, http.MethodPost, s.base+"/expenses", with(expense, part), http.StatusCreated)
	if rest := tasksOf(s.overview(""))[1]; rest != "record_expense Shop -900" {
		t.Errorf("the rest = %q", rest)
	}
}

func TestTheBankSuggestionsOfManyTransactions(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	named, unnamed := s.issued(s.twoRates(0)), s.issued(s.twoRates(0))
	rows := []string{}
	for n := range 205 {
		rows = append(rows, bankLine(f.today(), "-1.00", fmt.Sprintf("Shop %03d", n), fmt.Sprintf("purchase %d", n)))
	}
	// Two invoices have the amount of the last one, and the payment made by hand is before both.
	s.importCSV(append([]string{bankLine("2026-05-01", "100.00", "", named.Number)}, append(rows, bankLine("2026-06-01", "100.00", "", "ambiguous"))...)...)
	first := s.transaction("ambiguous")
	if got := s.detail(first).Suggestions; len(got) != 2 {
		t.Fatalf("suggestions = %+v", got)
	}
	suggested := s.detail(first).Suggestions[0].Invoice.Id
	if suggested != unnamed.Id || s.listed(unnamed).SuggestedTransactionId == nil || *s.listed(unnamed).SuggestedTransactionId != first.Id {
		t.Errorf("the newest of two invoices is first: %s", suggested)
	}
	// More than one batch of transactions, with the number before the amount.
	if row := s.listed(named); row.SuggestedTransactionId == nil || *row.SuggestedTransactionId == first.Id {
		t.Errorf("the payment that names the invoice = %+v", row)
	}

	all, pages, cursor := []string{}, 0, ""
	for {
		got := s.overview("?limit=60&cursor=" + cursor)
		if got.TaskCount != 207 || got.OpenBankTransactionCount != 207 || got.Open.Count != 2 {
			t.Fatalf("page %d counts %d tasks, %d transactions, %d invoices", pages, got.TaskCount, got.OpenBankTransactionCount, got.Open.Count)
		}
		all, pages, cursor = append(all, tasksOf(got)...), pages+1, got.NextCursor
		if cursor == "" {
			break
		}
	}
	whole := slices.Clone(all)
	slices.Sort(whole)
	if pages != 4 || len(all) != 207 || len(slices.Compact(whole)) != 207 {
		t.Errorf("%d pages with %d tasks, %d of them different", pages, len(all), len(slices.Compact(whole)))
	}

	// The cursor still fits when its task is done in between.
	page := s.overview("?limit=3")
	done := page.Items[2].Transaction
	if page.Items[2].Kind != gen.RecordExpense {
		t.Fatalf("task = %+v", page.Items[2])
	}
	call[gen.BankTransaction](s.person, http.MethodPost, s.base+"/bank-transactions/"+done.Id.String()+"/mark", object{"mark": "transfer"}, http.StatusOK)
	if next := s.overview("?limit=1&cursor=" + page.NextCursor); len(next.Items) != 1 || tasksOf(next)[0] != all[3] {
		t.Errorf("after the cursor = %v, want %s", tasksOf(next), all[3])
	}
	for _, query := range []string{"?limit=0", "?limit=201", "?cursor=x", "?cursor=" + named.Id.String(), "?cursor=OXx8"} {
		refused(s.person, http.MethodGet, s.base+"/overview"+query, nil, http.StatusBadRequest, gen.InvalidRequest)
	}
}

func TestTheOverviewHasTheOpenTransactionsOfTheBank(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	today := f.today()
	s.importCSV(bankLine(today, "-10.00", "Shop", "one"), bankLine(today, "-20.00", "Shop", "two"), bankLine(today, "-30.00", "Shop", "three"))
	one, two, three := s.transaction("one"), s.transaction("two"), s.transaction("three")
	// open compares the overview with the list of the bank, which computes each transaction alone.
	open := func(want ...string) {
		t.Helper()
		listed := []string{}
		for _, r := range call[gen.BankTransactionList](s.person, http.MethodGet, s.base+"/bank-transactions?state=open", nil, http.StatusOK).Items {
			listed = append(listed, fmt.Sprintf("record_expense Shop %d", r.RestCents))
		}
		got := s.overview("")
		wantStrings(t, listed, want...)
		wantStrings(t, tasksOf(got), want...)
		if got.OpenBankTransactionCount != int32(len(want)) { //nolint:gosec // At most three.
			t.Errorf("%d open transactions, want %d", got.OpenBankTransactionCount, len(want))
		}
	}
	mark := func(r gen.BankTransaction, as string) {
		t.Helper()
		call[gen.BankTransaction](s.person, http.MethodPost, s.base+"/bank-transactions/"+r.Id.String()+"/mark", object{"mark": as}, http.StatusOK)
	}
	open("record_expense Shop -3000", "record_expense Shop -2000", "record_expense Shop -1000")

	// The newest mark counts.
	mark(three, "private")
	open("record_expense Shop -2000", "record_expense Shop -1000")
	mark(three, "none")
	open("record_expense Shop -3000", "record_expense Shop -2000", "record_expense Shop -1000")

	// So does the newest match of a booking, and a reversed booking counts no more.
	part := s.spent(today, "goods", 0, 700)
	s.match(part, one)
	open("record_expense Shop -3000", "record_expense Shop -2000", "record_expense Shop -300")
	call[gen.BankTransaction](s.person, http.MethodPost, s.base+"/bookings/"+part.Id.String()+"/unmatch", nil, http.StatusOK)
	open("record_expense Shop -3000", "record_expense Shop -2000", "record_expense Shop -1000")
	s.match(part, two)
	rest := s.spent(today, "goods", 0, 1300)
	s.match(rest, two)
	open("record_expense Shop -3000", "record_expense Shop -1000")
	s.reverse(rest)
	open("record_expense Shop -3000", "record_expense Shop -1300", "record_expense Shop -1000")
}

// TestReadingTheInvoicesReadsEachOnce counts the rows that the database reads for a page of the
// invoices. Under the row-level policy it once read every document again for each one.
func TestReadingTheInvoicesReadsEachOnce(t *testing.T) {
	const many = 1_000
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	first := s.issued(s.twoRates(0))
	owner, err := pgx.Connect(t.Context(), f.database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(t.Context()) }()
	// Issuing each one takes long, so these are copies of the first one.
	if _, err := owner.Exec(t.Context(), `INSERT INTO documents
SELECT (jsonb_populate_record(d, jsonb_build_object('id', gen_random_uuid(), 'number', d.number + n, 'display_number', 'COPY-' || n))).*
FROM documents d, generate_series(1, $2::integer) n WHERE d.id = $1`, first.Id, many-1); err != nil {
		t.Fatal(err)
	}
	app, err := pgx.Connect(t.Context(), f.app)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close(t.Context()) }()
	tx, err := app.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	var business uuid.UUID
	if err := owner.QueryRow(t.Context(), "SELECT business_id FROM documents WHERE id = $1", first.Id).Scan(&business); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "SELECT set_config('app.business_id', $1, true)", business.String()); err != nil {
		t.Fatal(err)
	}
	rows, err := sqlcgen.New(tx).ListDocuments(t.Context(), sqlcgen.ListDocumentsParams{BusinessID: business, Types: []string{"invoice"}, Before: uuid.Max, MaxRows: 200})
	if err != nil || len(rows) != 200 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	var read int64
	if err := tx.QueryRow(t.Context(), "SELECT seq_tup_read + idx_tup_fetch FROM pg_stat_xact_user_tables WHERE schemaname = 'public' AND relname = 'documents'").Scan(&read); err != nil {
		t.Fatal(err)
	}
	// Sorting a page may read all of them, and so may looking up the corrections.
	if read < 200 || read > 5*many {
		t.Errorf("read %d documents of %d", read, many)
	}
}

// TestReadingTheOpenTransactionsReadsEachBookingOnce counts the bookings that the database reads when
// many of them and many transactions have one amount on near days. Joining each pair reads many times
// more.
func TestReadingTheOpenTransactionsReadsEachBookingOnce(t *testing.T) {
	const many = 1_000
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	today := f.today()
	s.importCSV(bankLine(today, "-7.00", "Shop", "copied"), bankLine(today, "-7.00", "Shop", "settled"), bankLine(today, "7.00", "Shop", "back"))
	// Neither a matched booking nor a reversed one nor its reversal stands for a transaction.
	copied := s.spent(today, "goods", 0, 700)
	s.match(s.spent(today, "goods", 0, 700), s.transaction("settled"))
	s.reverse(s.spent(today, "goods", 0, 700))
	owner, err := pgx.Connect(t.Context(), f.database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(t.Context()) }()
	var business uuid.UUID
	if err := owner.QueryRow(t.Context(), "SELECT business_id FROM bookings WHERE id = $1", copied.Id).Scan(&business); err != nil {
		t.Fatal(err)
	}
	// Booking each one takes long, so these are copies.
	if _, err := owner.Exec(t.Context(), `WITH ids AS MATERIALIZED (
    SELECT n, gen_random_uuid() AS id FROM generate_series(1, $2::integer) n
), copies AS (
    INSERT INTO bookings
    SELECT (jsonb_populate_record(b, jsonb_build_object('id', ids.id, 'payment_date', b.payment_date - ids.n % 20))).*
    FROM bookings b, ids WHERE b.id = $1
)
INSERT INTO booking_lines
SELECT (jsonb_populate_record(l, jsonb_build_object('id', gen_random_uuid(), 'booking_id', ids.id))).* FROM booking_lines l, ids WHERE l.booking_id = $1`, copied.Id, many); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(t.Context(), `INSERT INTO bank_transactions
SELECT (jsonb_populate_record(t, jsonb_build_object('id', gen_random_uuid(), 'source_key', sha256(n::text::bytea), 'booking_date', t.booking_date - n % 40))).*
FROM bank_transactions t, generate_series(1, $2::integer) n WHERE t.id = $1`, s.transaction("copied").Id, many); err != nil {
		t.Fatal(err)
	}

	app, err := pgx.Connect(t.Context(), f.app)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close(t.Context()) }()
	tx, err := app.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT set_config('app.business_id', $1, true)", business.String()); err != nil {
		t.Fatal(err)
	}
	q := sqlcgen.New(tx)
	found, err := bank.ReadOpen(t.Context(), q, business)
	if err != nil || len(found.Rows) != many+2 || len(found.Bookings) != many+1 {
		t.Fatalf("%d transactions, %d bookings, %v", len(found.Rows), len(found.Bookings), err)
	}
	var read int64
	if err := tx.QueryRow(t.Context(), "SELECT seq_tup_read + idx_tup_fetch FROM pg_stat_xact_user_tables WHERE schemaname = 'public' AND relname = 'bookings'").Scan(&read); err != nil {
		t.Fatal(err)
	}
	if read < many || read > 10*many {
		t.Errorf("read %d bookings of %d", read, many)
	}

	// The first booking is the one that the detail of the transaction has first.
	leads, err := found.Leads(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	with := 0
	for i, l := range leads {
		if i%10 != 0 && l.RestCents < 0 {
			continue
		}
		alone, err := bookkeeping.Unmatched(t.Context(), q, business, l.ID, 10)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case (l.First == nil) != (len(alone) == 0), l.RestCents > 0 && l.First != nil:
			t.Errorf("%s of %d: first %+v, alone %d", l.BookingDate.Format(time.DateOnly), l.RestCents, l.First, len(alone))
		case l.First != nil && l.First.Booking.ID != alone[0].ID:
			t.Errorf("%s: first %s, alone %s", l.BookingDate.Format(time.DateOnly), l.First.Booking.ID, alone[0].ID)
		case l.First != nil:
			with++
		}
	}
	if with == 0 {
		t.Error("no transaction has a booking")
	}
}

func TestPaidAmountsOfTheQuarters(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.October, 2, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).taxed()
	quarters := func() []string {
		t.Helper()
		out := []string{}
		got := s.overview("")
		var income, expense int64
		for _, q := range got.Quarters {
			out = append(out, fmt.Sprintf("Q%d %d %d", q.Quarter, q.IncomeCents, q.ExpenseCents))
			income, expense = income+q.IncomeCents, expense+q.ExpenseCents
		}
		if income != got.IncomeCents || expense != got.ExpenseCents {
			t.Errorf("the year has %d and %d, its quarters %d and %d", got.IncomeCents, got.ExpenseCents, income, expense)
		}
		return out
	}
	s.earned("2025-12-31", "taxable_income", 1900, 99)
	turn := s.earned("2026-01-01", "taxable_income", 1900, 11900)
	s.earned("2026-03-31", "vat_refund", 0, 500)
	s.spent("2026-04-01", "goods", 1900, 2380)
	// An asset counts in full on the day it is paid.
	s.bought("2026-06-30", 1900, 119000)
	s.earned("2026-07-01", "asset_sale", 0, 3000)
	s.spent("2026-09-30", "travel", 700, 107)
	wantStrings(t, quarters(), "Q1 12400 0", "Q2 0 121380", "Q3 3000 107", "Q4 0 0")

	// Another tax year moves no money, and amounts for the tax form are none.
	s.assign(turn, 2025, http.StatusOK)
	call[gen.ManualAmount](s.person, http.MethodPost, s.year(2026)+"/manual-amounts", object{"key": "home_office_lump_sum", "amount_cents": 126000, "note": "n"}, http.StatusCreated)
	wantStrings(t, quarters(), "Q1 12400 0", "Q2 0 121380", "Q3 3000 107", "Q4 0 0")

	// A payment, its part refund, a write-off and a reversal.
	invoice := s.issued(s.twoRates(1900))
	payment := s.pay(invoice, 6000)
	s.refund(invoice, 1000)
	call[gen.WriteOff](s.person, http.MethodPost, s.path(invoice)+"/write-offs", object{"amount_cents": 6900, "reason": "r"}, http.StatusCreated)
	s.importCSV(bankLine(f.today(), "-77.00", "Shop", "not booked"))
	wantStrings(t, quarters(), "Q1 12400 0", "Q2 0 121380", "Q3 3000 107", "Q4 5000 0")
	late := s.spent("2026-10-01", "goods", 0, 300)
	s.reverse(late)
	wantStrings(t, quarters(), "Q1 12400 0", "Q2 0 121380", "Q3 3000 107", "Q4 5000 0")
	refused(s.person, http.MethodPost, s.base+"/bookings/"+payment.Id.String()+"/reverse", nil, http.StatusConflict, gen.RefundTooHigh)
}

func TestThePreviousYearClosesAndReopens(t *testing.T) {
	f := newClosingFixture(t)
	s := f.person(ada).shop().books()
	s.earned("2025-03-01", "small_business_income", 0, 10000)
	previous := func() string {
		t.Helper()
		got := s.overview("").PreviousYear
		return fmt.Sprint(got.Year, got.Closed, got.ClosedAt != nil)
	}
	for _, step := range []struct {
		do   func()
		want string
	}{
		{func() {}, "2025 false false"},
		{func() { s.closeYear(2025) }, "2025 true true"},
		{func() { s.reopen(2025) }, "2025 false false"},
		{func() { s.closeYear(2025) }, "2025 true true"},
	} {
		step.do()
		if got := previous(); got != step.want {
			t.Errorf("previous year = %s, want %s", got, step.want)
		}
	}
}

func TestTheListKeepsWhatWasIssued(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC))
	s := f.person(ada).shop().books()
	in := s.due(14)
	in["subject"] = "Website"
	draft := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", in, http.StatusCreated)
	before := s.listed(draft)
	if before.Subject != "Website" || before.DueDate == nil || before.DueDate.String() != "2026-06-15" || before.UpdatedAt.Before(before.CreatedAt) {
		t.Errorf("draft = %+v", before)
	}
	in["revision"], in["subject"] = draft.Revision, "New website"
	draft = call[gen.Invoice](s.person, http.MethodPut, s.path(draft), in, http.StatusOK)
	after := s.listed(draft)
	if after.Subject != "New website" || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("edited = %+v", after)
	}
	// The name of the customer and the subject are the ones of the issue.
	issued := s.issue(draft)
	call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, object{"name": "Renamed"}, http.StatusOK)
	if row := s.listed(issued); row.CustomerName != "Beispiel GmbH" || row.Subject != "New website" || row.DueDate.String() != "2026-06-15" {
		t.Errorf("issued = %+v", row)
	}

	// A term counts from the day of the issue, so the due date of a draft moves with today.
	terms := call[gen.PaymentTerms](s.person, http.MethodGet, s.base+"/payment-terms", nil, http.StatusOK)
	relative := s.twoRates(0)
	for _, term := range terms.Items {
		if term.Days != nil && *term.Days == 14 {
			relative["payment_term_id"] = term.Id
		}
	}
	waiting := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", relative, http.StatusCreated)
	f.clock.Advance(2 * 24 * time.Hour)
	if row := s.listed(waiting); row.DueDate == nil || row.DueDate.String() != "2026-06-17" {
		t.Errorf("due = %v", row.DueDate)
	}
}

func TestTheOverviewOfAnotherBusiness(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop().books()
	s.issued(s.twoRates(0))
	refused(f.person(bob), http.MethodGet, s.base+"/overview", nil, http.StatusNotFound, gen.NotFound)
	if theirs := f.person(bob).shop().books().overview(""); theirs.Open.Count != 0 || theirs.TaskCount != 0 {
		t.Errorf("another business sees %+v", theirs)
	}
}
