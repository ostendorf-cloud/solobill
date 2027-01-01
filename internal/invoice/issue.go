// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// storedSnapshot builds the payload of a saved draft, without a number.
func storedSnapshot(ctx context.Context, q *sqlcgen.Queries, business sqlcgen.Business, doc sqlcgen.LockDocumentRow, issueDate time.Time) (docpayload.FrozenPayloadV5, error) {
	entered, err := lines(ctx, q, business.ID, doc.ID)
	if err != nil {
		return docpayload.FrozenPayloadV5{}, err
	}
	return snapshot(ctx, q, business, doc, entered, issueDate)
}

// snapshot builds the payload of a row with its lines, without a number. Neither has to be stored.
func snapshot(ctx context.Context, q *sqlcgen.Queries, business sqlcgen.Business, doc sqlcgen.LockDocumentRow, entered []Line, issueDate time.Time) (docpayload.FrozenPayloadV5, error) {
	var p docpayload.FrozenPayloadV5
	customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business.ID, ID: doc.CustomerID})
	if err != nil {
		return p, fmt.Errorf("read the customer: %w", err)
	}
	// A payload without lines is a cancellation, so a correction that lost its lines is refused here.
	if doc.Type == docpayload.TypeCorrection && !doc.Cancellation && len(entered) == 0 {
		return p, failed(map[string]string{"lines": docpayload.Required})
	}
	discount := docpayload.Discount{PercentPermyriad: doc.DiscountPercentPermyriad, AmountCents: doc.DiscountAmountCents}
	results, totals, err := amounts(entered, discount, doc.VatRegime)
	if err != nil {
		return p, err
	}
	var logo string
	if business.LogoFileID != nil {
		file, err := q.GetFile(ctx, sqlcgen.GetFileParams{BusinessID: business.ID, ID: *business.LogoFileID})
		if err != nil {
			return p, fmt.Errorf("read the logo: %w", err)
		}
		logo = hex.EncodeToString(file.Sha256)
	}
	d := draftOf(doc, nil)
	if err := d.resolve(issueDate); err != nil {
		return p, err
	}
	p.Subject, p.SellerOwner = d.Subject, business.Owner
	if d.PaymentDate != nil {
		p.Cash = &docpayload.CashSettlement{PaidCents: totals.GrandTotalCents, PaymentDate: date(d.PaymentDate)}
		if d.CashAccountID != nil {
			p.Cash.AccountID = d.CashAccountID.String()
		}
	}
	p.FrozenPayloadV1 = docpayload.FrozenPayloadV1{
		Version: docpayload.Version3, Type: doc.Type, Language: doc.Language, VATRegime: doc.VatRegime,
		TemplateVersion: docpayload.TemplateCurrent, Currency: docpayload.CurrencyEUR,
		IssueDate: date(&issueDate), DueDate: date(d.DueDate), ValidUntil: date(doc.ValidUntil), CustomerReference: doc.CustomerReference,
		Seller: docpayload.SellerSnapshot{
			LegalName: business.LegalName,
			Address: docpayload.Address{
				Street: business.Street, Line2: business.Line2, PostalCode: business.PostalCode, City: business.City,
				CountryCode: business.CountryCode,
			},
			TaxNumber: business.TaxNumber, VATID: business.VatID, KleinunternehmerID: business.KleinunternehmerID,
			BankName: business.BankName, IBAN: business.Iban, BIC: business.Bic, Email: business.Email,
			Phone: business.Phone, Website: business.Website, FooterText: business.FooterText, LogoSHA256: logo,
		},
		Customer: docpayload.CustomerSnapshot{
			ID: customer.ID.String(), Name: customer.Name, VATID: customer.VatID,
			Address: docpayload.Address{
				Street: customer.Street, Line2: customer.NameLine2, PostalCode: customer.PostalCode, City: customer.City,
				CountryCode: customer.CountryCode,
			},
		},
		Lines: make([]docpayload.Line, len(entered)), DocumentDiscount: discount, Totals: totals,
		PaymentTerms: d.PaymentTerms, Notes: doc.Notes,
	}
	if doc.ServiceDateFrom != nil {
		p.ServicePeriod = &docpayload.ServicePeriod{From: date(doc.ServiceDateFrom), To: date(doc.ServiceDateTo)}
	}
	p.TaxCase, p.TaxExemptionReason = doc.TaxCase, doc.TaxExemptionReason
	p.TaxNote = taxNote(doc.VatRegime, doc.TaxCase, doc.TaxExemptionReason, doc.Language)
	if doc.Type == docpayload.TypeOffer {
		reasons := docpayload.DiscountReasons{Document: doc.DiscountReason, Lines: make([]*string, len(entered))}
		has := doc.DiscountReason != nil
		for i, l := range entered {
			reasons.Lines[i] = l.DiscountReason
			has = has || l.DiscountReason != nil
		}
		if has {
			p.Version, p.TemplateVersion, p.Reasons = docpayload.Version4, docpayload.QuoteTemplate, &reasons
		}
	}
	// A blank introduction prints nothing, so it keeps the version of a document without one.
	if strings.TrimSpace(doc.Introduction) != "" {
		p.Version, p.TemplateVersion, p.Introduction = docpayload.Version5, docpayload.IntroductionTemplate, doc.Introduction
	}
	for i, l := range entered {
		p.Lines[i] = docpayload.Line{
			Position: int32(i) + 1, Description: l.Description, QuantityThousandths: l.QuantityThousandths, //nolint:gosec // At most MaxLines.
			Unit: l.Unit, UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VATRatePermyriad,
			LineDiscount:               l.Discount,
			NetAfterLineDiscountCents:  int64(results[i].NetAfterLineDiscountCents),
			DocumentDiscountShareCents: int64(results[i].DocumentDiscountShareCents),
			NetAfterAllDiscountsCents:  int64(results[i].NetAfterAllDiscountsCents),
		}
	}
	if doc.CorrectsID != nil {
		from, err := original(ctx, q, business.ID, *doc.CorrectsID)
		if err != nil {
			return p, err
		}
		p.Corrects = &docpayload.DocumentReference{ID: from.ID.String(), Number: *from.DisplayNumber, IssueDate: date(from.IssueDate)}
	}
	if doc.Type != docpayload.TypeOffer {
		p.EInvoice = electronicData(business, customer.Email, doc.BuyerReference)
		p.EInvoice.Profiles = issuable(p)
	}
	return p, nil
}

