// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

// bought books a purchase of an asset on the day.
func (b books) bought(day string, rate int, gross int64) gen.Booking {
	b.f.t.Helper()
	in := b.expense(b.receipt("r.pdf", aPDF).Id.String(), expenseLine("asset_purchase", rate, gross))
	in["payment_date"] = day
	return call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses", in, http.StatusCreated)
}

func entryInput(method, day string, life int) object {
	in := object{"name": "Laptop", "asset_group": "other_movable", "method": method, "acquired_on": day}
	if life != 0 {
		in["useful_life_months"] = life
	}
	return in
}

func fromPurchase(method, day string, life int, booking gen.Booking, gross int64) object {
	in := entryInput(method, day, life)
	in["purchase"] = object{"booking_id": booking.Id, "position": 1, "gross_cents": gross}
	return in
}

func older(method, day string, life int, cost int64, year int, value int64) object {
	in := entryInput(method, day, life)
	in["opening"] = object{"cost_cents": cost, "opening_year": year, "opening_value_cents": value}
	return in
}

func (b books) record(in object) gen.AssetDetail {
	b.f.t.Helper()
	return call[gen.AssetDetail](b.person, http.MethodPost, b.base+"/assets", in, http.StatusCreated)
}

func (b books) act(d gen.AssetDetail, action string, body any) gen.AssetDetail {
	b.f.t.Helper()
	return call[gen.AssetDetail](b.person, http.MethodPost, b.base+"/assets/"+d.Asset.Id.String()+"/"+action, body, http.StatusCreated)
}

func (b books) refusedAsset(in object, status int, code gen.ProblemCode) {
	b.f.t.Helper()
	refused(b.person, http.MethodPost, b.base+"/assets", in, status, code)
}

// schedule shows the years as "year depreciation remaining closing".
func schedule(d gen.AssetDetail) []string {
	out := []string{}
	for _, y := range d.Schedule {
		out = append(out, strings.Join([]string{
			strconv.Itoa(int(y.Year)), strconv.FormatInt(y.DepreciationCents, 10),
			strconv.FormatInt(y.RemainingValueCents, 10), strconv.FormatInt(y.ClosingCents, 10),
		}, " "))
	}
	return out
}

// figures shows the sums of a year as "category amount".
func (b books) figures(year int) []string {
	b.f.t.Helper()
	got := call[gen.DepreciationYear](b.person, http.MethodGet, b.base+"/depreciation/"+strconv.Itoa(year), nil, http.StatusOK)
	out := []string{}
	for _, c := range got.Categories {
		var sum int64
		for _, i := range c.Items {
			sum += i.AmountCents
		}
		if sum != c.AmountCents {
			b.f.t.Errorf("%s: the items add up to %d, the sum is %d", c.Category, sum, c.AmountCents)
		}
		out = append(out, string(c.Category)+" "+strconv.FormatInt(c.AmountCents, 10))
	}
	return out
}

func wantStrings(t *testing.T, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
}

func (b books) purchases() []gen.AssetPurchase {
	b.f.t.Helper()
	return call[gen.AssetPurchaseList](b.person, http.MethodGet, b.base+"/asset-purchases", nil, http.StatusOK).Items
}

func TestEntriesUseUpTheLineOfAPurchase(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	booking := b.bought("2026-03-01", 1900, 100000)
	if len(b.purchases()) != 1 || b.purchases()[0].RemainingCents != 100000 || booking.Lines[0].Position != 1 {
		t.Fatalf("purchases = %+v", b.purchases())
	}
	var vat, gross int64
	for _, part := range []int64{33333, 33333, 33334} {
		e := b.record(fromPurchase("linear", "2026-03-01", 36, booking, part)).Asset
		vat, gross = vat+e.VatCents, gross+e.GrossCents
		if e.CostCents != e.GrossCents-e.VatCents {
			t.Errorf("entry = %+v", e)
		}
	}
	if gross != 100000 || vat != -booking.Lines[0].VatCents {
		t.Errorf("the entries add up to %d with %d VAT", gross, vat)
	}
	if len(b.purchases()) != 0 {
		t.Errorf("purchases = %+v", b.purchases())
	}
	b.refusedAsset(fromPurchase("linear", "2026-03-01", 36, booking, 1), http.StatusBadRequest, gen.InvalidRequest)

	// The VAT of a rated line is computed, not entered.
	other := b.bought("2026-03-01", 1900, 100000)
	in := fromPurchase("linear", "2026-03-01", 36, other, 100000)
	in["purchase"].(object)["vat_cents"] = 1
	b.refusedAsset(in, http.StatusBadRequest, gen.InvalidRequest)
	// Neither is another expense a purchase.
	paper := call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses",
		b.expense(b.receipt("p.pdf", aPDF).Id.String(), expenseLine("goods", 1900, 100)), http.StatusCreated)
	b.refusedAsset(fromPurchase("linear", "2026-03-01", 36, paper, 100), http.StatusBadRequest, gen.InvalidRequest)
}

