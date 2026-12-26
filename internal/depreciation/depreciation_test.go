// SPDX-License-Identifier: Elastic-2.0

package depreciation_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/depreciation"
)

func on(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func deductions(years []depreciation.Year) []int64 {
	out := []int64{}
	for _, y := range years {
		out = append(out, y.DepreciationCents)
	}
	return out
}

// The figures are computed by hand in exact fractions. The documentation shows them.
func TestSchedules(t *testing.T) {
	t.Parallel()
	march := on(2026, time.March, 31)
	for name, tt := range map[string]struct {
		asset depreciation.Asset
		first int
		want  []int64
	}{
		"linear": {
			depreciation.Asset{Method: depreciation.Linear, Acquired: on(2026, time.March, 15), LifeMonths: 36, CostCents: 149900},
			2026,
			[]int64{41639, 49967, 49966, 8328},
		},
		"degressive at 30 percent": {
			depreciation.Asset{Method: depreciation.Degressive, Acquired: on(2025, time.July, 1), LifeMonths: 84, CostCents: 1000000},
			2025,
			[]int64{150000, 255000, 178500, 124950, 87465, 81634, 81634, 40817},
		},
		"degressive at 20 percent": {
			depreciation.Asset{Method: depreciation.Degressive, Acquired: on(2024, time.April, 1), LifeMonths: 84, CostCents: 1000000},
			2024,
			[]int64{150000, 170000, 136000, 128000, 128000, 128000, 128000, 32000},
		},
		"the same from what is left in 2026": {
			depreciation.Asset{
				Method: depreciation.Degressive, Acquired: on(2024, time.April, 1), LifeMonths: 84, CostCents: 1000000,
				Opening: &depreciation.Opening{Year: 2026, ValueCents: 680000},
			},
			2026,
			[]int64{136000, 128000, 128000, 128000, 128000, 32000},
		},
		"degressive at 25 percent": {
			depreciation.Asset{Method: depreciation.Degressive, Acquired: on(2021, time.January, 1), LifeMonths: 60, CostCents: 500000},
			2021,
			[]int64{125000, 93750, 93750, 93750, 93750},
		},
		"sold in March of the second year": {
			depreciation.Asset{Method: depreciation.Degressive, Acquired: on(2025, time.July, 1), LifeMonths: 84, CostCents: 1000000, Disposed: &march},
			2025,
			[]int64{150000, 63750},
		},
		"low value": {
			depreciation.Asset{Method: depreciation.LowValue, Acquired: on(2026, time.December, 31), CostCents: 95200},
			2026,
			[]int64{95200},
		},
		"one year": {
			depreciation.Asset{Method: depreciation.OneYear, Acquired: on(2026, time.December, 1), CostCents: 200000},
			2026,
			[]int64{200000},
		},
		"linear from what is left": {
			depreciation.Asset{
				Method: depreciation.Linear, Acquired: on(2024, time.July, 1), LifeMonths: 36, CostCents: 36000,
				Opening: &depreciation.Opening{Year: 2026, ValueCents: 18000},
			},
			2026,
			[]int64{12000, 6000},
		},
		"nothing left": {
			depreciation.Asset{
				Method: depreciation.LowValue, Acquired: on(2024, time.July, 1), CostCents: 36000,
				Opening: &depreciation.Opening{Year: 2026},
			},
			0,
			[]int64{},
		},
		"a pool from what is left": {
			depreciation.Asset{
				Method: depreciation.Pool, Acquired: on(2024, time.May, 1), CostCents: 200000,
				Opening: &depreciation.Opening{Year: 2026, ValueCents: 100000},
			},
			2026,
			[]int64{33333, 33334, 33333},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			years := depreciation.Schedule(tt.asset)
			if diff := cmp.Diff(tt.want, deductions(years)); diff != "" {
				t.Errorf("years (-want +got):\n%s", diff)
			}
			base := tt.asset.CostCents
			if tt.asset.Opening != nil {
				base = tt.asset.Opening.ValueCents
			}
			var sum int64
			for i, y := range years {
				sum += y.DepreciationCents + y.RemainingCents
				if y.Year != tt.first+i || y.OpeningCents != y.DepreciationCents+y.RemainingCents+y.ClosingCents {
					t.Errorf("year %d = %+v", i, y)
				}
			}
			if sum != base {
				t.Errorf("the years add up to %d, want %d", sum, base)
			}
		})
	}
}

