// SPDX-License-Identifier: Elastic-2.0

package docpayload

import (
	"slices"
	"time"
)

// Version2 is the value of FrozenPayloadV2.Version.
const Version2 = 2

// The tax cases of a document, one per document. TaxCaseDomestic is the case of every version 1
// payload: 19 %, 7 % or the note of section 19 UStG.
const (
	TaxCaseDomestic            = "domestic"
	TaxCaseReverseCharge       = "reverse_charge"
	TaxCaseEUService           = "eu_service"
	TaxCaseThirdCountryService = "third_country_service"
	TaxCaseExempt              = "exempt"
)

// The e-invoice formats.
const (
	ProfileZUGFeRD   = "zugferd"
	ProfileXRechnung = "xrechnung"
)

// The schemes of an electronic address, from the code list EAS.
const (
	SchemeEmail     = "EM"
	SchemeLeitwegID = "0204"
)

// TaxCases are the known tax cases.
var TaxCases = []string{TaxCaseDomestic, TaxCaseReverseCharge, TaxCaseEUService, TaxCaseThirdCountryService, TaxCaseExempt}

// euStates are the member states of the European Union by their ISO 3166-1 code.
var euStates = []string{
	"AT", "BE", "BG", "CY", "CZ", "DE", "DK", "EE", "ES", "FI", "FR", "GR", "HR", "HU", "IE", "IT", "LT", "LU", "LV",
	"MT", "NL", "PL", "PT", "RO", "SE", "SI", "SK",
}

// InEU reports whether the country is a member state of the European Union.
func InEU(country string) bool { return slices.Contains(euStates, country) }

// TaxCaseAllowed reports whether a VAT regime knows the tax case. A Kleinunternehmer has no reverse
// charge at home and no other exemption than the one of section 19 UStG.
func TaxCaseAllowed(regime, taxCase string) bool {
	switch taxCase {
	case TaxCaseDomestic, TaxCaseEUService, TaxCaseThirdCountryService:
		return true
	case TaxCaseReverseCharge, TaxCaseExempt:
		return regime == RegimeStandard
	}
	return false
}

// FrozenPayloadV2 is version 2 of the frozen payload: version 1 with the tax case and the data of
// the e-invoice. Its shape never changes.
type FrozenPayloadV2 struct {
	FrozenPayloadV1
	// TaxCase is one of TaxCases.
	TaxCase string `json:"tax_case"`
	// TaxExemptionReason is the reason of TaxCaseExempt as entered.
	TaxExemptionReason string   `json:"tax_exemption_reason,omitempty"`
	EInvoice           EInvoice `json:"e_invoice"`
}

// EInvoice is what an e-invoice holds and a plain invoice does not.
type EInvoice struct {
	// Profiles are the formats the document was issued in, fixed at issue.
	Profiles       []string          `json:"profiles,omitempty"`
	BuyerReference string            `json:"buyer_reference,omitempty"`
	SellerContact  string            `json:"seller_contact,omitempty"`
	SellerAddress  ElectronicAddress `json:"seller_address"`
	BuyerAddress   ElectronicAddress `json:"buyer_address"`
}

// ElectronicAddress is an address an invoice can be sent to, with its scheme.
type ElectronicAddress struct {
	Scheme  string `json:"scheme,omitempty"`
	Address string `json:"address,omitempty"`
}

// Has reports whether the document was issued in the format.
func (e EInvoice) Has(profile string) bool { return slices.Contains(e.Profiles, profile) }

// FromV1 reads a version 1 payload as version 2: a domestic document that is no e-invoice. Its
// Version stays 1.
func FromV1(p FrozenPayloadV1) FrozenPayloadV3 {
	return FrozenPayloadV3{FrozenPayloadV2: FrozenPayloadV2{FrozenPayloadV1: p, TaxCase: TaxCaseDomestic}}
}

// Cancellation reports whether the document cancels an invoice: a correction without lines.
func (p FrozenPayloadV2) Cancellation() bool { return p.Type == TypeCorrection && len(p.Lines) == 0 }

var monthsEnglish = [...]string{
	"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November",
	"December",
}

// PrintedDate is a date of a payload as a document in the language prints it: "05.12.2026" in
// German, "5 December 2026" with no-break spaces in English. An unparsable date is returned as it
// is, so that a renderer never hides what the payload holds.
func PrintedDate(s, lang string) string {
	t, err := time.Parse(DateLayout, s)
	if err != nil {
		return s
	}
	if lang == LanguageGerman {
		return t.Format("02.01.2006")
	}
	return t.Format("2") + "\u00a0" + monthsEnglish[t.Month()-1] + "\u00a0" + t.Format("2006")
}

// cancellationSentences name the canceled invoice: its number, then its date.
var cancellationSentences = map[string]string{
	LanguageGerman:  "Die Rechnung %s vom %s wird vollständig storniert.",
	LanguageEnglish: "Invoice %s of %s is canceled in full.",
}

// CancellationSentence is the sentence of a cancellation in a language, with a %s for the number
// and one for the date of the invoice.
func CancellationSentence(lang string) string { return cancellationSentences[lang] }
