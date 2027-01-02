// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	examples "github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
)

func TestQuoteReasonsV6(t *testing.T) {
	r := renderer(t)
	for lang, label := range map[string]string{"de-DE": "Rabatt", "en-US": "Discount"} {
		t.Run(lang, func(t *testing.T) {
			base := loadFixture(t, "quote-standard-de")
			base.Language = lang
			amount, percent := int64(100), int32(500)
			line := base.Lines[0]
			line.LineDiscount.AmountCents = &amount
			var lines []docpayload.Line
			doc, reason := "Volume", strings.Repeat("Long service description ", 4)
			reasons := docpayload.DiscountReasons{Document: &doc}
			for range 24 {
				lines = append(lines, line)
				reasons.Lines = append(reasons.Lines, &reason)
			}
			base = examples.Calculate(base, lines, docpayload.Discount{PercentPermyriad: &percent})
			base.Version, base.TemplateVersion = docpayload.Version4, templateV6
			p := docpayload.FrozenPayloadV5{FrozenPayloadV4: docpayload.FrozenPayloadV4{FrozenPayloadV3: base, Reasons: &reasons}}
			src, err := source(p, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{label + " " + FormatCents(amount, base.Currency, lang) + " – " + reason, label + " " + formatPercent(int64(percent), lang) + " – " + doc} {
				if !bytes.Contains(src.Data, []byte(want)) {
					t.Errorf("missing %q", want)
				}
			}
			src.Template = append(src.Template, []byte(`
#context {
  let marks = query(<fit-char>)
  let first = marks.filter(m => m.value.path == "lines[0].discount.reason")
  assert(first.len() > 60)
  assert(first.first().location().position().y != first.last().location().position().y)
  assert(counter(page).final().first() > 1)
}
`)...)
			if _, err := r.compile(t.Context(), src); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRoundedQuoteDiscountV6(t *testing.T) {
	r := renderer(t)
	for lang, label := range map[string]string{"de-DE": "Rabatt", "en-US": "Discount"} {
		t.Run(lang, func(t *testing.T) {
			base := loadFixture(t, "quote-standard-de")
			base.Language = lang
			line := base.Lines[0]
			line.QuantityThousandths, line.UnitPriceCents = 1000, 1
			line.LineDiscount = docpayload.Discount{}
			percent, reason := int32(1000), "Volume"
			base = examples.Calculate(base, []docpayload.Line{line}, docpayload.Discount{PercentPermyriad: &percent})
			if base.Totals.NetAfterDocumentDiscountCents != 1 || base.Totals.DocumentDiscountCents != 0 {
				t.Fatalf("totals = %+v", base.Totals)
			}
			base.Version, base.TemplateVersion = docpayload.Version4, templateV6
			in, _, err := buildDocument(docpayload.Current(base), false)
			if err != nil {
				t.Fatal(err)
			}
			var discount TotalRow
			for _, row := range in.Totals {
				if row.Path == "totals.document_discount_cents" {
					discount = row
				}
			}
			if discount.Label != label+" "+formatPercent(int64(percent), lang) || discount.Value != FormatCents(0, base.Currency, lang) {
				t.Errorf("rounded discount without a document reason = %+v", discount)
			}
			src, err := source(docpayload.FrozenPayloadV5{FrozenPayloadV4: docpayload.FrozenPayloadV4{FrozenPayloadV3: base, Reasons: &docpayload.DiscountReasons{Document: &reason, Lines: []*string{nil}}}}, false)
			if err != nil {
				t.Fatal(err)
			}
			want := label + " " + formatPercent(int64(percent), lang) + " – " + reason
			if !bytes.Contains(src.Data, []byte(want)) {
				t.Errorf("missing %q", want)
			}
			if _, err := r.compile(t.Context(), src); err != nil {
				t.Fatal(err)
			}
		})
	}
}
