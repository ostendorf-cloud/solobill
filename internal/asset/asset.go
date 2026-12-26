// SPDX-License-Identifier: Elastic-2.0

// Package asset holds the rules of the register of assets. An entry and a disposal are never
// changed: a new row reverses one. The schedules are computed by internal/depreciation and are not
// stored. Every write locks the row of the business first, as the reversal of a purchase does.
package asset

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// MaxEntries is how many entries a business can have, reversed ones included, so that the figures
// of a year never leave one out. The query ListCountingAssets has the same limit.
const MaxEntries = 5000

const (
	maxAmount = 1_000_000_000_000
	maxName   = 200
)

// The groups of the form Anlage AVEÜR.
const (
	GroupIntangible      = "intangible"
	GroupVehicle         = "vehicle"
	GroupOfficeEquipment = "office_equipment"
	GroupOtherMovable    = "other_movable"
)

// The kinds of a disposal.
const (
	Sale       = "sale"
	Loss       = "loss"
	Withdrawal = "withdrawal"
)

// Disposal is how an asset left the business.
type Disposal struct {
	ID   uuid.UUID
	Kind string
	Date time.Time
	// ValueCents is the value of a withdrawal, nil for another kind.
	ValueCents *int64
}

// Entry is one entry of the register.
type Entry struct {
	ID         uuid.UUID
	Name       string
	Group      string
	Method     depreciation.Method
	AcquiredOn time.Time
	LifeMonths *int32
	// CostCents is the base of the depreciation: the price without VAT, or with it when the VAT is
	// not deductible.
	GrossCents, VATCents, CostCents int64
	BookingID                       *uuid.UUID
	BookingPosition                 *int32
	OpeningYear                     *int32
	OpeningValueCents               *int64
	CreatedAt                       time.Time
	Reversed                        bool
	Disposal                        *Disposal
}

// Purchase is the line of an expense an entry comes from.
type Purchase struct {
	BookingID  uuid.UUID
	Position   int32
	GrossCents int64
	// VATCents is the VAT printed on the receipt, for a line at 0 % only. It decides the limits.
	VATCents *int64
}

// Opening is what is left of an asset that was bought before the books.
type Opening struct {
	Year       int32
	CostCents  int64
	ValueCents int64
}

// Input is what a person enters. Exactly one of Purchase and Opening is set.
type Input struct {
	Name       string
	Group      string
	Method     depreciation.Method
	AcquiredOn time.Time
	LifeMonths *int32
	Purchase   *Purchase
	Opening    *Opening
}

// Service works on the registers of the businesses.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// write is tx for a member who changes the register, with the business locked. What fn reads is the
// state after the lock.
func (s *Service) write(ctx context.Context, businessID, user uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		return fn(q)
	})
}

func (s *Service) today() time.Time { return invoice.Today(s.Now()) }

func conflict(code, title string) error { return problem.New(http.StatusConflict, code, title) }

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("make an id: %w", err)
	}
	return id, nil
}

func day(t time.Time) string { return t.Format(time.DateOnly) }

func checkAmount(field string, cents, least int64) error {
	if cents < least || cents > maxAmount {
		return problem.Invalid(field, fmt.Sprintf("%d to %d", least, int64(maxAmount)))
	}
	return nil
}

func (s *Service) check(in *Input) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return problem.Invalid("name", "required")
	}
	if err := problem.Text("name", in.Name, maxName); err != nil {
		return err
	}
	if !slices.Contains([]string{GroupIntangible, GroupVehicle, GroupOfficeEquipment, GroupOtherMovable}, in.Group) {
		return problem.Invalid("asset_group", "not a group")
	}
	// An old asset can be older than the books, so only a slip such as the year 26 is refused.
	if in.AcquiredOn.Year() < 1900 || in.AcquiredOn.After(s.today()) {
		return problem.Invalid(depreciation.FieldAcquired, "from 1900 to today")
	}
	if (in.Purchase == nil) == (in.Opening == nil) {
		return problem.Invalid("purchase", "either purchase or opening")
	}
	if in.LifeMonths != nil && (*in.LifeMonths < 1 || *in.LifeMonths > depreciation.MaxLifeMonths) {
		return problem.Invalid(depreciation.FieldLife, fmt.Sprintf("1 to %d months", depreciation.MaxLifeMonths))
	}
	if p := in.Purchase; p != nil {
		return checkAmount("purchase.gross_cents", p.GrossCents, 1)
	}
	if int(in.Opening.Year) > s.today().Year() {
		return problem.Invalid("opening."+depreciation.FieldOpeningYear, "at most this year")
	}
	return checkAmount("opening.cost_cents", in.Opening.CostCents, 1)
}

