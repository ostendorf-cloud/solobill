// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// amounts computes every amount of the lines. A discount above its amount is refused with the
// field it was entered in.
func amounts(lines []Line, discount docpayload.Discount, regime string) ([]money.LineResult, docpayload.Totals, error) {
	if len(lines) == 0 {
		if discount.AmountCents != nil {
			return nil, docpayload.Totals{}, tooHigh(-1)
		}
		return []money.LineResult{}, docpayload.Totals{VAT: []docpayload.VATBucket{}}, nil
	}
	in := make([]money.Line, len(lines))
	for i, l := range lines {
		in[i] = money.Line{
			QuantityThousandths: money.Thousandths(l.QuantityThousandths), UnitPriceCents: money.Cents(l.UnitPriceCents),
			VATRatePermyriad: money.Permyriad(l.VATRatePermyriad), Discount: moneyDiscount(l.Discount),
		}
	}
	res, err := money.Calculate(in, moneyDiscount(discount), money.VATRegime(regime))
	var high *money.DiscountTooHighError
	if errors.As(err, &high) {
		return nil, docpayload.Totals{}, tooHigh(high.Line)
	}
	if err != nil {
		return nil, docpayload.Totals{}, fmt.Errorf("calculate the document: %w", err)
	}
	return res.Lines, docpayload.TotalsFromMoney(res), nil
}

func tooHigh(line int) error {
	if line < 0 {
		return problem.Invalid("discount.amount_cents", "above the net total")
	}
	return problem.Invalid(fmt.Sprintf("lines[%d].discount.amount_cents", line), "above the amount of the line")
}

func moneyDiscount(d docpayload.Discount) money.Discount {
	var out money.Discount
	if d.PercentPermyriad != nil {
		p := money.Permyriad(*d.PercentPermyriad)
		out.PercentPermyriad = &p
	}
	if d.AmountCents != nil {
		a := money.Cents(*d.AmountCents)
		out.AmountCents = &a
	}
	return out
}

// Get reads one document.
func (s *Service) Get(ctx context.Context, business, id uuid.UUID, allowed tenant.Check) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		var err error
		view, err = s.read(ctx, q, business, id)
		return err
	})
	return view, err
}

// Frozen reads the payload of an issued document and checks it against its hash.
func Frozen(payload, hash []byte) (docpayload.FrozenPayloadV3, error) {
	p, err := readFrozen(payload, hash)
	return p.FrozenPayloadV3, err
}

func readFrozen(payload, hash []byte) (docpayload.FrozenPayloadV4, error) {
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], hash) {
		return docpayload.FrozenPayloadV4{}, errors.New("the frozen payload does not match its hash")
	}
	return docpayload.Read(payload)
}

func (s *Service) read(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) (View, error) {
	doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business, ID: id, Types: s.Kind.types()})
	if db.IsNoRows(err) {
		return View{}, problem.NotFoundError()
	}
	if err != nil {
		return View{}, fmt.Errorf("read the document: %w", err)
	}
	view := View{
		ID: doc.ID, Type: doc.Type, Cancellation: doc.Cancellation, Imported: doc.Imported, ImportedQuoteStatus: doc.ImportedQuoteStatus, State: doc.State, Revision: doc.Revision,
		VATRegime: doc.VatRegime, IssueDate: doc.IssueDate, Draft: draftOf(sqlcgen.LockDocumentRow(doc), []Line{}),
		Invoices: []Reference{},
	}
	if doc.State == StateIssued {
		err = showFrozen(&view, doc)
	} else {
		err = s.showDraft(ctx, q, business, &view, doc)
	}
	if err != nil {
		return View{}, err
	}
	if err := related(ctx, q, business, &view, doc); err != nil {
		return View{}, err
	}
	return view, s.settle(ctx, q, business, &view, doc)
}

