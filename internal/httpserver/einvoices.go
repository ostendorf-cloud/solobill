// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"mime"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
)

// The operations on e-invoices.

// GetInvoiceXrechnung implements gen.StrictServerInterface.
func (a *api) GetInvoiceXrechnung(ctx context.Context, req gen.GetInvoiceXrechnungRequestObject) (gen.GetInvoiceXrechnungResponseObject, error) {
	f, err := a.invoices.XRechnung(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	return gen.GetInvoiceXrechnung200ApplicationxmlResponse{
		Body: bytes.NewReader(f.Content), ContentLength: int64(len(f.Content)),
		Headers: gen.GetInvoiceXrechnung200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

// GetReceiptEInvoice implements gen.StrictServerInterface.
func (a *api) GetReceiptEInvoice(ctx context.Context, req gen.GetReceiptEInvoiceRequestObject) (gen.GetReceiptEInvoiceResponseObject, error) {
	r, err := a.receipts.EInvoice(ctx, req.BusinessId, userFrom(ctx).ID, req.ReceiptId, a.businesses.Today())
	if err != nil {
		return nil, err
	}
	return gen.GetReceiptEInvoice200JSONResponse(receivedOf(r)), nil
}

func formatsOf(found []einvoice.Availability) *gen.EInvoiceFormats {
	if len(found) == 0 {
		return nil
	}
	var out gen.EInvoiceFormats
	for _, a := range found {
		f := gen.EInvoiceFormat{Available: a.Available, Missing: append([]string{}, a.Missing...)}
		if a.Profile == docpayload.ProfileXRechnung {
			out.Xrechnung = f
		} else {
			out.Zugferd = f
		}
	}
	return &out
}

func partyOf(p einvoice.Party) gen.ReceivedParty {
	return gen.ReceivedParty{
		Name: p.Name, Street: p.Street, PostalCode: p.PostalCode, City: p.City, CountryCode: p.CountryCode, VatId: p.VATID,
		TaxNumber: p.TaxNumber,
	}
}

func receivedOf(r einvoice.Received) gen.ReceivedEInvoice {
	out := gen.ReceivedEInvoice{
		State: gen.ReceivedEInvoiceState(r.State), RulesChecked: r.RulesChecked,
		ViolatedRules: append([]string{}, r.ViolatedRules...),
	}
	if r.Reason != "" {
		out.NoProposalReason = (*gen.ReceivedEInvoiceNoProposalReason)(&r.Reason)
	}
	if c := r.Invoice; c != nil {
		lines := make([]gen.ReceivedLine, len(c.Lines))
		for i, l := range c.Lines {
			lines[i] = gen.ReceivedLine{Name: l.Name, Description: l.Description, Quantity: l.Quantity, Unit: l.Unit, NetCents: l.NetCents}
		}
		taxes := make([]gen.ReceivedTax, len(c.Taxes))
		for i, t := range c.Taxes {
			taxes[i] = gen.ReceivedTax{
				Category: t.Category, VatRatePermyriad: t.RatePermyriad, BasisCents: t.BasisCents, TaxCents: t.TaxCents, Reason: t.Reason,
			}
		}
		out.Invoice = &gen.ReceivedContent{
			Number: c.Number, TypeCode: c.TypeCode, Currency: c.Currency, IssueDate: dateOf(c.IssueDate),
			DueDate: dateOf(c.DueDate), ServiceDateFrom: dateOf(c.ServiceFrom), ServiceDateTo: dateOf(c.ServiceTo),
			Seller: partyOf(c.Seller), Buyer: partyOf(c.Buyer), Lines: lines, LineCount: int32(c.LineCount), //nolint:gosec // Of 5 MiB of XML.
			Taxes: taxes, NetCents: c.NetCents, TaxCents: c.TaxCents, GrossCents: c.GrossCents, Notes: c.Notes,
			PaymentTerms: c.PaymentTerms, Iban: c.IBAN,
		}
	}
	if p := r.Proposal; p != nil {
		lines := make([]gen.ExpenseProposalLine, len(p.Lines))
		for i, l := range p.Lines {
			lines[i] = gen.ExpenseProposalLine{VatRatePermyriad: l.RatePermyriad, GrossCents: l.GrossCents, VatCents: l.VATCents}
		}
		out.Proposal = &gen.ExpenseProposal{
			Description: p.Description, ServiceDateFrom: dateOf(p.ServiceFrom), ServiceDateTo: dateOf(p.ServiceTo), Lines: lines,
		}
	}
	return out
}

// taxFields reads the tax case and the reason of a request. A field that is left out is domestic or
// empty.
func taxFields[C ~string](d *invoice.Draft, taxCase *C, reason, buyerReference *string) {
	if taxCase != nil {
		d.TaxCase = string(*taxCase)
	}
	d.TaxExemptionReason, d.BuyerReference = value(reason), value(buyerReference)
}
