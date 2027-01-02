// SPDX-License-Identifier: Elastic-2.0

// Package einvoice writes the e-invoice of a frozen payload as CII, the XML of ZUGFeRD and of
// XRechnung, and reads the e-invoices that come in.
//
// Every figure of a written e-invoice is taken from the payload: nothing is calculated again but
// what a discount took off, which the payload does not hold as an amount.
package einvoice

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	lib "github.com/speedata/einvoice"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/money"
)

// The categories of VAT from the code list UNTDID 5305, and the codes of an exemption.
const (
	categoryStandard   = "S"
	categoryExempt     = "E"
	categoryReverse    = "AE"
	categoryIntraEU    = "K"
	categoryOutside    = "O"
	codeReverseCharge  = "VATEX-EU-AE"
	codeOutsideScope   = "VATEX-EU-O"
	codeDiscountReason = "95"
	codeCreditTransfer = 58
	unitOne            = "C62"
	standardRate       = 1900
)

var discountReason = map[string]string{docpayload.LanguageGerman: "Rabatt", docpayload.LanguageEnglish: "Discount"}

// Specification is the identifier of the specification (BT-24) a profile is written for.
func Specification(profile string) string {
	if profile == docpayload.ProfileXRechnung {
		return string(lib.SpecXRechnung30)
	}
	return string(lib.SpecEN16931)
}

// Write returns the CII of a payload without an introduction in a profile.
func Write(p docpayload.FrozenPayloadV3, profile string) ([]byte, error) {
	return WriteDocument(docpayload.Current(p), profile)
}

// WriteDocument returns the CII of a payload in a profile. It refuses one that lost its introduction.
func WriteDocument(p docpayload.FrozenPayloadV5, profile string) ([]byte, error) {
	if err := p.CheckVersion(); err != nil {
		return nil, fmt.Errorf("einvoice: %w", err)
	}
	inv, err := build(p.FrozenPayloadV3, p.Introduction, profile)
	if err != nil {
		return nil, err
	}
	// The library writes no declaration.
	buf := bytes.NewBufferString(xml.Header)
	if err := inv.Write(buf); err != nil {
		return nil, fmt.Errorf("einvoice: write the XML: %w", err)
	}
	return buf.Bytes(), nil
}

// category is the VAT category of a document and the code of its exemption. A document has one tax
// case, so every part of it has the same category.
func category(p docpayload.FrozenPayloadV3) (string, string) {
	switch p.TaxCase {
	case docpayload.TaxCaseReverseCharge, docpayload.TaxCaseEUService:
		return categoryReverse, codeReverseCharge
	case docpayload.TaxCaseThirdCountryService:
		return categoryOutside, codeOutsideScope
	case docpayload.TaxCaseExempt:
		return categoryExempt, ""
	}
	if p.VATRegime == docpayload.RegimeKleinunternehmer {
		return categoryExempt, ""
	}
	return categoryStandard, ""
}

// cents is an amount in cents as the library wants it.
func cents(c int64) decimal.Decimal { return decimal.New(c, -2) }

// permyriad is a rate as a percentage.
func permyriad(r int32) decimal.Decimal { return decimal.New(int64(r), -2) }

func day(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(docpayload.DateLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("einvoice: read a date: %w", err)
	}
	return t, nil
}

func address(a docpayload.Address) *lib.PostalAddress {
	return &lib.PostalAddress{Line1: a.Street, Line2: a.Line2, PostcodeCode: a.PostalCode, City: a.City, CountryID: a.CountryCode}
}

