// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	examples "github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
)

func introduced(p docpayload.FrozenPayloadV3, text string) docpayload.FrozenPayloadV5 {
	p.Version, p.TemplateVersion = docpayload.Version5, templateV7
	out := docpayload.Current(p)
	out.Introduction = text
	return out
}

// afterIntroduction fails the compile unless the introduction stands above the table and below what
// comes before it.
const afterIntroduction = `
#context {
  let marks = query(<fit-char>)
  let first(path) = marks.filter(m => m.value.path == path).first().location().position()
  let last(path) = marks.filter(m => m.value.path == path).last().location().position()
  let intro = first("introduction")
  assert(first("issue_date").y < intro.y, message: "above the dates")
  if marks.any(m => m.value.path == "corrects") {
    assert(last("corrects").y < intro.y, message: "above the sentence of the correction")
  }
  if marks.any(m => m.value.path == "template.columns") {
    let head = first("template.columns")
    assert(head.page > last("introduction").page or head.y > last("introduction").y, message: "below the table")
  }
  if marks.any(m => m.value.path == "notes") {
    let notes = first("notes")
    let total = last("totals.grand_total_cents")
    assert(notes.page > total.page or notes.y > total.y, message: "the closing text is above the totals")
  }
}
`

func TestIntroductionV7(t *testing.T) {
	r := renderer(t)
	for _, name := range []string{
		"invoice-standard-de", "invoice-kleinunternehmer-en", "invoice-discounts-standard-de", "quote-standard-de",
		"correction-kleinunternehmer-en", "cancellation-standard-en",
	} {
		t.Run(name, func(t *testing.T) {
			p := introduced(loadFixture(t, name), "Vielen Dank #strong[für] den Auftrag.\n"+strings.Repeat("Ein langer Satz bricht um. ", 12))
			p.Notes = "Bis bald."
			for _, draft := range []bool{true, false} {
				src, err := source(p, draft)
				if err != nil {
					t.Fatal(err)
				}
				if name == "invoice-standard-de" && !draft {
					const path = "testdata/v7.golden.json"
					if *update {
						if err := os.WriteFile(path, src.Data, 0o600); err != nil {
							t.Fatal(err)
						}
					}
					want, err := os.ReadFile(path)
					if err != nil || !bytes.Equal(src.Data, want) {
						t.Fatalf("print data changed: %v", err)
					}
				}
				src.Template = append(src.Template, []byte(afterIntroduction)...)
				if _, err := r.compile(t.Context(), src); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// An invoice with an introduction prints what the same one without it prints, and nothing else new.
func TestV7PrintsTheRestLikeV5(t *testing.T) {
	t.Parallel()
	base := loadFixture(t, "invoice-discounts-standard-de")
	base.Version, base.TemplateVersion = docpayload.Version3, templateV5
	before, _, err := buildDocument(docpayload.Current(base), false)
	if err != nil {
		t.Fatal(err)
	}
	after, _, err := buildDocument(introduced(base, "Hallo"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Introduction) != 1 || after.Introduction[0] != "Hallo" {
		t.Fatalf("introduction = %q", after.Introduction)
	}
	after.Introduction, after.TemplateVersion = nil, before.TemplateVersion
	for i := range after.Lines {
		if (after.Lines[i].DiscountPath == "line_discount") != (after.Lines[i].Discount != "") {
			t.Errorf("line %d: path %q", i, after.Lines[i].DiscountPath)
		}
		after.Lines[i].DiscountPath = ""
	}
	a, errA := MarshalInput(before)
	b, errB := MarshalInput(after)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		t.Errorf("print data differs:\n%s\n%s", a, b)
	}
}

func TestV7HoldsTheEInvoiceWithItsIntroduction(t *testing.T) {
	r := renderer(t)
	base := examples.Base()
	base.Subject, base.EInvoice.Profiles = "Workshop", []string{docpayload.ProfileZUGFeRD}
	src, err := source(introduced(base, "Vielen Dank."), false)
	if err != nil {
		t.Fatal(err)
	}
	xml := string(src.XML)
	subject, intro, notes := strings.Index(xml, "Workshop"), strings.Index(xml, "Vielen Dank."), strings.LastIndex(xml, base.Notes)
	if subject < 0 || subject >= intro || intro >= notes {
		t.Errorf("notes of the XML at %d, %d, %d", subject, intro, notes)
	}
	pdf, err := r.RenderDocument(t.Context(), introduced(base, "Vielen Dank."), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte(facturXNamespace)) {
		t.Error("the PDF has no Factur-X metadata")
	}
}

func TestV7RefusesWhatItCannotPrint(t *testing.T) {
	r := renderer(t)
	for name, text := range map[string]string{
		"a character without a glyph": "Danke 😀",
		"a word wider than the page":  strings.Repeat("W", 200),
		"too many lines":              strings.Repeat("a\n", 21) + "a",
	} {
		t.Run(name, func(t *testing.T) {
			p := introduced(loadFixture(t, "invoice-standard-de"), text)
			details, err := r.CheckDocument(t.Context(), p)
			if err != nil || details["introduction"] == "" {
				t.Errorf("details %v, error %v", details, err)
			}
		})
	}
	// A projection without the introduction is refused, never printed without it.
	lost := introduced(loadFixture(t, "invoice-standard-de"), "Hallo").FrozenPayloadV3
	if _, err := r.RenderPayload(t.Context(), lost, false, nil); !errors.Is(err, ErrUnsupported) {
		t.Errorf("render of a lost introduction: %v", err)
	}
}

func TestQuoteReasonsV7(t *testing.T) {
	r := renderer(t)
	base := loadFixture(t, "quote-standard-de")
	amount, percent := int64(100), int32(500)
	line := base.Lines[0]
	line.LineDiscount.AmountCents = &amount
	base = examples.Calculate(base, []docpayload.Line{line, line}, docpayload.Discount{PercentPermyriad: &percent})
	doc, reason := "Menge", "Treue"
	p := introduced(base, "Gern biete ich an:")
	p.Reasons = &docpayload.DiscountReasons{Document: &doc, Lines: []*string{&reason, nil}}
	in, _, err := buildDocument(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(in.Lines[0].Discount, " – "+reason) || in.Lines[0].DiscountPath != "discount.reason" ||
		strings.Contains(in.Lines[1].Discount, "–") || in.Lines[1].DiscountPath != "line_discount" {
		t.Errorf("lines = %+v", in.Lines)
	}
	if _, err := r.RenderDocument(t.Context(), p, false, nil); err != nil {
		t.Fatal(err)
	}
}
