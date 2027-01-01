// SPDX-License-Identifier: Elastic-2.0

package docpayload

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
)

// Validate reports every field the payload of an invoice, a correction or a quote lacks or gets
// wrong, as a map from a field path to a reason. An empty map means the payload is complete and
// its totals add up. Issuing refuses to freeze a payload with problems. A missing field has the
// reason Required.
//
// Field paths use the JSON names joined by ".", with "[i]" for an array index:
// "seller.address.city", "lines[1].description".
//
// The rules are section 14 (4) sentence 1 numbers 1 to 8 UStG under the standard regime, and
// section 34a UStDV under the Kleinunternehmer regime. A correction without lines is a
// cancellation: every total is 0. A quote is no invoice: it asks for no tax number and no date of
// supply.
func Validate(p FrozenPayloadV3) map[string]string {
	v := validator{problems: map[string]string{}}

	// A version 1 payload has no other tax case than the domestic one and no e-invoice.
	old := p.Version == Version1 && p.TaxCase == TaxCaseDomestic && len(p.EInvoice.Profiles) == 0
	printed := p.Version == Version3 || p.Version == Version4 || p.Version == Version5
	if !printed && (p.Subject != "" || p.SellerOwner != "" || p.Cash != nil) {
		v.add("version", "new fields require version 3")
	}
	if c := p.Cash; c != nil {
		if p.Type != TypeInvoice || p.DueDate != "" || c.PaidCents != p.Totals.GrandTotalCents || c.PaidCents < 0 {
			v.add("cash", "must settle the invoice in full without a due date")
		}
		v.date("cash.payment_date", c.PaymentDate)
		if c.PaidCents > 0 {
			v.required("cash.account_id", c.AccountID)
		}
	}
	if !printed && p.Version != Version2 && !old {
		v.add("version", fmt.Sprintf("must be %d", Version2))
	}
	if p.Currency != CurrencyEUR {
		v.add("currency", "must be "+CurrencyEUR)
	}
	v.oneOf("type", p.Type, TypeInvoice, TypeCorrection, TypeOffer)
	v.oneOf("language", p.Language, LanguageGerman, LanguageEnglish)
	v.oneOf("vat_regime", p.VATRegime, RegimeStandard, RegimeKleinunternehmer)

	// Number 1: names and addresses of both parties.
	v.required("seller.legal_name", p.Seller.LegalName)
	v.address("seller.address", p.Seller.Address)
	v.required("customer.name", p.Customer.Name)
	v.address("customer.address", p.Customer.Address)

	// Numbers 2, 3 and 4.
	if p.Type != TypeOffer {
		v.taxIdentity(p.FrozenPayloadV1)
	}
	v.date("issue_date", p.IssueDate)
	v.required("number", p.Number)
	if p.Number != "" && p.Type != TypeCorrection {
		if err := numbering.ValidNumber(p.Number); err != nil {
			v.add("number", err.Error())
		}
	}
	if p.NumberValue <= 0 {
		v.add("number_value", "must be positive")
	}
	if p.NumberYear <= 0 {
		v.add("number_year", "must be positive")
	}
	v.required("template_version", p.TemplateVersion)
	v.optionalDate("due_date", p.DueDate)
	v.byType(p.FrozenPayloadV1)

	// Number 6: the date of the supply. Section 34a UStDV does not ask for it, and a quote and a
	// cancellation have none to name.
	cancellation := p.Type == TypeCorrection && len(p.Lines) == 0
	if p.VATRegime == RegimeStandard && p.ServicePeriod == nil && p.Type != TypeOffer && !cancellation {
		v.add("service_period", Required)
	}
	if p.ServicePeriod != nil {
		v.date("service_period.from", p.ServicePeriod.From)
		v.date("service_period.to", p.ServicePeriod.To)
		if p.ServicePeriod.From > p.ServicePeriod.To {
			v.add("service_period", "from must not be after to")
		}
	}

	// Number 5: quantity and kind of every line.
	if len(p.Lines) == 0 && !cancellation {
		v.add("lines", Required)
	}
	for i, l := range p.Lines {
		path := fmt.Sprintf("lines[%d]", i)
		v.required(path+".description", l.Description)
		v.required(path+".unit", l.Unit)
		if l.QuantityThousandths <= 0 {
			v.add(path+".quantity_thousandths", "must be positive")
		}
		if p.VATRegime == RegimeKleinunternehmer && l.VATRatePermyriad != 0 {
			v.add(path+".vat_rate_permyriad", "must be 0 under the Kleinunternehmer regime")
		}
	}

	// Numbers 7 and 8: one VAT total per rate, or the note of the exemption.
	if p.VATRegime == RegimeKleinunternehmer {
		v.required("tax_note", p.TaxNote)
	}
	if p.VATRegime == RegimeStandard && len(p.Lines) > 0 && len(p.Totals.VAT) == 0 {
		v.add("totals.vat", "one bucket per VAT rate is required")
	}

	if cancellation {
		v.nothingCharged(p.FrozenPayloadV1)
	}
	v.recompute(p.FrozenPayloadV1)
	v.taxCase(p.FrozenPayloadV2)

	return v.problems
}

