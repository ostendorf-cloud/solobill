// SPDX-License-Identifier: Elastic-2.0

package docpayload_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

func imported() docpayload.FrozenPayloadV2 {
	return docpayload.FrozenPayloadV2{
		TaxCase: docpayload.TaxCaseDomestic,
		FrozenPayloadV1: docpayload.FrozenPayloadV1{
			Version: docpayload.Version2, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman,
			VATRegime: docpayload.RegimeStandard, Currency: docpayload.CurrencyEUR, Number: "2024/7", NumberValue: 7,
			NumberYear: 2024, IssueDate: "2024-03-04", Customer: docpayload.CustomerSnapshot{Name: "Beispiel GmbH"},
			Totals: docpayload.Totals{
				NetTotalCents: 300, NetAfterDocumentDiscountCents: 300, VATTotalCents: 33, GrandTotalCents: 333,
				VAT: []docpayload.VATBucket{{RatePermyriad: 700, NetCents: 200, VATCents: 14}, {RatePermyriad: 1900, NetCents: 100, VATCents: 19}},
			},
			Imported: true, Original: &docpayload.OriginalDocument{FileID: "id", SHA256: strings.Repeat("ab", 32)},
		},
	}
}

func TestValidateImported(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change func(*docpayload.FrozenPayloadV2)
		want   []string
	}{
		"complete":              {func(*docpayload.FrozenPayloadV2) {}, []string{}},
		"version":               {func(p *docpayload.FrozenPayloadV2) { p.Version = 1 }, []string{"version"}},
		"currency":              {func(p *docpayload.FrozenPayloadV2) { p.Currency = "USD" }, []string{"currency"}},
		"unknown type":          {func(p *docpayload.FrozenPayloadV2) { p.Type = "other" }, []string{"type"}},
		"quote":                 {func(p *docpayload.FrozenPayloadV2) { p.Type, p.ValidUntil = docpayload.TypeOffer, p.IssueDate }, []string{}},
		"missing validity":      {func(p *docpayload.FrozenPayloadV2) { p.Type = docpayload.TypeOffer }, []string{"valid_until"}},
		"expired quote":         {func(p *docpayload.FrozenPayloadV2) { p.Type, p.ValidUntil = docpayload.TypeOffer, "2024-03-03" }, []string{"valid_until"}},
		"invoice with validity": {func(p *docpayload.FrozenPayloadV2) { p.ValidUntil = p.IssueDate }, []string{"valid_until"}},
		"quote with invoice fields": {func(p *docpayload.FrozenPayloadV2) {
			p.Type, p.ValidUntil = docpayload.TypeOffer, p.IssueDate
			p.PaymentTerms, p.DueDate = "now", p.IssueDate
			p.ServicePeriod = &docpayload.ServicePeriod{From: p.IssueDate, To: p.IssueDate}
		}, []string{"due_date", "payment_terms", "service_period"}},
		"language":                {func(p *docpayload.FrozenPayloadV2) { p.Language = "fr-FR" }, []string{"language"}},
		"regime":                  {func(p *docpayload.FrozenPayloadV2) { p.VATRegime = "x" }, []string{"vat_regime"}},
		"tax case":                {func(p *docpayload.FrozenPayloadV2) { p.TaxCase = "x" }, []string{"tax_case", "totals.vat[0].rate_permyriad", "totals.vat[1].rate_permyriad"}},
		"reverse charge with VAT": {func(p *docpayload.FrozenPayloadV2) { p.TaxCase = docpayload.TaxCaseReverseCharge }, []string{"totals.vat[0].rate_permyriad", "totals.vat[1].rate_permyriad"}},
		"small business with VAT": {func(p *docpayload.FrozenPayloadV2) { p.VATRegime = docpayload.RegimeKleinunternehmer }, []string{"totals.vat[0].rate_permyriad", "totals.vat[1].rate_permyriad"}},
		"number":                  {func(p *docpayload.FrozenPayloadV2) { p.Number = "a b" }, []string{"number"}},
		"counter":                 {func(p *docpayload.FrozenPayloadV2) { p.NumberValue, p.NumberYear = 0, 0 }, []string{"number_value", "number_year"}},
		"dates":                   {func(p *docpayload.FrozenPayloadV2) { p.IssueDate, p.DueDate = "", "x" }, []string{"due_date", "issue_date"}},
		"period": {func(p *docpayload.FrozenPayloadV2) {
			p.ServicePeriod = &docpayload.ServicePeriod{From: "2024-02-02", To: "2024-02-01"}
		}, []string{"service_period"}},
		"customer": {func(p *docpayload.FrozenPayloadV2) { p.Customer.Name = " " }, []string{"customer.name"}},
		"sum":      {func(p *docpayload.FrozenPayloadV2) { p.Totals.GrandTotalCents++ }, []string{"totals.grand_total_cents"}},
		"net":      {func(p *docpayload.FrozenPayloadV2) { p.Totals.NetTotalCents++ }, []string{"totals.net_total_cents"}},
		"vat":      {func(p *docpayload.FrozenPayloadV2) { p.Totals.VATTotalCents++ }, []string{"totals.vat_total_cents"}},
		"order": {func(p *docpayload.FrozenPayloadV2) {
			p.Totals.VAT[0], p.Totals.VAT[1] = p.Totals.VAT[1], p.Totals.VAT[0]
		}, []string{"totals.vat"}},
		"lines":    {func(p *docpayload.FrozenPayloadV2) { p.Lines = []docpayload.Line{{}} }, []string{"lines"}},
		"seller":   {func(p *docpayload.FrozenPayloadV2) { p.Seller.LegalName = "x" }, []string{"seller"}},
		"template": {func(p *docpayload.FrozenPayloadV2) { p.TemplateVersion = "document-v4" }, []string{"template_version"}},
		"marker":   {func(p *docpayload.FrozenPayloadV2) { p.Imported, p.Original = false, nil }, []string{"imported", "original"}},
		"hash":     {func(p *docpayload.FrozenPayloadV2) { p.Original.SHA256 = "ab" }, []string{"original.sha256"}},
		"no original invoice": {func(p *docpayload.FrozenPayloadV2) { p.Type = docpayload.TypeCorrection }, []string{
			"correction_seq", "corrects.id", "corrects.issue_date", "corrects.number",
		}},
		"invoice with a sequence": {func(p *docpayload.FrozenPayloadV2) {
			p.CorrectionSeq, p.Corrects = 1, &docpayload.DocumentReference{}
		}, []string{"correction_seq", "corrects"}},
	} {
		p := imported()
		tt.change(&p)
		if diff := cmp.Diff(tt.want, docpayload.SortedPaths(docpayload.ValidateImported(p))); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
	}
}
