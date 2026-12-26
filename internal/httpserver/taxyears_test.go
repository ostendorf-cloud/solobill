// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

func (b books) year(year int) string { return b.base + "/tax-years/" + strconv.Itoa(year) }

// assetSchedule gives the rows of a year with an amount as "line section pool-year item amount".
func (b books) assetSchedule(year int) (gen.AssetSchedule, []string) {
	b.f.t.Helper()
	got := call[gen.AssetSchedule](b.person, http.MethodGet, b.year(year)+"/asset-schedule", nil, http.StatusOK)
	rows := []string{}
	for _, r := range got.Figures.Rows {
		if r.AmountCents != 0 {
			rows = append(rows, fmt.Sprintf("%d %s %d %s %d", r.Line, r.Section, r.PoolYear, r.Item, r.AmountCents))
		}
	}
	return got, rows
}

// statement gives the rows of a year with an amount as "line key amount".
func (b books) statement(year int) (gen.IncomeSurplusStatement, []string) {
	b.f.t.Helper()
	got := call[gen.IncomeSurplusStatement](b.person, http.MethodGet, b.year(year)+"/income-surplus-statement", nil, http.StatusOK)
	rows := []string{}
	for _, r := range got.Figures.Rows {
		if r.AmountCents != 0 {
			rows = append(rows, strconv.Itoa(int(r.Line))+" "+r.Key+" "+strconv.FormatInt(r.AmountCents, 10))
		}
	}
	return got, rows
}

// spent books an expense of one line on a day.
func (b books) spent(day, category string, rate int, gross int64) gen.Booking {
	b.f.t.Helper()
	in := b.expense(b.receipt("r.pdf", aPDF).Id.String(), expenseLine(category, rate, gross))
	in["payment_date"] = day
	return call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses", in, http.StatusCreated)
}

// earned books other income on a day.
func (b books) earned(day, category string, rate int, gross int64) gen.Booking {
	b.f.t.Helper()
	return call[gen.Booking](b.person, http.MethodPost, b.base+"/other-income", object{
		"description": "d", "category": category, "vat_rate_permyriad": rate, "gross_cents": gross, "payment_date": day,
		"money_account_id": b.account,
	}, http.StatusCreated)
}

func (b books) assign(booking gen.Booking, year, status int) gen.TurnOfYearEntry {
	b.f.t.Helper()
	return call[gen.TurnOfYearEntry](b.person, http.MethodPost, b.base+"/bookings/"+booking.Id.String()+"/assign-tax-year",
		object{"tax_year": year}, status)
}

func (b books) enter(key string, cents int64) {
	b.f.t.Helper()
	call[gen.ManualAmount](b.person, http.MethodPost, b.year(2025)+"/manual-amounts",
		object{"key": key, "amount_cents": cents, "note": "why"}, http.StatusCreated)
}

func (b books) check(year int) gen.ClosingCheck {
	b.f.t.Helper()
	return call[gen.ClosingCheck](b.person, http.MethodGet, b.year(year)+"/closing-check", nil, http.StatusOK)
}

func (b books) closeYear(year int) gen.TaxYearClosing {
	b.f.t.Helper()
	return call[gen.TaxYearClosing](b.person, http.MethodPost, b.year(year)+"/close",
		object{"figures_sha256": b.check(year).FiguresSha256, "note": "filed"}, http.StatusCreated)
}

func (b books) reopen(year int) gen.TaxYearClosing {
	b.f.t.Helper()
	return call[gen.TaxYearClosing](b.person, http.MethodPost, b.year(year)+"/reopen", object{"reason": "a receipt was missing"}, http.StatusOK)
}

func blockers(c gen.ClosingCheck) []string {
	out := []string{}
	for _, b := range c.Blockers {
		out = append(out, string(b))
	}
	return out
}

func warnings(c gen.ClosingCheck) []string {
	out := []string{}
	for _, w := range c.Warnings {
		out = append(out, string(w))
	}
	return out
}