func build(p docpayload.FrozenPayloadV3, introduction, profile string) (*lib.Invoice, error) {
	issued, err := day(p.IssueDate)
	if err != nil {
		return nil, err
	}
	code, exemption := category(p)
	inv := &lib.Invoice{
		SchemaType:          lib.CII,
		InvoiceNumber:       p.Number,
		InvoiceTypeCode:     lib.DocumentCommercialInvoice,
		InvoiceDate:         issued,
		InvoiceCurrencyCode: p.Currency,
		TaxTotalCurrency:    p.Currency,
		BuyerReference:      p.EInvoice.BuyerReference,
		Seller:              seller(p, code),
		Buyer:               buyer(p, code),

		BuyerOrderReferencedDocument:               p.CustomerReference,
		GuidelineSpecifiedDocumentContextParameter: lib.SpecificationID(Specification(profile)),
	}
	if profile == docpayload.ProfileXRechnung {
		inv.BPSpecifiedDocumentContextParameter = lib.BPPEPPOLBilling01
	}
	if c := p.Corrects; c != nil {
		original, err := day(c.IssueDate)
		if err != nil {
			return nil, err
		}
		inv.InvoiceTypeCode = lib.DocumentCorrectedInvoice
		inv.InvoiceReferencedDocument = []lib.ReferencedDocument{{ID: c.Number, Date: original}}
	}
	if p.Subject != "" {
		inv.Notes = append(inv.Notes, lib.Note{Text: p.Subject})
	}
	if introduction != "" {
		inv.Notes = append(inv.Notes, lib.Note{Text: introduction})
	}
	if p.Notes != "" {
		inv.Notes = append(inv.Notes, lib.Note{Text: p.Notes})
	}
	if err := supplied(inv, p); err != nil {
		return nil, err
	}
	if p.Cash != nil {
		inv.PaymentMeans = []lib.PaymentMeans{{TypeCode: 10}}
	} else if iban := strings.ReplaceAll(p.Seller.IBAN, " ", ""); iban != "" {
		inv.PaymentMeans = []lib.PaymentMeans{{TypeCode: codeCreditTransfer, PayeePartyCreditorFinancialAccountIBAN: iban}}
	}
	due, err := day(p.DueDate)
	if err != nil {
		return nil, err
	}
	if p.PaymentTerms != "" || !due.IsZero() {
		inv.SpecifiedTradePaymentTerms = []lib.SpecifiedTradePaymentTerms{{Description: paymentTerms(p.PaymentTerms), DueDate: due}}
	}

	tax := func(rate int32, basis, vat int64) lib.TradeTax {
		t := lib.TradeTax{
			TypeCode: "VAT", CategoryCode: code, ExemptionReasonCode: exemption, Percent: permyriad(rate),
			BasisAmount: cents(basis), CalculatedAmount: cents(vat),
		}
		if code != categoryStandard {
			t.ExemptionReason = p.TaxNote
		}
		return t
	}
	line := func(n int, name, description, unit string, quantity, price, net decimal.Decimal, rate int32) lib.InvoiceLine {
		return lib.InvoiceLine{
			LineID: fmt.Sprint(n), ItemName: name, Description: description, BilledQuantity: quantity, BilledQuantityUnit: unit,
			NetPrice: price, Total: net, TaxTypeCode: "VAT", TaxCategoryCode: code, TaxRateApplicablePercent: permyriad(rate),
		}
	}

	if p.Cancellation() {
		var rate int32
		if code == categoryStandard {
			rate = standardRate
		}
		original := p.Corrects
		sentence := fmt.Sprintf(docpayload.CancellationSentence(p.Language), original.Number,
			docpayload.PrintedDate(original.IssueDate, p.Language))
		inv.InvoiceLines = []lib.InvoiceLine{line(1, sentence, "", unitOne, decimal.NewFromInt(1), cents(0), cents(0), rate)}
		inv.TradeTaxes = []lib.TradeTax{tax(rate, 0, 0)}
		totals(inv, p)
		return inv, nil
	}

	lineNets := map[int32]int64{}
	for i, l := range p.Lines {
		name, description, _ := strings.Cut(strings.TrimSpace(l.Description), "\n")
		out := line(i+1, strings.TrimSpace(name), strings.TrimSpace(description), docpayload.UnitCodes[l.Unit],
			decimal.New(l.QuantityThousandths, -3), cents(l.UnitPriceCents), cents(l.NetAfterLineDiscountCents), l.VATRatePermyriad)
		off, err := lineDiscount(l)
		if err != nil {
			return nil, err
		}
		if off != 0 {
			out.InvoiceLineAllowances = []lib.AllowanceCharge{{
				ActualAmount: cents(off), ReasonCode: codeDiscountReason, Reason: discountReason[p.Language],
			}}
		}
		inv.InvoiceLines = append(inv.InvoiceLines, out)
		lineNets[l.VATRatePermyriad] += l.NetAfterLineDiscountCents
	}
	for _, b := range p.Totals.VAT {
		inv.TradeTaxes = append(inv.TradeTaxes, tax(b.RatePermyriad, b.NetCents, b.VATCents))
		if off := lineNets[b.RatePermyriad] - b.NetCents; off != 0 {
			inv.SpecifiedTradeAllowanceCharge = append(inv.SpecifiedTradeAllowanceCharge, lib.AllowanceCharge{
				ActualAmount: cents(off), ReasonCode: codeDiscountReason, Reason: discountReason[p.Language],
				CategoryTradeTaxType: "VAT", CategoryTradeTaxCategoryCode: code,
				CategoryTradeTaxRateApplicablePercent: permyriad(b.RatePermyriad),
			})
		}
	}
	totals(inv, p)
	return inv, nil
}

