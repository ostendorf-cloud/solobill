// SPDX-License-Identifier: Elastic-2.0

// Package depreciation computes the schedules of assets: what each year deducts of the price of an
// asset (sections 6 and 7 EStG). Every amount is an integer in cents, every step before a rounding
// point is exact rational arithmetic, and a rounding is half away from zero.
//
// Pure calculation: no database, no clock, no I/O. A day is a time at midnight UTC.
package depreciation

import (
	"math/big"
	"time"
)

// Method says how the price of an asset is deducted.
type Method string

// The methods.
const (
	// Linear is the same amount each month.
	Linear Method = "linear"
	// Degressive is a rate of the book value, which changes to linear when that is not lower.
	Degressive Method = "degressive"
	// LowValue is all in the year of purchase, up to a price.
	LowValue Method = "low_value"
	// Pool is a fifth of the sum of a pool in each of five years.
	Pool Method = "pool"
	// OneYear is all in the year of purchase for computers and software.
	OneYear Method = "one_year"
)

// MaxLifeMonths is the longest useful life.
const MaxLifeMonths = 600

// Opening is the state of an asset that was bought before the books: what is left on January 1 of
// a year.
type Opening struct {
	Year       int
	ValueCents int64
}

// Asset is what a schedule is computed from. It has to pass Validate.
type Asset struct {
	Method   Method
	Acquired time.Time
	// LifeMonths is set for Linear and Degressive only.
	LifeMonths int
	// CostCents is the base of the depreciation.
	CostCents int64
	Opening   *Opening
	// Disposed is the day the asset left the business.
	Disposed *time.Time
}

// Year is one year of a schedule. OpeningCents is DepreciationCents, RemainingCents and
// ClosingCents together.
type Year struct {
	Year int
	// OpeningCents is the value on January 1, or the price in the year of purchase.
	OpeningCents      int64
	DepreciationCents int64
	// RemainingCents is what a disposal leaves: an expense of its year.
	RemainingCents int64
	ClosingCents   int64
}

// round rounds half away from zero.
func round(r *big.Rat) int64 {
	num := new(big.Int).Abs(r.Num())
	num.Lsh(num, 1).Add(num, r.Denom())
	num.Quo(num, new(big.Int).Lsh(r.Denom(), 1))
	if r.Sign() < 0 {
		num.Neg(num)
	}
	return num.Int64()
}

// part is value * n / d, rounded.
func part(value int64, n, d int) int64 {
	return round(new(big.Rat).Mul(new(big.Rat).SetInt64(value), big.NewRat(int64(n), int64(d))))
}

// lifeLeft is the months of the useful life from the first month of the schedule on.
func (a Asset) lifeLeft() int {
	if a.Opening == nil {
		return a.LifeMonths
	}
	return a.LifeMonths - ((a.Opening.Year-a.Acquired.Year())*12 - (int(a.Acquired.Month()) - 1))
}

// start is the first year of the schedule, its first month and the value then.
func (a Asset) start() (year, month int, value int64) {
	if a.Opening != nil {
		return a.Opening.Year, 1, a.Opening.ValueCents
	}
	return a.Acquired.Year(), int(a.Acquired.Month()), a.CostCents
}

// Schedule returns the years of an asset, the first one first. It is empty when nothing is left.
// A pool has no schedule of its own items: see PoolSchedule.
func Schedule(a Asset) []Year {
	year, month, value := a.start()
	if value <= 0 {
		return []Year{}
	}
	switch a.Method {
	case LowValue, OneYear:
		return []Year{{Year: year, OpeningCents: value, DepreciationCents: value}}
	case Pool:
		return PoolSchedule(a.Acquired.Year(), year, value)
	case Linear, Degressive:
	}

	// The yearly rate of the degressive method, or nil for linear.
	var rate *big.Rat
	if a.Method == Degressive {
		if r, ok := ruleOn(Degressive, a.Acquired); ok {
			rate = new(big.Rat).Mul(r.factor, big.NewRat(12, int64(a.LifeMonths)))
			if rate.Cmp(r.cap) > 0 {
				rate = r.cap
			}
		}
	}

	out := []Year{}
	left := a.lifeLeft()
	// From the change to linear on, the sum up to the end of each year is rounded once.
	var base, elapsed, total int
	var baseValue int64
	linear := false
	for ; value > 0 && left > 0; year, month = year+1, 1 {
		months := min(13-month, left)
		disposal := a.Disposed != nil && a.Disposed.Year() == year
		if disposal {
			// The month of the disposal counts in full.
			months = min(months, int(a.Disposed.Month())-month+1)
		}
		if !linear && (rate == nil || big.NewRat(12, int64(left)).Cmp(rate) >= 0) {
			linear, base, baseValue = true, left, value
		}
		var depreciation int64
		if linear {
			sum := int(part(baseValue, elapsed+months, base))
			depreciation = int64(sum - total)
			elapsed, total = elapsed+months, sum
		} else {
			exact := new(big.Rat).Mul(new(big.Rat).SetInt64(value), rate)
			depreciation = round(exact.Mul(exact, big.NewRat(int64(months), 12)))
		}
		y := Year{Year: year, OpeningCents: value, DepreciationCents: depreciation}
		if disposal {
			y.RemainingCents = value - depreciation
			return append(out, y)
		}
		y.ClosingCents = value - depreciation
		out = append(out, y)
		value, left = y.ClosingCents, left-months
	}
	return out
}

// PoolSchedule returns the years of a pool: all entries of one year of purchase whose schedule
// starts in the same year, on the sum of them. A disposal does not change it.
func PoolSchedule(acquiredYear, fromYear int, sumCents int64) []Year {
	// Without a row there are no years, so nothing is released.
	r, _ := poolOf(acquiredYear)
	years := r.years - (fromYear - acquiredYear)
	out := []Year{}
	if sumCents <= 0 || years <= 0 {
		return out
	}
	value := sumCents
	for i := 1; i <= years; i++ {
		depreciation := part(sumCents, i, years) - (sumCents - value)
		out = append(out, Year{
			Year: fromYear + i - 1, OpeningCents: value, DepreciationCents: depreciation, ClosingCents: value - depreciation,
		})
		value -= depreciation
	}
	return out
}
