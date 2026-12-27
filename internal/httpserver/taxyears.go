// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"cmp"
	"context"
	"encoding/hex"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/page"
)

// The operations on tax years: the statement, the turn of the year, entries by hand and closing.

func figuresOf(f euer.FiguresV1) gen.TaxYearFigures {
	out := gen.TaxYearFigures{
		Version: int32(f.Version), Year: int32(f.Year), Source: f.Source, Checked: f.Checked, //nolint:gosec // A version and a year.
		IncomeTotal:  gen.TaxYearTotal{Line: int32(f.IncomeTotal.Line), Code: f.IncomeTotal.Code},   //nolint:gosec // A line.
		ExpenseTotal: gen.TaxYearTotal{Line: int32(f.ExpenseTotal.Line), Code: f.ExpenseTotal.Code}, //nolint:gosec // A line.
		IncomeCents:  f.IncomeCents, ExpenseCents: f.ExpenseCents, Rows: make([]gen.TaxYearRow, len(f.Rows)),
	}
	for i, r := range f.Rows {
		out.Rows[i] = gen.TaxYearRow{
			Key: r.Key, Line: int32(r.Line), Code: r.Code, Label: r.Label, Side: gen.TaxYearRowSide(r.Side), //nolint:gosec // A line.
			Sign: int32(r.Sign), AmountCents: r.AmountCents, //nolint:gosec // -1 to 1.
		}
	}
	return out
}

func assetScheduleOf(s euer.AssetScheduleV1) gen.AssetScheduleFigures {
	out := gen.AssetScheduleFigures{
		Version: int32(s.Version), Year: int32(s.Year), Source: s.Source, Checked: s.Checked, //nolint:gosec // A version and a year.
		Rows: make([]gen.AssetScheduleRow, len(s.Rows)),
	}
	for i, r := range s.Rows {
		out.Rows[i] = gen.AssetScheduleRow{
			Section: gen.AssetScheduleRowSection(r.Section), PoolYear: int32(r.PoolYear), Item: gen.AssetScheduleRowItem(r.Item), //nolint:gosec // A year.
			Line: int32(r.Line), Code: r.Code, Label: r.Label, AmountCents: r.AmountCents, //nolint:gosec // A line.
		}
	}
	return out
}

// GetAssetSchedule implements gen.StrictServerInterface.
func (a *api) GetAssetSchedule(ctx context.Context, req gen.GetAssetScheduleRequestObject) (gen.GetAssetScheduleResponseObject, error) {
	v, err := a.years.AssetSchedule(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year))
	if err != nil {
		return nil, err
	}
	return gen.GetAssetSchedule200JSONResponse{Figures: assetScheduleOf(v.Schedule), Closed: v.Closed, Stored: v.Stored}, nil
}

// GetIncomeSurplusStatement implements gen.StrictServerInterface.
func (a *api) GetIncomeSurplusStatement(ctx context.Context, req gen.GetIncomeSurplusStatementRequestObject) (gen.GetIncomeSurplusStatementResponseObject, error) {
	v, err := a.years.Statement(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year))
	if err != nil {
		return nil, err
	}
	out := gen.GetIncomeSurplusStatement200JSONResponse{Figures: figuresOf(v.Figures), Closed: v.ClosedAt != nil}
	if v.ClosedAt != nil {
		at := v.ClosedAt.UTC()
		out.ClosedAt = &at
	}
	return out, nil
}

// ListTaxYearEntries implements gen.StrictServerInterface.
func (a *api) ListTaxYearEntries(ctx context.Context, req gen.ListTaxYearEntriesRequestObject) (gen.ListTaxYearEntriesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.years.Entries(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), req.Params.Category, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(e euer.Entry) uuid.UUID { return e.ID })
	items := make([]gen.TaxYearEntry, len(found))
	for i, e := range found {
		items[i] = gen.TaxYearEntry{
			Id: e.ID, BookingId: e.BookingID, Kind: gen.TaxYearEntryKind(e.Kind), PaymentDate: *dateOf(&e.PaymentDate),
			Description: e.Description, DocumentId: e.DocumentID, DocumentNumber: e.DocumentNumber, Reversal: e.Reversal,
			Category: e.Category, VatRatePermyriad: e.VATRatePermyriad, AmountCents: e.AmountCents,
		}
	}
	return gen.ListTaxYearEntries200JSONResponse{Items: items, NextCursor: next}, nil
}

