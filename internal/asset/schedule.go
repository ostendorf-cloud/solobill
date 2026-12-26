// SPDX-License-Identifier: Elastic-2.0

package asset

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
)

// Movement is what happened to a set of assets in a year. OpeningCents, AdditionsCents,
// DepreciationCents, DisposalsCents and ClosingCents are all positive, and the first two less the
// next two are the last.
type Movement struct {
	// CostCents is the original price of the assets that were there at the start of the year.
	CostCents         int64
	OpeningCents      int64
	AdditionsCents    int64
	DepreciationCents int64
	// DisposalsCents is what disposals leave of the value.
	DisposalsCents int64
	ClosingCents   int64
}

// Movements is what the register holds of a year, as the form Anlage AVEÜR asks for it. Low-value
// assets are not part of it.
type Movements struct {
	Year int
	// Groups has the assets outside a pool by their group.
	Groups map[string]Movement
	// Pools has the pools by the year of purchase: the year itself and the four before it.
	Pools map[int]Movement
}

// poolYears is over how many years of purchase the form lists the pools.
const poolYears = 5

// firstYear is the first year an entry is in the books.
func (e Entry) firstYear() int {
	if e.OpeningYear != nil {
		return int(*e.OpeningYear)
	}
	return e.AcquiredOn.Year()
}

// addedIn says whether the entry is an addition of the year, not a value taken over.
func (e Entry) addedIn(year int) bool {
	return e.OpeningYear == nil && e.AcquiredOn.Year() == year
}

// add adds one year of a schedule. added says that its opening value is an addition.
func (m *Movement) add(y depreciation.Year, added bool) {
	if added {
		m.AdditionsCents += y.OpeningCents
	} else {
		m.OpeningCents += y.OpeningCents
	}
	m.DepreciationCents += y.DepreciationCents
	m.DisposalsCents += y.RemainingCents
	m.ClosingCents += y.ClosingCents
}

// movementsOf computes the movements of a year from the entries that are not reversed. An entry
// counts from its first year on, so one that is entered late changes no earlier year.
func movementsOf(entries []Entry, year int) Movements {
	out := Movements{Year: year, Groups: map[string]Movement{}, Pools: map[int]Movement{}}
	listed := func(acquired int) bool { return acquired <= year && year-acquired < poolYears }
	for _, e := range entries {
		if year < e.firstYear() || e.Method == depreciation.LowValue {
			continue
		}
		if e.Method == depreciation.Pool {
			// A disposal does not change a pool.
			if acquired := e.AcquiredOn.Year(); listed(acquired) && !e.addedIn(year) {
				m := out.Pools[acquired]
				m.CostCents += e.CostCents
				out.Pools[acquired] = m
			}
			continue
		}
		if e.Disposal != nil && e.Disposal.Date.Year() < year {
			continue
		}
		m := out.Groups[e.Group]
		// An asset with nothing left has no year in its schedule, and its price still counts.
		if !e.addedIn(year) {
			m.CostCents += e.CostCents
		}
		for _, y := range depreciation.Schedule(e.asset()) {
			if y.Year == year {
				m.add(y, e.addedIn(year))
			}
		}
		out.Groups[e.Group] = m
	}
	keys, sums := pools(entries)
	for _, k := range keys {
		if !listed(k.acquired) {
			continue
		}
		for _, y := range depreciation.PoolSchedule(k.acquired, k.from, sums[k].sum) {
			if y.Year == year {
				m := out.Pools[k.acquired]
				m.add(y, k.acquired == year)
				out.Pools[k.acquired] = m
			}
		}
	}
	return out
}

// MovementsOfYear computes the movements of a year in an open transaction of the business.
func MovementsOfYear(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (Movements, error) {
	entries, err := counting(ctx, q, businessID)
	if err != nil {
		return Movements{}, err
	}
	return movementsOf(entries, year), nil
}
