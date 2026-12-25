// SPDX-License-Identifier: Elastic-2.0

// Package invoice holds the rules of an invoice: a draft that can change, and an issued one that
// has a number without gaps, a frozen payload and one PDF that never changes.
package invoice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	// The issue date is the day in Europe/Berlin, also in an image without time zones.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The limits of a draft. With them no amount of an invoice leaves the range of its integers.
const (
	MaxLines       = 200
	MaxQuantity    = 1_000_000_000
	MaxUnitPrice   = 10_000_000_000
	maxText        = 1000
	maxReference   = 200
	placeholderSeq = 999_999_999
	issueAttempts  = 3
	stateDraft     = "draft"
	StateIssued    = "issued"
	VATStandard    = 1900
	VATReduced     = 700
)

// The notes of section 19 UStG.
var taxNotes = map[string]string{
	docpayload.LanguageGerman:  "Gemäß § 19 UStG wird keine Umsatzsteuer berechnet.",
	docpayload.LanguageEnglish: "No VAT is charged under section 19 of the German VAT Act (Kleinunternehmer).",
}

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// Today is the calendar day in Germany, as midnight UTC.
func Today(now time.Time) time.Time {
	y, m, d := now.In(berlin).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Renderer makes PDFs from payloads. *pdf.Renderer is one.
type Renderer interface {
	CheckPayload(ctx context.Context, p docpayload.FrozenPayloadV1) (map[string]string, error)
	RenderPayload(ctx context.Context, p docpayload.FrozenPayloadV1, draft bool) ([]byte, error)
}

// Counter counts what happens to invoices.
type Counter interface {
	InvoiceIssued(ctx context.Context)
}

// Service works on the invoices of the businesses.
type Service struct {
	Pool     *pgxpool.Pool
	Renderer Renderer
	Counter  Counter
	Now      func() time.Time
}

// Line is one line of a draft.
type Line struct {
	Description         string
	QuantityThousandths int64
	Unit                string
	UnitPriceCents      int64
	VATRatePermyriad    int32
}

// Draft is what a person enters.
type Draft struct {
	CustomerID uuid.UUID
	// Language is empty for the one of the customer.
	Language                               string
	ServiceDateFrom, ServiceDateTo         *time.Time
	DueDate                                *time.Time
	PaymentTerms, Notes, CustomerReference string
	Lines                                  []Line
}

// View is an invoice as it is shown. An issued one shows what it was frozen with.
type View struct {
	ID           uuid.UUID
	State        string
	Revision     int64
	VATRegime    string
	Number       string
	IssueDate    *time.Time
	Draft        Draft
	CustomerName string
	LineNetCents []int64
	Totals       docpayload.Totals
}

// check refuses a draft that breaks a limit, before the database sees it.
func (d Draft) check(regime string) error {
	errs := []error{
		problem.Text("payment_terms", d.PaymentTerms, maxText), problem.Text("notes", d.Notes, maxText),
		problem.Text("customer_reference", d.CustomerReference, maxReference),
	}
	if d.Language != "" && d.Language != docpayload.LanguageGerman && d.Language != docpayload.LanguageEnglish {
		errs = append(errs, problem.Invalid("language", "de-DE or en-US"))
	}
	if (d.ServiceDateFrom == nil) != (d.ServiceDateTo == nil) {
		errs = append(errs, problem.Invalid("service_date_to", "give both days of the supply or none"))
	} else if d.ServiceDateFrom != nil && d.ServiceDateTo.Before(*d.ServiceDateFrom) {
		errs = append(errs, problem.Invalid("service_date_to", "before the first day"))
	}
	for field, day := range map[string]*time.Time{"service_date_from": d.ServiceDateFrom, "service_date_to": d.ServiceDateTo, "due_date": d.DueDate} {
		if day != nil && (day.Year() < 2000 || day.Year() > 2999) {
			errs = append(errs, problem.Invalid(field, "not a date of this century"))
		}
	}
	if len(d.Lines) > MaxLines {
		errs = append(errs, problem.Invalid("lines", fmt.Sprintf("at most %d lines", MaxLines)))
	}
	for i, l := range d.Lines {
		path := fmt.Sprintf("lines[%d].", i)
		errs = append(errs, problem.Text(path+"description", l.Description, maxText))
		if l.QuantityThousandths < 1 || l.QuantityThousandths > MaxQuantity {
			errs = append(errs, problem.Invalid(path+"quantity_thousandths", "out of range"))
		}
		if l.UnitPriceCents < 0 || l.UnitPriceCents > MaxUnitPrice {
			errs = append(errs, problem.Invalid(path+"unit_price_cents", "out of range"))
		}
		if _, ok := docpayload.UnitCodes[l.Unit]; !ok {
			errs = append(errs, problem.Invalid(path+"unit", "unknown unit"))
		}
		// Tax-free and reverse charge supplies are not part of this version.
		allowed := []int32{0}
		if regime == docpayload.RegimeStandard {
			allowed = []int32{VATStandard, VATReduced}
		}
		if !slices.Contains(allowed, l.VATRatePermyriad) {
			errs = append(errs, problem.Invalid(path+"vat_rate_permyriad", "not a rate of the VAT regime "+regime))
		}
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// amounts computes every amount of the lines.
func amounts(lines []Line, regime string) ([]int64, docpayload.Totals, error) {
	if len(lines) == 0 {
		return []int64{}, docpayload.Totals{VAT: []docpayload.VATBucket{}}, nil
	}
	in := make([]money.Line, len(lines))
	for i, l := range lines {
		in[i] = money.Line{
			QuantityThousandths: money.Thousandths(l.QuantityThousandths), UnitPriceCents: money.Cents(l.UnitPriceCents),
			VATRatePermyriad: money.Permyriad(l.VATRatePermyriad),
		}
	}
	res, err := money.Calculate(in, money.Discount{}, money.VATRegime(regime))
	if err != nil {
		return nil, docpayload.Totals{}, fmt.Errorf("calculate the invoice: %w", err)
	}
	nets := make([]int64, len(lines))
	for i, l := range res.Lines {
		nets[i] = int64(l.NetAfterLineDiscountCents)
	}
	return nets, docpayload.TotalsFromMoney(res), nil
}

func regimeOn(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, day time.Time) (string, error) {
	regime, err := q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: business, Day: day})
	if db.IsNoRows(err) {
		return "", problem.New(http.StatusBadRequest, problem.VatRegimeMissing, "No VAT period covers today")
	}
	if err != nil {
		return "", fmt.Errorf("read the VAT regime: %w", err)
	}
	return regime, nil
}

// Create adds a draft.
func (s *Service) Create(ctx context.Context, business, actor uuid.UUID, d Draft, allowed tenant.Check) (View, error) {
	return s.save(ctx, business, actor, uuid.Nil, 0, d, allowed)
}

// Update replaces a draft that has the given revision.
func (s *Service) Update(ctx context.Context, business, actor, id uuid.UUID, revision int64, d Draft, allowed tenant.Check) (View, error) {
	return s.save(ctx, business, actor, id, revision, d, allowed)
}

func (s *Service) save(ctx context.Context, business, actor, id uuid.UUID, revision int64, d Draft, allowed tenant.Check) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		var before sqlcgen.LockDocumentRow
		var beforeLines []Line
		if id != uuid.Nil {
			var err error
			if before, err = lockDraft(ctx, q, business, id, revision); err != nil {
				return err
			}
			if beforeLines, err = lines(ctx, q, business, id); err != nil {
				return err
			}
		}
		regime, err := regimeOn(ctx, q, business, Today(s.Now()))
		if err != nil {
			return err
		}
		if err := d.check(regime); err != nil {
			return err
		}
		customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business, ID: d.CustomerID})
		if db.IsNoRows(err) {
			return problem.Invalid("customer_id", "no customer of this business")
		}
		if err != nil {
			return fmt.Errorf("read the customer: %w", err)
		}
		if customer.ArchivedAt != nil && before.CustomerID != customer.ID {
			return problem.New(http.StatusConflict, problem.Archived, "The customer is archived")
		}
		if d.Language == "" {
			d.Language = customer.Language
		}
		action := "invoice.updated"
		if id == uuid.Nil {
			action = "invoice.created"
			id = uuid.Must(uuid.NewV7())
			err = q.InsertDocument(ctx, sqlcgen.InsertDocumentParams{
				ID: id, BusinessID: business, CustomerID: d.CustomerID, VatRegime: regime, Language: d.Language,
				ServiceDateFrom: d.ServiceDateFrom, ServiceDateTo: d.ServiceDateTo, DueDate: d.DueDate,
				PaymentTerms: d.PaymentTerms, Notes: d.Notes, CustomerReference: d.CustomerReference,
			})
		} else {
			err = q.UpdateDraft(ctx, sqlcgen.UpdateDraftParams{
				BusinessID: business, ID: id, CustomerID: d.CustomerID, VatRegime: regime, Language: d.Language,
				ServiceDateFrom: d.ServiceDateFrom, ServiceDateTo: d.ServiceDateTo, DueDate: d.DueDate,
				PaymentTerms: d.PaymentTerms, Notes: d.Notes, CustomerReference: d.CustomerReference,
			})
		}
		if err != nil {
			return fmt.Errorf("store the draft: %w", err)
		}
		if err := q.DeleteLines(ctx, sqlcgen.DeleteLinesParams{BusinessID: business, DocumentID: id}); err != nil {
			return fmt.Errorf("remove the old lines: %w", err)
		}
		for i, l := range d.Lines {
			err := q.InsertLine(ctx, sqlcgen.InsertLineParams{
				ID: uuid.Must(uuid.NewV7()), BusinessID: business, DocumentID: id, Position: int32(i) + 1, //nolint:gosec // At most MaxLines.
				Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: l.Unit,
				UnitPriceCents: l.UnitPriceCents, VatRatePermyriad: l.VATRatePermyriad,
			})
			if err != nil {
				return fmt.Errorf("store a line: %w", err)
			}
		}
		changes := map[string]any{"customer_id": d.CustomerID, "lines": len(d.Lines), "vat_regime": regime}
		if action == "invoice.updated" {
			old := Draft{
				CustomerID: before.CustomerID, Language: before.Language, ServiceDateFrom: before.ServiceDateFrom,
				ServiceDateTo: before.ServiceDateTo, DueDate: before.DueDate, PaymentTerms: before.PaymentTerms,
				Notes: before.Notes, CustomerReference: before.CustomerReference, Lines: beforeLines,
			}
			changes["fields"] = audit.Names(old.audited(before.VatRegime), d.audited(regime))
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: business, Actor: actor, Action: action, Entity: "invoice", EntityID: id, Changes: changes,
		})
		if err != nil {
			return err
		}
		view, err = read(ctx, q, business, id)
		return err
	})
	return view, err
}

