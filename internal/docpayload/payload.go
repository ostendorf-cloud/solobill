// SPDX-License-Identifier: Elastic-2.0

// Package docpayload defines the frozen payload of an issued document: the complete snapshot that
// is stored in documents.frozen_payload, hashed, and rendered into its PDF.
//
// The payload is versioned. FrozenPayloadV1 is version 1 and FrozenPayloadV2 version 2, and their
// shapes never change. A new shape
// is a new type with a new version number, and the renderer keeps reading every version it ever
// wrote. Every figure is precomputed with internal/money: the renderer formats and never
// calculates.
//
// Pure data and checks: no database, no clock, no I/O.
package docpayload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/money"
)

// Version1 is the value of FrozenPayloadV1.Version.
const Version1 = 1

// CurrencyEUR is the only currency of version 1.
const CurrencyEUR = "EUR"

// DateLayout is the only date format in a payload: ISO 8601 calendar
// date, no time and no zone, because every date on an invoice is a
// calendar date.
const DateLayout = "2006-01-02"

// Document types, regimes and languages as they appear in a payload.
// They equal the values of the database. The corrections and offers of later versions use the
// same payload.
const (
	TypeInvoice    = "invoice"
	TypeCorrection = "correction"
	TypeOffer      = "offer"

	RegimeStandard         = "standard"
	RegimeKleinunternehmer = "kleinunternehmer"

	LanguageGerman  = "de-DE"
	LanguageEnglish = "en-US"
)

// FrozenPayloadV1 is version 1 of the frozen payload. The JSON field
// names are the contract: they are never renamed.
//
// Field to law map for an invoice (section 14 Abs. 4 Satz 1 UStG):
//
//   - Nr. 1, names and addresses: Seller, Customer.
//   - Nr. 2, Steuernummer or USt-IdNr: Seller.TaxNumber, Seller.VATID.
//   - Nr. 3, Ausstellungsdatum: IssueDate.
//   - Nr. 4, Rechnungsnummer: Number.
//   - Nr. 5, Menge und Art: Lines[].Quantity, Unit, Description.
//   - Nr. 6, Zeitpunkt der Leistung: ServicePeriod.
//   - Nr. 7, Entgelt nach Steuersätzen and reductions: Totals.VAT[].NetCents,
//     Lines[].LineDiscount, DocumentDiscount, Totals.DocumentDiscountCents.
//   - Nr. 8, Steuersatz and Steuerbetrag or the exemption note:
//     Totals.VAT[], TaxNote.
//
// Section 34a UStDV for a Kleinunternehmer: Seller and Customer, one of
// Seller.TaxNumber, Seller.VATID or Seller.KleinunternehmerID,
// IssueDate, Lines, Totals.GrandTotalCents and TaxNote naming the
// exemption of section 19 UStG.
type FrozenPayloadV1 struct {
	Version int `json:"version"`
	// Type is TypeInvoice, TypeCorrection or TypeOffer.
	Type string `json:"type"`
	// Language is LanguageGerman or LanguageEnglish.
	Language string `json:"language"`
	// VATRegime is RegimeStandard or RegimeKleinunternehmer.
	VATRegime string `json:"vat_regime"`
	// TemplateVersion names the embedded template the document was first
	// rendered with. The renderer keeps every version it ever shipped.
	TemplateVersion string `json:"template_version"`
	// Currency is the ISO 4217 code of every amount. Only CurrencyEUR is
	// accepted; the field exists so a later currency never needs a new
	// payload version.
	Currency string `json:"currency"`

	// Number is the display number, for example "RE-20260009", rendered
	// from the seller's number format. For a correction it is the
	// original's number plus "-" and CorrectionSeq. For an imported
	// document it is the original number, unchanged.
	Number string `json:"number"`
	// NumberValue and NumberYear are the counter key behind Number. A
	// correction carries the values of its original.
	NumberValue int64 `json:"number_value"`
	NumberYear  int   `json:"number_year"`
	// CorrectionSeq is a correction's place in its chain, 1 or higher.
	// 0 for every other type.
	CorrectionSeq int `json:"correction_seq,omitempty"`

	// IssueDate is the Ausstellungsdatum, DateLayout.
	IssueDate string `json:"issue_date"`
	// ServicePeriod is the Leistungszeitpunkt. Required for an invoice and a
	// correction under standard VAT. A Kleinunternehmer invoice may leave it
	// out (§ 34a UStDV). Absent for an offer.
	ServicePeriod *ServicePeriod `json:"service_period,omitempty"`
	// DueDate is the payment due date, DateLayout, optional.
	DueDate string `json:"due_date,omitempty"`
	// ValidUntil is an offer's validity date, DateLayout, offers only.
	ValidUntil string `json:"valid_until,omitempty"`

	Seller   SellerSnapshot   `json:"seller"`
	Customer CustomerSnapshot `json:"customer"`
	// CustomerReference is the customer's own reference, for example an
	// order number, printed as given. Optional.
	CustomerReference string `json:"customer_reference,omitempty"`

	// Corrects names the original invoice of a correction, the root of
	// the chain, nil otherwise. A correction replaces the invoice: its
	// lines are the full corrected lines, never a difference.
	Corrects *DocumentReference `json:"corrects,omitempty"`

	Lines            []Line   `json:"lines"`
	DocumentDiscount Discount `json:"document_discount"`
	Totals           Totals   `json:"totals"`

	// TaxNote is the printed note required under Nr. 8 for a tax exempt
	// supply and under section 34a UStDV for a Kleinunternehmer, frozen
	// as text in the document language. Empty when no note applies.
	TaxNote string `json:"tax_note,omitempty"`
	// PaymentTerms and Notes are free text, frozen as printed.
	PaymentTerms string `json:"payment_terms,omitempty"`
	Notes        string `json:"notes,omitempty"`

	// Imported is set for a historic document brought in by an import. Its lines may be empty, its
	// totals come from the imported data, and Original references the original PDF.
	Imported bool              `json:"imported,omitempty"`
	Original *OriginalDocument `json:"original,omitempty"`
}