// electronicData is what an e-invoice holds and a plain invoice does not, without the formats.
func electronicData(business sqlcgen.Business, buyerEmail, buyerReference string) docpayload.EInvoice {
	e := docpayload.EInvoice{BuyerReference: buyerReference, SellerContact: business.ContactName}
	if e.SellerContact == "" {
		e.SellerContact = business.LegalName
	}
	e.SellerAddress, e.BuyerAddress = einvoice.Addresses(business.Email, buyerReference, buyerEmail)
	return e
}

// availability checks a payload for every format. The number is not yet taken when a payload is
// built, and none of the checks depends on it, so a placeholder stands in.
func availability(p docpayload.FrozenPayloadV5) []einvoice.Availability {
	if p.Number == "" {
		p.Number = strconv.Itoa(placeholderSeq)
	}
	return einvoice.ProfilesOf(p)
}

// issuable are the formats a payload can be issued in.
func issuable(p docpayload.FrozenPayloadV5) []string {
	var out []string
	for _, a := range availability(p) {
		if a.Available {
			out = append(out, a.Profile)
		}
	}
	return out
}

func failed(details map[string]string) error {
	e := problem.New(http.StatusBadRequest, problem.ValidationFailed, "The document is not complete")
	for _, path := range docpayload.SortedPaths(details) {
		code := problem.FieldInvalid
		switch reason := details[path]; {
		case reason == docpayload.Required:
			code = problem.FieldRequired
		case strings.Contains(reason, "print") || strings.Contains(reason, " cell") || strings.Contains(reason, "not allowed"):
			code = problem.FieldNotPrintable
		}
		e.Fields = append(e.Fields, problem.Field{Field: path, Code: code, Detail: details[path]})
	}
	return e
}