func turnEntryOf(e euer.TurnEntry) gen.TurnOfYearEntry {
	return gen.TurnOfYearEntry{
		BookingId: e.ID, Kind: gen.TurnOfYearEntryKind(e.Kind), PaymentDate: *dateOf(&e.PaymentDate), Description: e.Description,
		GrossCents: e.GrossCents, DocumentId: e.DocumentID, DocumentNumber: e.DocumentNumber,
		TaxYear: int32(e.TaxYear), Reviewed: e.Reviewed, //nolint:gosec // A year.
	}
}

// ListTurnOfYearEntries implements gen.StrictServerInterface.
func (a *api) ListTurnOfYearEntries(ctx context.Context, req gen.ListTurnOfYearEntriesRequestObject) (gen.ListTurnOfYearEntriesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.years.TurnOfYear(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(e euer.TurnEntry) uuid.UUID { return e.ID })
	items := make([]gen.TurnOfYearEntry, len(found))
	for i, e := range found {
		items[i] = turnEntryOf(e)
	}
	return gen.ListTurnOfYearEntries200JSONResponse{Items: items, NextCursor: next}, nil
}

// AssignTaxYear implements gen.StrictServerInterface.
func (a *api) AssignTaxYear(ctx context.Context, req gen.AssignTaxYearRequestObject) (gen.AssignTaxYearResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.years.Assign(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId, int(b.TaxYear))
	if err != nil {
		return nil, err
	}
	return gen.AssignTaxYear200JSONResponse(turnEntryOf(v)), nil
}

func manualOf(m euer.ManualAmount) gen.ManualAmount {
	return gen.ManualAmount{
		Id: m.ID, Key: gen.ManualAmountKey(m.Key), Revision: m.Revision, AmountCents: m.AmountCents, Note: m.Note,
		CreatedAt: m.CreatedAt.UTC(), CreatedBy: m.CreatedBy,
	}
}

// ListManualAmounts implements gen.StrictServerInterface.
func (a *api) ListManualAmounts(ctx context.Context, req gen.ListManualAmountsRequestObject) (gen.ListManualAmountsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.years.ManualAmounts(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(m euer.ManualAmount) uuid.UUID { return m.ID })
	items := make([]gen.ManualAmount, len(found))
	for i, m := range found {
		items[i] = manualOf(m)
	}
	return gen.ListManualAmounts200JSONResponse{Items: items, NextCursor: next}, nil
}

// RecordManualAmount implements gen.StrictServerInterface.
func (a *api) RecordManualAmount(ctx context.Context, req gen.RecordManualAmountRequestObject) (gen.RecordManualAmountResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.years.RecordManualAmount(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), string(b.Key), b.AmountCents, b.Note)
	if err != nil {
		return nil, err
	}
	return gen.RecordManualAmount201JSONResponse(manualOf(v)), nil
}

// CheckTaxYear implements gen.StrictServerInterface.
func (a *api) CheckTaxYear(ctx context.Context, req gen.CheckTaxYearRequestObject) (gen.CheckTaxYearResponseObject, error) {
	v, err := a.years.Check(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year))
	if err != nil {
		return nil, err
	}
	out := gen.CheckTaxYear200JSONResponse{
		Closed: v.Closed, FiguresSha256: hex.EncodeToString(v.SHA256), FiledFigures: gen.ClosingCheckFiledFigures(cmp.Or(v.Filed, euer.FiledNone)),
		Blockers: make([]gen.ClosingCheckBlockers, len(v.Blockers)), Warnings: make([]gen.ClosingCheckWarnings, len(v.Warnings)),
	}
	for i, b := range v.Blockers {
		out.Blockers[i] = gen.ClosingCheckBlockers(b)
	}
	for i, w := range v.Warnings {
		out.Warnings[i] = gen.ClosingCheckWarnings(w)
	}
	return out, nil
}