// ServicePeriod is a single service date (From equals To) or a period.
type ServicePeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Address is a postal address as printed.
type Address struct {
	Street string `json:"street"`
	// Line2 is an optional second line (c/o, building).
	Line2       string `json:"line2,omitempty"`
	PostalCode  string `json:"postal_code"`
	City        string `json:"city"`
	CountryCode string `json:"country_code"`
}

// SellerSnapshot is the seller profile at issue time.
type SellerSnapshot struct {
	LegalName          string  `json:"legal_name"`
	Address            Address `json:"address"`
	TaxNumber          string  `json:"tax_number,omitempty"`
	VATID              string  `json:"vat_id,omitempty"`
	KleinunternehmerID string  `json:"kleinunternehmer_id,omitempty"`
	BankName           string  `json:"bank_name,omitempty"`
	IBAN               string  `json:"iban,omitempty"`
	BIC                string  `json:"bic,omitempty"`
	Email              string  `json:"email,omitempty"`
	Phone              string  `json:"phone,omitempty"`
	Website            string  `json:"website,omitempty"`
	FooterText         string  `json:"footer_text,omitempty"`
	// LogoSHA256 is the hash of the logo file printed, so a later
	// render proves it uses the same image. Empty without a logo.
	LogoSHA256 string `json:"logo_sha256,omitempty"`
}

// CustomerSnapshot is the customer at issue time.
type CustomerSnapshot struct {
	// ID is the customer's id in solobill, for reference only.
	ID string `json:"id"`
	// Number is the owner's own customer number, optional.
	Number  string  `json:"number,omitempty"`
	Name    string  `json:"name"`
	Address Address `json:"address"`
	VATID   string  `json:"vat_id,omitempty"`
}

// DocumentReference names another issued document.
type DocumentReference struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	IssueDate string `json:"issue_date"`
}

// OriginalDocument references the original PDF of an imported document.
type OriginalDocument struct {
	FileID string `json:"file_id"`
	SHA256 string `json:"sha256"`
}

// Discount is a percentage or an amount, never both. Both nil is no
// discount.
type Discount struct {
	PercentPermyriad *int32 `json:"percent_permyriad,omitempty"`
	AmountCents      *int64 `json:"amount_cents,omitempty"`
}

// Line is one document line with its precomputed figures.
type Line struct {
	Position            int32    `json:"position"`
	Description         string   `json:"description"`
	QuantityThousandths int64    `json:"quantity_thousandths"`
	Unit                string   `json:"unit"`
	UnitPriceCents      int64    `json:"unit_price_cents"`
	VATRatePermyriad    int32    `json:"vat_rate_permyriad"`
	LineDiscount        Discount `json:"line_discount"`
	// The three figures below are money.LineResult's.
	NetAfterLineDiscountCents  int64 `json:"net_after_line_discount_cents"`
	DocumentDiscountShareCents int64 `json:"document_discount_share_cents"`
	NetAfterAllDiscountsCents  int64 `json:"net_after_all_discounts_cents"`
}

// VATBucket is money.VATBucket with stable JSON names.
type VATBucket struct {
	RatePermyriad int32 `json:"rate_permyriad"`
	NetCents      int64 `json:"net_cents"`
	VATCents      int64 `json:"vat_cents"`
}

