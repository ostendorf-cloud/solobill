// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// Row is the amount of one key. Line, Code and Label are empty for a year without a mapping.
type Row struct {
	Key         string `json:"key"`
	Line        int    `json:"line"`
	Code        string `json:"code"`
	Label       string `json:"label"`
	Side        string `json:"side"`
	Sign        int    `json:"sign"`
	AmountCents int64  `json:"amount_cents"`
}

// FiguresV1 are the figures of a year, as a closing stores them. The type never changes shape:
// stored figures are read with it for as long as the books are kept.
type FiguresV1 struct {
	Version      int    `json:"version"`
	Year         int    `json:"year"`
	Source       string `json:"source"`
	Checked      bool   `json:"checked"`
	IncomeTotal  Total  `json:"income_total"`
	ExpenseTotal Total  `json:"expense_total"`
	Rows         []Row  `json:"rows"`
	IncomeCents  int64  `json:"income_cents"`
	ExpenseCents int64  `json:"expense_cents"`
}

// booked is what the books hold of one category in a year.
type booked struct {
	category           string
	netCents, vatCents int64
}

// amounts turns the books, the register and the entries by hand into the amount of each key.
func amounts(books []booked, register asset.Figures, manual map[string]int64) map[string]int64 {
	out := map[string]int64{}
	for _, b := range books {
		c, ok := category.Find(b.category)
		if !ok {
			continue
		}
		switch c.Kind {
		case category.Income:
			out[b.category] += b.netCents
			out[category.VATReceived] += b.vatCents
		case category.Expense:
			// Money that goes out is booked negative.
			out[b.category] -= b.netCents
			out[category.InputVAT] -= b.vatCents
		case category.Asset:
			// The register deducts the price over the years, the input VAT is deducted now.
			out[category.InputVAT] -= b.vatCents
		case category.Derived, category.Depreciation, category.Manual:
			// Never booked.
		}
	}
	for _, s := range register.Sums {
		out[s.Category] += s.AmountCents
	}
	for key, cents := range manual {
		out[key] += cents
	}
	return out
}

// compose makes the figures of a year from the amount of each key. A year without a mapping has
// the keys with an amount, without line numbers, and takes side and sign from the newest form.
func compose(year int, sums map[string]int64) FiguresV1 {
	m, mapped := MappingOf(year)
	out := FiguresV1{Version: 1, Year: year, Rows: []Row{}}
	keys := m.Keys
	if mapped {
		out.Source, out.Checked, out.IncomeTotal, out.ExpenseTotal = m.Source, m.Checked, m.IncomeTotal, m.ExpenseTotal
	} else {
		newest, _ := MappingOf(lastMapped)
		keys = newest.Keys
	}
	// The order of the categories keeps two keys of one line in a stable order.
	for _, c := range category.All() {
		k, ok := keys[c.Key]
		if !ok || (!mapped && sums[c.Key] == 0) {
			continue
		}
		row := Row{Key: c.Key, Side: k.Side, Sign: k.Sign, AmountCents: sums[c.Key]}
		if mapped {
			row.Line, row.Code, row.Label = k.Line, k.Code, k.Label
		}
		out.Rows = append(out.Rows, row)
		cents := int64(row.Sign) * row.AmountCents
		if row.Side == SideIncome {
			out.IncomeCents += cents
		} else {
			out.ExpenseCents += cents
		}
	}
	slices.SortStableFunc(out.Rows, func(a, b Row) int {
		// The column "nicht abziehbar" stands left of the deductible one.
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(abs(a.Sign), abs(b.Sign)))
	})
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Compute computes the figures of a year in an open transaction of the business.
func Compute(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (FiguresV1, error) {
	rows, err := q.SumLinesOfTaxYear(ctx, sqlcgen.SumLinesOfTaxYearParams{BusinessID: businessID, TaxYear: int32(year)}) //nolint:gosec // A year.
	if err != nil {
		return FiguresV1{}, fmt.Errorf("sum the bookings of the year: %w", err)
	}
	books := make([]booked, len(rows))
	for i, r := range rows {
		books[i] = booked{category: r.Category, netCents: r.NetCents, vatCents: r.VatCents}
	}
	register, err := asset.FiguresOfYear(ctx, q, businessID, year)
	if err != nil {
		return FiguresV1{}, fmt.Errorf("compute the figures of the register: %w", err)
	}
	entered, err := q.ListNewestManualAmounts(ctx, sqlcgen.ListNewestManualAmountsParams{BusinessID: businessID, TaxYear: int32(year)}) //nolint:gosec // A year.
	if err != nil {
		return FiguresV1{}, fmt.Errorf("read the amounts entered by hand: %w", err)
	}
	manual := map[string]int64{}
	for _, e := range entered {
		manual[e.Key] = e.AmountCents
	}
	return compose(year, amounts(books, register, manual)), nil
}

// Decode reads stored figures.
func Decode(data []byte) (FiguresV1, error) {
	var out FiguresV1
	if err := json.Unmarshal(data, &out); err != nil {
		return FiguresV1{}, fmt.Errorf("read the stored figures: %w", err)
	}
	if out.Version != 1 {
		return FiguresV1{}, fmt.Errorf("stored figures of version %d", out.Version)
	}
	return out, nil
}