// complete refuses a payload that lacks a field the law asks for, or that cannot be printed.
func (s *Service) complete(ctx context.Context, p docpayload.FrozenPayloadV5) error {
	if details := docpayload.Validate(p.FrozenPayloadV3); len(details) > 0 {
		return failed(details)
	}
	details, err := s.Renderer.CheckDocument(ctx, p)
	if err != nil {
		return unavailable(err)
	}
	if len(details) > 0 {
		return failed(details)
	}
	return nil
}

func unavailable(err error) error {
	if errors.Is(err, pdf.ErrUnavailable) || errors.Is(err, pdf.ErrBusy) {
		return problem.New(http.StatusServiceUnavailable, problem.Unavailable, "PDFs cannot be made right now")
	}
	return err
}

func number(format string, year int, seq int64) (string, error) {
	t, err := numbering.Parse(format)
	if err != nil {
		return "", fmt.Errorf("read the number format: %w", err)
	}
	return t.Render(year, seq)
}

// candidate is a draft as it was read for an issue.
type candidate struct {
	business sqlcgen.Business
	payload  docpayload.FrozenPayloadV5
}

// errOutdated rolls back an issue whose content is no longer the one that was checked.
var errOutdated = errors.New("the content changed after its check")

// Issue gives a draft its number and freezes it. The number is taken in the transaction that
// freezes, so a failure uses no number. The full check renders the document, which can take long,
// so it runs before that transaction and no connection is held meanwhile. When the content changed
// in between, the transaction rolls back and the check runs again.
func (s *Service) Issue(ctx context.Context, businessID, actor, id uuid.UUID, revision int64, allowed tenant.Check) (View, error) {
	for range issueAttempts {
		checked, err := s.candidate(ctx, businessID, id, revision, allowed)
		if err != nil {
			return View{}, err
		}
		if err := s.complete(ctx, checked.payload); err != nil {
			return View{}, err
		}
		view, err := s.freeze(ctx, businessID, actor, id, revision, checked, allowed)
		if errors.Is(err, errOutdated) {
			continue
		}
		if err == nil && s.Counter != nil && view.Type == docpayload.TypeInvoice {
			s.Counter.InvoiceIssued(ctx)
		}
		return view, err
	}
	return View{}, problem.New(http.StatusConflict, problem.Conflict, "What the document shows keeps changing, issue it again")
}

// draft is a document that is about to be issued: its payload without a number, and what decides
// the number.
type draft struct {
	payload docpayload.FrozenPayloadV5
	// original is set for a correction: the number and its year are those of the original.
	original *sqlcgen.GetDocumentRow
}

