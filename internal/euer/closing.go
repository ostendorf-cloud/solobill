// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The blockers of a close.
const (
	// TooEarly is a day up to 10 January of the next year.
	TooEarly = "too_early"
	// NoCheckedMapping is a year whose form solobill has not checked.
	NoCheckedMapping = "no_checked_mapping"
	// AssetEntryMissing is a purchase of an asset that the register does not cover.
	AssetEntryMissing = "asset_entry_missing"
)

// The warnings of a close.
const (
	TurnOfYearUnreviewed   = "turn_of_year_unreviewed"
	EarlierYearOpen        = "earlier_year_open"
	ReceiptsWithoutExpense = "receipts_without_expense"
)

// Check is what stands against a close, and the figures it would store.
type Check struct {
	Closed             bool
	Blockers, Warnings []string
	// SHA256 covers both forms of an open year, and the close sends it back. Of a closed year it is
	// the hash of its stored figures of Anlage EÜR.
	SHA256 []byte
	// Filed says how the filed figures of an open year stand to those of solobill.
	Filed           string
	figures, assets stored
	filed           *newestFiled
}

// stored is one set of figures as a close stores it, with its hash.
type stored struct{ content, sum []byte }

func encode(figures any) (stored, error) {
	content, err := json.Marshal(figures)
	if err != nil {
		return stored{}, fmt.Errorf("encode the figures: %w", err)
	}
	sum := sha256.Sum256(content)
	return stored{content: content, sum: sum[:]}, nil
}

