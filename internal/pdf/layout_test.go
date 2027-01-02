// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

// TestRealisticValuesFit measures realistic values in their cells: they
// must fit, so the fixed widths of document-v1 refuse only the absurd.
func TestRealisticValuesFit(t *testing.T) {
	m, err := loadMetrics()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		s    string
		c    cell
	}{
		{"position", "1000", cellPosition},
		{"quantity", "1.234,5", cellQuantity},
		{"quantity", "1.234,567", cellQuantity},
		{"unit", "Pauschale", cellUnit},
		{"unit", "Kilogramm", cellUnit},
		{"unit price", "99.999,99 EUR", cellUnitPrice},
		{"unit price", "999.999,99 EUR", cellUnitPrice},
		{"unit price negative", "-99.999,99 EUR", cellUnitPrice},
		{"vat", "10,5" + string(noBreakSpace) + "%", cellVAT},
		// 10 million EUR and more, and -1 million EUR and less, are refused.
		{"amount", "9.999.999,99 EUR", cellAmount},
		{"amount negative", "-999.999,99 EUR", cellAmount},
		{"description word", "Donaudampfschifffahrtsgesellschaft", cellDescription(true)},
		{"meta word", "RE-2026-000001-1", cellMetaValue},
		{"total value", "99.999.999,99 EUR", cellTotalStrong},
		{"footer word", "buchhaltung@mustermann-consulting.de", cellFooter},
		{"address word", "Rechtsanwaltsgesellschaft", cellAddress},
	}
	for _, c := range cases {
		w := m.widthMM(c.s, c.c)
		t.Logf("%-18s %-40q %5.1f mm of %5.1f mm", c.name, c.s, w, c.c.widthMM)
		if w > c.c.widthMM {
			t.Errorf("%s: %q needs %.1f mm, the cell has %.1f mm", c.name, c.s, w, c.c.widthMM)
		}
	}
}

// TestLineHeightFactor checks the row height the page estimate uses
// against the fonts: ascender plus descender plus the template's
// leading.
func TestLineHeightFactor(t *testing.T) {
	cov, err := loadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	for i, f := range cov.fonts {
		upem := f.UnitsPerEm()
		m, err := f.Metrics(&buf, fixed.I(int(upem)), font.HintingNone)
		if err != nil {
			t.Fatal(err)
		}
		row := float64(m.Ascent+m.Descent)/64/float64(upem) + leadingEm
		t.Logf("font %d: %.3f em a row", i, row)
		if row > lineHeightFactor {
			t.Errorf("font %d needs %.3f em a row, the estimate uses %.2f", i, row, lineHeightFactor)
		}
	}
}

// TestLabelsFit checks the template's own texts against their cells.
func TestLabelsFit(t *testing.T) {
	m, err := loadMetrics()
	if err != nil {
		t.Fatal(err)
	}
	for lang, l := range labelsByLanguage {
		heads := []string{l.Position, l.Description, l.Quantity, l.Unit, l.UnitPrice, l.VATRate, l.Amount}
		for i, c := range tableHeaderCells(true) {
			if w := m.tooWide(heads[i], c); w != "" {
				t.Errorf("%s: table header %q is too wide", lang, w)
			}
		}
		for _, label := range []string{
			l.Date, l.ServiceDate, l.ServicePeriod, l.CustomerNumber, l.CustomerReference,
			l.CustomerVATID, l.DueDate, l.Number, l.QuoteNumber, l.ValidUntil,
		} {
			if m.rows(label, cellMetaLabel) > 1 || m.tooWide(label, cellMetaLabel) != "" {
				t.Errorf("%s: meta label %q does not fit one line", lang, label)
			}
		}
		for unit := range docpayload.UnitCodes {
			if w := m.widthMM(l.unit(unit), cellUnit); w > cellUnit.widthMM {
				t.Errorf("%s: unit %q needs %.1f mm", lang, l.unit(unit), w)
			}
		}
	}
}

// TestLayoutConstantsMatchTemplate compares layout.go's widths with the
// template's.
func TestLayoutConstantsMatchTemplate(t *testing.T) {
	for version := range templates {
		t.Run(version, func(t *testing.T) { matchTemplate(t, version) })
	}
}

