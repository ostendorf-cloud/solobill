// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// check refuses a draft that breaks a limit, before the database sees it.
func (d Draft) check(regime string) error {
	errs := []error{
		problem.Text("payment_terms", d.PaymentTerms, maxText), problem.Text("subject", d.Subject, 200), problem.Text("notes", d.Notes, maxText),
		problem.Text("introduction", d.Introduction, maxText),
		problem.Text("customer_reference", d.CustomerReference, maxReference),
		problem.Text("buyer_reference", d.BuyerReference, maxReference),
		problem.Text("tax_exemption_reason", d.TaxExemptionReason, maxText),
	}
	switch {
	case !slices.Contains(docpayload.TaxCases, d.TaxCase):
		errs = append(errs, problem.Invalid("tax_case", "unknown tax case"))
	case !docpayload.TaxCaseAllowed(regime, d.TaxCase):
		errs = append(errs, problem.Invalid("tax_case", "not a case of the VAT regime "+regime))
	}
	if d.TaxExemptionReason != "" && d.TaxCase != docpayload.TaxCaseExempt {
		errs = append(errs, problem.Invalid("tax_exemption_reason", "only a tax-free supply has one"))
	}
	if d.Language != "" && d.Language != docpayload.LanguageGerman && d.Language != docpayload.LanguageEnglish {
		errs = append(errs, problem.Invalid("language", "de-DE or en-US"))
	}
	if (d.ServiceDateFrom == nil) != (d.ServiceDateTo == nil) {
		errs = append(errs, problem.Invalid("service_date_to", "give both days of the supply or none"))
	} else if d.ServiceDateFrom != nil && d.ServiceDateTo.Before(*d.ServiceDateFrom) {
		errs = append(errs, problem.Invalid("service_date_to", "before the first day"))
	}
	for field, day := range map[string]*time.Time{"service_date_from": d.ServiceDateFrom, "service_date_to": d.ServiceDateTo, "payment_date": d.PaymentDate, "due_date": d.DueDate, "valid_until": d.ValidUntil} {
		if day != nil && (day.Year() < 2000 || day.Year() > 2999) {
			errs = append(errs, problem.Invalid(field, "not a date of this century"))
		}
	}
	errs = append(errs, checkDiscount("discount", d.Discount))
	if len(d.Lines) > MaxLines {
		errs = append(errs, problem.Invalid("lines", fmt.Sprintf("at most %d lines", MaxLines)))
	}
	for i, l := range d.Lines {
		path := fmt.Sprintf("lines[%d].", i)
		errs = append(errs, problem.Text(path+"description", l.Description, maxText))
		if l.QuantityThousandths < 1 || l.QuantityThousandths > MaxQuantity {
			errs = append(errs, problem.Invalid(path+"quantity_thousandths", "out of range"))
		}
		errs = append(errs, checkDiscount(path+"discount", l.Discount))
		if l.UnitPriceCents < 0 || l.UnitPriceCents > MaxUnitPrice {
			errs = append(errs, problem.Invalid(path+"unit_price_cents", "out of range"))
		}
		if _, ok := docpayload.UnitCodes[l.Unit]; !ok {
			errs = append(errs, problem.Invalid(path+"unit", "unknown unit"))
		}
		// Only a domestic supply under standard VAT charges it.
		allowed := []int32{0}
		if regime == docpayload.RegimeStandard && d.TaxCase == docpayload.TaxCaseDomestic {
			allowed = []int32{VATStandard, VATReduced}
		}
		if !slices.Contains(allowed, l.VATRatePermyriad) {
			errs = append(errs, problem.Invalid(path+"vat_rate_permyriad", "not a rate of the VAT regime "+regime+" in this tax case"))
		}
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func checkDiscount(field string, d docpayload.Discount) error {
	switch {
	case d.PercentPermyriad != nil && d.AmountCents != nil:
		return problem.Invalid(field, "a percentage or an amount, not both")
	case d.PercentPermyriad != nil && (*d.PercentPermyriad < 1 || *d.PercentPermyriad > 10_000):
		return problem.Invalid(field+".percent_permyriad", "out of range")
	case d.AmountCents != nil && (*d.AmountCents < 1 || *d.AmountCents > MaxUnitPrice):
		return problem.Invalid(field+".amount_cents", "out of range")
	}
	return nil
}

func regimeOn(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, day time.Time) (string, error) {
	regime, err := q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: business, Day: day})
	if db.IsNoRows(err) {
		return "", problem.New(http.StatusBadRequest, problem.VatRegimeMissing, "No VAT period covers the day")
	}
	if err != nil {
		return "", fmt.Errorf("read the VAT regime: %w", err)
	}
	return regime, nil
}

