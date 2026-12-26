// SPDX-License-Identifier: Elastic-2.0

package asset

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// ScheduleYear is one year of a schedule with the category of its depreciation.
type ScheduleYear struct {
	depreciation.Year
	Category string
}

// Named is an asset that a figure comes from.
type Named struct {
	ID   uuid.UUID
	Name string
}

// Pool is the pool an entry belongs to: every entry of one year of purchase whose schedule starts
// in the same year.
type Pool struct {
	AcquiredYear int
	// SumCents is what the schedule of the pool releases.
	SumCents int64
	Assets   []Named
}

// Detail is an entry with its schedule. A pool entry has the schedule of its pool, and a reversed
// entry has none.
type Detail struct {
	Entry    Entry
	Schedule []ScheduleYear
	Pool     *Pool
}

// PurchaseLine is a line of an expense that entries do not cover.
type PurchaseLine struct {
	// ID is the ID of the line, which pages the list.
	ID                                uuid.UUID
	BookingID                         uuid.UUID
	Position                          int32
	PaymentDate                       time.Time
	Description                       string
	VATRatePermyriad                  int32
	GrossCents, VATCents              int64
	RemainingCents, RemainingVATCents int64
}

func entryOf(r sqlcgen.GetAssetRow) Entry {
	e := Entry{
		ID: r.ID, Name: r.Name, Group: r.AssetGroup, Method: depreciation.Method(r.Method), AcquiredOn: r.AcquiredOn,
		LifeMonths: r.UsefulLifeMonths, GrossCents: r.GrossCents, VATCents: r.VatCents, CostCents: r.CostCents,
		BookingID: r.BookingID, BookingPosition: r.BookingPosition, OpeningYear: r.OpeningYear,
		OpeningValueCents: r.OpeningValueCents, CreatedAt: r.CreatedAt, Reversed: r.Reversed,
	}
	if r.DisposalID != nil && r.DisposalKind != nil && r.DisposedOn != nil {
		e.Disposal = &Disposal{ID: *r.DisposalID, Kind: *r.DisposalKind, Date: *r.DisposedOn, ValueCents: r.DisposalValueCents}
	}
	return e
}

func entry(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Entry, error) {
	r, err := q.GetAsset(ctx, sqlcgen.GetAssetParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return Entry{}, problem.NotFoundError()
	}
	if err != nil {
		return Entry{}, fmt.Errorf("read the asset: %w", err)
	}
	return entryOf(r), nil
}

// counting are the entries that are not reversed.
func counting(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID) ([]Entry, error) {
	rows, err := q.ListCountingAssets(ctx, businessID)
	if err != nil {
		return nil, fmt.Errorf("list the assets: %w", err)
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = entryOf(sqlcgen.GetAssetRow(r))
	}
	return out, nil
}

// asset is the entry as the computation takes it.
func (e Entry) asset() depreciation.Asset {
	a := depreciation.Asset{Method: e.Method, Acquired: e.AcquiredOn, CostCents: e.CostCents}
	if e.LifeMonths != nil {
		a.LifeMonths = int(*e.LifeMonths)
	}
	if e.OpeningYear != nil && e.OpeningValueCents != nil {
		a.Opening = &depreciation.Opening{Year: int(*e.OpeningYear), ValueCents: *e.OpeningValueCents}
	}
	if e.Disposal != nil {
		a.Disposed = &e.Disposal.Date
	}
	return a
}

// category is where the depreciation of an entry counts.
func (e Entry) category() string {
	switch e.Method {
	case depreciation.LowValue:
		return category.LowValueAssets
	case depreciation.Pool:
		return category.PoolRelease
	case depreciation.Linear, depreciation.Degressive, depreciation.OneYear:
	}
	if e.Group == GroupIntangible {
		return category.IntangibleDepreciation
	}
	return category.MovableDepreciation
}

// poolKey says which pool an entry belongs to.
type poolKey struct{ acquired, from int }

func (e Entry) poolKey() poolKey {
	k := poolKey{acquired: e.AcquiredOn.Year(), from: e.AcquiredOn.Year()}
	if e.OpeningYear != nil {
		k.from = int(*e.OpeningYear)
	}
	return k
}

type pool struct {
	sum    int64
	assets []Named
}

// pools sums the pools of the entries, in the order of their first entry.
func pools(entries []Entry) ([]poolKey, map[poolKey]*pool) {
	keys, out := []poolKey{}, map[poolKey]*pool{}
	for _, e := range entries {
		if e.Method != depreciation.Pool {
			continue
		}
		k := e.poolKey()
		p := out[k]
		if p == nil {
			p, keys = &pool{}, append(keys, k)
			out[k] = p
		}
		value := e.CostCents
		if e.OpeningValueCents != nil {
			value = *e.OpeningValueCents
		}
		p.sum += value
		p.assets = append(p.assets, Named{ID: e.ID, Name: e.Name})
	}
	return keys, out
}

func detail(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Detail, error) {
	e, err := entry(ctx, q, businessID, id)
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Entry: e, Schedule: []ScheduleYear{}}
	if e.Reversed {
		return out, nil
	}
	var years []depreciation.Year
	if e.Method == depreciation.Pool {
		all, err := counting(ctx, q, businessID)
		if err != nil {
			return Detail{}, err
		}
		_, sums := pools(all)
		k := e.poolKey()
		p := sums[k]
		out.Pool = &Pool{AcquiredYear: k.acquired, SumCents: p.sum, Assets: p.assets}
		years = depreciation.PoolSchedule(k.acquired, k.from, p.sum)
	} else {
		years = depreciation.Schedule(e.asset())
	}
	for _, y := range years {
		out.Schedule = append(out.Schedule, ScheduleYear{Year: y, Category: e.category()})
	}
	return out, nil
}

// Get returns an entry with its schedule.
func (s *Service) Get(ctx context.Context, businessID, user, id uuid.UUID) (Detail, error) {
	var out Detail
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = detail(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// Entries returns up to limit entries older than before, the newest first.
func (s *Service) Entries(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Entry, error) {
	var out []Entry
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAssets(ctx, sqlcgen.ListAssetsParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the assets: %w", err)
		}
		out = make([]Entry, len(rows))
		for i, r := range rows {
			out[i] = entryOf(sqlcgen.GetAssetRow(r))
		}
		return nil
	})
	return out, err
}

// Purchases returns up to limit lines of purchases that entries do not cover, older than before,
// the newest first. With a booking it returns the ones of it.
func (s *Service) Purchases(ctx context.Context, businessID, user uuid.UUID, booking *uuid.UUID, before uuid.UUID, limit int32) ([]PurchaseLine, error) {
	var out []PurchaseLine
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAssetPurchases(ctx, sqlcgen.ListAssetPurchasesParams{
			BusinessID: businessID, BookingID: booking, Before: before, MaxRows: limit,
		})
		if err != nil {
			return fmt.Errorf("list the purchases: %w", err)
		}
		out = make([]PurchaseLine, len(rows))
		for i, r := range rows {
			// An expense is booked negative.
			out[i] = PurchaseLine{
				ID: r.ID, BookingID: r.BookingID, Position: r.Position, PaymentDate: r.PaymentDate, Description: r.Description,
				VATRatePermyriad: r.VatRatePermyriad, GrossCents: -r.GrossCents, VATCents: -r.VatCents,
				RemainingCents:    -r.GrossCents - r.UsedGrossCents,
				RemainingVATCents: max(-r.VatCents-r.UsedVatCents, 0),
			}
		}
		return nil
	})
	return out, err
}