func TestTheStatementAndTheTurnOfTheYear(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	b.earned("2025-12-10", "taxable_income", 1900, 11900)
	late := b.earned("2026-01-05", "taxable_income", 1900, 23800)
	b.spent("2025-11-02", "meals_deductible", 1900, 1190)
	b.spent("2025-11-03", "goods", 1900, 595)
	mistake := b.spent("2025-11-04", "goods", 1900, 119)
	b.reverse(mistake)
	asset := b.bought("2025-06-01", 1900, 59500)
	b.record(fromPurchase("low_value", "2025-06-01", 0, asset, 59500))
	b.enter("commute_costs", 500)
	b.enter("commute_costs", 300)
	b.enter("commute_allowance", 200)
	b.enter("home_office_lump_sum", 126000)

	got, rows := b.statement(2025)
	wantStrings(t, rows,
		"15 taxable_income 10000", "17 vat_received 1900", "27 goods 500", "36 low_value_assets 50000", "57 input_vat 9785",
		"63 meals_deductible 1000", "65 home_office_lump_sum 126000", "72 commute_costs 300", "73 commute_allowance 200")
	if got.Closed || !got.Figures.Checked || got.Figures.IncomeCents != 11900 || got.Figures.ExpenseCents != 500+50000+9785+1000+126000-300+200 {
		t.Errorf("statement = %+v", got)
	}

	// Each amount opens its bookings.
	entries := func(year int, category string) []int64 {
		out := []int64{}
		for _, e := range call[gen.TaxYearEntryList](b.person, http.MethodGet, b.year(year)+"/entries?category="+category, nil, http.StatusOK).Items {
			out = append(out, e.AmountCents)
		}
		return out
	}
	if got := entries(2025, "goods"); len(got) != 3 || got[0]+got[1]+got[2] != 500 {
		t.Errorf("entries of goods = %v", got)
	}
	var vat int64
	for _, a := range entries(2025, "input_vat") {
		vat += a
	}
	if vat != 9785 {
		t.Errorf("entries of the input VAT add up to %d", vat)
	}
	refused(b.person, http.MethodGet, b.year(2025)+"/entries?category=low_value_assets", nil, http.StatusBadRequest, gen.InvalidRequest)

	// The payment of 5 January counts in the old year after an assignment: both years change.
	list := call[gen.TurnOfYearEntryList](b.person, http.MethodGet, b.year(2025)+"/turn-of-year-entries", nil, http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].BookingId != late.Id || list.Items[0].TaxYear != 2026 || list.Items[0].Reviewed {
		t.Fatalf("turn of the year = %+v", list.Items)
	}
	// The receipt of the reversed expense has no expense any more.
	wantStrings(t, warnings(b.check(2025)), "turn_of_year_unreviewed", "receipts_without_expense")
	if e := b.assign(late, 2025, http.StatusOK); e.TaxYear != 2025 || !e.Reviewed {
		t.Errorf("assigned = %+v", e)
	}
	_, rows = b.statement(2025)
	if rows[0] != "15 taxable_income 30000" {
		t.Errorf("after the assignment: %v", rows)
	}
	_, rows = b.statement(2026)
	wantStrings(t, rows)
	wantStrings(t, warnings(b.check(2025)), "receipts_without_expense")
	// Its own year marks it as reviewed.
	if e := b.assign(late, 2026, http.StatusOK); e.TaxYear != 2026 || !e.Reviewed {
		t.Errorf("assigned back = %+v", e)
	}
	b.assign(late, 2024, http.StatusBadRequest)
	b.assign(mistake, 2025, http.StatusConflict)
	outside := b.earned("2025-03-01", "vat_refund", 0, 100)
	b.assign(outside, 2025, http.StatusConflict)

	// Every revision stays.
	manual := call[gen.ManualAmountList](b.person, http.MethodGet, b.year(2025)+"/manual-amounts", nil, http.StatusOK).Items
	if len(manual) != 4 || manual[2].Revision != 2 || manual[2].AmountCents != 300 || manual[2].CreatedBy == "" {
		t.Errorf("manual amounts = %+v", manual)
	}
	refused(b.person, http.MethodPost, b.year(2025)+"/manual-amounts", object{"key": "goods", "amount_cents": 1, "note": "n"},
		http.StatusBadRequest, gen.InvalidRequest)
	refused(b.person, http.MethodPost, b.year(2025)+"/manual-amounts", object{"key": "commute_costs", "amount_cents": 1, "note": " "},
		http.StatusBadRequest, gen.InvalidRequest)
}

