// SPDX-License-Identifier: Elastic-2.0

package docpayload

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"

	"github.com/ostendorf-cloud/solobill/internal/numbering"
)

// The VAT rates an imported document can have.
var importedRates = []int32{0, 700, 1900}

// ValidateImported is Validate for an imported document, whose original PDF is the authority: it
// has no lines and no seller, and its totals are the printed ones, which are not recomputed. A
// correction keeps its own old number.
func ValidateImported(p FrozenPayloadV2) map[string]string {
	v := validator{problems: map[string]string{}}
	if p.Version != Version2 {
		v.add("version", fmt.Sprintf("must be %d", Version2))
	}
	if p.Currency != CurrencyEUR {
		v.add("currency", "must be "+CurrencyEUR)
	}
	v.oneOf("type", p.Type, TypeInvoice, TypeCorrection, TypeOffer)
	v.oneOf("language", p.Language, LanguageGerman, LanguageEnglish)
	v.oneOf("vat_regime", p.VATRegime, RegimeStandard, RegimeKleinunternehmer)
	v.oneOf("tax_case", p.TaxCase, TaxCases...)
	validRegime := p.VATRegime == RegimeStandard || p.VATRegime == RegimeKleinunternehmer
	if validRegime && slices.Contains(TaxCases, p.TaxCase) && !TaxCaseAllowed(p.VATRegime, p.TaxCase) {
		v.add("tax_case", "not a case of the VAT regime "+p.VATRegime)
	}
	if err := numbering.ValidNumber(p.Number); err != nil {
		v.add("number", err.Error())
	}
	if p.NumberValue <= 0 {
		v.add("number_value", "must be positive")
	}
	if p.NumberYear <= 0 {
		v.add("number_year", "must be positive")
	}
	v.date("issue_date", p.IssueDate)
	v.optionalDate("due_date", p.DueDate)
	if s := p.ServicePeriod; s != nil {
		v.date("service_period.from", s.From)
		v.date("service_period.to", s.To)
		if s.From > s.To {
			v.add("service_period", "from must not be after to")
		}
	}
	v.required("customer.name", p.Customer.Name)
	v.importedCorrection(p.FrozenPayloadV1)
	if p.Type == TypeOffer {
		v.offer(p.FrozenPayloadV1)
	} else if p.ValidUntil != "" {
		v.add("valid_until", "only a quote has one")
	}

	if len(p.Lines) != 0 {
		v.add("lines", "an imported document has none")
	}
	if !reflect.DeepEqual(p.Seller, SellerSnapshot{}) {
		v.add("seller", "an imported document holds none")
	}
	if p.TemplateVersion != "" {
		v.add("template_version", "an imported document has none")
	}
	if !p.Imported {
		v.add("imported", Required)
	}
	if o := p.Original; o == nil || o.FileID == "" {
		v.add("original", Required)
	} else if sum, err := hex.DecodeString(o.SHA256); err != nil || len(sum) != sha256.Size {
		v.add("original.sha256", "must be a SHA-256")
	}
	v.importedTotals(p)
	return v.problems
}

func (v validator) importedCorrection(p FrozenPayloadV1) {
	if p.Type != TypeCorrection {
		if p.Corrects != nil {
			v.add("corrects", "only a correction names another document")
		}
		if p.CorrectionSeq != 0 {
			v.add("correction_seq", "only a correction has one")
		}
		return
	}
	var original DocumentReference
	if p.Corrects != nil {
		original = *p.Corrects
	}
	v.required("corrects.id", original.ID)
	v.required("corrects.number", original.Number)
	v.date("corrects.issue_date", original.IssueDate)
	if p.CorrectionSeq < 1 || p.CorrectionSeq > numbering.MaxCorrectionSeq {
		v.add("correction_seq", fmt.Sprintf("must be 1 to %d", numbering.MaxCorrectionSeq))
	}
}

// importedTotals checks that the printed totals add up, with one bucket per rate in the order of
// internal/money.
func (v validator) importedTotals(p FrozenPayloadV2) {
	t := p.Totals
	var net, vat int64
	for i, b := range t.VAT {
		path := fmt.Sprintf("totals.vat[%d].", i)
		if !slices.Contains(importedRates, b.RatePermyriad) {
			v.add(path+"rate_permyriad", "not a rate")
		}
		if i > 0 && b.RatePermyriad <= t.VAT[i-1].RatePermyriad {
			v.add("totals.vat", "one bucket per rate, the lowest first")
		}
		if b.RatePermyriad != 0 && (p.VATRegime == RegimeKleinunternehmer || p.TaxCase != TaxCaseDomestic) {
			v.add(path+"rate_permyriad", "must be 0")
		}
		if b.NetCents < 0 || b.VATCents < 0 || (b.RatePermyriad == 0 && b.VATCents != 0) {
			v.add(path+"vat_cents", "not an amount of the rate")
		}
		net, vat = net+b.NetCents, vat+b.VATCents
	}
	if t.NetTotalCents != net || t.NetAfterDocumentDiscountCents != net || t.DocumentDiscountCents != 0 {
		v.add("totals.net_total_cents", "does not add up")
	}
	if t.VATTotalCents != vat {
		v.add("totals.vat_total_cents", "does not add up")
	}
	if t.GrandTotalCents != net+vat {
		v.add("totals.grand_total_cents", "does not add up")
	}
}
