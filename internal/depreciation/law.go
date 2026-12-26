// SPDX-License-Identifier: Elastic-2.0

package depreciation

import (
	"math/big"
	"time"
)

// The limits of the price without VAT (section 6 (2) and (2a) EStG, R 9b (2) EStR), in cents.
const (
	LowValueMaxNet = 80_000
	PoolAboveNet   = 25_000
	PoolMaxNet     = 100_000
)

// PoolYears is over how many years a pool is released.
const PoolYears = 5

// row is what the law allows for purchases between two days. A row that has shipped never changes:
// schedules are computed again from it.
type row struct {
	method Method
	// from and to are the first and the last day of a purchase. The zero to never ends.
	from, to time.Time
	// cap is the highest rate of a year of the degressive method, and factor how many times the
	// linear rate it may be. Both are nil for another method.
	cap, factor *big.Rat
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// rows returns the law. Linear has no row: it is always allowed.
func rows() []row {
	return []row{
		// Section 52 (12) EStG.
		{method: LowValue, from: date(2018, time.January, 1)},
		{method: Pool, from: date(2018, time.January, 1)},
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