// Totals is money.Result's document level figures with stable JSON
// names.
type Totals struct {
	NetTotalCents                 int64       `json:"net_total_cents"`
	DocumentDiscountCents         int64       `json:"document_discount_cents"`
	NetAfterDocumentDiscountCents int64       `json:"net_after_document_discount_cents"`
	VAT                           []VATBucket `json:"vat"`
	VATTotalCents                 int64       `json:"vat_total_cents"`
	GrandTotalCents               int64       `json:"grand_total_cents"`
}

// TotalsFromMoney copies the document level figures of a money.Result.
func TotalsFromMoney(r money.Result) Totals {
	buckets := make([]VATBucket, 0, len(r.VAT))
	for _, b := range r.VAT {
		buckets = append(buckets, VATBucket{
			RatePermyriad: int32(b.RatePermyriad),
			NetCents:      int64(b.NetCents),
			VATCents:      int64(b.VATCents),
		})
	}

	return Totals{
		NetTotalCents:                 int64(r.NetTotalCents),
		DocumentDiscountCents:         int64(r.DocumentDiscountCents),
		NetAfterDocumentDiscountCents: int64(r.NetAfterDocumentDiscountCents),
		VAT:                           buckets,
		VATTotalCents:                 int64(r.VATTotalCents),
		GrandTotalCents:               int64(r.GrandTotalCents),
	}
}

// Marshal encodes p as the bytes that are frozen and hashed. It sets
// nothing on p: the caller sets Version.
func Marshal(p FrozenPayloadV3) ([]byte, error) {
	if p.Version == Version2 && p.Subject == "" && p.SellerOwner == "" && p.Cash == nil {
		return MarshalV2(p.FrozenPayloadV2)
	}
	if p.Version != Version3 {
		return nil, fmt.Errorf("docpayload: version %d, want %d", p.Version, Version3)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("docpayload: marshal: %w", err)
	}
	return data, nil
}

// MarshalV2 keeps the original import format.
func MarshalV2(p FrozenPayloadV2) ([]byte, error) {
	if p.Version != Version2 {
		return nil, fmt.Errorf("docpayload: version %d, want %d", p.Version, Version2)
	}

	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("docpayload: marshal: %w", err)
	}

	return data, nil
}

// ErrUnsupportedVersion is returned by Unmarshal for a payload whose
// version this package does not know.
var ErrUnsupportedVersion = errors.New("docpayload: unsupported payload version")

// Unmarshal decodes a stored payload strictly: an unknown field or
// version is an error, never silently dropped. A version 1 payload is
// returned as FromV1 reads it.
func Unmarshal(data []byte) (FrozenPayloadV3, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return FrozenPayloadV3{}, fmt.Errorf("docpayload: read version: %w", err)
	}

	switch head.Version {
	case Version1:
		p, err := decode[FrozenPayloadV1](data)

		return FromV1(p), err
	case Version2:
		p, err := decode[FrozenPayloadV2](data)
		return FrozenPayloadV3{FrozenPayloadV2: p}, err
	case Version3:
		return decode[FrozenPayloadV3](data)
	default:
		return FrozenPayloadV3{}, fmt.Errorf("%w: %d", ErrUnsupportedVersion, head.Version)
	}
}

func decode[T FrozenPayloadV1 | FrozenPayloadV2 | FrozenPayloadV3 | FrozenPayloadV4 | FrozenPayloadV5](data []byte) (T, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var p T
	if err := dec.Decode(&p); err != nil {
		var zero T

		return zero, fmt.Errorf("docpayload: decode: %w", err)
	}

	return p, nil
}

// validDate reports whether s is a DateLayout date.
func validDate(s string) bool {
	_, err := time.Parse(DateLayout, s)

	return err == nil
}

// TemplateCurrent is the template version issuing writes into a payload. internal/pdf keeps every
// version it ever shipped.
const TemplateCurrent = "document-v5"

// TemplateV8 prints every type of document and every version of the payload. A check of a stored
// payload names it and never TemplateCurrent, which moves on.
const TemplateV8 = "document-v8"

// The units of a line. An e-invoice needs their UN/ECE codes.
const (
	UnitPiece     = "piece"
	UnitHour      = "hour"
	UnitDay       = "day"
	UnitMonth     = "month"
	UnitKilometer = "kilometer"
	UnitFlatRate  = "flat_rate"
)

// UnitCodes maps every unit to its UN/ECE code.
var UnitCodes = map[string]string{
	UnitPiece: "C62", UnitHour: "HUR", UnitDay: "DAY", UnitMonth: "MON", UnitKilometer: "KMT", UnitFlatRate: "LS",
}