// settle fills what is paid and open. Only the issued document of an invoice that counts has it.
func (s *Service) settle(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, view *View, doc sqlcgen.GetDocumentRow) error {
	if doc.Type == docpayload.TypeOffer || doc.State != StateIssued || view.SupersededBy != nil {
		return nil
	}
	root := rootOf(doc.ID, doc.CorrectsID)
	sums, err := SumsOf(ctx, q, business, []uuid.UUID{root})
	if err != nil {
		return err
	}
	settlement := Settle(view.Totals.GrandTotalCents, doc.Cancellation, doc.DueDate, sums[root], Today(s.Now()))
	view.Settlement = &settlement
	view.HistoricalPayments, err = q.ListHistoricalPayments(ctx, sqlcgen.ListHistoricalPaymentsParams{BusinessID: business, DocumentID: root})
	if err != nil {
		return fmt.Errorf("read historical payments: %w", err)
	}
	return nil
}

// showFrozen fills the view of an issued document from its payload.
func showFrozen(view *View, doc sqlcgen.GetDocumentRow) error {
	p, err := readFrozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
	if err != nil {
		return err
	}
	view.Number, view.CustomerName, view.Totals = p.Number, p.Customer.Name, p.Totals
	view.Draft.Discount = p.DocumentDiscount
	if p.Reasons != nil {
		view.Draft.DiscountReason = p.Reasons.Document
	}
	view.Draft.TaxCase, view.Draft.TaxExemptionReason = p.TaxCase, p.TaxExemptionReason
	view.Draft.BuyerReference = p.EInvoice.BuyerReference
	// An imported document has no e-invoice: its PDF is the original.
	if p.Type != docpayload.TypeOffer && !p.Imported {
		for _, profile := range []string{docpayload.ProfileZUGFeRD, docpayload.ProfileXRechnung} {
			view.EInvoice = append(view.EInvoice, einvoice.Availability{Profile: profile, Available: p.EInvoice.Has(profile)})
		}
	}
	view.LineNetCents = make([]int64, len(p.Lines))
	for i, l := range p.Lines {
		view.LineNetCents[i] = l.NetAfterLineDiscountCents
		view.Draft.Lines = append(view.Draft.Lines, Line{
			Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: l.Unit,
			UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VATRatePermyriad, Discount: l.LineDiscount,
		})
		if p.Reasons != nil {
			view.Draft.Lines[i].DiscountReason = p.Reasons.Lines[i]
		}
	}
	if c := p.Corrects; c != nil {
		id, errID := uuid.Parse(c.ID)
		day, errDay := time.Parse(docpayload.DateLayout, c.IssueDate)
		if err := errors.Join(errID, errDay); err != nil {
			return fmt.Errorf("read the reference to the original: %w", err)
		}
		view.Corrects = &Reference{ID: id, Number: c.Number, IssueDate: &day}
	}
	return nil
}

// showDraft fills the view of a draft from its rows.
func (s *Service) showDraft(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, view *View, doc sqlcgen.GetDocumentRow) error {
	customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business, ID: doc.CustomerID})
	if err != nil {
		return fmt.Errorf("read the customer: %w", err)
	}
	view.CustomerName = customer.Name
	if err := view.Draft.resolve(Today(s.Now())); err != nil {
		return err
	}
	if view.Draft.Lines, err = lines(ctx, q, business, doc.ID); err != nil {
		return err
	}
	results, totals, err := amounts(view.Draft.Lines, view.Draft.Discount, doc.VatRegime)
	if err != nil {
		return err
	}
	view.Totals = totals
	view.LineNetCents = make([]int64, len(results))
	for i, l := range results {
		view.LineNetCents[i] = int64(l.NetAfterLineDiscountCents)
	}
	if doc.CorrectsID != nil {
		from, err := original(ctx, q, business, *doc.CorrectsID)
		if err != nil {
			return err
		}
		view.Corrects = &Reference{ID: from.ID, Number: *from.DisplayNumber, IssueDate: from.IssueDate}
	}
	day, err := s.regimeDay(ctx, q, business, doc.CorrectsID)
	if err != nil {
		return err
	}
	view.SaveRegime, err = q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: business, Day: day})
	if err != nil && !db.IsNoRows(err) {
		return fmt.Errorf("read the VAT regime: %w", err)
	}
	if view.SaveRegime != "" {
		view.SaveRegime = keptRegime(view.SaveRegime, doc.VatRegime, doc.TaxCase, doc.Cancellation)
	}
	return s.showFormats(ctx, q, business, view, doc)
}

