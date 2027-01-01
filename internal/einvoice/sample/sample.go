// SPDX-License-Identifier: Elastic-2.0

// Package sample holds made up payloads that show every kind of e-invoice solobill writes. The
// golden tests of internal/einvoice read them, and the check e-invoice gives them to the public
// validators.
package sample

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
)

// Sample is a payload with its name.
type Sample struct {
	Name    string
	Payload docpayload.FrozenPayloadV3
	// Logo is the image the payload names, nil without one.
	Logo []byte
	// Introduction is the text above the lines, empty without one.
	Introduction string
}

// Document is the payload with its introduction.
func (s Sample) Document() docpayload.FrozenPayloadV5 {
	p := docpayload.Current(s.Payload)
	p.Introduction = s.Introduction
	return p
}

// The rates of the samples.
const (
	full    = 1900
	reduced = 700
)

var notes = map[string]string{
	docpayload.TaxCaseReverseCharge:       "Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG).",
	docpayload.TaxCaseEUService:           "Steuerschuldnerschaft des Leistungsempfängers.",
	docpayload.TaxCaseThirdCountryService: "Nicht im Inland steuerbare Leistung (§ 3a Abs. 2 UStG).",
	docpayload.TaxCaseExempt:              "Steuerfrei nach § 4 Nr. 21 UStG.",
}

const smallBusinessNote = "Gemäß § 19 UStG wird keine Umsatzsteuer berechnet."

// Base is an invoice with everything an XRechnung asks for.
func Base() docpayload.FrozenPayloadV3 {
	p := docpayload.FrozenPayloadV3{FrozenPayloadV2: docpayload.FrozenPayloadV2{
		FrozenPayloadV1: docpayload.FrozenPayloadV1{
			Version: docpayload.Version3, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman,
			VATRegime: docpayload.RegimeStandard, TemplateVersion: docpayload.TemplateCurrent, Currency: docpayload.CurrencyEUR,
			Number: "RE-20260001", NumberValue: 1, NumberYear: 2026, IssueDate: "2026-03-02", DueDate: "2026-03-16",
			ServicePeriod:     &docpayload.ServicePeriod{From: "2026-02-27", To: "2026-02-27"},
			CustomerReference: "PO-7",
			Seller: docpayload.SellerSnapshot{
				LegalName: "Erika Beispiel Design", Email: "erika@example.com", Phone: "+49 30 1234567",
				Address:   docpayload.Address{Street: "Ring 1", PostalCode: "10115", City: "Berlin", CountryCode: "DE"},
				TaxNumber: "11/222/33333", VATID: "DE123456789", IBAN: "DE02 1203 0000 0000 2020 51",
			},
			Customer: docpayload.CustomerSnapshot{
				Name: "Muster GmbH", VATID: "DE987654321",
				Address: docpayload.Address{Street: "Weg 2", PostalCode: "20095", City: "Hamburg", CountryCode: "DE"},
			},
			PaymentTerms: "Zahlbar ohne Abzug.", Notes: "Vielen Dank.",
		},
		TaxCase: docpayload.TaxCaseDomestic,
		EInvoice: docpayload.EInvoice{
			Profiles:       []string{docpayload.ProfileZUGFeRD, docpayload.ProfileXRechnung},
			BuyerReference: "04011000-1234512345-06", SellerContact: "Erika Beispiel",
		},
	}}
	p.EInvoice.SellerAddress, p.EInvoice.BuyerAddress = einvoice.Addresses(p.Seller.Email, p.EInvoice.BuyerReference, "buyer@example.com")
	return Calculate(p, []docpayload.Line{
		line("Beratung\nWorkshop und Protokoll", 2500, "hour", 9000, full),
		line("Buch", 3000, "piece", 1999, reduced),
	}, docpayload.Discount{})
}

func line(description string, quantity int64, unit string, price int64, rate int32) docpayload.Line {
	return docpayload.Line{Description: description, QuantityThousandths: quantity, Unit: unit, UnitPriceCents: price, VATRatePermyriad: rate}
}