// audited are the fields of a draft by their names in the record of changes.
func (d Draft) audited(regime string) map[string]any {
	return map[string]any{
		"customer_id": d.CustomerID, "language": d.Language, "service_date_from": date(d.ServiceDateFrom),
		"service_date_to": date(d.ServiceDateTo), "due_date": date(d.DueDate), "payment_terms": d.PaymentTerms,
		"notes": d.Notes, "customer_reference": d.CustomerReference, "vat_regime": regime,
		// Copied into a list that is never nil, so that no line and an empty list count as the same.
		"lines": append([]Line{}, d.Lines...),
	}
}

// lockDraft locks a document and requires that it is a draft of the revision.
func lockDraft(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID, revision int64) (sqlcgen.LockDocumentRow, error) {
	doc, err := q.LockDocument(ctx, sqlcgen.LockDocumentParams{BusinessID: business, ID: id})
	switch {
	case db.IsNoRows(err):
		return doc, problem.NotFoundError()
	case err != nil:
		return doc, fmt.Errorf("lock the invoice: %w", err)
	case doc.State != stateDraft:
		return doc, problem.New(http.StatusConflict, problem.NotDraft, "An issued invoice cannot be changed")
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
		doc, err := q.LockDocument(ctx, sqlcgen.LockDocumentParams{BusinessID: business, ID: id})
		if db.IsNoRows(err) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("lock the invoice: %w", err)
		}
		if doc.State != stateDraft {
			return problem.New(http.StatusConflict, problem.NotDraft, "An issued invoice cannot be deleted")
		}
		if err := q.DeleteLines(ctx, sqlcgen.DeleteLinesParams{BusinessID: business, DocumentID: id}); err != nil {
			return fmt.Errorf("remove the lines: %w", err)
		}
		if err := q.DeleteDraft(ctx, sqlcgen.DeleteDraftParams{BusinessID: business, ID: id}); err != nil {
			return fmt.Errorf("remove the draft: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{Business: business, Actor: actor, Action: "invoice.deleted", Entity: "invoice", EntityID: id})
	})
}