func TestASmallBusinessCountsGross(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).shop().books()
	b.earned("2025-03-01", "small_business_income", 0, 11900)
	b.spent("2025-03-02", "goods", 0, 1190)
	got, rows := b.statement(2025)
	wantStrings(t, rows, "12 small_business_income 11900", "27 goods 1190")
	if got.Figures.IncomeCents != 11900 || got.Figures.ExpenseCents != 1190 {
		t.Errorf("sums = %+v", got.Figures)
	}
}

func TestClosingAndReopeningAYear(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).taxed()
	member := books{shop: shop{person: owner.join("member@example.com", "member"), id: owner.id, base: owner.base}, account: owner.account}
	invoice := owner.issue(owner.draft(1900))
	old := owner.earned("2025-03-01", "taxable_income", 1900, 11900)
	owner.receipt("loose.pdf", aPDF)
	purchase := owner.bought("2025-06-01", 1900, 11900)

	current := f.clock.Now().Year()
	wantStrings(t, blockers(owner.check(current)), "too_early")
	wantStrings(t, blockers(owner.check(2023)), "no_checked_mapping")
	check := owner.check(2025)
	wantStrings(t, blockers(check), "asset_entry_missing")
	wantStrings(t, warnings(check), "receipts_without_expense")
	refused(owner.person, http.MethodPost, owner.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256},
		http.StatusConflict, gen.YearNotClosable)
	owner.record(fromPurchase("low_value", "2025-06-01", 0, purchase, 11900))
	owner.earned("2024-03-01", "vat_refund", 0, 100)

	check = owner.check(2025)
	wantStrings(t, blockers(check))
	wantStrings(t, warnings(check), "earlier_year_open", "receipts_without_expense")
	member.earned("2025-04-01", "vat_refund", 0, 5)
	refused(owner.person, http.MethodPost, owner.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256},
		http.StatusConflict, gen.FiguresChanged)
	refused(member.person, http.MethodPost, owner.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256},
		http.StatusForbidden, gen.Forbidden)
	first := owner.closeYear(2025)
	if first.Revision != 1 || first.Note != "filed" || first.ClosedBy == "" || first.Reopening != nil {
		t.Errorf("first close = %+v", first)
	}

	// A closed year returns the stored figures and refuses whatever would change them.
	got, _ := owner.statement(2025)
	if !got.Closed || got.ClosedAt == nil || got.Figures.IncomeCents != first.Figures.IncomeCents {
		t.Errorf("statement of a closed year = %+v", got)
	}
	closedYear := func(method, path string, body any) {
		t.Helper()
		p := refused(owner.person, method, path, body, http.StatusConflict, gen.YearClosed)
		if p.Detail == nil || *p.Detail != "The year 2025 is closed. An owner can open it again." {
			t.Errorf("%s: detail = %v", path, p.Detail)
		}
	}
	income := object{"description": "d", "category": "vat_refund", "vat_rate_permyriad": 0, "gross_cents": 1, "payment_date": "2025-05-01", "money_account_id": owner.account}
	closedYear(http.MethodPost, owner.base+"/other-income", income)
	spent := owner.expense(owner.receipt("x.pdf", aPDF).Id.String(), expenseLine("goods", 1900, 100))
	spent["payment_date"] = "2025-05-01"
	closedYear(http.MethodPost, owner.base+"/expenses", spent)
	closedYear(http.MethodPost, owner.base+"/invoices/"+invoice.Id.String()+"/payments",
		object{"amount_cents": 1, "payment_date": "2025-05-01", "money_account_id": owner.account})
	closedYear(http.MethodPost, owner.base+"/bookings/"+old.Id.String()+"/reverse", nil)
	closedYear(http.MethodPost, owner.base+"/assets", older("linear", "2024-01-01", 36, 1000, 2025, 500))
	closedYear(http.MethodPost, owner.year(2025)+"/manual-amounts", object{"key": "commute_costs", "amount_cents": 1, "note": "n"})
	closedYear(http.MethodPost, owner.year(2025)+"/close", object{"figures_sha256": first.FiguresSha256})
	// A write-off moves no money.
	call[gen.WriteOff](owner.person, http.MethodPost, owner.base+"/invoices/"+invoice.Id.String()+"/write-offs",
		object{"amount_cents": invoice.Totals.GrossCents, "reason": "r"}, http.StatusCreated)

	refused(member.person, http.MethodPost, owner.year(2025)+"/reopen", object{"reason": "r"}, http.StatusForbidden, gen.Forbidden)
	refused(owner.person, http.MethodPost, owner.year(2025)+"/reopen", object{"reason": " "}, http.StatusBadRequest, gen.InvalidRequest)
	opened := owner.reopen(2025)
	if opened.Reopening == nil || opened.Reopening.Reason != "a receipt was missing" || opened.Reopening.ReopenedBy == "" {
		t.Errorf("reopened = %+v", opened)
	}
	refused(owner.person, http.MethodPost, owner.year(2025)+"/reopen", object{"reason": "r"}, http.StatusConflict, gen.Conflict)
	owner.earned("2025-07-01", "taxable_income", 1900, 1190)
	second := owner.closeYear(2025)

	history := call[gen.TaxYearClosingList](owner.person, http.MethodGet, owner.year(2025)+"/closings", nil, http.StatusOK).Items
	if len(history) != 2 || history[0].Id != second.Id || history[0].Revision != 2 || history[1].Reopening == nil ||
		history[0].Figures.IncomeCents != history[1].Figures.IncomeCents+1190 || history[0].FiguresSha256 == history[1].FiguresSha256 {
		t.Errorf("history = %+v", history)
	}
}