func TestASmallBusinessComparesTheNetPrice(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).shop().books()
	booking := b.bought("2026-03-01", 0, 95200)
	in := fromPurchase("low_value", "2026-03-01", 0, booking, 95200)
	b.refusedAsset(in, http.StatusBadRequest, gen.InvalidRequest)
	in["purchase"].(object)["vat_cents"] = 15200
	got := b.record(in)
	if got.Asset.CostCents != 95200 || got.Asset.VatCents != 15200 {
		t.Errorf("entry = %+v", got.Asset)
	}
	wantStrings(t, schedule(got), "2026 95200 0 0")
	wantStrings(t, b.figures(2026), "low_value_assets 95200")
}

func TestAnOlderAssetAndItsDisposals(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	got := b.record(older("degressive", "2024-04-01", 84, 1000000, 2026, 680000))
	before := []string{
		"2026 136000 0 544000", "2027 128000 0 416000", "2028 128000 0 288000", "2029 128000 0 160000",
		"2030 128000 0 32000", "2031 32000 0 0",
	}
	wantStrings(t, schedule(got), before...)
	wantStrings(t, b.figures(2026), "depreciation_movable 136000")
	wantStrings(t, b.figures(2025))

	for _, tt := range []struct {
		kind  string
		value any
		want  []string
	}{
		{"sale", nil, []string{"depreciation_movable 34000", "asset_remaining_value 646000"}},
		{"loss", nil, []string{"depreciation_movable 34000", "asset_remaining_value 646000"}},
		{"withdrawal", 50000, []string{"asset_sale 50000", "depreciation_movable 34000", "asset_remaining_value 646000"}},
	} {
		body := object{"kind": tt.kind, "disposed_on": "2026-03-15"}
		if tt.value != nil {
			body["value_cents"] = tt.value
		}
		disposed := b.act(got, "dispose", body)
		wantStrings(t, schedule(disposed), "2026 34000 646000 0")
		wantStrings(t, b.figures(2026), tt.want...)
		refused(b.person, http.MethodPost, b.base+"/assets/"+got.Asset.Id.String()+"/dispose", body, http.StatusConflict, gen.AssetDisposed)
		refused(b.person, http.MethodPost, b.base+"/assets/"+got.Asset.Id.String()+"/reverse", nil, http.StatusConflict, gen.AssetDisposed)
		back := b.act(got, "reverse-disposal", nil)
		if back.Asset.Disposal != nil {
			t.Errorf("%s is still disposed", tt.kind)
		}
		wantStrings(t, schedule(back), before...)
		wantStrings(t, b.figures(2026), "depreciation_movable 136000")
	}
	path := b.base + "/assets/" + got.Asset.Id.String()
	refused(b.person, http.MethodPost, path+"/reverse-disposal", nil, http.StatusConflict, gen.Conflict)
	for _, body := range []object{
		{"kind": "sale", "disposed_on": "2025-12-31"},
		{"kind": "sale", "disposed_on": "2999-01-01"},
		{"kind": "sale", "disposed_on": "2026-03-01", "value_cents": 1},
		{"kind": "withdrawal", "disposed_on": "2026-03-01"},
	} {
		refused(b.person, http.MethodPost, path+"/dispose", body, http.StatusBadRequest, gen.InvalidRequest)
	}

	reversed := b.act(got, "reverse", nil)
	if !reversed.Asset.Reversed || len(reversed.Schedule) != 0 {
		t.Errorf("reversed = %+v", reversed)
	}
	wantStrings(t, b.figures(2026))
	refused(b.person, http.MethodPost, path+"/reverse", nil, http.StatusConflict, gen.AlreadyReversed)
	list := call[gen.AssetList](b.person, http.MethodGet, b.base+"/assets", nil, http.StatusOK)
	if len(list.Items) != 1 || !list.Items[0].Reversed {
		t.Errorf("list = %+v", list.Items)
	}
}