// taxCase checks what the tax case of a document asks for. A quote is no invoice: it asks for no
// VAT ID.
func (v validator) taxCase(p FrozenPayloadV2) {
	v.oneOf("tax_case", p.TaxCase, TaxCases...)
	if p.TaxCase != TaxCaseExempt && p.TaxExemptionReason != "" {
		v.add("tax_exemption_reason", "only a tax-free supply has one")
	}
	if p.TaxCase == TaxCaseDomestic || !slices.Contains(TaxCases, p.TaxCase) {
		return
	}
	if !TaxCaseAllowed(p.VATRegime, p.TaxCase) {
		v.add("tax_case", "not a case of the VAT regime "+p.VATRegime)
	}
	for i, l := range p.Lines {
		if l.VATRatePermyriad != 0 {
			v.add(fmt.Sprintf("lines[%d].vat_rate_permyriad", i), "must be 0 in this tax case")
		}
	}
	v.required("tax_note", p.TaxNote)

	country := p.Customer.Address.CountryCode
	switch p.TaxCase {
	case TaxCaseReverseCharge:
		if country != "DE" {
			v.add("customer.address.country_code", "reverse charge of section 13b UStG is for a customer in Germany")
		}
	case TaxCaseEUService:
		if country == "DE" || !InEU(country) {
			v.add("customer.address.country_code", "must be another member state of the EU")
		}
		if p.Type != TypeOffer {
			v.required("seller.vat_id", p.Seller.VATID)
			v.required("customer.vat_id", p.Customer.VATID)
		}
	case TaxCaseThirdCountryService:
		if InEU(country) {
			v.add("customer.address.country_code", "must be a country outside the EU")
		}
	case TaxCaseExempt:
		v.required("tax_exemption_reason", p.TaxExemptionReason)
	}
}

// byType checks the fields that belong to one type of document.
func (v validator) byType(p FrozenPayloadV1) {
	if p.Type != TypeCorrection {
		if p.Corrects != nil {
			v.add("corrects", "only a correction names another document")
		}
		if p.CorrectionSeq != 0 {
			v.add("correction_seq", "only a correction has one")
		}
	}
	if p.Type != TypeOffer && p.ValidUntil != "" {
		v.add("valid_until", "only a quote has one")
	}

	switch p.Type {
	case TypeCorrection:
		v.correction(p)
	case TypeOffer:
		v.offer(p)
	}
}

func (v validator) correction(p FrozenPayloadV1) {
	var original DocumentReference
	if p.Corrects != nil {
		original = *p.Corrects
	}
	v.required("corrects.id", original.ID)
	v.required("corrects.number", original.Number)
	if original.IssueDate == "" {
		v.add("corrects.issue_date", Required)
	} else {
		v.date("corrects.issue_date", original.IssueDate)
	}
	if p.CorrectionSeq < 1 || p.CorrectionSeq > numbering.MaxCorrectionSeq {
		v.add("correction_seq", fmt.Sprintf("must be 1 to %d", numbering.MaxCorrectionSeq))

		return
	}
	if p.Number != "" && original.Number != "" {
		if err := numbering.ValidCorrection(p.Number, original.Number, p.CorrectionSeq); err != nil {
			v.add("number", err.Error())
		}
	}
}

func (v validator) offer(p FrozenPayloadV1) {
	switch {
	case p.ValidUntil == "":
		v.add("valid_until", Required)
	case !validDate(p.ValidUntil):
		v.date("valid_until", p.ValidUntil)
	case p.ValidUntil < p.IssueDate:
		v.add("valid_until", "must not be before the issue date")
	}
	if p.ServicePeriod != nil {
		v.add("service_period", "a quote has none")
	}
	if p.DueDate != "" {
		v.add("due_date", "a quote has none")
	}
	if p.PaymentTerms != "" {
		v.add("payment_terms", "a quote has none")
	}
}

// nothingCharged checks a cancellation: it has no lines, so nothing remains to charge.
func (v validator) nothingCharged(p FrozenPayloadV1) {
	t := p.Totals
	v.equal("totals.net_total_cents", t.NetTotalCents, 0)
	v.equal("totals.document_discount_cents", t.DocumentDiscountCents, 0)
	v.equal("totals.net_after_document_discount_cents", t.NetAfterDocumentDiscountCents, 0)
	v.equal("totals.vat_total_cents", t.VATTotalCents, 0)
	v.equal("totals.grand_total_cents", t.GrandTotalCents, 0)
	if len(t.VAT) > 0 {
		v.add("totals.vat", "a cancellation has no VAT")
	}
	if p.DocumentDiscount.PercentPermyriad != nil || p.DocumentDiscount.AmountCents != nil {
		v.add("document_discount", "a cancellation has no discount")
	}
}

