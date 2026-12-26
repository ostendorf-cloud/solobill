// SPDX-License-Identifier: Elastic-2.0

package docpayload_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

func complete(regime string) docpayload.FrozenPayloadV1 {
	address := docpayload.Address{Street: "Ring 1", PostalCode: "10115", City: "Berlin", CountryCode: "DE"}
	rate, vat := int32(1900), int64(19)
	note := ""
	if regime == docpayload.RegimeKleinunternehmer {
		rate, vat, note = 0, 0, "Note of section 19 UStG"
	}
	return docpayload.FrozenPayloadV1{
		Version: docpayload.Version1, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman, VATRegime: regime,
		TemplateVersion: docpayload.TemplateCurrent, Currency: docpayload.CurrencyEUR, Number: "RE-20260001",
		NumberValue: 1, NumberYear: 2026, IssueDate: "2026-03-04",
		ServicePeriod: &docpayload.ServicePeriod{From: "2026-03-01", To: "2026-03-04"},
		Seller:        docpayload.SellerSnapshot{LegalName: "Erika Muster", Address: address, TaxNumber: "1/2/3"},
		Customer:      docpayload.CustomerSnapshot{Name: "Beispiel GmbH", Address: address},
		Lines: []docpayload.Line{{
			Position: 1, Description: "Beratung", QuantityThousandths: 1000, Unit: docpayload.UnitHour, UnitPriceCents: 100,
			VATRatePermyriad: rate, NetAfterLineDiscountCents: 100, NetAfterAllDiscountsCents: 100,
		}},
		Totals: docpayload.Totals{
			NetTotalCents: 100, NetAfterDocumentDiscountCents: 100, VATTotalCents: vat, GrandTotalCents: 100 + vat,
			VAT: []docpayload.VATBucket{{RatePermyriad: rate, NetCents: 100, VATCents: vat}},
		},
		TaxNote: note,
	}
}

func TestValidate(t *testing.T) {
	for name, tt := range map[string]struct {
		regime string
		change func(*docpayload.FrozenPayloadV1)
		want   []string
	}{
		"standard":          {"standard", func(*docpayload.FrozenPayloadV1) {}, []string{}},
		"kleinunternehmer":  {"kleinunternehmer", func(*docpayload.FrozenPayloadV1) {}, []string{}},
		"no tax identity":   {"standard", func(p *docpayload.FrozenPayloadV1) { p.Seller.TaxNumber = "" }, []string{"seller.tax_number"}},
		"own identifier":    {"kleinunternehmer", func(p *docpayload.FrozenPayloadV1) { p.Seller.TaxNumber, p.Seller.KleinunternehmerID = "", "DE-KU" }, []string{}},
		"no supply date":    {"standard", func(p *docpayload.FrozenPayloadV1) { p.ServicePeriod = nil }, []string{"service_period"}},
		"not asked of them": {"kleinunternehmer", func(p *docpayload.FrozenPayloadV1) { p.ServicePeriod = nil }, []string{}},
		"no note":           {"kleinunternehmer", func(p *docpayload.FrozenPayloadV1) { p.TaxNote = "" }, []string{"tax_note"}},
		"no customer town":  {"standard", func(p *docpayload.FrozenPayloadV1) { p.Customer.Address.City = "" }, []string{"customer.address.city"}},
		"blank address": {"standard", func(p *docpayload.FrozenPayloadV1) {
			p.Customer.Address.Street, p.Customer.Address.PostalCode, p.Customer.Address.City = " ", "\t", "\u00a0"
		}, []string{"customer.address.city", "customer.address.postal_code", "customer.address.street"}},
		"blank line":         {"standard", func(p *docpayload.FrozenPayloadV1) { p.Lines[0].Description = "  " }, []string{"lines[0].description"}},
		"blank tax identity": {"standard", func(p *docpayload.FrozenPayloadV1) { p.Seller.TaxNumber = " " }, []string{"seller.tax_number"}},
		"blank note":         {"kleinunternehmer", func(p *docpayload.FrozenPayloadV1) { p.TaxNote = " " }, []string{"tax_note"}},
		"wrong total":        {"standard", func(p *docpayload.FrozenPayloadV1) { p.Totals.GrandTotalCents++ }, []string{"totals.grand_total_cents"}},
		"no lines":           {"standard", func(p *docpayload.FrozenPayloadV1) { p.Lines = nil }, []string{"lines"}},
	} {
		p := complete(tt.regime)
		tt.change(&p)
		if diff := cmp.Diff(tt.want, docpayload.SortedPaths(docpayload.Validate(p))); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
	}
}