// keptRegime is the regime a draft takes when the one of its day is regime, and own is the one it
// has. A cancellation keeps the tax case of its invoice: when the day's regime does not know that
// case, it also keeps the regime of the invoice, or it could never be issued.
func keptRegime(regime, own, taxCase string, cancellation bool) string {
	if cancellation && !docpayload.TaxCaseAllowed(regime, taxCase) {
		return own
	}
	return regime
}

// original reads the invoice that a correction replaces.
func original(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) (sqlcgen.GetDocumentRow, error) {
	doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business, ID: id, Types: []string{docpayload.TypeInvoice}})
	if err != nil {
		return doc, fmt.Errorf("read the original: %w", err)
	}
	if doc.IssueDate == nil || doc.DisplayNumber == nil {
		return doc, errors.New("the original of a correction is not issued")
	}
	return doc, nil
}

// regimeDay is the day whose VAT regime a draft takes: the issue date of the original for a
// correction, so that a later change of the regime does not tax it again, and today otherwise.
func (s *Service) regimeDay(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, correctsID *uuid.UUID) (time.Time, error) {
	if correctsID == nil {
		return Today(s.Now()), nil
	}
	doc, err := original(ctx, q, business, *correctsID)
	if err != nil {
		return time.Time{}, err
	}
	return *doc.IssueDate, nil
}

// Create adds a draft.
func (s *Service) Create(ctx context.Context, business, actor uuid.UUID, d Draft, allowed tenant.Check) (View, error) {
	return s.save(ctx, business, actor, uuid.Nil, 0, d, allowed, nil)
}

// Update replaces a draft that has the given revision.
func (s *Service) Update(ctx context.Context, business, actor, id uuid.UUID, revision int64, d Draft, allowed tenant.Check) (View, error) {
	return s.save(ctx, business, actor, id, revision, d, allowed, nil)
}

// taxCase is the tax case of the draft: a field that is left out is the domestic one.
func (d Draft) taxCase() string {
	if d.TaxCase == "" {
		return docpayload.TaxCaseDomestic
	}
	return d.TaxCase
}

// keepsChain refuses a change that a correction or a cancellation does not take: the customer
// stays the one of the invoice, and a cancellation charges nothing.
func keepsChain(before sqlcgen.LockDocumentRow, d Draft) error {
	if before.Type != docpayload.TypeCorrection {
		return nil
	}
	if d.CustomerID != before.CustomerID {
		return problem.Invalid("customer_id", "a correction keeps the customer of the invoice")
	}
	if !before.Cancellation {
		return nil
	}
	switch {
	case len(d.Lines) > 0:
		return problem.Invalid("lines", "a cancellation has none")
	case d.Discount != docpayload.Discount{}:
		return problem.Invalid("discount", "a cancellation has none")
	case d.DueDate != nil:
		return problem.Invalid("due_date", "a cancellation has none")
	case d.PaymentTerms != "":
		return problem.Invalid("payment_terms", "a cancellation has none")
	case d.taxCase() != before.TaxCase:
		return problem.Invalid("tax_case", "a cancellation keeps the tax case of the invoice")
	case d.TaxExemptionReason != before.TaxExemptionReason:
		return problem.Invalid("tax_exemption_reason", "a cancellation keeps the reason of the invoice")
	}
	return nil
}

// blank is the row of a document that is not stored yet.
func (s *Service) blank() sqlcgen.LockDocumentRow {
	if s.Kind == Quotes {
		return sqlcgen.LockDocumentRow{Type: docpayload.TypeOffer}
	}
	return sqlcgen.LockDocumentRow{Type: docpayload.TypeInvoice}
}

