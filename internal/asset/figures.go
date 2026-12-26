// SPDX-License-Identifier: Elastic-2.0

package asset

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
)

// Item is one amount behind a sum: of one asset, or of a pool and its assets.
type Item struct {
	AmountCents int64
	Assets      []Named
}

// Sum is what one category gets from the register in a year.
type Sum struct {
	Category    string
	AmountCents int64
	Items       []Item
}

// Figures are what the register adds to a year. The sums follow the order of the categories.
type Figures struct {
	Year int
	Sums []Sum
}

// figuresOf computes the figures of a year from the entries that are not reversed.
func figuresOf(entries []Entry, year int) Figures {
	items := map[string][]Item{}
	add := func(key string, cents int64, assets ...Named) {
		if cents != 0 {
			items[key] = append(items[key], Item{AmountCents: cents, Assets: assets})
		}
	}
	for _, e := range entries {
		named := Named{ID: e.ID, Name: e.Name}
		// The value of a withdrawal is income, also for a low-value or a pool asset.
		if d := e.Disposal; d != nil && d.ValueCents != nil && d.Date.Year() == year {
			add(category.AssetSale, *d.ValueCents, named)
		}
		if e.Method == depreciation.Pool {
			continue
		}
		for _, y := range depreciation.Schedule(e.asset()) {
			if y.Year == year {
				add(e.category(), y.DepreciationCents, named)
				add(category.AssetRemainingValue, y.RemainingCents, named)
			}
		}
	}
	keys, sums := pools(entries)
	for _, k := range keys {
		for _, y := range depreciation.PoolSchedule(k.acquired, k.from, sums[k].sum) {
			if y.Year == year {
				add(category.PoolRelease, y.DepreciationCents, sums[k].assets...)
			}
		}
	}
	out := Figures{Year: year, Sums: []Sum{}}
	for _, c := range category.All() {
		if found := items[c.Key]; found != nil {
			sum := Sum{Category: c.Key, Items: found}
			for _, i := range found {
				sum.AmountCents += i.AmountCents
			}
			out.Sums = append(out.Sums, sum)
		}
	}
	return out
}

// FiguresOfYear computes the figures of a year in an open transaction of the business, so that
// closing a year can use them.
func FiguresOfYear(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (Figures, error) {
	entries, err := counting(ctx, q, businessID)
	if err != nil {
		return Figures{}, err
	}
	return figuresOf(entries, year), nil
}

// Year returns the figures of a year.
func (s *Service) Year(ctx context.Context, businessID, user uuid.UUID, year int) (Figures, error) {
	var out Figures
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = FiguresOfYear(ctx, q, businessID, year)
		return err
	})
	return out, err
}
