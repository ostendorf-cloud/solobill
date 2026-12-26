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

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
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
	RenderPayload(ctx context.Context, p docpayload.FrozenPayloadV1, draft bool, logo []byte) ([]byte, error)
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

// Service works on the documents of one kind of the businesses.
type Service struct {
	Kind     Kind
	Pool     *pgxpool.Pool
	Renderer Renderer
	Logos    Logos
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
	Discount            docpayload.Discount
}

// Draft is what a person enters. A quote has a validity date and no service period, due date or
// payment terms.
type Draft struct {
	CustomerID uuid.UUID
	// Language is empty for the one of the customer.
	Language                               string
	ServiceDateFrom, ServiceDateTo         *time.Time
	DueDate, ValidUntil                    *time.Time
	PaymentTerms, Notes, CustomerReference string
	Lines                                  []Line
	Discount                               docpayload.Discount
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
	State        string
	Revision     int64
	VATRegime    string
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
}