// amounts are the figures of a new entry.
type amounts struct{ gross, vat, cost int64 }

// fromPurchase computes the amounts of an entry from the line it comes from.
func fromPurchase(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, p Purchase) (amounts, error) {
	line, err := q.GetPurchaseLine(ctx, sqlcgen.GetPurchaseLineParams{BusinessID: businessID, BookingID: p.BookingID, Position: p.Position})
	if db.IsNoRows(err) || (err == nil && line.Category != category.AssetPurchase) {
		return amounts{}, problem.Invalid("purchase.booking_id", "no such purchase of an asset")
	}
	if err != nil {
		return amounts{}, fmt.Errorf("read the purchase: %w", err)
	}
	if line.ReversesID != nil || line.Reversed {
		return amounts{}, conflict(problem.AlreadyReversed, "This expense is reversed")
	}
	// An expense is booked negative.
	left := -line.GrossCents - line.UsedGrossCents
	if p.GrossCents > left {
		return amounts{}, problem.Invalid("purchase.gross_cents", fmt.Sprintf("at most the %d cents of the line without an entry", left))
	}
	out := amounts{gross: p.GrossCents, cost: p.GrossCents}
	if line.VatRatePermyriad == 0 {
		if p.VATCents != nil {
			if *p.VATCents < 0 || *p.VATCents >= p.GrossCents {
				return amounts{}, problem.Invalid("purchase.vat_cents", "0 to less than the price")
			}
			out.vat = *p.VATCents
		}
		return out, nil
	}
	if p.VATCents != nil {
		return amounts{}, problem.Invalid("purchase.vat_cents", "only for a line without a VAT rate")
	}
	out.vat = int64(money.TaxInGross(money.Cents(p.GrossCents), money.Permyriad(line.VatRatePermyriad)))
	if p.GrossCents == left {
		// The entry that uses up the line takes the VAT that is left, so the cents add up.
		out.vat = min(max(-line.VatCents-line.UsedVatCents, 0), p.GrossCents-1)
	}
	out.cost = p.GrossCents - out.vat
	return out, nil
}

func (s *Service) validate(in Input, a amounts) error {
	check := depreciation.Input{
		Asset:    depreciation.Asset{Method: in.Method, Acquired: in.AcquiredOn, CostCents: a.cost},
		NetCents: a.gross - a.vat, Intangible: in.Group == GroupIntangible,
	}
	if in.LifeMonths != nil {
		check.LifeMonths = int(*in.LifeMonths)
	}
	if o := in.Opening; o != nil {
		check.Opening = &depreciation.Opening{Year: int(o.Year), ValueCents: o.ValueCents}
	}
	err := depreciation.Validate(check)
	var refused *depreciation.Error
	if errors.As(err, &refused) {
		field := refused.Field
		switch {
		case field == depreciation.FieldAmount && in.Purchase != nil:
			field = "purchase.gross_cents"
		case field == depreciation.FieldAmount:
			field = "opening.cost_cents"
		case field == depreciation.FieldOpeningYear || field == depreciation.FieldOpeningValue:
			field = "opening." + field
		}
		return problem.Invalid(field, refused.Reason)
	}
	return err
}

