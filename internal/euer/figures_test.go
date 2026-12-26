// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/category"
)

func TestEveryMappingHoldsEveryCategory(t *testing.T) {
	t.Parallel()
	want := []string{}
	for _, c := range category.All() {
		if c.Key != category.AssetPurchase {
			want = append(want, c.Key)
		}
	}
	slices.Sort(want)
	for _, year := range []int{2024, 2025, 2026} {
		m, ok := MappingOf(year)
		if !ok || m.TaxYear != year || !m.Checked || m.CheckedOn == "" || m.Source == "" {
			t.Fatalf("%d: %v %+v", year, ok, m)
		}
		got := []string{}
		for key, k := range m.Keys {
			got = append(got, key)
			if k.Line < 12 || k.Code == "" || k.Label == "" || (k.Side != SideIncome && k.Side != SideExpense) || k.Sign < -1 || k.Sign > 1 {
				t.Errorf("%d %s: %+v", year, key, k)
			}
		}
		slices.Sort(got)
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("keys of %d (-categories +mapping):\n%s", year, diff)
		}
	}
	for year, line := range map[int]int{2025: 27, 2026: 29} {
		if m, _ := MappingOf(year); m.Keys["goods"].Line != line {
			t.Errorf("goods of %d is line %d, want %d", year, m.Keys["goods"].Line, line)
		}
	}
	if _, ok := MappingOf(2027); ok {
		t.Error("2027 has a mapping")
	}
}

// The forms of 2024 and 2025 number these lines alike and word them differently, and a close stores
// the words.
func TestWordingOfEachForm(t *testing.T) {
	t.Parallel()
	const (
		small = "Betriebseinnahmen als umsatzsteuerlicher Kleinunternehmer (nach § 19 Abs. 1 UStG)"
		free  = "Betriebseinnahmen, die umsatzsteuerfrei"
		rest  = " oder nicht umsatzsteuerbar sind oder nach § 12 Abs. 3 UStG dem ermäßigten Steuersatz von 0 % " +
			"unterliegen oder für die der Leistungsempfänger die Umsatzsteuer nach § 13b UStG schuldet"
	)
	for year, want := range map[int]map[string]string{
		2024: {category.SmallBusinessIncome: small, category.TaxFreeIncome: free + rest},
		2025: {category.SmallBusinessIncome: small + " ohne Beträge laut Zeilen 18 bis 22", category.TaxFreeIncome: free + " (§ 4 UStG)" + rest},
	} {
		m, _ := MappingOf(year)
		for key, label := range want {
			if got := m.Keys[key].Label; got != label {
				t.Errorf("%d %s: %q, want %q", year, key, got, label)
			}
		}
	}
}

// show gives the rows with an amount as "line key amount".
func show(f FiguresV1) []string {
	out := []string{}
	for _, r := range f.Rows {
		if r.AmountCents != 0 {
			out = append(out, strconv.Itoa(r.Line)+" "+r.Key+" "+strconv.FormatInt(r.AmountCents, 10))
		}
	}
	return out
}

func TestFigures(t *testing.T) {
	t.Parallel()
	register := asset.Figures{Sums: []asset.Sum{
		{Category: category.AssetSale, AmountCents: 300},
		{Category: category.MovableDepreciation, AmountCents: 2000},
	}}
	// Refunds and reversals are part of the sums of the books already: they are booked negative.
	tests := map[string]struct {
		year            int
		books           []booked
		register        asset.Figures
		manual          map[string]int64
		rows            []string
		income, expense int64
	}{
		"standard VAT": {
			year: 2025,
			books: []booked{
				{category.TaxableIncome, 10000, 1900},
				{category.AssetSale, 100, 19},
				{category.VATRefund, 500, 0},
				{"goods", -1000, -190},
				{"meals_deductible", -700, -190},
				{"meals_non_deductible", -300, 0},
				{category.AssetPurchase, -50000, -9500},
				{"vat_payment", -800, 0},
			},
			register: register,
			manual:   map[string]int64{category.WithdrawalVAT: 76, category.PrivateCarUse: 400, category.CommuteCosts: 250, category.CommuteAllowance: 90},
			rows: []string{
				"15 taxable_income 10000", "17 vat_received 1919", "17 withdrawal_vat 76", "18 vat_refund 500", "19 asset_sale 400",
				"20 private_car_use 400", "27 goods 1000", "33 depreciation_movable 2000", "57 input_vat 9880", "58 vat_payment 800",
				"63 meals_non_deductible 300", "63 meals_deductible 700", "72 commute_costs 250", "73 commute_allowance 90",
			},
			income: 10000 + 1919 + 76 + 500 + 400 + 400,
			// The not deductible meals are shown and not summed, the commute costs are subtracted.
			expense: 1000 + 2000 + 9880 + 800 + 700 - 250 + 90,
		},
		"small business": {
			year: 2026,
			books: []booked{
				{category.SmallBusinessIncome, 11900, 0},
				{"goods", -1190, 0},
			},
			rows:   []string{"12 small_business_income 11900", "29 goods 1190"},
			income: 11900, expense: 1190,
		},
		"a year without a form": {
			year:   2027,
			books:  []booked{{category.TaxableIncome, 100, 19}, {"goods", -50, 0}},
			rows:   []string{"0 taxable_income 100", "0 vat_received 19", "0 goods 50"},
			income: 119, expense: 50,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := compose(tt.year, amounts(tt.books, tt.register, tt.manual))
			if diff := cmp.Diff(tt.rows, show(got)); diff != "" {
				t.Errorf("rows (-want +got):\n%s", diff)
			}
			if got.IncomeCents != tt.income || got.ExpenseCents != tt.expense {
				t.Errorf("sums = %d and %d, want %d and %d", got.IncomeCents, got.ExpenseCents, tt.income, tt.expense)
			}
		})
	}
}

// Stored figures never change shape: this is what a close of version 1 holds.
func TestFiguresV1KeepItsShape(t *testing.T) {
	t.Parallel()
	const stored = `{"version":1,"year":2025,"source":"s","checked":true,"income_total":{"line":23,"code":"159"},` +
		`"expense_total":{"line":75,"code":"199"},"rows":[{"key":"taxable_income","line":15,"code":"112","label":"l","side":"income",` +
		`"sign":1,"amount_cents":100}],"income_cents":100,"expense_cents":0}`
	f, err := Decode([]byte(stored))
	if err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(stored, string(again)); diff != "" {
		t.Errorf("(-stored +written):\n%s", diff)
	}
	if _, err := Decode([]byte(`{"version":2}`)); err == nil {
		t.Error("read figures of another version")
	}
}

func TestNeighborYear(t *testing.T) {
	t.Parallel()
	for day, want := range map[string]int{
		"2025-12-21": 0, "2025-12-22": 2026, "2025-12-31": 2026, "2026-01-01": 2025, "2026-01-10": 2025, "2026-01-11": 0,
	} {
		paid, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := NeighborYear(paid)
		if got != want || ok != (want != 0) {
			t.Errorf("%s = %d, %v, want %d", day, got, ok, want)
		}
	}
}