func openClosing(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (sqlcgen.GetOpenClosingRow, bool, error) {
	row, err := q.GetOpenClosing(ctx, sqlcgen.GetOpenClosingParams{BusinessID: businessID, TaxYear: int32(year)}) //nolint:gosec // A year.
	if db.IsNoRows(err) {
		return row, false, nil
	}
	if err != nil {
		return row, false, fmt.Errorf("read the closing: %w", err)
	}
	return row, true, nil
}

// ClosedAt is when a year was closed, nil for an open or reopened one. It reads inside the
// transaction of the caller.
func ClosedAt(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (*time.Time, error) {
	closing, closed, err := openClosing(ctx, q, businessID, year)
	if err != nil || !closed {
		return nil, err
	}
	return &closing.CreatedAt, nil
}

func (s *Service) check(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int) (Check, error) {
	out := Check{Blockers: []string{}, Warnings: []string{}, Filed: FiledNone}
	closing, closed, err := openClosing(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	if closed {
		out.Closed, out.SHA256 = true, closing.FiguresSha256
		return out, nil
	}
	y := int32(year) //nolint:gosec // A year.
	if !s.today().After(date(year+1, time.January, windowLastDay)) {
		out.Blockers = append(out.Blockers, TooEarly)
	}
	if m, ok := MappingOf(year); !ok || !m.Checked {
		out.Blockers = append(out.Blockers, NoCheckedMapping)
	}
	missing, err := q.CountIncompletePurchases(ctx, sqlcgen.CountIncompletePurchasesParams{BusinessID: businessID, TaxYear: y})
	if err != nil {
		return out, fmt.Errorf("count the purchases without an entry: %w", err)
	}
	if missing > 0 {
		out.Blockers = append(out.Blockers, AssetEntryMissing)
	}

	p := sqlcgen.CountUnreviewedTurnOfYearParams{BusinessID: businessID}
	p.FirstFrom, p.FirstTo, p.SecondFrom, p.SecondTo = windows(year)
	unreviewed, err := q.CountUnreviewedTurnOfYear(ctx, p)
	if err != nil {
		return out, fmt.Errorf("count the bookings without a review: %w", err)
	}
	if unreviewed > 0 {
		out.Warnings = append(out.Warnings, TurnOfYearUnreviewed)
	}
	earlier, err := q.HasEarlierOpenYear(ctx, sqlcgen.HasEarlierOpenYearParams{BusinessID: businessID, TaxYear: y})
	if err != nil {
		return out, fmt.Errorf("look for an earlier open year: %w", err)
	}
	if earlier {
		out.Warnings = append(out.Warnings, EarlierYearOpen)
	}
	receipts, err := q.CountUnbookedReceipts(ctx, businessID)
	if err != nil {
		return out, fmt.Errorf("count unbooked receipts: %w", err)
	}
	if receipts > 0 {
		out.Warnings = append(out.Warnings, ReceiptsWithoutExpense)
	}

	figures, err := Compute(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	if out.figures, err = encode(figures); err != nil {
		return out, err
	}
	schedule, err := ComputeAssetSchedule(ctx, q, businessID, year)
	if err != nil {
		return out, err
	}
	if out.assets, err = encode(schedule); err != nil {
		return out, err
	}
	covered := slices.Concat(out.figures.sum, out.assets.sum)
	if out.filed, _, err = readFiled(ctx, q, businessID, year); err != nil {
		return out, err
	}
	if out.filed != nil {
		// The person saw these filed figures too.
		covered = append(covered, out.filed.sum...)
		out.Filed = FiledEqual
		if differs(compare(figures, out.filed.figures.Amounts)) {
			out.Filed = FiledDifferent
		}
	} else {
		imported, err := q.HasImportedBookings(ctx, sqlcgen.HasImportedBookingsParams{BusinessID: businessID, TaxYear: y})
		if err != nil {
			return out, fmt.Errorf("look for imported bookings: %w", err)
		}
		if imported {
			out.Warnings = append(out.Warnings, FiledFiguresMissing)
		}
	}
	sum := sha256.Sum256(covered)
	out.SHA256 = sum[:]
	return out, nil
}

// Check says whether a year can be closed.
func (s *Service) Check(ctx context.Context, businessID, user uuid.UUID, year int) (Check, error) {
	var out Check
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = s.check(ctx, q, businessID, year)
		return err
	})
	return out, err
}

// Reopening is who opened a closed year again, when and why.
type Reopening struct {
	Reason string
	At     time.Time
	By     string
}

// Closing is one close of a year with its figures.
type Closing struct {
	ID       uuid.UUID
	Revision int32
	Figures  FiguresV1
	SHA256   []byte
	// AssetSchedule and its hash are nil for a close from before solobill stored them.
	AssetSchedule       *AssetScheduleV1
	AssetScheduleSHA256 []byte
	// Filed is the comparison with the filed figures, nil for a close without them.
	Filed     []ComparisonRow
	Note      string
	ClosedAt  time.Time
	ClosedBy  string
	Reopening *Reopening
}

func closings(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.ListClosingsParams) ([]Closing, error) {
	rows, err := q.ListClosings(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("list the closes of the year: %w", err)
	}
	out := make([]Closing, len(rows))
	for i, r := range rows {
		figures, err := Decode(r.Figures)
		if err != nil {
			return nil, err
		}
		out[i] = Closing{
			ID: r.ID, Revision: r.Revision, Figures: figures, SHA256: r.FiguresSha256, Note: r.Note,
			ClosedAt: r.CreatedAt, ClosedBy: r.CreatedByName,
		}
		if r.AssetSchedule != nil {
			schedule, err := DecodeAssetSchedule(r.AssetSchedule)
			if err != nil {
				return nil, err
			}
			out[i].AssetSchedule, out[i].AssetScheduleSHA256 = &schedule, r.AssetScheduleSha256
		}
		if r.FiledFigures != nil {
			filed, err := decodeFiled(r.FiledFigures)
			if err != nil {
				return nil, err
			}
			out[i].Filed = compare(figures, filed.Amounts)
		}
		if r.ReopenedAt != nil && r.ReopenReason != nil {
			out[i].Reopening = &Reopening{Reason: *r.ReopenReason, At: *r.ReopenedAt, By: r.ReopenedByName}
		}
	}
	return out, nil
}

// last is above every ID, the cursor of a list from its start.
var last = uuid.UUID{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

func oneClosing(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, year int, id uuid.UUID) (Closing, error) {
	found, err := closings(ctx, q, sqlcgen.ListClosingsParams{
		BusinessID: businessID, TaxYear: int32(year), Before: last, OnlyID: &id, MaxRows: 1, //nolint:gosec // A year.
	})
	if err != nil {
		return Closing{}, err
	}
	if len(found) != 1 {
		return Closing{}, fmt.Errorf("the closing %s is not there", id)
	}
	return found[0], nil
}

// Closings returns up to limit closes of a year older than before, the newest first.
func (s *Service) Closings(ctx context.Context, businessID, user uuid.UUID, year int, before uuid.UUID, limit int32) ([]Closing, error) {
	if err := checkYear("year", year); err != nil {
		return nil, err
	}
	var out []Closing
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = closings(ctx, q, sqlcgen.ListClosingsParams{
			BusinessID: businessID, TaxYear: int32(year), Before: before, MaxRows: limit, //nolint:gosec // A year.
		})
		return err
	})
	return out, err
}

// Close stores the figures of a year and locks it. sum is the hash of the figures the person saw.
func (s *Service) Close(ctx context.Context, businessID, user uuid.UUID, year int, sum []byte, note string) (Closing, error) {
	var out Closing
	note = strings.TrimSpace(note)
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	if err := problem.Text("note", note, maxText); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		check, err := s.check(ctx, q, businessID, year)
		if err != nil {
			return err
		}
		switch {
		case check.Closed:
			return YearClosed(strconv.Itoa(year))
		case len(check.Blockers) > 0:
			p := problem.New(http.StatusConflict, problem.YearNotClosable, "The year cannot be closed")
			p.Detail = strings.Join(check.Blockers, ", ")
			return p
		case hex.EncodeToString(check.SHA256) != hex.EncodeToString(sum):
			return conflict(problem.FiguresChanged, "The figures changed meanwhile")
		case check.Filed == FiledDifferent && note == "":
			return conflict(problem.FiledFiguresDiffer, "The filed figures differ, which needs a note")
		}
		var filedID *uuid.UUID
		if check.filed != nil {
			filedID = &check.filed.id
		}
		revision, err := q.NextClosingRevision(ctx, sqlcgen.NextClosingRevisionParams{BusinessID: businessID, TaxYear: int32(year)}) //nolint:gosec // A year.
		if err != nil {
			return fmt.Errorf("number the closing: %w", err)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		err = q.InsertClosing(ctx, sqlcgen.InsertClosingParams{
			ID: id, BusinessID: businessID, TaxYear: int32(year), Revision: revision, Figures: check.figures.content, //nolint:gosec // A year.
			FiguresSha256: check.figures.sum, AssetSchedule: check.assets.content, AssetScheduleSha256: check.assets.sum,
			Note: note, CreatedBy: user, FiledStatementID: filedID,
		})
		if err != nil {
			return fmt.Errorf("store the closing: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "tax_year.closed", Entity: "tax_year", EntityID: id,
			Changes: map[string]any{
				"tax_year": year, "revision": revision, "figures_sha256": hex.EncodeToString(check.figures.sum),
				"asset_schedule_sha256": hex.EncodeToString(check.assets.sum), "filed_figures": check.Filed,
			},
		})
		if err != nil {
			return err
		}
		out, err = oneClosing(ctx, q, businessID, year, id)
		return err
	})
	return out, err
}