// Get reads one invoice.
func (s *Service) Get(ctx context.Context, business, id uuid.UUID, allowed tenant.Check) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		var err error
		view, err = read(ctx, q, business, id)
		return err
	})
	return view, err
}

// frozen reads the payload of an issued document and checks it against its hash.
func frozen(payload, hash []byte) (docpayload.FrozenPayloadV1, error) {
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], hash) {
		return docpayload.FrozenPayloadV1{}, errors.New("the frozen payload does not match its hash")
	}
	return docpayload.Unmarshal(payload)
}

func read(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) (View, error) {
	doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business, ID: id})
	if db.IsNoRows(err) {
		return View{}, problem.NotFoundError()
	}
	if err != nil {
		return View{}, fmt.Errorf("read the invoice: %w", err)
	}
	view := View{
		ID: doc.ID, State: doc.State, Revision: doc.Revision, VATRegime: doc.VatRegime, IssueDate: doc.IssueDate,
		Draft: Draft{
			CustomerID: doc.CustomerID, Language: doc.Language, ServiceDateFrom: doc.ServiceDateFrom,
			ServiceDateTo: doc.ServiceDateTo, DueDate: doc.DueDate, PaymentTerms: doc.PaymentTerms, Notes: doc.Notes,
			CustomerReference: doc.CustomerReference, Lines: []Line{},
		},
	}
	if doc.State == StateIssued {
		p, err := frozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
		if err != nil {
			return View{}, err
		}
		view.Number, view.CustomerName, view.Totals = p.Number, p.Customer.Name, p.Totals
		view.LineNetCents = make([]int64, len(p.Lines))
		for i, l := range p.Lines {
			view.LineNetCents[i] = l.NetAfterLineDiscountCents
			view.Draft.Lines = append(view.Draft.Lines, Line{
				Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: l.Unit,
				UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VATRatePermyriad,
			})
		}
		return view, nil
	}
	customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business, ID: doc.CustomerID})
	if err != nil {
		return View{}, fmt.Errorf("read the customer: %w", err)
	}
	view.CustomerName = customer.Name
	if view.Draft.Lines, err = lines(ctx, q, business, id); err != nil {
		return View{}, err
	}
	view.LineNetCents, view.Totals, err = amounts(view.Draft.Lines, doc.VatRegime)
	return view, err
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
		}
	}
	return out, nil
}