// The transfers of the asset schedule are the amounts of the statement of the same year.
func TestTheAssetSchedule(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).taxed()
	owner.record(older("linear", "2024-07-01", 36, 360000, 2025, 300000))
	laptop := owner.record(fromPurchase("linear", "2025-03-01", 36, owner.bought("2025-03-01", 1900, 119000), 119000))
	owner.record(fromPurchase("pool", "2025-05-01", 0, owner.bought("2025-05-01", 1900, 59500), 59500))
	sold := owner.record(older("linear", "2023-01-01", 60, 60000, 2025, 36000))
	owner.act(sold, "dispose", object{"kind": "loss", "disposed_on": "2025-06-15"})

	open, rows := owner.assetSchedule(2025)
	if open.Closed || open.Stored || !open.Figures.Checked || open.Figures.Source == "" || len(open.Figures.Rows) != 44 {
		t.Errorf("schedule = %+v", open)
	}
	wantStrings(t, rows,
		"55 other_movable 0 cost 420000", "56 other_movable 0 opening 336000", "57 other_movable 0 additions 100000",
		"59 other_movable 0 depreciation 153778", "60 other_movable 0 disposals 30000", "61 other_movable 0 closing 252222",
		"63 movable_total 0 depreciation 153778", "64 pool 2025 additions 50000", "65 pool 2025 depreciation 10000",
		"66 pool 2025 closing 40000", "82 pool_total 0 depreciation 10000")
	if laptop.Asset.CostCents != 100000 {
		t.Errorf("cost = %d", laptop.Asset.CostCents)
	}
	statement, _ := owner.statement(2025)
	amounts := map[string]int64{}
	for _, r := range statement.Figures.Rows {
		amounts[r.Key] = r.AmountCents
	}
	sums := map[string]int64{}
	for _, r := range open.Figures.Rows {
		switch {
		case r.Section == "intangible" && r.Item == "depreciation":
			sums["depreciation_intangible"] += r.AmountCents
		case r.Section == "movable_total":
			sums["depreciation_movable"] += r.AmountCents
		case r.Section == "pool_total":
			sums["pool_release"] += r.AmountCents
		case r.Item == "disposals":
			sums["asset_remaining_value"] += r.AmountCents
		}
	}
	for _, key := range []string{"depreciation_intangible", "depreciation_movable", "pool_release", "asset_remaining_value"} {
		if sums[key] != amounts[key] {
			t.Errorf("%s = %d, the statement has %d", key, sums[key], amounts[key])
		}
	}

	// An entry with nothing left moves no figure of the statement, and the schedule it changes
	// refuses the close.
	check := owner.check(2025)
	owner.record(older("linear", "2010-01-10", 36, 100000, 2025, 0))
	refused(owner.person, http.MethodPost, owner.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256},
		http.StatusConflict, gen.FiguresChanged)

	closing := owner.closeYear(2025)
	if closing.AssetSchedule == nil || closing.AssetScheduleSha256 == nil || len(*closing.AssetScheduleSha256) != 64 ||
		*closing.AssetScheduleSha256 == closing.FiguresSha256 {
		t.Fatalf("closing = %+v", closing)
	}
	reader := books{shop: shop{person: owner.join("reader@example.com", "read_only"), id: owner.id, base: owner.base}}
	closed, _ := reader.assetSchedule(2025)
	if !closed.Closed || !closed.Stored {
		t.Errorf("schedule of a closed year = %+v", closed)
	}
	if diff := cmp.Diff(*closing.AssetSchedule, closed.Figures); diff != "" {
		t.Errorf("stored schedule (-close +year):\n%s", diff)
	}
	history := call[gen.TaxYearClosingList](owner.person, http.MethodGet, owner.year(2025)+"/closings", nil, http.StatusOK).Items
	if len(history) != 1 || history[0].AssetSchedule == nil || *history[0].AssetScheduleSha256 != *closing.AssetScheduleSha256 {
		t.Errorf("history = %+v", history)
	}

	// The unchecked form of 2024 does not stand against its close.
	if c := owner.closeYear(2024); !c.Figures.Checked || c.AssetSchedule == nil || c.AssetSchedule.Checked {
		t.Errorf("close of 2024 = %+v", c.AssetSchedule)
	}
	// A year without a form has the lines with an amount only.
	unmapped, later := owner.assetSchedule(2027)
	if unmapped.Figures.Checked || unmapped.Figures.Source != "" || len(later) == 0 || len(later) != len(unmapped.Figures.Rows) || later[0][:2] != "0 " {
		t.Errorf("schedule of 2027 = %+v", unmapped)
	}
}