// Reopen opens a closed year again. The figures of the close stay.
func (s *Service) Reopen(ctx context.Context, businessID, user uuid.UUID, year int, reason string) (Closing, error) {
	var out Closing
	reason = strings.TrimSpace(reason)
	if err := checkYear("year", year); err != nil {
		return out, err
	}
	if reason == "" {
		return out, problem.Invalid("reason", "required")
	}
	if err := problem.Text("reason", reason, maxText); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		closing, closed, err := openClosing(ctx, q, businessID, year)
		if err != nil {
			return err
		}
		if !closed {
			return conflict(problem.Conflict, "The year is not closed")
		}
		id, err := newID()
		if err != nil {
			return err
		}
		err = q.InsertReopening(ctx, sqlcgen.InsertReopeningParams{ID: id, BusinessID: businessID, ClosingID: closing.ID, Reason: reason, CreatedBy: user})
		if err != nil {
			return fmt.Errorf("store the reopening: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "tax_year.reopened", Entity: "tax_year", EntityID: closing.ID,
			Changes: map[string]any{"tax_year": year, "reason": reason},
		})
		if err != nil {
			return err
		}
		out, err = oneClosing(ctx, q, businessID, year, closing.ID)
		return err
	})
	return out, err
}

// YearClosed is the answer for a change that a closed year refuses.
func YearClosed(year string) error {
	p := problem.New(http.StatusConflict, problem.YearClosed, "The year is closed")
	p.Detail = "The year " + year + " is closed. An owner can open it again."
	return p
}