// poolMix refuses a pool and a low-value asset above the limit of the pool in one year of
// purchase: the choice is made once for a year (section 6 (2a) EStG).
func poolMix(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, in Input, net int64) error {
	poolAbove, ok := depreciation.PoolAboveNet(in.AcquiredOn)
	if !ok {
		return nil
	}
	var other depreciation.Method
	var above int64
	switch {
	case in.Method == depreciation.Pool:
		other, above = depreciation.LowValue, poolAbove
	case in.Method == depreciation.LowValue && net > poolAbove:
		other = depreciation.Pool
	default:
		return nil
	}
	year := in.AcquiredOn.Year()
	mixed, err := q.HasPoolMix(ctx, sqlcgen.HasPoolMixParams{
		BusinessID: businessID, Method: string(other), AboveNet: above,
		FirstDay: time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC),
		LastDay:  time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return fmt.Errorf("look for a pool: %w", err)
	}
	if mixed {
		return conflict(problem.PoolMixed, "A year of purchase has either a pool or low-value assets above 250 EUR")
	}
	return nil
}

// Record adds an entry.
func (s *Service) Record(ctx context.Context, businessID, user uuid.UUID, in Input) (Detail, error) {
	if err := s.check(&in); err != nil {
		return Detail{}, err
	}
	var out Detail
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		var err error
		out, err = s.record(ctx, q, businessID, user, in)
		return err
	})
	return out, err
}

func record(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, action string, id uuid.UUID, changes map[string]any) error {
	return audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: action, Entity: "asset", EntityID: id, Changes: changes})
}

