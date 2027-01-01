// SPDX-License-Identifier: Elastic-2.0

// Package invoice holds the rules of invoices, their corrections and cancellations, and of quotes:
// a draft that can change, and an issued document that has a number, a frozen payload and one PDF
// that never changes.
package invoice

import (
	"context"
	"time"

	// The issue date is the day in Europe/Berlin, also in an image without time zones.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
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

// caseNotes are the notes of the tax cases that print one of their own.
var caseNotes = map[string]map[string]string{
	docpayload.TaxCaseReverseCharge: {
		docpayload.LanguageGerman:  "Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG).",
		docpayload.LanguageEnglish: "Reverse charge: the customer is liable for the VAT (section 13b UStG).",
	},
	docpayload.TaxCaseEUService: {
		docpayload.LanguageGerman:  "Steuerschuldnerschaft des Leistungsempfängers.",
		docpayload.LanguageEnglish: "Reverse charge: the customer is liable for the VAT.",
	},
	docpayload.TaxCaseThirdCountryService: {
		docpayload.LanguageGerman:  "Nicht im Inland steuerbare Leistung (§ 3a Abs. 2 UStG).",
		docpayload.LanguageEnglish: "Not subject to German VAT (section 3a (2) UStG).",
	},
}

// taxNote is the note a document prints and freezes. A tax case has its own note, also for a
// Kleinunternehmer, and a tax-free supply names the reason that was entered.
func taxNote(regime, taxCase, reason, language string) string {
	if taxCase == docpayload.TaxCaseExempt {
		return reason
	}
	if note, ok := caseNotes[taxCase]; ok {
		return note[language]
	}
	if regime == docpayload.RegimeKleinunternehmer {
		return taxNotes[language]
	}
	return ""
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
	CheckDocument(ctx context.Context, p docpayload.FrozenPayloadV5) (map[string]string, error)
	RenderDocument(ctx context.Context, p docpayload.FrozenPayloadV5, draft bool, logo []byte) ([]byte, error)
}

// Logos reads the logo a payload names by its hash. *vault.Vault is one.
type Logos interface {
	Logo(ctx context.Context, businessID uuid.UUID, hash string) ([]byte, error)
}

// Counter counts what happens to invoices.
type Counter interface {
	InvoiceIssued(ctx context.Context)
}

// Kind is what a Service works on. A service of one kind never finds a document of the other.
type Kind int

// The kinds. Invoices includes their corrections and cancellations.
const (
	Invoices Kind = iota
	Quotes
)

// types are the document types of the kind.
func (k Kind) types() []string {
	if k == Quotes {
		return []string{docpayload.TypeOffer}
	}
	return []string{docpayload.TypeInvoice, docpayload.TypeCorrection}
}

// entity is the name of a document type in the record of changes and in the answers.
func entity(documentType string) string {
	if documentType == docpayload.TypeOffer {
		return "quote"
	}
	return documentType
}

// CashRecorder books a receipt in the same transaction as the issue.
type CashRecorder func(context.Context, *sqlcgen.Queries, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, time.Time, int64) error

// PaymentFinder names, for some invoices to be paid, the open bank transaction that is probably the
// payment. The key is the document that counts. It reads in its own transaction, which allowed
// guards, and may wait before: call it without an open one.
type PaymentFinder func(ctx context.Context, business uuid.UUID, allowed tenant.Check, invoices []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)

// Service works on the documents of one kind of the businesses.
type Service struct {
	RecordCash CashRecorder
	// FindPayments fills the suggested transactions of a list. Without it a list has none.
	FindPayments PaymentFinder
	Kind         Kind
	Pool         *pgxpool.Pool
	Renderer     Renderer
	Logos        Logos
	Counter      Counter
	Now          func() time.Time
	// PreviewSlot holds a token while a preview renders. Services that share it render one at a time.
	PreviewSlot chan struct{}
}

// Line is one line of a draft.
type Line struct {
	Description         string
	QuantityThousandths int64
	Unit                string
	UnitPriceCents      int64
	VATRatePermyriad    int32
	Discount            docpayload.Discount
	DiscountReason      *string
}

// Draft is what a person enters. A quote has a validity date and no service period, due date or
// payment terms.
type Draft struct {
	Choice
	Subject    string
	CustomerID uuid.UUID
	// Language is empty for the one of the customer.
	Language                               string
	ServiceDateFrom, ServiceDateTo         *time.Time
	DueDate, ValidUntil                    *time.Time
	PaymentTerms, Notes, CustomerReference string
	// TaxCase is empty for the domestic one. TaxExemptionReason belongs to the exempt case.
	TaxCase, TaxExemptionReason string
	// BuyerReference is the Leitweg-ID or another reference of the buyer (BT-10). A quote has none.
	BuyerReference string
	Lines          []Line
	Discount       docpayload.Discount
	DiscountReason *string
	// Introduction is printed above the lines, Notes below them. Left out of the JSON when empty:
	// the digest of a handover from before this field has to stay the same.
	Introduction string `json:",omitempty"`
	// KeepIntroduction takes the introduction of the saved draft, for input that names none.
	KeepIntroduction bool `json:"-"`
}

// Reference names another document. A draft has no number and no issue date.
type Reference struct {
	ID        uuid.UUID
	Number    string
	IssueDate *time.Time
}

// View is a document as it is shown. An issued one shows what it was frozen with.
type View struct {
	ID           uuid.UUID
	Type         string
	Cancellation bool
	// Imported is set for a document from an earlier year, whose PDF is the original.
	Imported            bool
	ImportedQuoteStatus *string
	HistoricalPayments  []sqlcgen.HistoricalPayment
	State               string
	Revision            int64
	VATRegime           string
	// SaveRegime is the regime the next save of a draft applies, empty when there is none.
	SaveRegime   string
	Number       string
	IssueDate    *time.Time
	Draft        Draft
	CustomerName string
	LineNetCents []int64
	Totals       docpayload.Totals
	// Corrects is the original of a correction, SupersededBy the newest document of its chain when
	// that is a later one, SourceQuote the quote an invoice was made from.
	Corrects, SupersededBy, SourceQuote *Reference
	// Invoices are those made from a quote, the newest first.
	Invoices []Reference
	// Settlement is set for the issued document of an invoice that counts.
	Settlement *Settlement
	// EInvoice says for every format whether the document is issued in it: what a draft would
	// become, or what an issued document is. Empty for a quote.
	EInvoice []einvoice.Availability
}