// showFormats says in which formats a draft of an invoice would be issued today, and what is
// missing for the others. A draft that no payload can be built from says nothing.
func (s *Service) showFormats(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, view *View, doc sqlcgen.GetDocumentRow) error {
	if doc.Type == docpayload.TypeOffer {
		return nil
	}
	seller, err := q.GetBusiness(ctx, business)
	if err != nil {
		return fmt.Errorf("read the business: %w", err)
	}
	p, err := snapshot(ctx, q, seller, sqlcgen.LockDocumentRow(doc), Today(s.Now()))
	var refused *problem.Error
	if errors.As(err, &refused) {
		return nil
	}
	if err != nil {
		return err
	}
	view.EInvoice = availability(p.FrozenPayloadV3)
	return nil
}

// related fills the documents that the one of the view points to or that point to it.
func related(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, view *View, doc sqlcgen.GetDocumentRow) error {
	if doc.Type == docpayload.TypeOffer {
		rows, err := q.ListInvoicesOfQuote(ctx, sqlcgen.ListInvoicesOfQuoteParams{BusinessID: business, QuoteID: doc.ID})
		if err != nil {
			return fmt.Errorf("list the invoices of the quote: %w", err)
		}
		for _, r := range rows {
			view.Invoices = append(view.Invoices, Reference{ID: r.ID, Number: value(r.DisplayNumber), IssueDate: r.IssueDate})
		}
		return nil
	}
	if doc.SourceQuoteID != nil {
		quote, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business, ID: *doc.SourceQuoteID, Types: Quotes.types()})
		if err != nil {
			return fmt.Errorf("read the quote: %w", err)
		}
		view.SourceQuote = &Reference{ID: quote.ID, Number: value(quote.DisplayNumber), IssueDate: quote.IssueDate}
	}
	if doc.State != StateIssued {
		return nil
	}
	root := rootOf(doc.ID, doc.CorrectsID)
	newest, err := q.NewestInChain(ctx, sqlcgen.NewestInChainParams{BusinessID: business, OriginalID: root})
	if err != nil {
		return fmt.Errorf("read the newest document: %w", err)
	}
	if newest.ID != doc.ID {
		view.SupersededBy = &Reference{ID: newest.ID, Number: value(newest.DisplayNumber), IssueDate: newest.IssueDate}
	}
	return nil
}

