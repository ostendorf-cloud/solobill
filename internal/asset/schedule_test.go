// SPDX-License-Identifier: Elastic-2.0

package asset

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
)

func on(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func made(group string, method depreciation.Method, acquired time.Time, life int32, cost int64) Entry {
	e := Entry{Group: group, Method: method, AcquiredOn: acquired, CostCents: cost}
	if life != 0 {
		e.LifeMonths = &life
	}
	return e
}

func (e Entry) from(year int32, value int64) Entry {
	e.OpeningYear, e.OpeningValueCents = &year, &value
	return e
}

func (e Entry) sold(on time.Time) Entry {
	e.Disposal = &Disposal{Kind: Sale, Date: on}
	return e
}

func TestMovements(t *testing.T) {
	t.Parallel()
	const office = GroupOfficeEquipment
	linear := func(acquired time.Time, life int32, cost int64) Entry {
		return made(office, depreciation.Linear, acquired, life, cost)
	}
	pooled := func(acquired time.Time, cost int64) Entry {
		return made(office, depreciation.Pool, acquired, 0, cost)
	}
	none := map[string]Movement{}
	group := func(m Movement) map[string]Movement { return map[string]Movement{office: m} }
	for name, tt := range map[string]struct {
		entries []Entry
		year    int
		groups  map[string]Movement
		pools   map[int]Movement
	}{
		"an asset written down to 0 has its price only": {
			[]Entry{linear(on(2010, time.January, 10), 156, 100000).from(2024, 0)},
			2025, group(Movement{CostCents: 100000}), nil,
		},
		"a disposal in the year": {
			[]Entry{linear(on(2024, time.January, 1), 60, 60000).sold(on(2025, time.June, 15))},
			2025, group(Movement{CostCents: 60000, OpeningCents: 48000, DepreciationCents: 6000, DisposalsCents: 42000}), nil,
		},
		"a disposal in an earlier year": {
			[]Entry{linear(on(2024, time.January, 1), 60, 60000).sold(on(2025, time.June, 15))},
			2026, none, nil,
		},
		"a disposal in the year of purchase": {
			[]Entry{linear(on(2025, time.January, 1), 60, 60000).sold(on(2025, time.March, 1))},
			2025, group(Movement{AdditionsCents: 60000, DepreciationCents: 3000, DisposalsCents: 57000}), nil,
		},
		"an opening entry in its opening year": {
			[]Entry{linear(on(2023, time.January, 1), 60, 60000).from(2025, 36000)},
			2025, group(Movement{CostCents: 60000, OpeningCents: 36000, DepreciationCents: 12000, ClosingCents: 24000}), nil,
		},
		"a late entry before its opening year": {
			[]Entry{linear(on(2023, time.January, 1), 60, 60000).from(2026, 24000), pooled(on(2023, time.May, 1), 50000).from(2026, 20000)},
			2025, none, nil,
		},
		"a low-value and a one-year asset": {
			[]Entry{
				made(office, depreciation.LowValue, on(2025, time.March, 1), 0, 20000),
				made(office, depreciation.OneYear, on(2025, time.March, 1), 0, 149900),
			},
			2025, group(Movement{AdditionsCents: 149900, DepreciationCents: 149900}), nil,
		},
		"two pools of one year of purchase with different first years": {
			[]Entry{pooled(on(2024, time.March, 1), 50000), pooled(on(2024, time.May, 1), 40000).from(2025, 32000)},
			2025, none,
			map[int]Movement{2024: {CostCents: 90000, OpeningCents: 72000, DepreciationCents: 18000, ClosingCents: 54000}},
		},
		"a pool in its fifth year": {
			[]Entry{pooled(on(2021, time.May, 1), 60000).sold(on(2022, time.May, 1))},
			2025, none,
			map[int]Movement{2021: {CostCents: 60000, OpeningCents: 12000, DepreciationCents: 12000}},
		},
		"a pool in its sixth year": {
			[]Entry{pooled(on(2021, time.May, 1), 60000)},
			2026, none, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if tt.pools == nil {
				tt.pools = map[int]Movement{}
			}
			want := Movements{Year: tt.year, Groups: tt.groups, Pools: tt.pools}
			if diff := cmp.Diff(want, movementsOf(tt.entries, tt.year)); diff != "" {
				t.Errorf("movements (-want +got):\n%s", diff)
			}
		})
	}
}