// Summary is an invoice in a list.
type Summary struct {
	ID, CustomerID uuid.UUID
	State, Number  string
	CustomerName   string
	IssueDate      *time.Time
	GrossCents     int64
	CreatedAt      time.Time
}

// List reads up to limit invoices older than before, the newest first.
func (s *Service) List(ctx context.Context, business, before uuid.UUID, limit int32, allowed tenant.Check) ([]Summary, error) {
	var out []Summary
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		rows, err := q.ListDocuments(ctx, sqlcgen.ListDocumentsParams{BusinessID: business, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the invoices: %w", err)
		}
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
				return fmt.Errorf("list the lines: %w", err)
			}
			for _, l := range found {
				draftLines[l.DocumentID] = append(draftLines[l.DocumentID], Line{
					QuantityThousandths: l.QuantityThousandths, UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VatRatePermyriad,
				})
			}
		}
		out = make([]Summary, len(rows))
		for i, r := range rows {
			out[i] = Summary{
				ID: r.ID, CustomerID: r.CustomerID, State: r.State, CustomerName: r.CustomerName,
				IssueDate: r.IssueDate, CreatedAt: r.CreatedAt,
			}
			if r.State == StateIssued {
				p, err := docpayload.Unmarshal(r.FrozenPayload)
				if err != nil {
					return fmt.Errorf("read a frozen invoice: %w", err)
				}
				out[i].Number, out[i].CustomerName, out[i].GrossCents = p.Number, p.Customer.Name, p.Totals.GrandTotalCents
				continue
			}
			_, totals, err := amounts(draftLines[r.ID], r.VatRegime)
			if err != nil {
				return err
			}
			out[i].GrossCents = totals.GrandTotalCents
		}
		return nil
	})
	return out, err
}

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(docpayload.DateLayout)
}

