// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	examples "github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
)

// introducedV8 is the payload with an introduction as a new document is issued.
func introducedV8(p docpayload.FrozenPayloadV3, text string) docpayload.FrozenPayloadV5 {
	out := introduced(p, text)
	out.TemplateVersion = templateV8
	return out
}

// compileWith fails the test unless the document compiles with the Typst assertions.
func compileWith(t *testing.T, src Source, assertions string) []byte {
	t.Helper()
	src.Template = append(slices.Clone(src.Template), []byte(assertions)...)
	content, err := New(Options{TempDir: t.TempDir()}).compile(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// The header, the values and the fields that an overflow names stand in the same columns.
func TestColumnOrderV8(t *testing.T) {
	t.Parallel()
	for name, vat := range map[string]bool{"with VAT": true, "without VAT": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := examples.Base()
			if !vat {
				p = loadFixture(t, "invoice-kleinunternehmer-de")
			}
			p.Version, p.TemplateVersion = docpayload.Version3, templateV8
			line := p.Lines[0]
			line.Description, line.Unit, line.QuantityThousandths, line.UnitPriceCents = "Beratung", "hour", 2000, 123456
			line.LineDiscount = docpayload.Discount{}
			p = examples.Calculate(p, []docpayload.Line{line}, docpayload.Discount{})
			src, err := BuildSource(p, false)
			if err != nil {
				t.Fatal(err)
			}
			const header = `mark("template.columns", h)`
			if bytes.Count(src.Template, []byte(header)) != 1 {
				t.Fatal("the template has no header to name")
			}
			src.Template = bytes.Replace(src.Template, []byte(header), []byte(`mark("head " + h, h)`), 1)
			rate := `("USt.", "vat_rate_permyriad", "19 %"),`
			if !vat {
				rate = ""
			}
			compileWith(t, src, `
#context {
  let marks = query(<fit-char>)
  let of(path) = marks.filter(m => m.value.path == path)
  let cell(m) = query(<fit-cell>).find(c => c.value.id == m.value.id).location().position().x
  let previous = 0pt
  for (head, field, value) in (
    ("Pos.", "position", "1."),
    ("Beschreibung", "description", "Beratung"),
    ("Menge", "quantity_thousandths", "2,00"),
    ("Einheit", "unit", "Std."),
    `+rate+`
    ("Einzelpreis", "unit_price_cents", "1.234,56"),
    ("Gesamt", "net_after_line_discount_cents", "2.469,12"),
  ) {
    let found = of("lines[0]." + field)
    assert.eq(found.len(), value.clusters().len(), message: field + " prints another value")
    let x = cell(found.first())
    assert(x > previous, message: field + " is not right of the column before it")
    assert.eq(cell(of("head " + head).first()), x, message: head + " is not above its column")
    previous = x
  }
}
`)
		})
	}
}

// oneLineTotals fails the compile unless each label and its amount share one line.
const oneLineTotals = `
#context {
  let marks = query(<fit-char>)
  for t in d.totals {
    let found = marks.filter(m => m.value.path == t.path)
    assert.eq(found.map(m => m.value.id).dedup().len(), 2, message: t.path + " has no label and amount")
    let ys = found.map(m => m.location().position().y)
    assert(ys.all(y => y == ys.first()), message: t.path + " wraps")
  }
}
`

func TestTotalsV8StayOnOneLine(t *testing.T) {
	t.Parallel()
	for _, lang := range []string{docpayload.LanguageGerman, docpayload.LanguageEnglish} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			p := examples.Base()
			p.Language, p.TemplateVersion = lang, templateV8
			high := docpayload.Line{Description: "Anlage", QuantityThousandths: 1000, Unit: "piece", UnitPriceCents: 999999999, VATRatePermyriad: 1900}
			low := high
			low.VATRatePermyriad = 1050
			p = examples.Calculate(p, []docpayload.Line{high, low}, docpayload.Discount{})
			if len(p.Totals.VAT) != 2 {
				t.Fatalf("rates = %+v", p.Totals.VAT)
			}
			if details, err := New(Options{TempDir: t.TempDir()}).CheckPayload(t.Context(), p); err != nil || details != nil {
				t.Fatalf("the document cannot be issued: %v, %v", details, err)
			}
			src, err := BuildSource(p, false)
			if err != nil {
				t.Fatal(err)
			}
			compileWith(t, src, oneLineTotals)
		})
	}
}