// mixed is a register with every method that the form takes, and one that it does not.
func mixed() []Entry {
	const office = GroupOfficeEquipment
	pooled := func(acquired time.Time, cost int64) Entry {
		return made(office, depreciation.Pool, acquired, 0, cost)
	}
	return []Entry{
		made(GroupIntangible, depreciation.Linear, on(2024, time.July, 1), 36, 360000),
		made(GroupVehicle, depreciation.Linear, on(2023, time.January, 10), 72, 3000000).from(2024, 2500000).sold(on(2025, time.June, 15)),
		made(office, depreciation.Linear, on(2010, time.January, 10), 156, 100000).from(2024, 0),
		made(office, depreciation.OneYear, on(2025, time.March, 1), 0, 149900),
		made(GroupOtherMovable, depreciation.Degressive, on(2025, time.July, 1), 84, 1000000),
		made(office, depreciation.LowValue, on(2025, time.March, 1), 0, 20000),
		pooled(on(2024, time.March, 1), 50000),
		pooled(on(2024, time.May, 1), 40000).from(2025, 32000),
		pooled(on(2021, time.May, 1), 60000).from(2024, 24000),
		pooled(on(2025, time.May, 1), 30000),
		made(GroupOtherMovable, depreciation.Linear, on(2022, time.January, 1), 120, 70000).from(2026, 42000),
	}
}

func TestMovementsOfAMixedRegister(t *testing.T) {
	t.Parallel()
	want := Movements{
		Year: 2025,
		Groups: map[string]Movement{
			GroupIntangible:      {CostCents: 360000, OpeningCents: 300000, DepreciationCents: 120000, ClosingCents: 180000},
			GroupVehicle:         {CostCents: 3000000, OpeningCents: 2000000, DepreciationCents: 250000, DisposalsCents: 1750000},
			GroupOfficeEquipment: {CostCents: 100000, AdditionsCents: 149900, DepreciationCents: 149900},
			GroupOtherMovable:    {AdditionsCents: 1000000, DepreciationCents: 150000, ClosingCents: 850000},
		},
		Pools: map[int]Movement{
			2025: {AdditionsCents: 30000, DepreciationCents: 6000, ClosingCents: 24000},
			2024: {CostCents: 90000, OpeningCents: 72000, DepreciationCents: 18000, ClosingCents: 54000},
			2021: {CostCents: 60000, OpeningCents: 12000, DepreciationCents: 12000},
		},
	}
	if diff := cmp.Diff(want, movementsOf(mixed(), 2025)); diff != "" {
		t.Errorf("movements (-want +got):\n%s", diff)
	}
}

// The schedule agrees with what the register adds to the income surplus statement, and each year
// carries on from the one before.
func TestMovementsAgreeWithTheFigures(t *testing.T) {
	t.Parallel()
	entries := mixed()
	before := movementsOf(entries, 2023)
	for year := 2024; year <= 2033; year++ {
		got := movementsOf(entries, year)
		sums := map[string]int64{}
		check := func(name string, m, last Movement, opensNow int64) {
			if m.OpeningCents+m.AdditionsCents-m.DepreciationCents-m.DisposalsCents != m.ClosingCents {
				t.Errorf("%d %s does not add up: %+v", year, name, m)
			}
			if year > 2024 && m.OpeningCents != last.ClosingCents+opensNow {
				t.Errorf("%d %s opens with %d after %d", year, name, m.OpeningCents, last.ClosingCents)
			}
		}
		for group, m := range got.Groups {
			// The one entry that opens after 2024.
			var opensNow int64
			if year == 2026 && group == GroupOtherMovable {
				opensNow = 42000
			}
			check(group, m, before.Groups[group], opensNow)
			key := category.MovableDepreciation
			if group == GroupIntangible {
				key = category.IntangibleDepreciation
			}
			sums[key] += m.DepreciationCents
			sums[category.AssetRemainingValue] += m.DisposalsCents
		}
		for acquired, m := range got.Pools {
			var opensNow int64
			// The pool entry that opens in 2025.
			if year == 2025 && acquired == 2024 {
				opensNow = 32000
			}
			check("pool", m, before.Pools[acquired], opensNow)
			sums[category.PoolRelease] += m.DepreciationCents
		}
		figures := map[string]int64{}
		for _, s := range figuresOf(entries, year).Sums {
			figures[s.Category] = s.AmountCents
		}
		for _, key := range []string{
			category.IntangibleDepreciation, category.MovableDepreciation, category.PoolRelease, category.AssetRemainingValue,
		} {
			if sums[key] != figures[key] {
				t.Errorf("%d %s = %d, the figures have %d", year, key, sums[key], figures[key])
			}
		}
		before = got
	}
}
