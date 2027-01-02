// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	examples "github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
)

func TestDocumentV5(t *testing.T) {
	r := renderer(t)
	for _, name := range []string{"invoice-kleinunternehmer-de", "invoice-standard-de", "invoice-kleinunternehmer-en", "quote-standard-de", "correction-kleinunternehmer-en", "cancellation-standard-en", "cash", "long"} {
		t.Run(name, func(t *testing.T) {
			var p docpayload.FrozenPayloadV3
			var logo []byte
			switch name {
			case "long":
				p = examples.Base()
				var lines []docpayload.Line
				for range 24 {
					lines = append(lines, p.Lines...)
				}
				p = examples.Calculate(p, lines, docpayload.Discount{})
			case "cash":
				p = examples.All(nil)[0].Payload
				logo = pngLogo(t)
				p.Seller.LogoSHA256 = hash(logo)
			default:
				p = loadFixture(t, name)
			}
			p.Version = docpayload.Version3
			p.TemplateVersion = templateV5
			p.Subject = "Workshop Berlin"
			if name == "invoice-kleinunternehmer-de" || name == "cash" {
				p.Subject = "Gig 21.11. Musterstadt"
			}
			if name == "cash" {
				p.Customer.Number = "K-1001"
			}
			p.SellerOwner = "Alex Beispiel"
			p.Seller.VATID = "DE123456789"
			got, err := r.RenderPayload(t.Context(), p, false, logo)
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "invoice-kleinunternehmer-de", "invoice-standard-de", "cash":
				checkV5Layout(t, r, p, logo)
			}
			if name == "cash" {
				again, err := r.RenderPayload(t.Context(), p, false, logo)
				if err != nil || !bytes.Equal(got, again) {
					t.Fatal("cash rendering changed")
				}
				src, err := BuildSource(p, false)
				if err != nil {
					t.Fatal(err)
				}
				const path = "testdata/v5.golden.json"
				if *update {
					if err := os.WriteFile(path, src.Data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(src.Data, want) {
					t.Fatal("cash print data changed")
				}
			}
		})
	}
}

func checkV5Layout(t *testing.T, r *Renderer, p docpayload.FrozenPayloadV3, logo []byte) {
	t.Helper()
	src, err := BuildSource(p, false)
	if err != nil {
		t.Fatal(err)
	}
	src.Logo = logo
	// Read character positions from the template's overflow markers.
	src.Template = append(src.Template, []byte(`
#context {
  let marks = query(<fit-char>)
  let points(path) = marks.filter(m => m.value.path == path).map(m => m.location().position())
  let single-line(path) = {
    let ys = points(path).map(p => p.y)
    assert(ys.all(y => y == ys.first()), message: path + " wraps")
  }
  single-line("subject")
  single-line("seller.address")
  assert.eq(points("lines[0].position").first().y, points("lines[0].description").first().y)
}
`)...)
	if _, err := r.compile(t.Context(), src); err != nil {
		t.Fatal(err)
	}
}

func TestV5PageLimit(t *testing.T) {
	t.Parallel()
	for _, version := range []string{templateV5, templateV8} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			p := examples.Base()
			p.TemplateVersion, p.Subject = version, ""
			line := p.Lines[0]
			line.Description = strings.Repeat("Long description\n", 19) + "End"
			p.Lines = slices.Repeat([]docpayload.Line{line}, 1000)
			var invalid *InvalidPayloadError
			if err := CheckPrintable(p); !errors.As(err, &invalid) || !strings.Contains(invalid.Details["lines"], "pages") {
				t.Fatalf("expected page limit, got %v", err)
			}
		})
	}
}

func TestV5Pagination(t *testing.T) {
	for _, tc := range []struct {
		version      string
		lines, pages int
	}{{templateV5, 6, 2}, {templateV5, 25, 3}, {templateV8, 6, 2}, {templateV8, 25, 3}} {
		t.Run(fmt.Sprintf("%s, %d pages", tc.version, tc.pages), func(t *testing.T) {
			t.Parallel()
			p := examples.Base()
			p.TemplateVersion = tc.version
			p.Seller.Phone, p.Seller.Email, p.Seller.IBAN = "", "", ""
			p = examples.Calculate(p, slices.Repeat(p.Lines[:1], tc.lines), docpayload.Discount{})
			src, err := BuildSource(p, false)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(src.Data, []byte("Kontakt")) || bytes.Contains(src.Data, []byte("Bankverbindung")) {
				t.Error("empty footer has a heading")
			}
			// Collect the strings passed to the visible cells, independently of the hidden fit checks.
			var labels []string
			for i := 1; i <= tc.pages; i++ {
				labels = append(labels, fmt.Sprintf("%q", fmt.Sprintf("Seite %d von %d", i, tc.pages)))
			}
			src.Template = bytes.Replace(src.Template, []byte("body((path, s) => s)"), []byte(
				`body((path, s) => { if path == "page" { [#metadata(s)<printed-page>] }; s })`), 1)
			src.Template = append(src.Template, []byte(
				`#context assert.eq(query(<printed-page>).map(m => m.value), (`+strings.Join(labels, ", ")+`))`)...)
			pdf, err := renderer(t).compile(t.Context(), src)
			if err != nil {
				t.Fatal(err)
			}
			if pages, err := pageCount(pdf); err != nil || pages != tc.pages {
				t.Fatalf("got %d pages, want %d: %v", pages, tc.pages, err)
			}
		})
	}
}