// fill checks what a person entered against the row it replaces, completes it with what the
// business and the customer say, and returns its VAT regime. A save and a preview share it.
func (s *Service) fill(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, before sqlcgen.LockDocumentRow, d *Draft) (string, error) {
	if d.KeepIntroduction {
		d.Introduction = before.Introduction
	}
	if err := keepsChain(before, *d); err != nil {
		return "", err
	}
	day, err := s.regimeDay(ctx, q, business, before.CorrectsID)
	if err != nil {
		return "", err
	}
	regime, err := regimeOn(ctx, q, business, day)
	if err != nil {
		return "", err
	}
	regime = keptRegime(regime, before.VatRegime, before.TaxCase, before.Cancellation)
	d.TaxCase = d.taxCase()
	if s.Kind == Quotes {
		d.BuyerReference = ""
	}
	if err := d.check(regime); err != nil {
		return "", err
	}
	// Computed before it is stored, so that a discount above its amount is refused.
	if _, _, err := amounts(d.Lines, d.Discount, regime); err != nil {
		return "", err
	}
	customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business, ID: d.CustomerID})
	if db.IsNoRows(err) {
		return "", problem.Invalid("customer_id", "no customer of this business")
	}
	if err != nil {
		return "", fmt.Errorf("read the customer: %w", err)
	}
	if customer.ArchivedAt != nil && before.CustomerID != customer.ID {
		return "", problem.New(http.StatusConflict, problem.Archived, "The customer is archived")
	}
	if d.Language == "" {
		d.Language = customer.Language
	}
	return regime, d.choose(ctx, q, business, before)
}

func (s *Service) save(ctx context.Context, business, actor, id uuid.UUID, revision int64, d Draft, allowed tenant.Check, request *handover) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		if request != nil {
			row, err := q.QuoteRequest(ctx, sqlcgen.QuoteRequestParams{BusinessID: business, RequestKey: request.key})
			switch {
			case db.IsNoRows(err):
			case err != nil:
				return fmt.Errorf("read quote request: %w", err)
			case !bytes.Equal(row.RequestDigest, request.digest[:]):
				return problem.New(http.StatusConflict, problem.IdempotencyConflict, "This key was used for different input")
			case row.DocumentID == nil:
				return problem.New(http.StatusGone, problem.QuoteGone, "The draft was deleted")
			default:
				view.ID = *row.DocumentID
				return nil
			}
		}
		before := s.blank()
		var beforeLines []Line
		if id != uuid.Nil {
			var err error
			if before, err = s.lockDraft(ctx, q, business, id, revision); err != nil {
				return err
			}
			if beforeLines, err = lines(ctx, q, business, id); err != nil {
				return err
			}
		}
		regime, err := s.fill(ctx, q, business, before, &d)
		if err != nil {
			return err
		}
		name := entity(before.Type)
		changes := map[string]any{"customer_id": d.CustomerID, "lines": len(d.Lines), "vat_regime": regime}
		action := name + ".updated"
		if id == uuid.Nil {
			action = name + ".created"
			id, err = insert(ctx, q, business, d, sqlcgen.InsertDocumentParams{Type: before.Type, VatRegime: regime})
		} else {
			err = q.UpdateDraft(ctx, sqlcgen.UpdateDraftParams{
				BusinessID: business, ID: id, CustomerID: d.CustomerID, VatRegime: regime, Language: d.Language,
				ServiceDateFrom: d.ServiceDateFrom, ServiceDateTo: d.ServiceDateTo, DueDate: d.DueDate,
				Subject: d.Subject, PaymentTermID: d.PaymentTermID,
				PaymentDays: d.PaymentDays,
				PaymentDate: d.PaymentDate, CashAccountID: d.CashAccountID,
				PaymentTextOverride: d.PaymentTextOverride,
				PaymentDateOverride: d.PaymentDateOverride,
				PaymentTerms:        d.PaymentTerms,
				Notes:               d.Notes, CustomerReference: d.CustomerReference, ValidUntil: d.ValidUntil,
				DiscountReason: d.DiscountReason, DiscountPercentPermyriad: d.Discount.PercentPermyriad, DiscountAmountCents: d.Discount.AmountCents,
				BuyerReference: d.BuyerReference, TaxCase: d.TaxCase, TaxExemptionReason: d.TaxExemptionReason, Introduction: d.Introduction,
			})
			if err == nil {
				err = replaceLines(ctx, q, business, id, d.Lines)
			}
			old := draftOf(before, beforeLines)
			changes["fields"] = audit.Names(old.audited(before.VatRegime), d.audited(regime))
		}
		if err != nil {
			return fmt.Errorf("store the draft: %w", err)
		}
		if request != nil {
			n, err := q.ReserveQuote(ctx, sqlcgen.ReserveQuoteParams{ID: uuid.Must(uuid.NewV7()), BusinessID: business, RequestKey: request.key, RequestDigest: request.digest[:], DocumentID: &id})
			if err != nil {
				return fmt.Errorf("reserve quote request: %w", err)
			}
			if n == 0 {
				return errConcurrentHandover
			}
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: business, Actor: actor, Action: action, Entity: name, EntityID: id, Changes: changes,
		})
		if err != nil {
			return err
		}
		if request != nil {
			view.ID = id
			return nil
		}
		view, err = s.read(ctx, q, business, id)
		return err
	})
	return view, err
}