// snapshot builds the payload of a draft, without a number.
func snapshot(ctx context.Context, q *sqlcgen.Queries, business sqlcgen.Business, doc sqlcgen.LockDocumentRow, issueDate time.Time) (docpayload.FrozenPayloadV1, error) {
	var p docpayload.FrozenPayloadV1
	customer, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: business.ID, ID: doc.CustomerID})
	if err != nil {
		return p, fmt.Errorf("read the customer: %w", err)
	}
	entered, err := lines(ctx, q, business.ID, doc.ID)
	if err != nil {
		return p, err
	}
	nets, totals, err := amounts(entered, doc.VatRegime)
	if err != nil {
		return p, err
	}
	p = docpayload.FrozenPayloadV1{
		Version: docpayload.Version1, Type: docpayload.TypeInvoice, Language: doc.Language, VATRegime: doc.VatRegime,
		TemplateVersion: docpayload.TemplateCurrent, Currency: docpayload.CurrencyEUR,
		IssueDate: date(&issueDate), DueDate: date(doc.DueDate), CustomerReference: doc.CustomerReference,
		Seller: docpayload.SellerSnapshot{
			LegalName: business.LegalName,
			Address: docpayload.Address{
				Street: business.Street, Line2: business.Line2, PostalCode: business.PostalCode, City: business.City,
				CountryCode: business.CountryCode,
			},
			TaxNumber: business.TaxNumber, VATID: business.VatID, KleinunternehmerID: business.KleinunternehmerID,
			BankName: business.BankName, IBAN: business.Iban, BIC: business.Bic, Email: business.Email,
			Phone: business.Phone, Website: business.Website, FooterText: business.FooterText,
		},
		Customer: docpayload.CustomerSnapshot{
			ID: customer.ID.String(), Name: customer.Name, VATID: customer.VatID,
			Address: docpayload.Address{
				Street: customer.Street, Line2: customer.NameLine2, PostalCode: customer.PostalCode, City: customer.City,
				CountryCode: customer.CountryCode,
			},
		},
		Lines: make([]docpayload.Line, len(entered)), Totals: totals,
		PaymentTerms: doc.PaymentTerms, Notes: doc.Notes,
	}
	if doc.ServiceDateFrom != nil {
		p.ServicePeriod = &docpayload.ServicePeriod{From: date(doc.ServiceDateFrom), To: date(doc.ServiceDateTo)}
	}
	if doc.VatRegime == docpayload.RegimeKleinunternehmer {
		p.TaxNote = taxNotes[doc.Language]
	}
	for i, l := range entered {
		p.Lines[i] = docpayload.Line{
			Position: int32(i) + 1, Description: l.Description, QuantityThousandths: l.QuantityThousandths, //nolint:gosec // At most MaxLines.
			Unit: l.Unit, UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VATRatePermyriad,
			NetAfterLineDiscountCents: nets[i], NetAfterAllDiscountsCents: nets[i],
		}
	}
	return p, nil
}

func failed(details map[string]string) error {
	e := problem.New(http.StatusBadRequest, problem.ValidationFailed, "The invoice is not complete")
	for _, path := range docpayload.SortedPaths(details) {
		code := problem.FieldInvalid
		switch reason := details[path]; {
		case reason == docpayload.Required:
			code = problem.FieldRequired
		case strings.Contains(reason, "print") || strings.Contains(reason, "cell") || strings.Contains(reason, "not allowed"):
			code = problem.FieldNotPrintable
		}
		e.Fields = append(e.Fields, problem.Field{Field: path, Code: code, Detail: details[path]})
	}
	return e
}

