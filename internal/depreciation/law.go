// SPDX-License-Identifier: Elastic-2.0

package depreciation

import (
	"math/big"
	"time"
)

// row is what the law allows for purchases between two days. A row that has shipped never changes:
// schedules are computed again from it.
type row struct {
	method Method
	// from and to are the first and the last day of a purchase. The zero to never ends.
	from, to time.Time
	// cap is the highest rate of a year of the degressive method, and factor how many times the
	// linear rate it may be. Both are nil for another method.
	cap, factor *big.Rat
	// aboveNet and maxNet are the limits of the price without VAT of the low-value and the pool
	// method: above the one, up to the other (section 6 (2) and (2a) EStG, R 9b (2) EStR), in cents.
	aboveNet, maxNet int64
	// years is over how many years a pool is released.
	years int
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// rows returns the law. Linear has no row: it is always allowed.
func rows() []row {
	return []row{
		// Section 52 (12) EStG.
		{method: LowValue, from: date(2018, time.January, 1), maxNet: 80_000},
		{method: Pool, from: date(2018, time.January, 1), aboveNet: 25_000, maxNet: 100_000, years: 5},
		// BMF letter of 2022-02-22: computers and software over one year.
		{method: OneYear, from: date(2021, time.January, 1)},
		// Section 7 (2) EStG in the windows of section 52 (15).
		{method: Degressive, from: date(2020, time.January, 1), to: date(2022, time.December, 31), cap: big.NewRat(25, 100), factor: big.NewRat(5, 2)},
		{method: Degressive, from: date(2024, time.April, 1), to: date(2024, time.December, 31), cap: big.NewRat(20, 100), factor: big.NewRat(2, 1)},
		{method: Degressive, from: date(2025, time.July, 1), to: date(2027, time.December, 31), cap: big.NewRat(30, 100), factor: big.NewRat(3, 1)},
	}
}

// ruleOn returns the row of a method for a purchase on a day.
func ruleOn(m Method, day time.Time) (row, bool) {
	for _, r := range rows() {
		if r.method == m && !day.Before(r.from) && (r.to.IsZero() || !day.After(r.to)) {
			return r, true
		}
	}
	return row{}, false
}

// poolOf returns the row of the pool of a year of purchase. Without one there is no pool: nothing
// of an older one is left to release.
func poolOf(year int) (row, bool) {
	return ruleOn(Pool, date(year, time.January, 1))
}

// PoolAboveNet is the price without VAT above which an asset bought on a day can go into a pool, in
// cents. It says no when the law has no pool for that day.
func PoolAboveNet(day time.Time) (int64, bool) {
	r, ok := ruleOn(Pool, day)
	return r.aboveNet, ok
}