// insert adds a new draft with its lines and returns its id. with carries what Draft does not: the
// type, the regime and the documents it comes from.
func insert(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, d Draft, with sqlcgen.InsertDocumentParams) (uuid.UUID, error) {
	with.ID, with.BusinessID, with.CustomerID, with.Language = uuid.Must(uuid.NewV7()), business, d.CustomerID, d.Language
	with.ServiceDateFrom, with.ServiceDateTo, with.DueDate = d.ServiceDateFrom, d.ServiceDateTo, d.DueDate
	with.PaymentTerms, with.Notes, with.CustomerReference = d.PaymentTerms, d.Notes, d.CustomerReference
	with.PaymentTermID = d.PaymentTermID
	with.PaymentDays = d.PaymentDays
	with.PaymentDate = d.PaymentDate
	with.CashAccountID = d.CashAccountID
	with.PaymentTextOverride = d.PaymentTextOverride
	with.PaymentDateOverride = d.PaymentDateOverride
	with.Subject, with.Introduction = d.Subject, d.Introduction
	with.ValidUntil = d.ValidUntil
	with.DiscountReason = d.DiscountReason
	with.DiscountPercentPermyriad, with.DiscountAmountCents = d.Discount.PercentPermyriad, d.Discount.AmountCents
	with.BuyerReference, with.TaxCase, with.TaxExemptionReason = d.BuyerReference, d.taxCase(), d.TaxExemptionReason
	if err := q.InsertDocument(ctx, with); err != nil {
		return with.ID, err
	}
	return with.ID, replaceLines(ctx, q, business, with.ID, d.Lines)
}

func replaceLines(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID, entered []Line) error {
	if err := q.DeleteLines(ctx, sqlcgen.DeleteLinesParams{BusinessID: business, DocumentID: id}); err != nil {
		return fmt.Errorf("remove the old lines: %w", err)
	}
	for i, l := range entered {
		err := q.InsertLine(ctx, sqlcgen.InsertLineParams{
			ID: uuid.Must(uuid.NewV7()), BusinessID: business, DocumentID: id, Position: int32(i) + 1, //nolint:gosec // At most MaxLines.
			Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: l.Unit,
			UnitPriceCents: l.UnitPriceCents, VatRatePermyriad: l.VATRatePermyriad,
			DiscountReason: l.DiscountReason, DiscountPercentPermyriad: l.Discount.PercentPermyriad, DiscountAmountCents: l.Discount.AmountCents,
		})
		if err != nil {
			return fmt.Errorf("store a line: %w", err)
		}
	}
	return nil
}

// draftOf is what a person entered for a stored document.
func draftOf(doc sqlcgen.LockDocumentRow, entered []Line) Draft {
	return Draft{
		CustomerID: doc.CustomerID, Language: doc.Language, ServiceDateFrom: doc.ServiceDateFrom,
		ServiceDateTo: doc.ServiceDateTo, DueDate: doc.DueDate, ValidUntil: doc.ValidUntil,
		Subject: doc.Subject, Introduction: doc.Introduction,
		Choice: Choice{
			PaymentTermID: doc.PaymentTermID,
			PaymentDays:   doc.PaymentDays,
			PaymentDate:   doc.PaymentDate, CashAccountID: doc.CashAccountID,
			PaymentTextOverride: doc.PaymentTextOverride,
			PaymentDateOverride: doc.PaymentDateOverride,
		},
		PaymentTerms: doc.PaymentTerms,
		Notes:        doc.Notes, CustomerReference: doc.CustomerReference,
		Lines:          entered,
		DiscountReason: doc.DiscountReason, Discount: docpayload.Discount{PercentPermyriad: doc.DiscountPercentPermyriad, AmountCents: doc.DiscountAmountCents},
		TaxCase: doc.TaxCase, TaxExemptionReason: doc.TaxExemptionReason, BuyerReference: doc.BuyerReference,
	}
}