func totals(inv *lib.Invoice, p docpayload.FrozenPayloadV3) {
	t := p.Totals
	inv.LineTotal = cents(t.NetTotalCents)
	inv.AllowanceTotal = cents(t.DocumentDiscountCents)
	inv.TaxBasisTotal = cents(t.NetAfterDocumentDiscountCents)
	inv.TaxTotal = cents(t.VATTotalCents)
	inv.GrandTotal = cents(t.GrandTotalCents)
	if p.Cash != nil {
		inv.TotalPrepaid = cents(p.Cash.PaidCents)
	}
	inv.DuePayableAmount = cents(t.GrandTotalCents).Sub(inv.TotalPrepaid)
}

// lineDiscount is what the discount of a line took off: quantity times price, rounded as
// internal/money rounds it, minus the net of the line.
func lineDiscount(l docpayload.Line) (int64, error) {
	if l.LineDiscount == (docpayload.Discount{}) {
		return 0, nil
	}
	gross, err := money.Calculate([]money.Line{{
		QuantityThousandths: money.Thousandths(l.QuantityThousandths), UnitPriceCents: money.Cents(l.UnitPriceCents),
	}}, money.Discount{}, money.VATRegimeStandard)
	if err != nil {
		return 0, fmt.Errorf("einvoice: calculate a line: %w", err)
	}
	return int64(gross.Lines[0].NetAfterLineDiscountCents) - l.NetAfterLineDiscountCents, nil
}

// supplied sets the day or the period of the supply.
func supplied(inv *lib.Invoice, p docpayload.FrozenPayloadV3) error {
	if p.ServicePeriod == nil {
		return nil
	}
	from, err := day(p.ServicePeriod.From)
	if err != nil {
		return err
	}
	to, err := day(p.ServicePeriod.To)
	if err != nil {
		return err
	}
	if from.Equal(to) {
		inv.OccurrenceDateTime = from
		return nil
	}
	inv.BillingSpecifiedPeriodStart, inv.BillingSpecifiedPeriodEnd = from, to
	return nil
}

// seller is BG-4. An invoice outside the scope of VAT names no VAT ID (BR-O-02), and a seller
// without one there is known by the identifier BT-29 (BR-CO-26).
func seller(p docpayload.FrozenPayloadV3, code string) lib.Party {
	s := p.Seller
	out := lib.Party{
		Name: s.LegalName, PostalAddress: address(s.Address), FCTaxRegistration: s.TaxNumber,
		DefinedTradeContact: []lib.DefinedTradeContact{{PersonName: p.EInvoice.SellerContact, PhoneNumber: s.Phone, EMail: s.Email}},
	}
	out.URIUniversalCommunication, out.URIUniversalCommunicationScheme = electronic(p.EInvoice.SellerAddress)
	if id := s.TaxNumber; id != "" {
		out.ID = []string{id}
	} else if s.VATID != "" {
		out.ID = []string{s.VATID}
	}
	if code != categoryOutside {
		out.VATaxRegistration = s.VATID
	}
	return out
}

func buyer(p docpayload.FrozenPayloadV3, code string) lib.Party {
	c := p.Customer
	out := lib.Party{Name: c.Name, PostalAddress: address(c.Address)}
	out.URIUniversalCommunication, out.URIUniversalCommunicationScheme = electronic(p.EInvoice.BuyerAddress)
	if code != categoryOutside {
		out.VATaxRegistration = c.VATID
	}
	return out
}

func electronic(a docpayload.ElectronicAddress) (string, lib.EASCode) {
	return a.Address, lib.EASCode(a.Scheme)
}