func TestAYearHasEitherAPoolOrLowValueAssets(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	first := b.record(fromPurchase("pool", "2026-03-01", 0, b.bought("2026-03-01", 0, 33333), 33333))
	b.record(fromPurchase("pool", "2026-05-01", 0, b.bought("2026-05-01", 0, 40001), 40001))
	low := fromPurchase("low_value", "2026-06-01", 0, b.bought("2026-06-01", 0, 30000), 30000)
	b.refusedAsset(low, http.StatusConflict, gen.PoolMixed)
	// Up to 250 EUR is not part of the choice, and neither is another year or method.
	b.record(fromPurchase("low_value", "2026-06-01", 0, b.bought("2026-06-01", 0, 25000), 25000))
	b.record(fromPurchase("low_value", "2025-06-01", 0, b.bought("2025-06-01", 0, 30000), 30000))
	b.record(fromPurchase("linear", "2026-06-01", 12, b.bought("2026-06-01", 0, 30000), 30000))
	b.record(fromPurchase("low_value", "2024-06-01", 0, b.bought("2024-06-01", 0, 30000), 30000))
	b.refusedAsset(fromPurchase("pool", "2024-06-01", 0, b.bought("2024-06-01", 0, 30000), 30000), http.StatusConflict, gen.PoolMixed)

	got := call[gen.AssetDetail](b.person, http.MethodGet, b.base+"/assets/"+first.Asset.Id.String(), nil, http.StatusOK)
	pool := []string{"2026 14667 0 58667", "2027 14667 0 44000", "2028 14666 0 29334", "2029 14667 0 14667", "2030 14667 0 0"}
	wantStrings(t, schedule(got), pool...)
	if got.Pool == nil || got.Pool.SumCents != 73334 || len(got.Pool.Assets) != 2 {
		t.Errorf("pool = %+v", got.Pool)
	}
	wantStrings(t, schedule(b.act(got, "dispose", object{"kind": "loss", "disposed_on": "2026-07-01"})), pool...)
	wantStrings(t, b.figures(2027), "depreciation_movable 12500", "pool_release 14667")
}

func TestAnExpenseWithAnEntryIsNotReversed(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	booking := b.bought("2026-03-01", 1900, 119000)
	entry := b.record(fromPurchase("linear", "2026-03-01", 36, booking, 119000))
	path := b.base + "/bookings/" + booking.Id.String() + "/reverse"
	refused(b.person, http.MethodPost, path, nil, http.StatusConflict, gen.AssetExists)
	b.act(entry, "reverse", nil)
	b.reverse(booking)
	if len(b.purchases()) != 0 {
		t.Errorf("a reversed expense is offered: %+v", b.purchases())
	}
	b.refusedAsset(fromPurchase("linear", "2026-03-01", 36, booking, 100), http.StatusConflict, gen.AlreadyReversed)
}

func TestTwoEntriesForTheRestOfALine(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	in := fromPurchase("linear", "2026-03-01", 36, b.bought("2026-03-01", 1900, 119000), 119000)
	codes := make([]int, 2)
	var both sync.WaitGroup
	for i := range codes {
		both.Go(func() { codes[i] = b.do(http.MethodPost, b.base+"/assets", in).Code })
	}
	both.Wait()
	if codes[0]+codes[1] != http.StatusCreated+http.StatusBadRequest {
		t.Errorf("answers = %v", codes)
	}
}

func TestAnEntryAndTheReversalOfItsExpense(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	booking := b.bought("2026-03-01", 1900, 119000)
	requests := []struct {
		path string
		body any
	}{
		{b.base + "/assets", fromPurchase("linear", "2026-03-01", 36, booking, 119000)},
		{b.base + "/bookings/" + booking.Id.String() + "/reverse", nil},
	}
	codes := make([]int, len(requests))
	var both sync.WaitGroup
	for i, r := range requests {
		both.Go(func() { codes[i] = b.do(http.MethodPost, r.path, r.body).Code })
	}
	both.Wait()
	// The one that comes second finds what the first did: the entry, or the reversal.
	if codes[0]+codes[1] != http.StatusCreated+http.StatusConflict {
		t.Errorf("answers = %v", codes)
	}
}

func TestAssetsOfAnotherBusinessDoNotExist(t *testing.T) {
	f := newFixture(t)
	mine := f.person(ada).shop().books()
	theirs := f.person(bob).shop().books()
	booking := theirs.bought("2026-03-01", 0, 30000)
	entry := theirs.record(older("linear", "2025-01-01", 60, 30000, 2026, 24000))
	path := mine.base + "/assets/" + entry.Asset.Id.String()
	refused(mine.person, http.MethodGet, path, nil, http.StatusNotFound, gen.NotFound)
	for _, action := range []string{"/reverse", "/reverse-disposal"} {
		refused(mine.person, http.MethodPost, path+action, nil, http.StatusNotFound, gen.NotFound)
	}
	mine.refusedAsset(fromPurchase("linear", "2026-03-01", 36, booking, 100), http.StatusBadRequest, gen.InvalidRequest)
	if len(mine.purchases()) != 0 {
		t.Errorf("purchases = %+v", mine.purchases())
	}
	wantStrings(t, mine.figures(2026))
}