// complete refuses a payload that lacks a field the law asks for, or that cannot be printed.
func (s *Service) complete(ctx context.Context, p docpayload.FrozenPayloadV1) error {
	if details := docpayload.Validate(p); len(details) > 0 {
		return failed(details)
	}
	details, err := s.Renderer.CheckPayload(ctx, p)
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

// candidate is a draft as it was read for an issue, with a placeholder number.
type candidate struct {
	business sqlcgen.Business
	payload  docpayload.FrozenPayloadV1
}

// errOutdated rolls back an issue whose content is no longer the one that was checked.
var errOutdated = errors.New("the content changed after its check")

// Issue gives a draft its number and freezes it. The number is taken in the transaction that
// freezes, so a failure uses no number. The full check renders the invoice, which can take long, so
// it runs before that transaction and no connection is held meanwhile. When the content changed in
// between, the transaction rolls back and the check runs again.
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
		if err == nil && s.Counter != nil {
			s.Counter.InvoiceIssued(ctx)
		}
		return view, err
	}
	return View{}, problem.New(http.StatusConflict, problem.Conflict, "What the invoice shows keeps changing, issue it again")
}

// candidate reads what the check before an issue needs, with the longest number the format can
// give.
func (s *Service) candidate(ctx context.Context, businessID, id uuid.UUID, revision int64, allowed tenant.Check) (candidate, error) {
	var c candidate
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := lockDraft(ctx, q, businessID, id, revision)
		if err != nil {
			return err
		}
		if c.business, err = q.GetBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		day := Today(s.Now())
		if err := s.matches(ctx, q, businessID, doc.VatRegime, day); err != nil {
			return err
		}
		if c.payload, err = snapshot(ctx, q, c.business, doc, day); err != nil {
			return err
		}
		c.payload.NumberValue, c.payload.NumberYear = placeholderSeq, day.Year()
		c.payload.Number, err = number(c.business.InvoiceNumberFormat, day.Year(), placeholderSeq)
		return err
	})
	return c, err
}

// freeze issues the draft in one transaction, or returns errOutdated when it is no longer what was
// checked.
func (s *Service) freeze(ctx context.Context, businessID, actor, id uuid.UUID, revision int64, checked candidate, allowed tenant.Check) (View, error) {
	var view View
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := lockDraft(ctx, q, businessID, id, revision)
		if err != nil {
			return err
		}
		// The lock orders the issues of a business. The date is read after it, so a higher number
		// never has an earlier date.
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		business, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		now := s.Now()
		day := Today(now)
		if err := s.matches(ctx, q, businessID, doc.VatRegime, day); err != nil {
			return err
		}
		p, err := snapshot(ctx, q, business, doc, day)
		if err != nil {
			return err
		}
		year := int32(day.Year()) //nolint:gosec // A year.
		seq, err := q.NextNumber(ctx, sqlcgen.NextNumberParams{ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, Year: year})
		if err != nil {
			return fmt.Errorf("take the next number: %w", err)
		}
		p.NumberValue, p.NumberYear = seq, day.Year()
		if p.Number, err = number(business.InvoiceNumberFormat, day.Year(), seq); err != nil {
			return err
		}
		// The customer is not locked, so anything but the number and the date may have changed.
		if !checked.business.UpdatedAt.Equal(business.UpdatedAt) || !sameContent(checked.payload, p) {
			return errOutdated
		}
		if details := docpayload.Validate(p); len(details) > 0 {
			return failed(details)
		}
		taken, err := q.DisplayNumberTaken(ctx, sqlcgen.DisplayNumberTakenParams{BusinessID: businessID, DisplayNumber: p.Number})
		if err != nil {
			return fmt.Errorf("check the number: %w", err)
		}
		if taken {
			return problem.New(http.StatusConflict, problem.NumberTaken, "Another invoice has this number")
		}
		payload, err := docpayload.Marshal(p)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(payload)
		err = q.IssueDocument(ctx, sqlcgen.IssueDocumentParams{
			BusinessID: businessID, ID: id, Number: &seq, NumberYear: &year, DisplayNumber: &p.Number,
			FrozenPayload: payload, FrozenPayloadSha256: hash[:], IssueDate: &day, IssuedAt: &now, IssuedBy: &actor,
		})
		if err != nil {
			return fmt.Errorf("issue the invoice: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: actor, Action: "invoice.issued", Entity: "invoice", EntityID: id,
			Changes: map[string]any{"number": p.Number, "issue_date": p.IssueDate},
		})
		if err != nil {
			return err
		}
		view, err = read(ctx, q, businessID, id)
		return err
	})
	return view, err
}

