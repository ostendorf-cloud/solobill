// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/documentmail"
)

func (a *api) GetMailSettings(ctx context.Context, req gen.GetMailSettingsRequestObject) (gen.GetMailSettingsResponseObject, error) {
	v, err := a.Mail.Settings(ctx, req.BusinessId, userFrom(ctx).ID, nil)
	if err != nil {
		return nil, err
	}
	return gen.GetMailSettings200JSONResponse(v), nil
}

func (a *api) TestMailSettings(ctx context.Context, req gen.TestMailSettingsRequestObject) (gen.TestMailSettingsResponseObject, error) {
	v, err := a.Mail.Test(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return gen.TestMailSettings200JSONResponse(v), nil
}

func (a *api) PutMailSettings(ctx context.Context, req gen.PutMailSettingsRequestObject) (gen.PutMailSettingsResponseObject, error) {
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.Settings(ctx, req.BusinessId, userFrom(ctx).ID, &in)
	if err != nil {
		return nil, err
	}
	return gen.PutMailSettings200JSONResponse(v), nil
}

func (a *api) GetMailTemplate(ctx context.Context, req gen.GetMailTemplateRequestObject) (gen.GetMailTemplateResponseObject, error) {
	v, err := a.Mail.Template(ctx, req.BusinessId, userFrom(ctx).ID, req.Kind, req.Locale, nil, false)
	if err != nil {
		return nil, err
	}
	return gen.GetMailTemplate200JSONResponse(v), nil
}

func (a *api) PutMailTemplate(ctx context.Context, req gen.PutMailTemplateRequestObject) (gen.PutMailTemplateResponseObject, error) {
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.Template(ctx, req.BusinessId, userFrom(ctx).ID, req.Kind, req.Locale, &in, false)
	if err != nil {
		return nil, err
	}
	return gen.PutMailTemplate200JSONResponse(v), nil
}

func (a *api) PreviewMailTemplate(ctx context.Context, req gen.PreviewMailTemplateRequestObject) (gen.PreviewMailTemplateResponseObject, error) {
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.Template(ctx, req.BusinessId, userFrom(ctx).ID, req.Kind, req.Locale, &in, true)
	if err != nil {
		return nil, err
	}
	return gen.PreviewMailTemplate200JSONResponse(v), nil
}

func (a *api) PreviewInvoiceMail(ctx context.Context, req gen.PreviewInvoiceMailRequestObject) (gen.PreviewInvoiceMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.InvoiceId, Kind: "invoice", PDF: a.invoices}
	v, err := a.Mail.Preview(ctx, d)
	if err != nil {
		return nil, err
	}
	return gen.PreviewInvoiceMail200JSONResponse(v), nil
}

func (a *api) ListInvoiceMail(ctx context.Context, req gen.ListInvoiceMailRequestObject) (gen.ListInvoiceMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.InvoiceId, Kind: "invoice", PDF: a.invoices}
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.History(ctx, d, p)
	if err != nil {
		return nil, err
	}
	return gen.ListInvoiceMail200JSONResponse(v), nil
}

func (a *api) SendInvoiceMail(ctx context.Context, req gen.SendInvoiceMailRequestObject) (gen.SendInvoiceMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.InvoiceId, Kind: "invoice", PDF: a.invoices}
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.Submit(ctx, d, in)
	if err != nil {
		return nil, err
	}
	return gen.SendInvoiceMail200JSONResponse(v), nil
}

func (a *api) PreviewQuoteMail(ctx context.Context, req gen.PreviewQuoteMailRequestObject) (gen.PreviewQuoteMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.QuoteId, Kind: "quote", PDF: a.quotes}
	v, err := a.Mail.Preview(ctx, d)
	if err != nil {
		return nil, err
	}
	return gen.PreviewQuoteMail200JSONResponse(v), nil
}

func (a *api) ListQuoteMail(ctx context.Context, req gen.ListQuoteMailRequestObject) (gen.ListQuoteMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.QuoteId, Kind: "quote", PDF: a.quotes}
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.History(ctx, d, p)
	if err != nil {
		return nil, err
	}
	return gen.ListQuoteMail200JSONResponse(v), nil
}

func (a *api) SendQuoteMail(ctx context.Context, req gen.SendQuoteMailRequestObject) (gen.SendQuoteMailResponseObject, error) {
	d := documentmail.Document{Business: req.BusinessId, Actor: userFrom(ctx).ID, ID: req.QuoteId, Kind: "quote", PDF: a.quotes}
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.Mail.Submit(ctx, d, in)
	if err != nil {
		return nil, err
	}
	return gen.SendQuoteMail200JSONResponse(v), nil
}
