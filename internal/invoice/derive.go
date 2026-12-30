// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The drafts that come from another document. Both belong to the service of the invoices.

func notIssued() error {
	return problem.New(http.StatusConflict, problem.NotIssued, "The document is not issued")
}

// FromQuote adds an invoice draft with the customer, the lines and the discounts of an issued
// quote. A quote can be used more than once, also after its validity date.
func (s *Service) FromQuote(ctx context.Context, business, actor, quoteID uuid.UUID, allowed tenant.Check) (View, error) {
	return s.derive(ctx, business, actor, allowed, func(q *sqlcgen.Queries) (Draft, sqlcgen.InsertDocumentParams, error) {
		var d Draft
		var with sqlcgen.InsertDocumentParams
		quotes := Service{Kind: Quotes}
		quote, err := quotes.lock(ctx, q, business, quoteID)
		if err != nil {
			return d, with, err
		}
		if quote.State != StateIssued {
			return d, with, notIssued()
		}
		if quote.Imported && (quote.ImportedQuoteStatus == nil || *quote.ImportedQuoteStatus != "accepted") {
			return d, with, problem.New(http.StatusConflict, problem.Conflict, "The imported quote was not accepted")
		}
		customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business, ID: quote.CustomerID})
		if err != nil {
			return d, with, fmt.Errorf("read the customer: %w", err)
		}
		if customer.ArchivedAt != nil {
			return d, with, problem.New(http.StatusConflict, problem.Archived, "The customer is archived")
		}
		entered, err := lines(ctx, q, business, quoteID)
		if err != nil {
			return d, with, err
		}
		for i := range entered {
			entered[i].DiscountReason = nil
		}
		from := draftOf(quote, entered)
		d = Draft{
			Subject: from.Subject, CustomerID: from.CustomerID, Language: from.Language, CustomerReference: from.CustomerReference,
			Lines: from.Lines, Discount: from.Discount,
			TaxCase: from.TaxCase, TaxExemptionReason: from.TaxExemptionReason, BuyerReference: customer.BuyerReference,
		}
		t, err := tenant.ActiveTerm(ctx, q, business, customer.PaymentTermID)
		if err != nil {
			return d, with, err
		}
		d.selectTerm(t)
		// The regime of the quote, whose rates the lines hold. When today's differs, the draft has to
		// be saved again before it is issued.
		return d, sqlcgen.InsertDocumentParams{Type: docpayload.TypeInvoice, VatRegime: quote.VatRegime, SourceQuoteID: &quote.ID}, nil
	})
}

// Correct adds a draft of a correction with everything of the newest issued document of the
// invoice that id belongs to.
func (s *Service) Correct(ctx context.Context, business, actor, id uuid.UUID, allowed tenant.Check) (View, error) {
	return s.follow(ctx, business, actor, id, false, allowed)
}

// Cancel adds a draft of a cancellation: a correction without lines.
func (s *Service) Cancel(ctx context.Context, business, actor, id uuid.UUID, allowed tenant.Check) (View, error) {
	return s.follow(ctx, business, actor, id, true, allowed)
}

func (s *Service) follow(ctx context.Context, business, actor, id uuid.UUID, cancel bool, allowed tenant.Check) (View, error) {
	return s.derive(ctx, business, actor, allowed, func(q *sqlcgen.Queries) (Draft, sqlcgen.InsertDocumentParams, error) {
		var d Draft
		var with sqlcgen.InsertDocumentParams
		doc, err := s.lock(ctx, q, business, id)
		if err != nil {
			return d, with, err
		}
		if doc.State != StateIssued {
			return d, with, notIssued()
		}
		root := doc.ID
		if doc.CorrectsID != nil {
			root = *doc.CorrectsID
		}
		newest, err := q.NewestInChain(ctx, sqlcgen.NewestInChainParams{BusinessID: business, OriginalID: root})
		if err != nil {
			return d, with, fmt.Errorf("read the newest document: %w", err)
		}
		if newest.Cancellation {
			return d, with, problem.New(http.StatusConflict, problem.InvoiceCanceled, "The invoice is canceled")
		}
		base, err := s.lock(ctx, q, business, newest.ID)
		if err != nil {
			return d, with, err
		}
		entered, err := lines(ctx, q, business, base.ID)
		if err != nil {
			return d, with, err
		}
		with = sqlcgen.InsertDocumentParams{
			Type: docpayload.TypeCorrection, VatRegime: base.VatRegime, CorrectsID: &root, CorrectionBaseID: &base.ID,
			Cancellation: cancel,
		}
		d = draftOf(base, entered)
		if d.PaymentTermID != nil && d.PaymentDays == nil {
			d.PaymentTerms = ""
		}
		d.Choice = Choice{}
		if !cancel {
			return d, with, nil
		}
		// Without lines no rate has to match: the cancellation takes the regime that a save applies.
		day, err := s.regimeDay(ctx, q, business, &root)
		if err != nil {
			return d, with, err
		}
		regime, err := regimeOn(ctx, q, business, day)
		if err != nil {
			return d, with, err
		}
		with.VatRegime = keptRegime(regime, base.VatRegime, base.TaxCase, true)
		return Draft{
			Subject: d.Subject, CustomerID: d.CustomerID, Language: d.Language, CustomerReference: d.CustomerReference,
			ServiceDateFrom: d.ServiceDateFrom, ServiceDateTo: d.ServiceDateTo,
			TaxCase: d.TaxCase, TaxExemptionReason: d.TaxExemptionReason, BuyerReference: d.BuyerReference,
		}, with, nil
	})
}

// derive stores the draft that from makes and records which documents it came from.
func (s *Service) derive(
	ctx context.Context, business, actor uuid.UUID, allowed tenant.Check,
	from func(q *sqlcgen.Queries) (Draft, sqlcgen.InsertDocumentParams, error),
) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		d, with, err := from(q)
		if err != nil {
			return err
		}
		id, err := insert(ctx, q, business, d, with)
		if err != nil {
			return fmt.Errorf("store the draft: %w", err)
		}
		changes := map[string]any{"customer_id": d.CustomerID, "lines": len(d.Lines), "vat_regime": with.VatRegime}
		if with.SourceQuoteID != nil {
			changes["source_quote_id"] = *with.SourceQuoteID
		}
		if with.CorrectsID != nil {
			changes["corrects_id"], changes["correction_base_id"] = *with.CorrectsID, *with.CorrectionBaseID
			changes["cancellation"] = with.Cancellation
		}
		name := entity(with.Type)
		err = audit.Record(ctx, q, audit.Event{
			Business: business, Actor: actor, Action: name + ".created", Entity: name, EntityID: id, Changes: changes,
		})
		if err != nil {
			return err
		}
		view, err = s.read(ctx, q, business, id)
		return err
	})
	return view, err
}
