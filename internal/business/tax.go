// SPDX-License-Identifier: Elastic-2.0

package business

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Period is a VAT period: from ValidFrom on the regime applies. It is never changed. A later one
// can replace it.
type Period struct {
	ID           uuid.UUID
	ValidFrom    time.Time
	Regime       string
	SupersedesID *uuid.UUID
	Superseded   bool
	Note         string
	CreatedAt    time.Time
}

func (p Period) check() error {
	if p.Regime != docpayload.RegimeStandard && p.Regime != docpayload.RegimeKleinunternehmer {
		return problem.Invalid("regime", "standard or kleinunternehmer")
	}
	if p.ValidFrom.Year() < 2000 || p.ValidFrom.Year() > 2999 {
		return problem.Invalid("valid_from", "not a date of this century")
	}
	return problem.Text("note", p.Note, 500)
}

func period(r sqlcgen.GetVatPeriodRow) Period {
	return Period{
		ID: r.ID, ValidFrom: r.ValidFrom, Regime: r.Regime, SupersedesID: r.SupersedesID, Superseded: r.Superseded,
		Note: r.Note, CreatedAt: r.CreatedAt,
	}
}

func addPeriod(ctx context.Context, q *sqlcgen.Queries, business, user uuid.UUID, p Period) (Period, error) {
	if p.SupersedesID != nil {
		old, err := q.GetVatPeriod(ctx, sqlcgen.GetVatPeriodParams{BusinessID: business, ID: *p.SupersedesID})
		if db.IsNoRows(err) || (err == nil && old.Superseded) {
			return Period{}, problem.Invalid("supersedes_id", "no period that can be replaced")
		}
		if err != nil {
			return Period{}, fmt.Errorf("read the VAT period: %w", err)
		}
	}
	id := uuid.Must(uuid.NewV7())
	err := q.InsertVatPeriod(ctx, sqlcgen.InsertVatPeriodParams{
		ID: id, BusinessID: business, ValidFrom: p.ValidFrom, Regime: p.Regime, SupersedesID: p.SupersedesID, Note: p.Note,
	})
	if err != nil {
		return Period{}, fmt.Errorf("store the VAT period: %w", err)
	}
	err = audit.Record(ctx, q, audit.Event{
		Business: business, Actor: user, Action: "vat_period.created", Entity: "vat_period", EntityID: id,
		Changes: map[string]any{"regime": p.Regime, "valid_from": p.ValidFrom.Format(docpayload.DateLayout)},
	})
	if err != nil {
		return Period{}, err
	}
	row, err := q.GetVatPeriod(ctx, sqlcgen.GetVatPeriodParams{BusinessID: business, ID: id})
	if err != nil {
		return Period{}, fmt.Errorf("read the VAT period: %w", err)
	}
	return period(row), nil
}

// AddPeriod adds a VAT period.
func (s *Service) AddPeriod(ctx context.Context, business, user uuid.UUID, p Period) (Period, error) {
	if err := p.check(); err != nil {
		return Period{}, err
	}
	var out Period
	err := s.lockedTx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		var err error
		out, err = addPeriod(ctx, q, business, user, p)
		return err
	})
	return out, err
}

// Periods returns up to limit VAT periods older than before, the newest first.
func (s *Service) Periods(ctx context.Context, business, user, before uuid.UUID, limit int32) ([]Period, error) {
	var out []Period
	err := s.tx(ctx, business, Allow(business, user, ReadOnly), func(q *sqlcgen.Queries) error {
		rows, err := q.ListVatPeriods(ctx, sqlcgen.ListVatPeriodsParams{BusinessID: business, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the VAT periods: %w", err)
		}
		out = make([]Period, len(rows))
		for i, r := range rows {
			out[i] = period(sqlcgen.GetVatPeriodRow(r))
		}
		return nil
	})
	return out, err
}

// Series is the invoice counter of one year.
type Series struct {
	Year                    int32
	LastNumber, IssuedCount int64
	NextNumber              string
}

func series(format numbering.Template, year int32, last, issued int64) (Series, error) {
	next, err := format.Render(int(year), last+1)
	if err != nil {
		return Series{}, fmt.Errorf("render the next number: %w", err)
	}
	return Series{Year: year, LastNumber: last, IssuedCount: issued, NextNumber: next}, nil
}

func formatOf(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID) (numbering.Template, error) {
	b, err := q.GetBusiness(ctx, business)
	if err != nil {
		return numbering.Template{}, fmt.Errorf("read the business: %w", err)
	}
	return numbering.Parse(b.InvoiceNumberFormat)
}

// NumberSeries returns up to limit counters of years before the given one, the newest first.
func (s *Service) NumberSeries(ctx context.Context, business, user uuid.UUID, before, limit int32) ([]Series, error) {
	var out []Series
	err := s.tx(ctx, business, Allow(business, user, ReadOnly), func(q *sqlcgen.Queries) error {
		format, err := formatOf(ctx, q, business)
		if err != nil {
			return err
		}
		rows, err := q.ListCounters(ctx, sqlcgen.ListCountersParams{BusinessID: business, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the counters: %w", err)
		}
		out = make([]Series, len(rows))
		for i, r := range rows {
			if out[i], err = series(format, r.Year, r.LastNumber, r.IssuedCount); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// SetLastNumber sets the last number that was used elsewhere in a year. It works only while no
// invoice of the year is issued here, and only upward.
func (s *Service) SetLastNumber(ctx context.Context, business, user uuid.UUID, year int32, last int64) (Series, error) {
	if year < 2000 || year > 2999 {
		return Series{}, problem.Invalid("year", "not a year of this century")
	}
	if last < 1 || last > 999_999_999 {
		return Series{}, problem.Invalid("last_number", "1 to 999999999")
	}
	var out Series
	err := s.lockedTx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		issued, err := q.CountIssuedInYear(ctx, sqlcgen.CountIssuedInYearParams{BusinessID: business, Year: year})
		if err != nil {
			return fmt.Errorf("count the invoices: %w", err)
		}
		if issued > 0 {
			return problem.New(http.StatusConflict, problem.NumberSeriesLocked, "Invoices of this year are issued already")
		}
		// No row comes back when the counter is higher already.
		_, err = q.RaiseCounter(ctx, sqlcgen.RaiseCounterParams{ID: uuid.Must(uuid.NewV7()), BusinessID: business, Year: year, LastNumber: last})
		if db.IsNoRows(err) {
			return problem.New(http.StatusConflict, problem.NumberSeriesLower, "The counter can only go up")
		}
		if err != nil {
			return fmt.Errorf("store the counter: %w", err)
		}
		format, err := formatOf(ctx, q, business)
		if err != nil {
			return err
		}
		if out, err = series(format, year, last, 0); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			Business: business, Actor: user, Action: "number_series.set", Entity: "number_series", EntityID: business,
			Changes: map[string]any{"year": year, "last_number": last},
		})
	})
	return out, err
}