// A year closed before the schedule was stored shows the computed one, which the lock keeps.
func TestTheAssetScheduleOfAnOlderClose(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).taxed()
	owner.record(older("linear", "2024-07-01", 36, 360000, 2025, 300000))
	conn, err := pgx.Connect(t.Context(), f.database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	const figures = `{"version":1,"year":2025,"rows":[]}`
	_, err = conn.Exec(t.Context(), `INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, note, created_by)
		SELECT '01900000-0000-7000-8000-000000000001', business_id, 2025, 1, $2::bytea, sha256($2::bytea), '', user_id
		FROM memberships WHERE business_id = $1`, owner.id, []byte(figures))
	if err != nil {
		t.Fatal(err)
	}

	before, rows := owner.assetSchedule(2025)
	if !before.Closed || before.Stored {
		t.Errorf("schedule = %+v", before)
	}
	owner.record(older("linear", "2020-01-01", 120, 120000, 2026, 48000))
	_, after := owner.assetSchedule(2025)
	wantStrings(t, after, rows...)
	history := call[gen.TaxYearClosingList](owner.person, http.MethodGet, owner.year(2025)+"/closings", nil, http.StatusOK).Items
	if len(history) != 1 || history[0].AssetSchedule != nil || history[0].AssetScheduleSha256 != nil {
		t.Errorf("history = %+v", history)
	}
}