func TestAmountsV8(t *testing.T) {
	t.Parallel()
	amount := int64(5100)
	for lang, want := range map[string]struct {
		totals []string
		line   string
	}{
		docpayload.LanguageGerman: {[]string{
			"Summe netto|€ 1.080,00", "Rabatt|-€ 51,00", "Summe netto nach Rabatt|€ 1.029,00",
			"Umsatzsteuer 19 % auf € 1.029,00|€ 195,51", "Gesamtbetrag|€ 1.224,51",
		}, "1.080,00"},
		docpayload.LanguageEnglish: {[]string{
			"Net total|1,080.00 EUR", "Discount|-51.00 EUR", "Net total after discount|1,029.00 EUR",
			"VAT 19% on 1,029.00 EUR|195.51 EUR", "Total|1,224.51 EUR",
		}, "1,080.00"},
	} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			p := examples.Base()
			p.Language, p.TemplateVersion = lang, templateV8
			line := docpayload.Line{Description: "Beratung", QuantityThousandths: 1000, Unit: "hour", UnitPriceCents: 108000, VATRatePermyriad: 1900}
			p = examples.Calculate(p, []docpayload.Line{line}, docpayload.Discount{AmountCents: &amount})
			in, err := BuildInput(p, false)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, row := range in.Totals {
				got = append(got, row.Label+"|"+row.Value)
			}
			totals := slices.Clone(want.totals)
			if lang == docpayload.LanguageGerman {
				for i := range totals {
					totals[i] = strings.NewReplacer("€ ", "€\u00a0", " %", "\u00a0%").Replace(totals[i])
				}
			}
			if !slices.Equal(got, totals) {
				t.Errorf("sums = %q, want %q", got, totals)
			}
			if l := in.Lines[0]; l.UnitPrice != want.line || l.Amount != want.line {
				t.Errorf("line = %q, %q, want %q", l.UnitPrice, l.Amount, want.line)
			}
		})
	}
}