// The rate below the cap is 3/13, and it changes to linear in 2035.
func TestDegressiveBelowTheCap(t *testing.T) {
	t.Parallel()
	years := depreciation.Schedule(depreciation.Asset{
		Method: depreciation.Degressive, Acquired: on(2026, time.January, 2), LifeMonths: 156, CostCents: 1300000,
	})
	if diff := cmp.Diff([]int64{300000, 230769, 177515}, deductions(years[:3])); diff != "" {
		t.Errorf("first years (-want +got):\n%s", diff)
	}
	if len(years) != 13 || years[12].ClosingCents != 0 {
		t.Fatalf("%d years, the last one %+v", len(years), years[len(years)-1])
	}
	linear := years[9].DepreciationCents
	for i, y := range years[9:] {
		if d := y.DepreciationCents - linear; d < -1 || d > 1 || y.Year != 2035+i {
			t.Errorf("not linear: %+v", y)
		}
	}
	if d := years[8].DepreciationCents - linear; d >= -1 && d <= 1 {
		t.Errorf("linear before 2035: %+v", years[8])
	}
}

func TestSaleInMarchLeavesTheRest(t *testing.T) {
	t.Parallel()
	sold := on(2026, time.March, 1)
	years := depreciation.Schedule(depreciation.Asset{
		Method: depreciation.Degressive, Acquired: on(2025, time.July, 1), LifeMonths: 84, CostCents: 1000000, Disposed: &sold,
	})
	want := depreciation.Year{Year: 2026, OpeningCents: 850000, DepreciationCents: 63750, RemainingCents: 786250}
	if diff := cmp.Diff(want, years[1]); diff != "" || len(years) != 2 {
		t.Errorf("%d years, the last one (-want +got):\n%s", len(years), diff)
	}
}

func TestPool(t *testing.T) {
	t.Parallel()
	want := []int64{14667, 14667, 14666, 14667, 14667}
	if diff := cmp.Diff(want, deductions(depreciation.PoolSchedule(2026, 2026, 33333+40001))); diff != "" {
		t.Errorf("pool (-want +got):\n%s", diff)
	}
	// A disposal changes nothing, and neither for a low-value asset.
	sold := on(2027, time.March, 1)
	item := depreciation.Asset{Method: depreciation.Pool, Acquired: on(2026, time.May, 1), CostCents: 73334, Disposed: &sold}
	if diff := cmp.Diff(want, deductions(depreciation.Schedule(item))); diff != "" {
		t.Errorf("pool after a disposal (-want +got):\n%s", diff)
	}
}

// The law of the package has no pool before 2018.
func TestNoPoolBeforeItsFirstRow(t *testing.T) {
	t.Parallel()
	if years := depreciation.PoolSchedule(2017, 2019, 10000); len(years) != 0 {
		t.Errorf("years = %+v", years)
	}
	if _, ok := depreciation.PoolAboveNet(on(2017, time.December, 31)); ok {
		t.Error("a pool before 2018")
	}
}

// refusedField is the field Validate names, or "".
func refusedField(t *testing.T, in depreciation.Input) string {
	t.Helper()
	err := depreciation.Validate(in)
	if err == nil {
		return ""
	}
	var refused *depreciation.Error
	if !errors.As(err, &refused) {
		t.Fatalf("Validate = %v", err)
	}
	return refused.Field
}

func purchase(m depreciation.Method, day time.Time, life int, cost, net int64) depreciation.Input {
	return depreciation.Input{
		Asset: depreciation.Asset{Method: m, Acquired: day, LifeMonths: life, CostCents: cost}, NetCents: net,
	}
}

func TestWindowsOfTheLaw(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		method depreciation.Method
		day    time.Time
		ok     bool
	}{
		{depreciation.Degressive, on(2019, time.December, 31), false},
		{depreciation.Degressive, on(2020, time.January, 1), true},
		{depreciation.Degressive, on(2022, time.December, 31), true},
		{depreciation.Degressive, on(2023, time.January, 1), false},
		{depreciation.Degressive, on(2024, time.March, 31), false},
		{depreciation.Degressive, on(2024, time.April, 1), true},
		{depreciation.Degressive, on(2024, time.December, 31), true},
		{depreciation.Degressive, on(2025, time.January, 1), false},
		{depreciation.Degressive, on(2025, time.June, 30), false},
		{depreciation.Degressive, on(2025, time.July, 1), true},
		{depreciation.Degressive, on(2027, time.December, 31), true},
		{depreciation.Degressive, on(2028, time.January, 1), false},
		{depreciation.LowValue, on(2017, time.December, 31), false},
		{depreciation.LowValue, on(2018, time.January, 1), true},
		{depreciation.Pool, on(2017, time.December, 31), false},
		{depreciation.Pool, on(2018, time.January, 1), true},
		{depreciation.OneYear, on(2020, time.December, 31), false},
		{depreciation.OneYear, on(2021, time.January, 1), true},
		{depreciation.Linear, on(2000, time.January, 1), true},
	} {
		life := 0
		if tt.method == depreciation.Linear || tt.method == depreciation.Degressive {
			life = 60
		}
		if got := refusedField(t, purchase(tt.method, tt.day, life, 50000, 50000)); (got == "") != tt.ok {
			t.Errorf("%s on %s: refused %q", tt.method, tt.day.Format(time.DateOnly), got)
		}
	}
}