// matchTemplate compares layout.go's widths with those of one template. Every shipped template has
// the same ones.
func matchTemplate(t *testing.T, version string) {
	t.Helper()
	b, err := assets.ReadFile(templates[version])
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if modernTemplate(version) {
		columns := "(9mm, 1fr, 17mm, 24mm, 26mm) + vat-col(15mm) + (22mm,)"
		if version == templateV8 {
			columns = "(9mm, 1fr, 17mm, 22mm) + vat-col(14mm) + (26mm, 25mm)"
		}
		for _, fragment := range []string{"Open Sans", "170mm", "95mm", "30mm", "6.3pt", "table.header", "<fit-char>", "<fit-cell>", columns} {
			if !strings.Contains(src, fragment) {
				t.Errorf("missing %s", fragment)
			}
		}
		return
	}
	mm := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "mm" }
	for _, want := range []string{
		fmt.Sprintf("columns: (%s, 1fr, %s, %s, %s) + vat-col(%s) + (%s,)",
			mm(colPositionMM), mm(colQuantityMM), mm(colUnitMM), mm(colUnitPriceMM), mm(colVATMM), mm(colAmountMM)),
		fmt.Sprintf("inset: (x: %s, y: %s)", mm(cellInsetMM), mm(cellInsetYMM)),
		fmt.Sprintf("set text(size: %spt)", strconv.FormatFloat(tableSizePt, 'f', -1, 64)),
		fmt.Sprintf("text(size: %spt, fill: muted, mark(path(\"line_discount\")", strconv.FormatFloat(discountSizePt, 'f', -1, 64)),
		fmt.Sprintf("columns: (1fr, %s)", mm(metaWidthMM)),
		fmt.Sprintf("column-gutter: %s,\n  fit(mark => text(size: 10pt", mm(addressGutterMM)),
		fmt.Sprintf("columns: (%s, 1fr),\n    column-gutter: %s", mm(metaLabelMM), mm(metaGutterMM)),
		fmt.Sprintf("width: %s, grid(\n  columns: (1fr, %s),\n  column-gutter: %s", mm(totalsWidthMM), mm(totalsValueMM), mm(totalsGutterMM)),
		fmt.Sprintf("column-gutter: %s,\n    row-gutter: 1.5mm", mm(footerGutterMM)),
		fmt.Sprintf("#let text-width = %s", mm(textWidthMM)),
		fmt.Sprintf("#set par(leading: %sem", strconv.FormatFloat(leadingEm, 'f', -1, 64)),
		"top-edge: \"ascender\",\n  bottom-edge: \"descender\",\n  overhang: false,",
		fmt.Sprintf("top: %s, bottom: footer-height + %s", mm(topMarginMM), mm(bottomExtraMM)),
		"margin: (left: 25mm, right: 20mm",
		// Every cell clips as the last resort, and the overflow check runs.
		"block(width: 100%, clip: true, {",
		`assert(x <= c.x + c.w + 0.05pt and x >= c.x - 0.05pt, message: "overflow: " + m.value.path)`,
		"paper: \"a4\"",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("template %s lacks %q", version, want)
		}
	}
	if strings.Contains(src, "200B") || strings.Contains(src, "zws") {
		t.Error("the template inserts zero width spaces")
	}
}

// The description takes what the fixed columns of document-v8 and its insets leave of 170 mm.
func TestDescriptionWidthV8(t *testing.T) {
	for vat, want := range map[bool]float64{true: 170 - 113 - 2, false: 170 - 99 - 2} {
		if got := descriptionModern(templateV8, vat).widthMM; got != want {
			t.Errorf("with VAT %v: %v mm, want %v mm", vat, got, want)
		}
	}
}

// TestLimitsPinned pins the limits of the shipped templates: a shipped version's limits
// never tighten, because issued payloads must stay renderable.
func TestLimitsPinned(t *testing.T) {
	want := Limits{
		Lines: 1000, LineChars: 200, UnitChars: 16, SellerChars: 80,
		FooterTextChars: 300, FooterTextLines: 4, TextChars: 1000, TextLines: 20,
		Pages: 200, DataBytes: 2 << 20,
	}
	for _, version := range []string{"document-v1", "document-v2", "document-v3", "document-v4", templateV5, templateV6, templateV7, templateV8} {
		if got, ok := TemplateLimits(version); !ok || got != want {
			t.Errorf("%s limits = %+v, want %+v: a shipped version's limits never change", version, got, want)
		}
	}
	for version := range templates {
		if _, ok := limitsByTemplate[version]; !ok {
			t.Errorf("template %s has no limits", version)
		}
	}
}