// audited are the fields of a draft by their names in the record of changes.
func (d Draft) audited(regime string) map[string]any {
	return map[string]any{
		"customer_id": d.CustomerID, "language": d.Language, "service_date_from": date(d.ServiceDateFrom),
		"service_date_to": date(d.ServiceDateTo), "due_date": date(d.DueDate), "valid_until": date(d.ValidUntil),
		"subject": d.Subject, "payment_choice": d.Choice, "payment_terms": d.PaymentTerms, "notes": d.Notes, "introduction": d.Introduction, "customer_reference": d.CustomerReference,
		"vat_regime": regime, "discount": d.Discount, "discount_reason": d.DiscountReason,
		"tax_case": d.TaxCase, "tax_exemption_reason": d.TaxExemptionReason, "buyer_reference": d.BuyerReference,
		// Copied into a list that is never nil, so that no line and an empty list count as the same.
		"lines": append([]Line{}, d.Lines...),
	}
}

// lock locks a document of the kind.
func (s *Service) lock(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) (sqlcgen.LockDocumentRow, error) {
	doc, err := q.LockDocument(ctx, sqlcgen.LockDocumentParams{BusinessID: business, ID: id, Types: s.Kind.types()})
	switch {
	case db.IsNoRows(err):
		return doc, problem.NotFoundError()
	case err != nil:
		return doc, fmt.Errorf("lock the document: %w", err)
	}
	return doc, nil
}

// lockDraft locks a document and requires that it is a draft of the revision.
func (s *Service) lockDraft(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID, revision int64) (sqlcgen.LockDocumentRow, error) {
	doc, err := s.lock(ctx, q, business, id)
	switch {
	case err != nil:
		return doc, err
	case doc.State != stateDraft:
		return doc, problem.New(http.StatusConflict, problem.NotDraft, "An issued document cannot be changed")
	case doc.Revision != revision:
		return doc, problem.New(http.StatusConflict, problem.DraftChanged, "The draft was changed meanwhile")
	}
	return doc, nil
}

// Delete removes a draft with its lines.
func (s *Service) Delete(ctx context.Context, business, actor, id uuid.UUID, allowed tenant.Check) error {
	return db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := s.lock(ctx, q, business, id)
		if err != nil {
			return err
		}
		if doc.State != stateDraft {
			return problem.New(http.StatusConflict, problem.NotDraft, "An issued document cannot be deleted")
		}
		if err := q.DeleteLines(ctx, sqlcgen.DeleteLinesParams{BusinessID: business, DocumentID: id}); err != nil {
			return fmt.Errorf("remove the lines: %w", err)
		}
		if err := q.DeleteDraft(ctx, sqlcgen.DeleteDraftParams{BusinessID: business, ID: id}); err != nil {
			return fmt.Errorf("remove the draft: %w", err)
		}
		name := entity(doc.Type)
		return audit.Record(ctx, q, audit.Event{Business: business, Actor: actor, Action: name + ".deleted", Entity: name, EntityID: id})
	})
}

type handover struct {
	key    uuid.UUID
	digest [sha256.Size]byte
}

var errConcurrentHandover = errors.New("another request reserved this key")

// Handover hashes the entered values before the customer or tax regime supplies defaults.
func (s *Service) Handover(ctx context.Context, business, actor, key uuid.UUID, d Draft) (uuid.UUID, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return uuid.Nil, fmt.Errorf("encode quote input: %w", err)
	}
	request := handover{key: key, digest: sha256.Sum256(data)}
	create := func() (View, error) {
		return s.save(ctx, business, actor, uuid.Nil, 0, d, tenant.Allow(business, actor, tenant.Owner), &request)
	}
	v, err := create()
	if errors.Is(err, errConcurrentHandover) {
		// The losing draft has rolled back. Read the winner in a new transaction.
		v, err = create()
	}
	return v.ID, err
}