// Reverse takes an entry back. One with a disposal keeps it until the disposal is reversed.
func (s *Service) Reverse(ctx context.Context, businessID, user, id uuid.UUID) (Detail, error) {
	var out Detail
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		e, err := entry(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if e.Reversed {
			return conflict(problem.AlreadyReversed, "This entry is reversed already")
		}
		if e.Disposal != nil {
			return conflict(problem.AssetDisposed, "The asset has a disposal. Reverse it first")
		}
		rowID, err := newID()
		if err != nil {
			return err
		}
		if err := q.InsertAssetReversal(ctx, sqlcgen.InsertAssetReversalParams{ID: rowID, BusinessID: businessID, AssetID: id, CreatedBy: user}); err != nil {
			return fmt.Errorf("store the reversal: %w", err)
		}
		if err := record(ctx, q, businessID, user, "asset.reversed", id, nil); err != nil {
			return err
		}
		out, err = detail(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// Dispose records that an asset left the business. The money of a sale is not booked here.
func (s *Service) Dispose(ctx context.Context, businessID, user, id uuid.UUID, d Disposal) (Detail, error) {
	if err := checkDisposal(d); err != nil {
		return Detail{}, err
	}
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		return s.disposeAsset(ctx, q, businessID, user, id, d)
	})
	if err != nil {
		return Detail{}, err
	}
	return s.Get(ctx, businessID, user, id)
}

// DisposeIn is Dispose inside a transaction of the caller, which has checked the role and locked the
// business.
func (s *Service) DisposeIn(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID, d Disposal) error {
	if err := checkDisposal(d); err != nil {
		return err
	}
	return s.disposeAsset(ctx, q, businessID, user, id, d)
}

func checkDisposal(d Disposal) error {
	if !slices.Contains([]string{Sale, Loss, Withdrawal}, d.Kind) {
		return problem.Invalid("kind", "not a kind of disposal")
	}
	if (d.Kind == Withdrawal) != (d.ValueCents != nil) {
		return problem.Invalid("value_cents", "for a withdrawal and only for it")
	}
	if d.ValueCents != nil {
		if err := checkAmount("value_cents", *d.ValueCents, 0); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) disposeAsset(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID, d Disposal) error {
	e, err := entry(ctx, q, businessID, id)
	if err != nil {
		return err
	}
	if e.Reversed {
		return conflict(problem.AlreadyReversed, "This entry is reversed")
	}
	if e.Disposal != nil {
		return conflict(problem.AssetDisposed, "The asset has a disposal already")
	}
	from := e.AcquiredOn
	if e.OpeningYear != nil {
		from = time.Date(int(*e.OpeningYear), time.January, 1, 0, 0, 0, 0, time.UTC)
	}
	if d.Date.Before(from) || d.Date.After(s.today()) {
		return problem.Invalid("disposed_on", fmt.Sprintf("from %s to today", day(from)))
	}
	return dispose(ctx, q, businessID, user, id, "asset.disposed", d, nil)
}

// ReverseDisposal takes the disposal of an asset back by a row that repeats it.
func (s *Service) ReverseDisposal(ctx context.Context, businessID, user, id uuid.UUID) (Detail, error) {
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		e, err := entry(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if e.Disposal == nil {
			return conflict(problem.Conflict, "The asset has no disposal")
		}
		return dispose(ctx, q, businessID, user, id, "asset.disposal_reversed", *e.Disposal, &e.Disposal.ID)
	})
	if err != nil {
		return Detail{}, err
	}
	return s.Get(ctx, businessID, user, id)
}

func dispose(ctx context.Context, q *sqlcgen.Queries, businessID, user, assetID uuid.UUID, action string, d Disposal, reverses *uuid.UUID) error {
	id, err := newID()
	if err != nil {
		return err
	}
	err = q.InsertAssetDisposal(ctx, sqlcgen.InsertAssetDisposalParams{
		ID: id, BusinessID: businessID, AssetID: assetID, Kind: d.Kind, DisposedOn: d.Date, ValueCents: d.ValueCents,
		ReversesID: reverses, CreatedBy: user,
	})
	if err != nil {
		return fmt.Errorf("store the disposal: %w", err)
	}
	changes := map[string]any{"kind": d.Kind, "disposed_on": day(d.Date)}
	if d.ValueCents != nil {
		changes["value_cents"] = *d.ValueCents
	}
	return record(ctx, q, businessID, user, action, assetID, changes)
}

// RecordIn is Record inside a transaction of the caller, which has checked the role and locked the
// business.
func (s *Service) RecordIn(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, in Input) (Detail, error) {
	if err := s.check(&in); err != nil {
		return Detail{}, err
	}
	return s.record(ctx, q, businessID, user, in)
}

func (s *Service) record(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, in Input) (Detail, error) {
	n, err := q.CountAssets(ctx, businessID)
	if err != nil {
		return Detail{}, fmt.Errorf("count the assets: %w", err)
	}
	if n >= MaxEntries {
		return Detail{}, conflict(problem.AssetLimitReached, fmt.Sprintf("The register has %d entries already", MaxEntries))
	}
	id, err := newID()
	if err != nil {
		return Detail{}, err
	}
	row := sqlcgen.InsertAssetParams{
		ID: id, BusinessID: businessID, Name: in.Name, AssetGroup: in.Group, Method: string(in.Method),
		AcquiredOn: in.AcquiredOn, UsefulLifeMonths: in.LifeMonths, CreatedBy: user,
	}
	var a amounts
	if p := in.Purchase; p != nil {
		if a, err = fromPurchase(ctx, q, businessID, *p); err != nil {
			return Detail{}, err
		}
		row.BookingID, row.BookingPosition = &p.BookingID, &p.Position
	} else {
		o := in.Opening
		a = amounts{gross: o.CostCents, cost: o.CostCents}
		row.OpeningYear, row.OpeningValueCents = &o.Year, &o.ValueCents
	}
	row.GrossCents, row.VatCents, row.CostCents = a.gross, a.vat, a.cost
	if err := s.validate(in, a); err != nil {
		return Detail{}, err
	}
	if err := poolMix(ctx, q, businessID, in, a.gross-a.vat); err != nil {
		return Detail{}, err
	}
	if err := q.InsertAsset(ctx, row); err != nil {
		return Detail{}, fmt.Errorf("store the asset: %w", err)
	}
	changes := map[string]any{
		"name": in.Name, "asset_group": in.Group, "method": in.Method, "acquired_on": day(in.AcquiredOn),
		"gross_cents": a.gross, "cost_cents": a.cost,
	}
	if in.Purchase != nil {
		changes["booking_id"], changes["booking_position"] = in.Purchase.BookingID, in.Purchase.Position
	} else {
		changes["opening_year"], changes["opening_value_cents"] = in.Opening.Year, in.Opening.ValueCents
	}
	if err := record(ctx, q, businessID, user, "asset.recorded", id, changes); err != nil {
		return Detail{}, err
	}
	return detail(ctx, q, businessID, id)
}