// The reason of a discount is free text: it wraps and leaves the other sums on one line.
func TestQuoteReasonsV8(t *testing.T) {
	t.Parallel()
	for version, introduction := range map[int]string{docpayload.Version4: "", docpayload.Version5: "Gern biete ich an:"} {
		t.Run(map[int]string{docpayload.Version4: "version 4", docpayload.Version5: "version 5"}[version], func(t *testing.T) {
			t.Parallel()
			base := loadFixture(t, "quote-standard-de")
			percent, amount := int32(500), int64(100)
			line := base.Lines[0]
			line.LineDiscount = docpayload.Discount{AmountCents: &amount}
			base = examples.Calculate(base, []docpayload.Line{line, line}, docpayload.Discount{PercentPermyriad: &percent})
			doc, reason := strings.TrimSpace(strings.Repeat("Treue über viele Jahre ", 8)), "Menge"
			p := introducedV8(base, introduction)
			p.Version = version
			p.Reasons = &docpayload.DiscountReasons{Document: &doc, Lines: []*string{&reason, nil}}
			src, err := source(p, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{" – " + doc, "Rabatt 1,00 EUR – " + reason} {
				if !bytes.Contains(src.Data, []byte(want)) {
					t.Errorf("missing %q", want)
				}
			}
			rest := strings.Replace(oneLineTotals, "for t in d.totals {", `for t in d.totals.filter(t => t.path != "totals.document_discount_cents") {`, 1)
			if rest == oneLineTotals {
				t.Fatal("the assertion does not leave the discount out")
			}
			compileWith(t, src, rest+`
#context {
  let marks = query(<fit-char>).map(m => (path: m.value.path, at: m.location().position()))
  let discount = marks.filter(m => m.path == "totals.document_discount_cents").map(m => m.at.y)
  assert(discount.dedup().len() > 2, message: "the reason does not wrap")
  assert(marks.any(m => m.path == "lines[0].discount.reason"), message: "no reason of the line")
  assert(marks.any(m => m.path == "lines[1].line_discount"), message: "no discount of the line")
}
`)
		})
	}
}

// A percentage that rounds to 0 prints where it did before document-v8.
func TestRoundedDiscountV8(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fixture string
		version int
		printed bool
	}{
		"quote without reasons":           {"quote-standard-de", docpayload.Version3, false},
		"quote with reasons":              {"quote-standard-de", docpayload.Version4, true},
		"quote with an introduction":      {"quote-standard-de", docpayload.Version5, true},
		"invoice without an introduction": {"invoice-standard-de", docpayload.Version3, false},
		"invoice with an introduction":    {"invoice-standard-de", docpayload.Version5, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := loadFixture(t, tt.fixture)
			line, percent := base.Lines[0], int32(1000)
			line.QuantityThousandths, line.UnitPriceCents, line.LineDiscount = 1000, 1, docpayload.Discount{}
			base = examples.Calculate(base, []docpayload.Line{line}, docpayload.Discount{PercentPermyriad: &percent})
			p := introducedV8(base, "")
			p.Version = tt.version
			if tt.version == docpayload.Version5 {
				p.Introduction = "Hallo"
			}
			in, _, err := buildDocument(p, false)
			if err != nil {
				t.Fatal(err)
			}
			printed := slices.ContainsFunc(in.Totals, func(r TotalRow) bool { return r.Path == "totals.document_discount_cents" })
			if printed != tt.printed {
				t.Errorf("printed = %v, want %v", printed, tt.printed)
			}
		})
	}
}

func TestIntroductionV8(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"invoice-standard-de", "invoice-kleinunternehmer-en", "invoice-discounts-standard-de", "quote-standard-de",
		"correction-kleinunternehmer-en", "cancellation-standard-en",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := introducedV8(loadFixture(t, name), "Vielen Dank #strong[für] den Auftrag.\n"+strings.Repeat("Ein langer Satz bricht um. ", 12))
			p.Notes = "Bis bald."
			for _, draft := range []bool{true, false} {
				src, err := source(p, draft)
				if err != nil {
					t.Fatal(err)
				}
				if name == "invoice-standard-de" && !draft {
					const path = "testdata/v8.golden.json"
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
				compileWith(t, src, afterIntroduction)
			}
		})
	}
}

func TestLongInvoiceV8RepeatsTheTableHeader(t *testing.T) {
	t.Parallel()
	p := examples.Base()
	p.TemplateVersion = templateV8
	p = examples.Calculate(p, slices.Repeat(p.Lines, 24), docpayload.Discount{})
	src, err := source(introducedV8(p, "Hallo"), false)
	if err != nil {
		t.Fatal(err)
	}
	compileWith(t, src, `
#context {
  let pages(test) = query(<fit-char>).filter(m => test(m.value.path)).map(m => m.location().position().page).dedup()
  let lines = pages(p => p.starts-with("lines["))
  assert(lines.len() > 1, message: "one page only")
  assert.eq(pages(p => p == "template.columns"), lines, message: "a page has no table header")
}
`)
}

func TestV8HoldsTheEInvoice(t *testing.T) {
	t.Parallel()
	base := examples.Base()
	base.TemplateVersion = templateV8
	for name, p := range map[string]docpayload.FrozenPayloadV5{
		"without an introduction": docpayload.Current(base), "with an introduction": introducedV8(base, "Vielen Dank."),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			content, err := New(Options{TempDir: t.TempDir()}).RenderDocument(t.Context(), p, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			if names := attachmentsOf(t, content); len(names) != 1 || names[0] != attachmentFile {
				t.Errorf("attachments = %v", names)
			}
			if !bytes.Contains(content, []byte(facturXNamespace)) {
				t.Error("the PDF has no Factur-X metadata")
			}
		})
	}
}
