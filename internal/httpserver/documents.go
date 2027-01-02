// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"mime"

	"github.com/ostendorf-cloud/solobill/internal/problem"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/page"
)

// The operations on corrections and on quotes.

// CorrectInvoice implements gen.StrictServerInterface.
func (a *api) CorrectInvoice(ctx context.Context, req gen.CorrectInvoiceRequestObject) (gen.CorrectInvoiceResponseObject, error) {
	v, err := a.invoices.Correct(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.CorrectInvoice201JSONResponse(invoiceOf(v)), nil
}

// CancelInvoice implements gen.StrictServerInterface.
func (a *api) CancelInvoice(ctx context.Context, req gen.CancelInvoiceRequestObject) (gen.CancelInvoiceResponseObject, error) {
	v, err := a.invoices.Cancel(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.CancelInvoice201JSONResponse(invoiceOf(v)), nil
}

// ListQuotes implements gen.StrictServerInterface.
func (a *api) ListQuotes(ctx context.Context, req gen.ListQuotesRequestObject) (gen.ListQuotesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.quotes.List(ctx, req.BusinessId, newestFirst(p), p.Rows(), may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v invoice.Summary) uuid.UUID { return v.ID })
	items := make([]gen.QuoteSummary, len(found))
	for i, v := range found {
		items[i] = gen.QuoteSummary{
			Imported: &v.Imported, ImportedQuoteStatus: v.ImportedQuoteStatus,
			Id: v.ID, State: gen.QuoteSummaryState(v.State), Number: v.Number, CustomerId: v.CustomerID,
			CustomerName: v.CustomerName, IssueDate: dateOf(v.IssueDate), ValidUntil: dateOf(v.ValidUntil),
			GrossCents: v.GrossCents, CreatedAt: v.CreatedAt.UTC(),
		}
	}
	return gen.ListQuotes200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateQuote implements gen.StrictServerInterface.
func (a *api) CreateQuote(ctx context.Context, req gen.CreateQuoteRequestObject) (gen.CreateQuoteResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	user := userFrom(ctx)
	d, err := quoteDraftOf(b, user.Token)
	if err != nil {
		return nil, err
	}
	if user.Token {
		key := req.Params.IdempotencyKey
		if key == nil || *key == uuid.Nil {
			return nil, problem.Invalid("Idempotency-Key", "supply one UUID")
		}
		id, err := a.quotes.Handover(ctx, req.BusinessId, user.ID, *key, d)
		if err != nil {
			return nil, err
		}
		locale := d.Language
		if locale == "" {
			locale = "de-DE"
		}
		return gen.CreateQuote200JSONResponse{QuoteId: id, ReviewUrl: a.AppURL + "/" + locale + "/businesses/" + req.BusinessId.String() + "/quotes/" + id.String()}, nil
	}
	v, err := a.quotes.Create(ctx, req.BusinessId, user.ID, d, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.CreateQuote201JSONResponse(quoteOf(v)), nil
}

// GetQuote implements gen.StrictServerInterface.
func (a *api) GetQuote(ctx context.Context, req gen.GetQuoteRequestObject) (gen.GetQuoteResponseObject, error) {
	v, err := a.quotes.Get(ctx, req.BusinessId, req.QuoteId, may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	return gen.GetQuote200JSONResponse(quoteOf(v)), nil
}

// UpdateQuote implements gen.StrictServerInterface.
func (a *api) UpdateQuote(ctx context.Context, req gen.UpdateQuoteRequestObject) (gen.UpdateQuoteResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	d, err := quoteDraftOf(gen.QuoteInput{
		CustomerId: b.CustomerId, ValidUntil: b.ValidUntil, Notes: b.Notes, Introduction: b.Introduction, Subject: b.Subject, CustomerReference: b.CustomerReference,
		Lines: b.Lines, Discount: b.Discount, Language: (*gen.QuoteInputLanguage)(b.Language),
		TaxCase: (*gen.QuoteInputTaxCase)(b.TaxCase), TaxExemptionReason: b.TaxExemptionReason,
	}, false)
	if err != nil {
		return nil, err
	}
	v, err := a.quotes.Update(ctx, req.BusinessId, userFrom(ctx).ID, req.QuoteId, b.Revision, d, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.UpdateQuote200JSONResponse(quoteOf(v)), nil
}

// DeleteQuote implements gen.StrictServerInterface.
func (a *api) DeleteQuote(ctx context.Context, req gen.DeleteQuoteRequestObject) (gen.DeleteQuoteResponseObject, error) {
	err := a.quotes.Delete(ctx, req.BusinessId, userFrom(ctx).ID, req.QuoteId, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.DeleteQuote204Response{}, nil
}

// IssueQuote implements gen.StrictServerInterface.
func (a *api) IssueQuote(ctx context.Context, req gen.IssueQuoteRequestObject) (gen.IssueQuoteResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.quotes.Issue(ctx, req.BusinessId, userFrom(ctx).ID, req.QuoteId, b.Revision, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.IssueQuote200JSONResponse(quoteOf(v)), nil
}

// GetQuotePdf implements gen.StrictServerInterface.
func (a *api) GetQuotePdf(ctx context.Context, req gen.GetQuotePdfRequestObject) (gen.GetQuotePdfResponseObject, error) {
	f, err := a.quotes.PDF(ctx, req.BusinessId, userFrom(ctx).ID, req.QuoteId, may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	return gen.GetQuotePdf200ApplicationpdfResponse{
		Body: bytes.NewReader(f.Content), ContentLength: int64(len(f.Content)),
		Headers: gen.GetQuotePdf200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

// ConvertQuote implements gen.StrictServerInterface.
func (a *api) ConvertQuote(ctx context.Context, req gen.ConvertQuoteRequestObject) (gen.ConvertQuoteResponseObject, error) {
	v, err := a.invoices.FromQuote(ctx, req.BusinessId, userFrom(ctx).ID, req.QuoteId, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.ConvertQuote201JSONResponse(invoiceOf(v)), nil
}
