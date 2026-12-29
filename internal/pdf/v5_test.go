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

func TestDocumentV5(t *testing.T) {
	r := renderer(t)
	for _, name := range []string{"invoice-standard-de", "invoice-kleinunternehmer-en", "quote-standard-de", "correction-kleinunternehmer-en", "cancellation-standard-en", "cash", "long"} {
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
			p.Subject = "Workshop #1 [Berlin]"
			p.SellerOwner = "Alex Beispiel"
			p.Seller.VATID = "DE123456789"
			got, err := r.RenderPayload(t.Context(), p, false, logo)
			if err != nil {
				t.Fatal(err)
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

func TestV5PageLimit(t *testing.T) {
	t.Parallel()
	p := examples.Base()
	p.Subject = ""
	line := p.Lines[0]
	line.Description = strings.Repeat("Long description\n", 19) + "End"
	p.Lines = make([]docpayload.Line, 1000)
	for i := range p.Lines {
		p.Lines[i] = line
	}
	var invalid *InvalidPayloadError
	if err := CheckPrintable(p); !errors.As(err, &invalid) || !strings.Contains(invalid.Details["lines"], "pages") {
		t.Fatalf("expected page limit, got %v", err)
	}
}
