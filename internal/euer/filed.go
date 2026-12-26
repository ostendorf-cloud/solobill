// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// How the filed figures of a year stand to those of solobill.
const (
	FiledNone      = "none"
	FiledEqual     = "equal"
	FiledDifferent = "different"
)

// FiledFiguresMissing warns of a year with imported bookings and no filed figures.
const FiledFiguresMissing = "filed_figures_missing"

// FiledFiguresV1 are the figures of a filed statement as they are stored. The type never changes
// shape.
type FiledFiguresV1 struct {
	Version int           `json:"version"`
	Year    int           `json:"year"`
	Amounts []FiledAmount `json:"amounts"`
}

// FiledAmount is what the filed statement shows under a Kennzahl.
type FiledAmount struct {
	Code  string `json:"code"`
	Cents int64  `json:"cents"`
}

// The totals among the rows of a comparison.
const (
	TotalIncome  = "income"
	TotalExpense = "expense"
)

// ComparisonRow is one Kennzahl of the filed statement beside solobill. A Kennzahl that solobill
// does not fill has no line and 0 there.
type ComparisonRow struct {
	Code  string
	Line  int
	Label string
	// Total is set for the two lines that sum a side.
	Total       string
	AmountCents int64
	// FiledCents is nil for a Kennzahl that was not entered, which counts as 0.
	FiledCents *int64
}

// Difference is what the filed statement shows more than solobill.
func (r ComparisonRow) Difference() int64 {
	filed := int64(0)
	if r.FiledCents != nil {
		filed = *r.FiledCents
	}
	return filed - r.AmountCents
}

// compare lays the filed amounts beside the figures: every Kennzahl of the form and every one
// that was entered.
func compare(f FiguresV1, filed []FiledAmount) []ComparisonRow {
	byCode := map[string]*ComparisonRow{}
	row := func(code string) *ComparisonRow {
		if byCode[code] == nil {
			byCode[code] = &ComparisonRow{Code: code}
		}
		return byCode[code]
	}
	// Rows of one Kennzahl add up, and the label is that of the first key.
	ordered := slices.Clone(f.Rows)
	slices.SortStableFunc(ordered, func(a, b Row) int { return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Key, b.Key)) })
	for _, r := range ordered {
		c := row(r.Code)
		if c.Line == 0 {
			c.Line, c.Label = r.Line, r.Label
		}
		c.AmountCents += r.AmountCents
	}
	for _, t := range []struct {
		total Total
		side  string
		cents int64
	}{{f.IncomeTotal, TotalIncome, f.IncomeCents}, {f.ExpenseTotal, TotalExpense, f.ExpenseCents}} {
		c := row(t.total.Code)
		c.Line, c.Total, c.AmountCents = t.total.Line, t.side, t.cents
	}
	for _, a := range filed {
		row(a.Code).FiledCents = &a.Cents
	}
	out := make([]ComparisonRow, 0, len(byCode))
	for _, code := range slices.Sorted(maps.Keys(byCode)) {
		out = append(out, *byCode[code])
	}
	// The order of the form, and what it does not have at the end.
	last := func(line int) int { return cmp.Or(line, math.MaxInt) }
	slices.SortStableFunc(out, func(a, b ComparisonRow) int { return cmp.Compare(last(a.Line), last(b.Line)) })
	return out
}

func differs(rows []ComparisonRow) bool {
	return slices.ContainsFunc(rows, func(r ComparisonRow) bool { return r.Difference() != 0 })
}

// Filed are the filed figures of a year beside those of solobill.
type Filed struct {
	// Revision is 0 while nothing was entered. Entered is false also after the figures were
	// withdrawn.
	Revision int32
	Entered  bool
	At       *time.Time
	State    string
	Rows     []ComparisonRow
}

// newestFiled is the filed statement that counts, nil when there is none or it was withdrawn.
type newestFiled struct {
	id      uuid.UUID
	sum     []byte
	figures FiledFiguresV1
}

func decodeFiled(content []byte) (FiledFiguresV1, error) {
	var f FiledFiguresV1
	if err := json.Unmarshal(content, &f); err != nil {
		return f, fmt.Errorf("read the filed figures: %w", err)
	}
	return f, nil
}