// prepare checks the VAT regime of a draft and builds its payload. A correction also gets its
// number, which follows from the newest document of its chain.
func (s *Service) prepare(ctx context.Context, q *sqlcgen.Queries, business sqlcgen.Business, doc sqlcgen.LockDocumentRow, today time.Time) (draft, error) {
	if doc.SourceQuoteID != nil {
		quote, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business.ID, ID: *doc.SourceQuoteID, Types: Quotes.types()})
		if err != nil {
			return draft{}, fmt.Errorf("read source quote: %w", err)
		}
		if quote.Imported && quote.CustomerID != doc.CustomerID {
			return draft{}, problem.New(http.StatusConflict, problem.Conflict, "The customer differs from the imported quote")
		}
	}
	var out draft
	var newest sqlcgen.NewestInChainRow
	if doc.CorrectsID != nil {
		var err error
		newest, err = q.NewestInChain(ctx, sqlcgen.NewestInChainParams{BusinessID: business.ID, OriginalID: *doc.CorrectsID})
		if err != nil {
			return out, fmt.Errorf("read the newest document: %w", err)
		}
		if newest.ID != *doc.CorrectionBaseID {
			return out, problem.New(http.StatusConflict, problem.CorrectionBase, "A newer correction was issued meanwhile")
		}
	}
	day, err := s.regimeDay(ctx, q, business.ID, doc.CorrectsID)
	if err != nil {
		return out, err
	}
	if err := s.matches(ctx, q, business.ID, doc, day); err != nil {
		return out, err
	}
	if out.payload, err = storedSnapshot(ctx, q, business, doc, today); err != nil {
		return out, err
	}
	if doc.CorrectsID == nil {
		return out, nil
	}
	from, err := original(ctx, q, business.ID, *doc.CorrectsID)
	if err != nil {
		return out, err
	}
	seq := 1
	if newest.CorrectionSeq != nil {
		seq = int(*newest.CorrectionSeq) + 1
	}
	// An imported correction keeps its old number, which may be the one a later sequence gives.
	number := numbering.Correction(*from.DisplayNumber, seq)
	for ; seq <= numbering.MaxCorrectionSeq; seq++ {
		number = numbering.Correction(*from.DisplayNumber, seq)
		taken, err := q.ListDocumentsByNumbers(ctx, sqlcgen.ListDocumentsByNumbersParams{BusinessID: business.ID, Numbers: []string{number}})
		if err != nil {
			return out, fmt.Errorf("look for the number: %w", err)
		}
		if !slices.ContainsFunc(taken, func(d sqlcgen.ListDocumentsByNumbersRow) bool { return d.Type != docpayload.TypeOffer }) {
			break
		}
	}
	if seq > numbering.MaxCorrectionSeq {
		return out, problem.New(http.StatusConflict, problem.Conflict, "An invoice has at most 999 corrections")
	}
	out.original = &from
	p := &out.payload
	p.CorrectionSeq, p.Number = seq, number
	p.NumberValue, p.NumberYear = *from.Number, int(*from.NumberYear)
	return out, nil
}

// format is the number format of a type of document.
func format(business sqlcgen.Business, documentType string) string {
	if documentType == docpayload.TypeOffer {
		return business.QuoteNumberFormat
	}
	return business.InvoiceNumberFormat
}

// candidate reads what the check before an issue needs, with the longest number the format can
// give.
func (s *Service) candidate(ctx context.Context, businessID, id uuid.UUID, revision int64, allowed tenant.Check) (candidate, error) {
	var c candidate
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := s.lockDraft(ctx, q, businessID, id, revision)
		if err != nil {
			return err
		}
		if c.business, err = q.GetBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		day := Today(s.Now())
		prepared, err := s.prepare(ctx, q, c.business, doc, day)
		if err != nil {
			return err
		}
		c.payload = prepared.payload
		if c.payload.Cash != nil && c.payload.Cash.PaidCents > 0 {
			if err := checkCash(ctx, q, businessID, doc.CashAccountID); err != nil {
				return err
			}
		}
		if prepared.original != nil {
			return nil
		}
		c.payload.NumberValue, c.payload.NumberYear = placeholderSeq, day.Year()
		c.payload.Number, err = number(format(c.business, doc.Type), day.Year(), placeholderSeq)
		return err
	})
	return c, err
}