func TestUnmarshalIsStrict(t *testing.T) {
	data, err := docpayload.Marshal(complete("standard"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := docpayload.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(complete("standard"), p); diff != "" {
		t.Errorf("round trip:\n%s", diff)
	}
	for _, bad := range []string{`{"version":2}`, `{"version":1,"unknown":true}`, `[]`} {
		if _, err := docpayload.Unmarshal([]byte(bad)); err == nil {
			t.Errorf("%s was read", bad)
		}
	}
}

// quote and correction are complete documents of the other two types.
func quote(regime string) docpayload.FrozenPayloadV1 {
	p := complete(regime)
	p.Type, p.Number, p.ValidUntil, p.ServicePeriod = docpayload.TypeOffer, "AN-20260001", "2026-04-04", nil
	p.Seller.TaxNumber = ""
	return p
}

func correction(regime string) docpayload.FrozenPayloadV1 {
	p := complete(regime)
	p.Type, p.Number, p.CorrectionSeq = docpayload.TypeCorrection, "RE-20260001-1", 1
	p.Corrects = &docpayload.DocumentReference{ID: "1", Number: "RE-20260001", IssueDate: "2026-03-01"}
	return p
}

func cancellation(regime string) docpayload.FrozenPayloadV1 {
	p := correction(regime)
	p.ServicePeriod, p.Lines, p.Totals = nil, nil, docpayload.Totals{VAT: []docpayload.VATBucket{}}
	return p
}

func TestValidateOtherTypes(t *testing.T) {
	type payload = docpayload.FrozenPayloadV1
	longest := "RE-2026000000000000000000000000000000"[:36]
	for name, tt := range map[string]struct {
		p      payload
		change func(*payload)
		want   []string
	}{
		"quote":                  {quote("standard"), func(*payload) {}, []string{}},
		"quote, section 19":      {quote("kleinunternehmer"), func(*payload) {}, []string{}},
		"quote, valid one day":   {quote("standard"), func(p *payload) { p.ValidUntil = p.IssueDate }, []string{}},
		"quote without validity": {quote("standard"), func(p *payload) { p.ValidUntil = "" }, []string{"valid_until"}},
		"quote expired at issue": {quote("standard"), func(p *payload) { p.ValidUntil = "2026-03-03" }, []string{"valid_until"}},
		"quote without lines":    {quote("standard"), func(p *payload) { p.Lines = nil }, []string{"lines"}},
		"quote with invoice fields": {quote("standard"), func(p *payload) {
			p.ServicePeriod = &docpayload.ServicePeriod{From: "2026-03-01", To: "2026-03-01"}
			p.DueDate, p.PaymentTerms = "2026-03-10", "now"
		}, []string{"due_date", "payment_terms", "service_period"}},

		"correction": {correction("standard"), func(*payload) {}, []string{}},
		"correction of a long number": {correction("standard"), func(p *payload) {
			p.Corrects.Number, p.Number, p.CorrectionSeq = longest, longest+"-999", 999
		}, []string{}},
		"correction without reference": {
			correction("standard"), func(p *payload) { p.Corrects = nil },
			[]string{"corrects.id", "corrects.issue_date", "corrects.number"},
		},
		"correction without sequence": {correction("standard"), func(p *payload) { p.CorrectionSeq = 0 }, []string{"correction_seq"}},
		"correction, other number":    {correction("standard"), func(p *payload) { p.Number = "RE-20260001-2" }, []string{"number"}},
		"correction without period":   {correction("standard"), func(p *payload) { p.ServicePeriod = nil }, []string{"service_period"}},
		"correction without tax number": {
			correction("standard"), func(p *payload) { p.Seller.TaxNumber = "" }, []string{"seller.tax_number"},
		},

		"cancellation":             {cancellation("standard"), func(*payload) {}, []string{}},
		"cancellation, section 19": {cancellation("kleinunternehmer"), func(*payload) {}, []string{}},
		"cancellation that charges": {cancellation("standard"), func(p *payload) {
			percent := int32(100)
			p.Totals.GrandTotalCents, p.DocumentDiscount.PercentPermyriad = 1, &percent
			p.Totals.VAT = []docpayload.VATBucket{{RatePermyriad: 1900}}
		}, []string{"document_discount", "totals.grand_total_cents", "totals.vat"}},

		"invoice with fields of others": {complete("standard"), func(p *payload) {
			p.ValidUntil, p.CorrectionSeq, p.Corrects = "2026-04-04", 1, &docpayload.DocumentReference{}
		}, []string{"correction_seq", "corrects", "valid_until"}},
	} {
		tt.change(&tt.p)
		if diff := cmp.Diff(tt.want, docpayload.SortedPaths(docpayload.Validate(tt.p))); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
	}
}