// rootOf is the original invoice of a document.
func rootOf(id uuid.UUID, corrects *uuid.UUID) uuid.UUID {
	if corrects != nil {
		return *corrects
	}
	return id
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func lines(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) ([]Line, error) {
	rows, err := q.ListLines(ctx, sqlcgen.ListLinesParams{BusinessID: business, DocumentID: id})
	if err != nil {
		return nil, fmt.Errorf("read the lines: %w", err)
	}
	out := make([]Line, len(rows))
	for i, r := range rows {
		out[i] = Line{
			Description: r.Description, QuantityThousandths: r.QuantityThousandths, Unit: r.Unit,
			UnitPriceCents: r.UnitPriceCents, VATRatePermyriad: r.VatRatePermyriad,
			DiscountReason: r.DiscountReason, Discount: docpayload.Discount{PercentPermyriad: r.DiscountPercentPermyriad, AmountCents: r.DiscountAmountCents},
		}
	}
	return out, nil
}

// Summary is a document in a list.
type Summary struct {
	ID, CustomerID           uuid.UUID
	Type, State, Number      string
	Cancellation, Superseded bool
	// Imported is set for a document from an earlier year.
	Imported              bool
	ImportedQuoteStatus   *string
	CustomerName          string
	Subject               string
	IssueDate, ValidUntil *time.Time
	// DueDate of a draft is the one it would have if it were issued today.
	DueDate    *time.Time
	GrossCents int64
	CreatedAt  time.Time
	// UpdatedAt is the last edit of a draft, and the issue of an issued document.
	UpdatedAt time.Time
	// Settlement is set for the issued document of an invoice that counts.
	Settlement *Settlement
	// SuggestedTransactionID is the open bank transaction that probably pays the invoice.
	SuggestedTransactionID *uuid.UUID
}

// List reads up to limit documents older than before, the newest first.
func (s *Service) List(ctx context.Context, business, before uuid.UUID, limit int32, allowed tenant.Check) ([]Summary, error) {
	var out []Summary
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		rows, err := q.ListDocuments(ctx, sqlcgen.ListDocumentsParams{BusinessID: business, Types: s.Kind.types(), Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the documents: %w", err)
		}
		out, err = summaries(ctx, q, business, s.Kind, rows, Today(s.Now()))
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, s.findPayments(ctx, business, out, allowed)
}

// findPayments fills the suggested transactions. A list without an invoice to be paid reads nothing.
func (s *Service) findPayments(ctx context.Context, business uuid.UUID, list []Summary, allowed tenant.Check) error {
	open := []uuid.UUID{}
	for _, d := range list {
		if d.Settlement != nil && d.Settlement.OpenCents > 0 {
			open = append(open, d.ID)
		}
	}
	if s.FindPayments == nil || len(open) == 0 {
		return nil
	}
	found, err := s.FindPayments(ctx, business, allowed, open)
	if err != nil {
		return err
	}
	for i := range list {
		if id, ok := found[list[i].ID]; ok {
			list[i].SuggestedTransactionID = &id
		}
	}
	return nil
}

// summaries turns rows of the list of documents into what a list shows of them.
func summaries(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, kind Kind, rows []sqlcgen.ListDocumentsRow, today time.Time) ([]Summary, error) {
	drafts := []uuid.UUID{}
	for _, r := range rows {
		if r.State == stateDraft {
			drafts = append(drafts, r.ID)
		}
	}
	draftLines := map[uuid.UUID][]Line{}
	if len(drafts) > 0 {
		found, err := q.ListLinesOfDocuments(ctx, sqlcgen.ListLinesOfDocumentsParams{BusinessID: business, DocumentIds: drafts})
		if err != nil {
			return nil, fmt.Errorf("list the lines: %w", err)
		}
		for _, l := range found {
			draftLines[l.DocumentID] = append(draftLines[l.DocumentID], Line{
				QuantityThousandths: l.QuantityThousandths, UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VatRatePermyriad,
				Discount: docpayload.Discount{PercentPermyriad: l.DiscountPercentPermyriad, AmountCents: l.DiscountAmountCents},
			})
		}
	}
	originals := []uuid.UUID{}
	for _, r := range rows {
		if kind == Invoices && r.State == StateIssued && !r.Superseded {
			originals = append(originals, rootOf(r.ID, r.CorrectsID))
		}
	}
	sums, err := SumsOf(ctx, q, business, originals)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{
			ID: r.ID, CustomerID: r.CustomerID, Type: r.Type, State: r.State, CustomerName: r.CustomerName,
			Cancellation: r.Cancellation, Superseded: r.Superseded, Imported: r.Imported, ImportedQuoteStatus: r.ImportedQuoteStatus, IssueDate: r.IssueDate, ValidUntil: r.ValidUntil,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, DueDate: r.DueDate,
		}
		if r.State == StateIssued {
			p, err := docpayload.Read(r.FrozenPayload)
			if err != nil {
				return nil, fmt.Errorf("read a frozen document: %w", err)
			}
			out[i].Number, out[i].CustomerName, out[i].GrossCents = p.Number, p.Customer.Name, p.Totals.GrandTotalCents
			out[i].Subject = p.Subject
			if kind == Invoices && !r.Superseded {
				settlement := Settle(out[i].GrossCents, r.Cancellation, r.DueDate, sums[rootOf(r.ID, r.CorrectsID)], today)
				out[i].Settlement = &settlement
			}
			continue
		}
		out[i].Subject = r.Subject
		out[i].DueDate = dueOn(today, r.PaymentTermID, r.PaymentDays, r.PaymentDateOverride, r.DueDate)
		discount := docpayload.Discount{PercentPermyriad: r.DiscountPercentPermyriad, AmountCents: r.DiscountAmountCents}
		_, totals, err := amounts(draftLines[r.ID], discount, r.VatRegime)
		if err != nil {
			return nil, err
		}
		out[i].GrossCents = totals.GrandTotalCents
	}
	return out, nil
}

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(docpayload.DateLayout)
}