// freeze issues the draft in one transaction, or returns errOutdated when it is no longer what was
// checked.
func (s *Service) freeze(ctx context.Context, businessID, actor, id uuid.UUID, revision int64, checked candidate, allowed tenant.Check) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		// The lock orders the issues of a business. The date is read after it, so a higher number
		// never has an earlier date, and no second correction of one document gets through.
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := s.lockDraft(ctx, q, businessID, id, revision)
		if err != nil {
			return err
		}
		business, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		now := s.Now()
		day := Today(now)
		prepared, err := s.prepare(ctx, q, business, doc, day)
		if err != nil {
			return err
		}
		p := prepared.payload
		var seq int64
		var year int32
		var correctionSeq *int32
		if from := prepared.original; from != nil {
			seq, year = *from.Number, *from.NumberYear
			n := int32(p.CorrectionSeq) //nolint:gosec // At most 999.
			correctionSeq = &n
		} else {
			year = int32(day.Year()) //nolint:gosec // A year.
			seq, err = q.NextNumber(ctx, sqlcgen.NextNumberParams{ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, Year: year, Type: doc.Type})
			if err != nil {
				return fmt.Errorf("take the next number: %w", err)
			}
			p.NumberValue, p.NumberYear = seq, day.Year()
			if p.Number, err = number(format(business, doc.Type), day.Year(), seq); err != nil {
				return err
			}
		}
		// The customer is not locked, so anything but the number and the date may have changed.
		if !checked.business.UpdatedAt.Equal(business.UpdatedAt) || !sameContent(checked.payload, p) {
			return errOutdated
		}
		if details := docpayload.Validate(p.FrozenPayloadV3); len(details) > 0 {
			return failed(details)
		}
		taken, err := q.DisplayNumberTaken(ctx, sqlcgen.DisplayNumberTakenParams{BusinessID: businessID, DisplayNumber: p.Number})
		if err != nil {
			return fmt.Errorf("check the number: %w", err)
		}
		if taken {
			return problem.New(http.StatusConflict, problem.NumberTaken, "Another document has this number")
		}
		payload, err := docpayload.Encode(p)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(payload)
		resolved := draftOf(doc, nil)
		if err := resolved.resolve(day); err != nil {
			return err
		}
		if p.Cash != nil && p.Cash.PaidCents > 0 {
			if err := checkCash(ctx, q, businessID, doc.CashAccountID); err != nil {
				return err
			}
		}
		err = q.IssueDocument(ctx, sqlcgen.IssueDocumentParams{
			BusinessID: businessID, ID: id, Number: &seq, NumberYear: &year, DisplayNumber: &p.Number,
			FrozenPayload: payload, FrozenPayloadSha256: hash[:], IssueDate: &day, IssuedAt: &now, IssuedBy: &actor,
			CorrectionSeq: correctionSeq, PaymentTerms: p.PaymentTerms, DueDate: resolved.DueDate, PaymentDate: resolved.PaymentDate,
		})
		if err != nil {
			return fmt.Errorf("issue the document: %w", err)
		}
		if p.Cash != nil && p.Cash.PaidCents > 0 {
			if err := s.RecordCash(ctx, q, businessID, actor, id, *doc.CashAccountID, *resolved.PaymentDate, p.Cash.PaidCents); err != nil {
				return err
			}
		}
		name := entity(doc.Type)
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: actor, Action: name + ".issued", Entity: name, EntityID: id,
			Changes: map[string]any{"number": p.Number, "issue_date": p.IssueDate},
		})
		if err != nil {
			return err
		}
		view, err = s.read(ctx, q, businessID, id)
		return err
	})
	return view, err
}

// sameContent reports whether two payloads differ at most in their number and issue date.
func sameContent(a, b docpayload.FrozenPayloadV5) bool {
	a.Number, a.NumberValue, a.NumberYear, a.IssueDate = b.Number, b.NumberValue, b.NumberYear, b.IssueDate
	return reflect.DeepEqual(a, b)
}

func (s *Service) matches(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, doc sqlcgen.LockDocumentRow, day time.Time) error {
	regime, err := regimeOn(ctx, q, business, day)
	if err != nil {
		return err
	}
	if keptRegime(regime, doc.VatRegime, doc.TaxCase, doc.Cancellation) != doc.VatRegime {
		return problem.New(http.StatusConflict, problem.VatRegimeMismatch, "The draft has another VAT regime, save it again")
	}
	return nil
}