func TestLimitsAreComparedNet(t *testing.T) {
	t.Parallel()
	day := on(2026, time.May, 1)
	for _, tt := range []struct {
		net           int64
		lowValue, poo bool
	}{
		{25000, true, false},
		{25001, true, true},
		{80000, true, true},
		{80001, false, true},
		{100000, false, true},
		{100001, false, false},
	} {
		low := refusedField(t, purchase(depreciation.LowValue, day, 0, tt.net, tt.net)) == ""
		pool := refusedField(t, purchase(depreciation.Pool, day, 0, tt.net, tt.net)) == ""
		if low != tt.lowValue || pool != tt.poo {
			t.Errorf("%d: low value %v, pool %v", tt.net, low, pool)
		}
	}
	// A small business: 952.00 with 152.00 VAT is low value, and the base keeps the VAT.
	in := purchase(depreciation.LowValue, day, 0, 95200, 80000)
	if got := refusedField(t, in); got != "" {
		t.Errorf("small business: refused %q", got)
	}
	if got := deductions(depreciation.Schedule(in.Asset)); !cmp.Equal(got, []int64{95200}) {
		t.Errorf("small business: %v", got)
	}
}

func TestWhatIsRefused(t *testing.T) {
	t.Parallel()
	day := on(2026, time.May, 1)
	opening := func(m depreciation.Method, bought time.Time, life, year int, value int64) depreciation.Input {
		in := purchase(m, bought, life, 100000, 100000)
		in.Opening = &depreciation.Opening{Year: year, ValueCents: value}
		return in
	}
	intangible := purchase(depreciation.Pool, day, 0, 50000, 50000)
	intangible.Intangible = true
	for name, tt := range map[string]struct {
		in   depreciation.Input
		want string
	}{
		"an unknown method":              {purchase("", day, 0, 1, 1), depreciation.FieldMethod},
		"an intangible pool":             {intangible, depreciation.FieldMethod},
		"no price":                       {purchase(depreciation.Linear, day, 12, 0, 0), depreciation.FieldAmount},
		"no life":                        {purchase(depreciation.Linear, day, 0, 1, 1), depreciation.FieldLife},
		"a life for low value":           {purchase(depreciation.LowValue, day, 12, 1, 1), depreciation.FieldLife},
		"too long a life":                {purchase(depreciation.Linear, day, 601, 1, 1), depreciation.FieldLife},
		"an opening in the first year":   {opening(depreciation.Linear, day, 36, 2026, 1), depreciation.FieldOpeningYear},
		"more left than paid":            {opening(depreciation.Linear, day, 36, 2027, 100001), depreciation.FieldOpeningValue},
		"left of low value":              {opening(depreciation.LowValue, day, 0, 2027, 1), depreciation.FieldOpeningValue},
		"left after the life":            {opening(depreciation.Linear, day, 8, 2027, 1), depreciation.FieldOpeningValue},
		"left after the pool":            {opening(depreciation.Pool, day, 0, 2031, 1), depreciation.FieldOpeningValue},
		"an old pool above the limit":    {opening(depreciation.Pool, day, 0, 2027, 100000), ""},
		"an old degressive out of it":    {opening(depreciation.Degressive, on(2023, time.May, 1), 84, 2025, 1), depreciation.FieldMethod},
		"left of a pool before 2018":     {opening(depreciation.Pool, on(2017, time.May, 1), 0, 2019, 1), depreciation.FieldOpeningValue},
		"a pool before 2018, none left":  {opening(depreciation.Pool, on(2017, time.May, 1), 0, 2019, 0), ""},
		"an old low value, nothing left": {opening(depreciation.LowValue, on(2015, time.May, 1), 0, 2025, 0), ""},
	} {
		if got := refusedField(t, tt.in); got != tt.want {
			t.Errorf("%s: refused %q, want %q", name, got, tt.want)
		}
	}
}