// sameContent reports whether two payloads differ at most in their number and issue date.
func sameContent(a, b docpayload.FrozenPayloadV1) bool {
	a.Number, a.NumberValue, a.NumberYear, a.IssueDate = b.Number, b.NumberValue, b.NumberYear, b.IssueDate
	return reflect.DeepEqual(a, b)
}

func (s *Service) matches(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, draft string, day time.Time) error {
	regime, err := regimeOn(ctx, q, business, day)
	if err != nil {
		return err
	}
	if regime != draft {
		return problem.New(http.StatusConflict, problem.VatRegimeMismatch, "The draft has another VAT regime, save it again")
	}
	return nil
}

// File is a PDF with its name.
type File struct {
	Name    string
	Content []byte
}

// PDF returns the PDF of an invoice. The one of an issued invoice is made at the first call and
// stored, and every later call returns the stored bytes. A draft gets a watermark and is not
// stored.
func (s *Service) PDF(ctx context.Context, businessID, actor, id uuid.UUID, allowed tenant.Check) (File, error) {
	var (
		file    File
		payload docpayload.FrozenPayloadV1
		draft   bool
	)
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: businessID, ID: id})
		if db.IsNoRows(err) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("read the invoice: %w", err)
		}
		if doc.State == stateDraft {
			draft = true
			business, err := q.GetBusiness(ctx, businessID)
			if err != nil {
				return fmt.Errorf("read the business: %w", err)
			}
			payload, err = snapshot(ctx, q, business, sqlcgen.LockDocumentRow(doc), Today(s.Now()))
			file.Name = "draft.pdf"
			return err
		}
		file.Name = numbering.FileName(*doc.DisplayNumber)
		if file.Content, err = stored(ctx, q, businessID, id); err != nil || file.Content != nil {
			return err
		}
		payload, err = frozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
		return err
	})
	if err != nil || file.Content != nil {
		return file, err
	}
	// Outside a transaction: a render takes a while and needs no row.
	content, err := s.Renderer.RenderPayload(ctx, payload, draft)
	if err != nil {
		var invalid *pdf.InvalidPayloadError
		if draft && errors.As(err, &invalid) {
			return File{}, failed(invalid.Details)
		}
		return File{}, unavailable(err)
	}
	if draft {
		file.Content = content
		return file, nil
	}
	err = db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		hash := sha256.Sum256(content)
		added, err := q.InsertPDF(ctx, sqlcgen.InsertPDFParams{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, DocumentID: id, Content: content, Sha256: hash[:],
			TemplateVersion: payload.TemplateVersion, TypstVersion: pdf.TypstVersion,
		})
		if err != nil {
			return fmt.Errorf("store the PDF: %w", err)
		}
		if added > 0 {
			err := audit.Record(ctx, q, audit.Event{Business: businessID, Actor: actor, Action: "invoice.pdf_stored", Entity: "invoice", EntityID: id})
			if err != nil {
				return err
			}
		}
		// Another download may have stored its render first: that one is the PDF.
		file.Content, err = stored(ctx, q, businessID, id)
		return err
	})
	return file, err
}

// stored reads the PDF of a document and checks it against its hash, or returns nil without one.
func stored(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) ([]byte, error) {
	row, err := q.GetPDF(ctx, sqlcgen.GetPDFParams{BusinessID: business, DocumentID: id})
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the PDF: %w", err)
	}
	sum := sha256.Sum256(row.Content)
	if !bytes.Equal(sum[:], row.Sha256) {
		return nil, errors.New("the stored PDF does not match its hash")
	}
	return row.Content, nil
}