func closingOf(c euer.Closing) gen.TaxYearClosing {
	out := gen.TaxYearClosing{
		Id: c.ID, Revision: c.Revision, ClosedAt: c.ClosedAt.UTC(), ClosedBy: c.ClosedBy, Note: c.Note,
		Figures: figuresOf(c.Figures), FiguresSha256: hex.EncodeToString(c.SHA256),
	}
	if c.AssetSchedule != nil {
		schedule, sum := assetScheduleOf(*c.AssetSchedule), hex.EncodeToString(c.AssetScheduleSHA256)
		out.AssetSchedule, out.AssetScheduleSha256 = &schedule, &sum
	}
	if c.Filed != nil {
		rows := comparisonOf(c.Filed)
		out.FiledFigures = &rows
	}
	if r := c.Reopening; r != nil {
		out.Reopening = &gen.TaxYearReopening{Reason: r.Reason, ReopenedAt: r.At.UTC(), ReopenedBy: r.By}
	}
	return out
}

// ListTaxYearClosings implements gen.StrictServerInterface.
func (a *api) ListTaxYearClosings(ctx context.Context, req gen.ListTaxYearClosingsRequestObject) (gen.ListTaxYearClosingsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.years.Closings(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(c euer.Closing) uuid.UUID { return c.ID })
	items := make([]gen.TaxYearClosing, len(found))
	for i, c := range found {
		items[i] = closingOf(c)
	}
	return gen.ListTaxYearClosings200JSONResponse{Items: items, NextCursor: next}, nil
}

// CloseTaxYear implements gen.StrictServerInterface.
func (a *api) CloseTaxYear(ctx context.Context, req gen.CloseTaxYearRequestObject) (gen.CloseTaxYearResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	// A hash that does not decode matches no figures.
	sum, _ := hex.DecodeString(b.FiguresSha256)
	v, err := a.years.Close(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), sum, value(b.Note))
	if err != nil {
		return nil, err
	}
	return gen.CloseTaxYear201JSONResponse(closingOf(v)), nil
}

// ReopenTaxYear implements gen.StrictServerInterface.
func (a *api) ReopenTaxYear(ctx context.Context, req gen.ReopenTaxYearRequestObject) (gen.ReopenTaxYearResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.years.Reopen(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), b.Reason)
	if err != nil {
		return nil, err
	}
	return gen.ReopenTaxYear200JSONResponse(closingOf(v)), nil
}

func comparisonOf(rows []euer.ComparisonRow) []gen.FiledComparisonRow {
	out := make([]gen.FiledComparisonRow, len(rows))
	for i, r := range rows {
		out[i] = gen.FiledComparisonRow{
			Code: r.Code, Line: int32(r.Line), Label: r.Label, AmountCents: r.AmountCents, //nolint:gosec // A line of a form.
			FiledCents: r.FiledCents, DifferenceCents: r.Difference(),
		}
		if r.Total != "" {
			total := gen.FiledComparisonRowTotal(r.Total)
			out[i].Total = &total
		}
	}
	return out
}

func filedOf(f euer.Filed) gen.FiledFigures {
	out := gen.FiledFigures{State: gen.FiledFiguresState(f.State), Rows: comparisonOf(f.Rows)}
	if f.At != nil {
		at := f.At.UTC()
		out.RecordedAt = &at
	}
	return out
}

// GetFiledFigures implements gen.StrictServerInterface.
func (a *api) GetFiledFigures(ctx context.Context, req gen.GetFiledFiguresRequestObject) (gen.GetFiledFiguresResponseObject, error) {
	v, err := a.years.FiledFigures(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year))
	if err != nil {
		return nil, err
	}
	return gen.GetFiledFigures200JSONResponse(filedOf(v)), nil
}

// RecordFiledFigures implements gen.StrictServerInterface.
func (a *api) RecordFiledFigures(ctx context.Context, req gen.RecordFiledFiguresRequestObject) (gen.RecordFiledFiguresResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	amounts := make([]euer.FiledAmount, len(b.Amounts))
	for i, v := range b.Amounts {
		amounts[i] = euer.FiledAmount{Code: v.Code, Cents: v.AmountCents}
	}
	filed, err := a.years.RecordFiledFigures(ctx, req.BusinessId, userFrom(ctx).ID, int(req.Year), amounts)
	if err != nil {
		return nil, err
	}
	return gen.RecordFiledFigures201JSONResponse(filedOf(filed)), nil
}
