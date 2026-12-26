// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// The sections of the form Anlage AVEÜR beside the groups of the register.
const (
	SectionMovableTotal = "movable_total"
	SectionPool         = "pool"
	SectionPoolTotal    = "pool_total"
)

// The items of a section.
const (
	ItemCost         = "cost"
	ItemOpening      = "opening"
	ItemAdditions    = "additions"
	ItemDepreciation = "depreciation"
	ItemDisposals    = "disposals"
	ItemClosing      = "closing"
)

// assetMappingRow is one line of the form Anlage AVEÜR.
type assetMappingRow struct {
	Section string `json:"section"`
	// Age is how many years before the year of the form the purchases of a pool were.
	Age   int    `json:"age"`
	Item  string `json:"item"`
	Line  int    `json:"line"`
	Code  string `json:"code"`
	Label string `json:"label"`
}

// assetMapping is the form Anlage AVEÜR of one tax year.
type assetMapping struct {
	TaxYear int `json:"tax_year"`
	// Checked says that the file was compared with the official form line by line.
	Checked   bool              `json:"checked"`
	CheckedOn string            `json:"checked_on"`
	Source    string            `json:"source"`
	Rows      []assetMappingRow `json:"rows"`
}

// AssetScheduleV1 are the figures of Anlage AVEÜR of a year, as a closing stores them. The type
// never changes shape.
type AssetScheduleV1 struct {
	Version int                `json:"version"`
	Year    int                `json:"year"`
	Source  string             `json:"source"`
	Checked bool               `json:"checked"`
	Rows    []AssetScheduleRow `json:"rows"`
}

// AssetScheduleRow is one line. PoolYear is 0 outside a pool.
type AssetScheduleRow struct {
	Section     string `json:"section"`
	PoolYear    int    `json:"pool_year"`
	Item        string `json:"item"`
	Line        int    `json:"line"`
	Code        string `json:"code"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
}

func itemOf(m asset.Movement, item string) int64 {
	switch item {
	case ItemCost:
		return m.CostCents
	case ItemOpening:
		return m.OpeningCents
	case ItemAdditions:
		return m.AdditionsCents
	case ItemDepreciation:
		return m.DepreciationCents
	case ItemDisposals:
		return m.DisposalsCents
	case ItemClosing:
		return m.ClosingCents
	default:
		return 0
	}
}

// composeAssetSchedule puts the movements on the lines of the form. A year without a mapping has
// the lines with an amount, without line numbers, in the order of the newest form.
func composeAssetSchedule(movements asset.Movements) AssetScheduleV1 {
	year := movements.Year
	m, mapped := assetMappings[year]
	out := AssetScheduleV1{Version: 1, Year: year, Rows: []AssetScheduleRow{}}
	if mapped {
		out.Source, out.Checked = m.Source, m.Checked
	} else {
		m = assetMappings[lastMapped]
	}
	var movableTotal, poolTotal asset.Movement
	for group, movement := range movements.Groups {
		if group != asset.GroupIntangible {
			movableTotal.DepreciationCents += movement.DepreciationCents
		}
	}
	for _, movement := range movements.Pools {
		poolTotal.DepreciationCents += movement.DepreciationCents
	}
	for _, r := range m.Rows {
		row := AssetScheduleRow{Section: r.Section, Item: r.Item}
		movement := movements.Groups[r.Section]
		switch r.Section {
		case SectionMovableTotal:
			movement = movableTotal
		case SectionPool:
			row.PoolYear = year - r.Age
			movement = movements.Pools[row.PoolYear]
		case SectionPoolTotal:
			movement = poolTotal
		}
		row.AmountCents = itemOf(movement, r.Item)
		if mapped {
			row.Line, row.Code, row.Label = r.Line, r.Code, r.Label
		} else if row.AmountCents == 0 {
			continue
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// ComputeAssetSchedule computes the figures of Anlage AVEÜR of a year in an open transaction of the
// business.
func ComputeAssetSchedule(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (AssetScheduleV1, error) {
	movements, err := asset.MovementsOfYear(ctx, q, businessID, year)
	if err != nil {
		return AssetScheduleV1{}, fmt.Errorf("compute the movements of the register: %w", err)
	}
	return composeAssetSchedule(movements), nil
}

// AssetScheduleStatement is the asset schedule of a year.
type AssetScheduleStatement struct {
	Schedule AssetScheduleV1
	// Closed says that the year is closed now, and Stored that the schedule is the one its close
	// stored. A year closed before solobill stored it has a computed one, which the lock keeps
	// unchanged.
	Closed, Stored bool
}

// AssetScheduleOf returns the stored asset schedule of a closed year, and computes it otherwise, in
// an open transaction of the business.
func AssetScheduleOf(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (AssetScheduleStatement, error) {
	var out AssetScheduleStatement
	closing, closed, err := openClosing(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	out.Closed = closed
	if closed && closing.AssetSchedule != nil {
		out.Stored = true
		out.Schedule, err = DecodeAssetSchedule(closing.AssetSchedule)
		return out, err
	}
	out.Schedule, err = ComputeAssetSchedule(ctx, q, businessID, year)
	return out, err
}

// AssetSchedule returns the asset schedule of a year.
func (s *Service) AssetSchedule(ctx context.Context, businessID, user uuid.UUID, year int) (AssetScheduleStatement, error) {
	var out AssetScheduleStatement
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = AssetScheduleOf(ctx, q, businessID, year)
		return err
	})
	return out, err
}

// DecodeAssetSchedule reads a stored asset schedule.
func DecodeAssetSchedule(data []byte) (AssetScheduleV1, error) {
	var out AssetScheduleV1
	if err := json.Unmarshal(data, &out); err != nil {
		return AssetScheduleV1{}, fmt.Errorf("read the stored asset schedule: %w", err)
	}
	if out.Version != 1 {
		return AssetScheduleV1{}, fmt.Errorf("stored asset schedule of version %d", out.Version)
	}
	return out, nil
}