// Calculate fills in the figures of the lines and the totals.
func Calculate(p docpayload.FrozenPayloadV3, lines []docpayload.Line, discount docpayload.Discount) docpayload.FrozenPayloadV3 {
	in := make([]money.Line, len(lines))
	for i, l := range lines {
		in[i] = money.Line{
			QuantityThousandths: money.Thousandths(l.QuantityThousandths), UnitPriceCents: money.Cents(l.UnitPriceCents),
			VATRatePermyriad: money.Permyriad(l.VATRatePermyriad), Discount: convert(l.LineDiscount),
		}
	}
	res, err := money.Calculate(in, convert(discount), money.VATRegime(p.VATRegime))
	if err != nil {
		panic(err) // The samples are fixed: a failure is a mistake in this file.
	}
	out := make([]docpayload.Line, len(lines))
	for i, l := range lines {
		l.Position = int32(i) + 1 //nolint:gosec // A few lines.
		l.NetAfterLineDiscountCents = int64(res.Lines[i].NetAfterLineDiscountCents)
		l.DocumentDiscountShareCents = int64(res.Lines[i].DocumentDiscountShareCents)
		l.NetAfterAllDiscountsCents = int64(res.Lines[i].NetAfterAllDiscountsCents)
		out[i] = l
	}
	p.Lines, p.DocumentDiscount, p.Totals = out, discount, docpayload.TotalsFromMoney(res)
	return p
}

func convert(d docpayload.Discount) money.Discount {
	var out money.Discount
	if d.PercentPermyriad != nil {
		v := money.Permyriad(*d.PercentPermyriad)
		out.PercentPermyriad = &v
	}
	if d.AmountCents != nil {
		v := money.Cents(*d.AmountCents)
		out.AmountCents = &v
	}
	return out
}

// inCase turns the base into a tax case with its customer.
func inCase(taxCase string) docpayload.FrozenPayloadV3 {
	p := Base()
	p.TaxCase, p.TaxNote = taxCase, notes[taxCase]
	switch taxCase {
	case docpayload.TaxCaseEUService:
		p.Customer = docpayload.CustomerSnapshot{
			Name: "Atelier Lumière SARL", VATID: "FR12345678901",
			Address: docpayload.Address{Street: "Rue 3", PostalCode: "75001", City: "Paris", CountryCode: "FR"},
		}
	case docpayload.TaxCaseThirdCountryService:
		p.Customer = docpayload.CustomerSnapshot{
			Name: "Example Ltd", VATID: "GB123456789",
			Address: docpayload.Address{Street: "High Street 4", PostalCode: "EC1A", City: "London", CountryCode: "GB"},
		}
	case docpayload.TaxCaseExempt:
		p.TaxExemptionReason = notes[taxCase]
	}
	return Calculate(p, []docpayload.Line{line("Beratung", 2000, "hour", 9000, 0)}, docpayload.Discount{})
}

func smallBusiness() docpayload.FrozenPayloadV3 {
	p := Base()
	p.VATRegime, p.TaxNote, p.Seller.VATID = docpayload.RegimeKleinunternehmer, smallBusinessNote, ""
	p.ServicePeriod = nil
	return Calculate(p, []docpayload.Line{line("Gestaltung", 1000, "flat_rate", 50000, 0)}, docpayload.Discount{})
}

func corrects(p docpayload.FrozenPayloadV3) docpayload.FrozenPayloadV3 {
	p.Type, p.CorrectionSeq, p.Number = docpayload.TypeCorrection, 1, p.Number+"-1"
	p.Corrects = &docpayload.DocumentReference{ID: "0192f0a0-0000-7000-8000-000000000001", Number: "RE-20260001", IssueDate: "2026-03-02"}
	return p
}