// Required is the reason of a field that is missing.
const Required = "required"

// SortedPaths returns the keys of a Validate result in a stable order,
// for messages and tests.
func SortedPaths(problems map[string]string) []string {
	paths := make([]string, 0, len(problems))
	for k := range problems {
		paths = append(paths, k)
	}
	sort.Strings(paths)

	return paths
}

type validator struct {
	problems map[string]string
}

func (v validator) add(path, reason string) {
	if _, ok := v.problems[path]; !ok {
		v.problems[path] = reason
	}
}

func (v validator) required(path, value string) {
	if blank(value) {
		v.add(path, Required)
	}
}

// blank reports whether a field holds nothing that would be printed.
func blank(value string) bool { return strings.TrimSpace(value) == "" }

func (v validator) oneOf(path, value string, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v.add(path, fmt.Sprintf("must be one of %v", allowed))
}

func (v validator) date(path, value string) {
	if !validDate(value) {
		v.add(path, "must be a date in the form YYYY-MM-DD")
	}
}

func (v validator) optionalDate(path, value string) {
	if value != "" {
		v.date(path, value)
	}
}

func (v validator) address(path string, a Address) {
	v.required(path+".street", a.Street)
	v.required(path+".postal_code", a.PostalCode)
	v.required(path+".city", a.City)
	v.required(path+".country_code", a.CountryCode)
}

// taxIdentity checks Nr. 2: the Steuernummer or the USt-IdNr, and for a
// Kleinunternehmer also the Kleinunternehmer-Identifikationsnummer.
func (v validator) taxIdentity(p FrozenPayloadV1) {
	s := p.Seller
	if !blank(s.TaxNumber) || !blank(s.VATID) {
		return
	}
	if p.VATRegime == RegimeKleinunternehmer && !blank(s.KleinunternehmerID) {
		return
	}
	v.add("seller.tax_number", "a Steuernummer or USt-IdNr is required")
}

// recompute runs internal/money over the payload's own inputs and
// compares every frozen figure with the result, so a payload can never
// carry figures its lines do not produce.
func (v validator) recompute(p FrozenPayloadV1) {
	if len(p.Lines) == 0 {
		return
	}
	regime := money.VATRegime(p.VATRegime)
	if regime != money.VATRegimeStandard && regime != money.VATRegimeKleinunternehmer {
		return
	}

	in := make([]money.Line, len(p.Lines))
	for i, l := range p.Lines {
		in[i] = money.Line{
			QuantityThousandths: money.Thousandths(l.QuantityThousandths),
			UnitPriceCents:      money.Cents(l.UnitPriceCents),
			VATRatePermyriad:    money.Permyriad(l.VATRatePermyriad),
			Discount:            moneyDiscount(l.LineDiscount),
		}
	}
	res, err := money.Calculate(in, moneyDiscount(p.DocumentDiscount), regime)
	if err != nil {
		v.add("lines", "the lines cannot be calculated: "+err.Error())

		return
	}

	for i, r := range res.Lines {
		l := p.Lines[i]
		path := fmt.Sprintf("lines[%d].", i)
		v.equal(path+"net_after_line_discount_cents", l.NetAfterLineDiscountCents, int64(r.NetAfterLineDiscountCents))
		v.equal(path+"document_discount_share_cents", l.DocumentDiscountShareCents, int64(r.DocumentDiscountShareCents))
		v.equal(path+"net_after_all_discounts_cents", l.NetAfterAllDiscountsCents, int64(r.NetAfterAllDiscountsCents))
	}

	want := TotalsFromMoney(res)
	got := p.Totals
	v.equal("totals.net_total_cents", got.NetTotalCents, want.NetTotalCents)
	v.equal("totals.document_discount_cents", got.DocumentDiscountCents, want.DocumentDiscountCents)
	v.equal("totals.net_after_document_discount_cents", got.NetAfterDocumentDiscountCents, want.NetAfterDocumentDiscountCents)
	v.equal("totals.vat_total_cents", got.VATTotalCents, want.VATTotalCents)
	v.equal("totals.grand_total_cents", got.GrandTotalCents, want.GrandTotalCents)
	if len(got.VAT) != len(want.VAT) {
		v.add("totals.vat", fmt.Sprintf("must have %d buckets, one per rate", len(want.VAT)))

		return
	}
	for i := range want.VAT {
		path := fmt.Sprintf("totals.vat[%d].", i)
		v.equal(path+"rate_permyriad", int64(got.VAT[i].RatePermyriad), int64(want.VAT[i].RatePermyriad))
		v.equal(path+"net_cents", got.VAT[i].NetCents, want.VAT[i].NetCents)
		v.equal(path+"vat_cents", got.VAT[i].VATCents, want.VAT[i].VATCents)
	}
}

func (v validator) equal(path string, got, want int64) {
	if got != want {
		v.add(path, fmt.Sprintf("must be %d as internal/money computes it", want))
	}
}

func moneyDiscount(d Discount) money.Discount {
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
