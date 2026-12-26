// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The operations on the register of assets.

func assetOf(e asset.Entry) gen.Asset {
	out := gen.Asset{
		Id: e.ID, Name: e.Name, AssetGroup: gen.AssetAssetGroup(e.Group), Method: gen.AssetMethod(e.Method),
		AcquiredOn: *dateOf(&e.AcquiredOn), UsefulLifeMonths: e.LifeMonths, GrossCents: e.GrossCents, VatCents: e.VATCents,
		CostCents: e.CostCents, BookingId: e.BookingID, BookingPosition: e.BookingPosition, OpeningYear: e.OpeningYear,
		OpeningValueCents: e.OpeningValueCents, Reversed: e.Reversed, CreatedAt: e.CreatedAt.UTC(),
	}
	if d := e.Disposal; d != nil {
		out.Disposal = &gen.AssetDisposal{Kind: gen.AssetDisposalKind(d.Kind), DisposedOn: *dateOf(&d.Date), ValueCents: d.ValueCents}
	}
	return out
}

func assetNames(named []asset.Named) []gen.AssetName {
	out := make([]gen.AssetName, len(named))
	for i, n := range named {
		out[i] = gen.AssetName{Id: n.ID, Name: n.Name}
	}
	return out
}

func assetDetailOf(d asset.Detail) gen.AssetDetail {
	out := gen.AssetDetail{Asset: assetOf(d.Entry), Schedule: make([]gen.ScheduleYear, len(d.Schedule))}
	for i, y := range d.Schedule {
		out.Schedule[i] = gen.ScheduleYear{
			Year: int32(y.Year.Year), Category: gen.ScheduleYearCategory(y.Category), OpeningCents: y.OpeningCents, //nolint:gosec // A year.
			DepreciationCents: y.DepreciationCents, RemainingValueCents: y.RemainingCents, ClosingCents: y.ClosingCents,
		}
	}
	if p := d.Pool; p != nil {
		out.Pool = &gen.AssetPool{AcquiredYear: int32(p.AcquiredYear), SumCents: p.SumCents, Assets: assetNames(p.Assets)} //nolint:gosec // A year.
	}
	return out
}

func assetInput(b gen.AssetInput) asset.Input {
	in := asset.Input{
		Name: b.Name, Group: string(b.AssetGroup), Method: depreciation.Method(b.Method), AcquiredOn: b.AcquiredOn.Time,
		LifeMonths: b.UsefulLifeMonths,
	}
	if p := b.Purchase; p != nil {
		in.Purchase = &asset.Purchase{BookingID: p.BookingId, Position: p.Position, GrossCents: p.GrossCents, VATCents: p.VatCents}
	}
	if o := b.Opening; o != nil {
		in.Opening = &asset.Opening{Year: o.OpeningYear, CostCents: o.CostCents, ValueCents: o.OpeningValueCents}
	}
	return in
}

// ListAssets implements gen.StrictServerInterface.
func (a *api) ListAssets(ctx context.Context, req gen.ListAssetsRequestObject) (gen.ListAssetsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.assets.Entries(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(e asset.Entry) uuid.UUID { return e.ID })
	items := make([]gen.Asset, len(found))
	for i, e := range found {
		items[i] = assetOf(e)
	}
	return gen.ListAssets200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateAsset implements gen.StrictServerInterface.
func (a *api) CreateAsset(ctx context.Context, req gen.CreateAssetRequestObject) (gen.CreateAssetResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.assets.Record(ctx, req.BusinessId, userFrom(ctx).ID, assetInput(b))
	if err != nil {
		return nil, err
	}
	return gen.CreateAsset201JSONResponse(assetDetailOf(v)), nil
}

// GetAsset implements gen.StrictServerInterface.
func (a *api) GetAsset(ctx context.Context, req gen.GetAssetRequestObject) (gen.GetAssetResponseObject, error) {
	v, err := a.assets.Get(ctx, req.BusinessId, userFrom(ctx).ID, req.AssetId)
	if err != nil {
		return nil, err
	}
	return gen.GetAsset200JSONResponse(assetDetailOf(v)), nil
}

// ReverseAsset implements gen.StrictServerInterface.
func (a *api) ReverseAsset(ctx context.Context, req gen.ReverseAssetRequestObject) (gen.ReverseAssetResponseObject, error) {
	v, err := a.assets.Reverse(ctx, req.BusinessId, userFrom(ctx).ID, req.AssetId)
	if err != nil {
		return nil, err
	}
	return gen.ReverseAsset201JSONResponse(assetDetailOf(v)), nil
}

// DisposeAsset implements gen.StrictServerInterface.
func (a *api) DisposeAsset(ctx context.Context, req gen.DisposeAssetRequestObject) (gen.DisposeAssetResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.assets.Dispose(ctx, req.BusinessId, userFrom(ctx).ID, req.AssetId,
		asset.Disposal{Kind: string(b.Kind), Date: b.DisposedOn.Time, ValueCents: b.ValueCents})
	if err != nil {
		return nil, err
	}
	return gen.DisposeAsset201JSONResponse(assetDetailOf(v)), nil
}

// ReverseAssetDisposal implements gen.StrictServerInterface.
func (a *api) ReverseAssetDisposal(ctx context.Context, req gen.ReverseAssetDisposalRequestObject) (gen.ReverseAssetDisposalResponseObject, error) {
	v, err := a.assets.ReverseDisposal(ctx, req.BusinessId, userFrom(ctx).ID, req.AssetId)
	if err != nil {
		return nil, err
	}
	return gen.ReverseAssetDisposal201JSONResponse(assetDetailOf(v)), nil
}

// ListAssetPurchases implements gen.StrictServerInterface.
func (a *api) ListAssetPurchases(ctx context.Context, req gen.ListAssetPurchasesRequestObject) (gen.ListAssetPurchasesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.assets.Purchases(ctx, req.BusinessId, userFrom(ctx).ID, req.Params.BookingId, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(l asset.PurchaseLine) uuid.UUID { return l.ID })
	items := make([]gen.AssetPurchase, len(found))
	for i, l := range found {
		items[i] = gen.AssetPurchase{
			BookingId: l.BookingID, Position: l.Position, PaymentDate: *dateOf(&l.PaymentDate), Description: l.Description,
			VatRatePermyriad: l.VATRatePermyriad, GrossCents: l.GrossCents, VatCents: l.VATCents,
			RemainingCents: l.RemainingCents, RemainingVatCents: l.RemainingVATCents,
		}
	}
	return gen.ListAssetPurchases200JSONResponse{Items: items, NextCursor: next}, nil
}

// GetDepreciation implements gen.StrictServerInterface.
func (a *api) GetDepreciation(ctx context.Context, req gen.GetDepreciationRequestObject) (gen.GetDepreciationResponseObject, error) {
	year := int(req.Year)
	if year < 2000 || year > 2999 {
		return nil, problem.Invalid("year", "not a year of this century")
	}
	v, err := a.assets.Year(ctx, req.BusinessId, userFrom(ctx).ID, year)
	if err != nil {
		return nil, err
	}
	out := gen.GetDepreciation200JSONResponse{Year: req.Year, Categories: make([]gen.DepreciationSum, len(v.Sums))}
	for i, s := range v.Sums {
		items := make([]gen.DepreciationItem, len(s.Items))
		for j, item := range s.Items {
			items[j] = gen.DepreciationItem{AmountCents: item.AmountCents, Assets: assetNames(item.Assets)}
		}
		out.Categories[i] = gen.DepreciationSum{Category: gen.DepreciationSumCategory(s.Category), AmountCents: s.AmountCents, Items: items}
	}
	return out, nil
}