func cancels(p docpayload.FrozenPayloadV3) docpayload.FrozenPayloadV3 {
	p = corrects(p)
	p.DueDate, p.PaymentTerms = "", ""
	p.Lines, p.DocumentDiscount = []docpayload.Line{}, docpayload.Discount{}
	p.Totals = docpayload.Totals{VAT: []docpayload.VATBucket{}}
	return p
}

// All returns every sample. logo is a PNG for the sample that prints one.
func All(logo []byte) []Sample {
	percent, amount := int32(1000), int64(2500)
	discounted := func(d docpayload.Discount) docpayload.FrozenPayloadV3 {
		p := Base()
		first := line("Beratung", 2500, "hour", 9999, full)
		first.LineDiscount = docpayload.Discount{PercentPermyriad: &percent}
		return Calculate(p, []docpayload.Line{first, line("Buch", 3000, "piece", 1999, reduced)}, d)
	}
	period := Base()
	period.ServicePeriod = &docpayload.ServicePeriod{From: "2026-02-01", To: "2026-02-28"}
	// Its last line ends without a line break, as a form sends it.
	period.PaymentTerms = "Zahlbar in 14 Tagen.\n#SKONTO#TAGE=7#PROZENT=2.00#"
	texts := Base()
	texts.Customer.Name = "Müller & Söhne <Holding>"
	texts.Notes = "Grüße & <viel> Erfolg\nZweite Zeile"
	noVATID := Base()
	noVATID.Seller.VATID = ""
	sum := sha256.Sum256(logo)
	withLogo := Base()
	withLogo.Seller.LogoSHA256 = hex.EncodeToString(sum[:])

	cash := Base()
	cash.Subject = "Workshop"
	cash.DueDate = ""
	cash.PaymentTerms = "Bereits bar erhalten."
	cash.Cash = &docpayload.CashSettlement{PaidCents: cash.Totals.GrandTotalCents, PaymentDate: cash.IssueDate, AccountID: "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e"}
	noBank := cash
	noBank.Seller.IBAN = ""
	introduced := texts
	introduced.Version, introduced.TemplateVersion = docpayload.Version5, docpayload.IntroductionTemplate
	introduced.Subject = "Workshop"
	return []Sample{
		{Name: "cash", Payload: cash},
		{Name: "cash-no-bank", Payload: noBank},
		{Name: "standard", Payload: Base()},
		{Name: "discount-amount", Payload: discounted(docpayload.Discount{AmountCents: &amount})},
		{Name: "discount-percent", Payload: discounted(docpayload.Discount{PercentPermyriad: &percent})},
		{Name: "small-business", Payload: smallBusiness()},
		{Name: "reverse-charge", Payload: inCase(docpayload.TaxCaseReverseCharge)},
		{Name: "eu-service", Payload: inCase(docpayload.TaxCaseEUService)},
		{Name: "third-country-service", Payload: inCase(docpayload.TaxCaseThirdCountryService)},
		{Name: "exempt", Payload: inCase(docpayload.TaxCaseExempt)},
		{Name: "correction", Payload: corrects(Base())},
		{Name: "cancellation-standard", Payload: cancels(Base())},
		{Name: "cancellation-exempt", Payload: cancels(inCase(docpayload.TaxCaseExempt))},
		{Name: "cancellation-reverse-charge", Payload: cancels(inCase(docpayload.TaxCaseReverseCharge))},
		{Name: "cancellation-outside-scope", Payload: cancels(inCase(docpayload.TaxCaseThirdCountryService))},
		{Name: "service-period", Payload: period},
		{Name: "special-characters", Payload: texts},
		{Name: "no-vat-id", Payload: noVATID},
		{Name: "introduction", Payload: introduced, Introduction: "Vielen Dank für den <Auftrag> & das Vertrauen.\nIch berechne:"},
		{Name: "logo", Payload: withLogo, Logo: logo},
	}
}

// WithoutIBAN is an XRechnung that the validator must refuse with BR-DE-1.
func WithoutIBAN() docpayload.FrozenPayloadV3 {
	p := Base()
	p.Seller.IBAN = ""
	return p
}