func readFiled(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (*newestFiled, sqlcgen.GetNewestFiledStatementRow, error) {
	row, err := q.GetNewestFiledStatement(ctx, sqlcgen.GetNewestFiledStatementParams{BusinessID: businessID, TaxYear: int32(year)}) //nolint:gosec // A year.
	if db.IsNoRows(err) {
		return nil, row, nil
	}
	if err != nil {
		return nil, row, fmt.Errorf("read the filed figures: %w", err)
	}
	f, err := decodeFiled(row.Figures)
	if err != nil || len(f.Amounts) == 0 {
		return nil, row, err
	}
	return &newestFiled{id: row.ID, sum: row.FiguresSha256, figures: f}, row, nil
}

func (s *Service) filed(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (Filed, error) {
	out := Filed{State: FiledNone}
	closing, closed, err := openClosing(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	var figures FiguresV1
	if closed {
		figures, err = Decode(closing.Figures)
	} else {
		figures, err = Compute(ctx, q, businessID, year)
	}
	if err != nil {
		return out, err
	}
	newest, row, err := readFiled(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	out.Revision = row.Revision
	var amounts []FiledAmount
	if newest != nil {
		amounts, out.Entered, out.At = newest.figures.Amounts, true, &row.CreatedAt
	}
	out.Rows = compare(figures, amounts)
	if out.Entered {
		out.State = FiledEqual
		if differs(out.Rows) {
			out.State = FiledDifferent
		}
	}
	return out, nil
}

// FiledFigures returns the filed figures of a year beside those of solobill.
func (s *Service) FiledFigures(ctx context.Context, businessID, user uuid.UUID, year int) (Filed, error) {
	var out Filed
	if err := checkMapped(year); err != nil {
		return out, err
	}
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = s.filed(ctx, q, businessID, year)
		return err
	})
	return out, err
}

func checkMapped(year int) error {
	if _, ok := MappingOf(year); !ok {
		return problem.Invalid("year", "not a year with a form")
	}
	return nil
}

var kennzahl = regexp.MustCompile(`^[0-9]{3}$`)

// maxFiled is above the number of lines of the form.
const maxFiled = 200

// RecordFiledFigures stores the figures of the filed statement of a year as a new revision. An
// empty list withdraws them.
func (s *Service) RecordFiledFigures(ctx context.Context, businessID, user uuid.UUID, year int, amounts []FiledAmount) (Filed, error) {
	var out Filed
	if err := checkMapped(year); err != nil {
		return out, err
	}
	if len(amounts) > maxFiled {
		return out, problem.Invalid("amounts", "at most 200 Kennzahlen")
	}
	seen := map[string]bool{}
	for _, a := range amounts {
		switch {
		case !kennzahl.MatchString(a.Code):
			return out, problem.Invalid("amounts", "a Kennzahl has three digits")
		case seen[a.Code]:
			return out, problem.Invalid("amounts", "the Kennzahl "+a.Code+" is there twice")
		case a.Cents < -maxAmount || a.Cents > maxAmount:
			return out, problem.Invalid("amounts", "an amount is too large")
		}
		seen[a.Code] = true
	}
	sorted := append([]FiledAmount{}, amounts...)
	slices.SortFunc(sorted, func(a, b FiledAmount) int { return cmp.Compare(a.Code, b.Code) })
	content, err := encode(FiledFiguresV1{Version: 1, Year: year, Amounts: sorted})
	if err != nil {
		return out, err
	}
	err = s.write(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		_, closed, err := openClosing(ctx, q, businessID, year)
		if err != nil {
			return err
		}
		if closed {
			return YearClosed(strconv.Itoa(year))
		}
		_, newest, err := readFiled(ctx, q, businessID, year)
		if err != nil {
			return err
		}
		id, err := newID()
		if err != nil {
			return err
		}
		err = q.InsertFiledStatement(ctx, sqlcgen.InsertFiledStatementParams{
			ID: id, BusinessID: businessID, TaxYear: int32(year), Revision: newest.Revision + 1, //nolint:gosec // A year.
			Figures: content.content, FiguresSha256: content.sum, CreatedBy: user,
		})
		if err != nil {
			return fmt.Errorf("store the filed figures: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "filed_figures.recorded", Entity: "tax_year", EntityID: id,
			Changes: map[string]any{"tax_year": year, "revision": newest.Revision + 1, "figures_sha256": hex.EncodeToString(content.sum)},
		})
		if err != nil {
			return err
		}
		out, err = s.filed(ctx, q, businessID, year)
		return err
	})
	return out, err
}
