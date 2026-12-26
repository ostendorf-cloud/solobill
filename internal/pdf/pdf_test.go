// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

var update = flag.Bool("update", false, "write the golden files")

var fixtures = []string{
	"invoice-kleinunternehmer-de", "invoice-kleinunternehmer-en", "invoice-standard-de", "invoice-standard-en",
	"quote-standard-de", "correction-kleinunternehmer-en", "cancellation-standard-en", "invoice-discounts-standard-de",
	"invoice-logo-standard-de", "invoice-reverse-charge-standard-de",
}

func loadFixture(t *testing.T, name string) docpayload.FrozenPayloadV2 {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", name+".json")) //nolint:gosec // A file of the repository.
	if err != nil {
		t.Fatal(err)
	}
	p, err := docpayload.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func renderer(t *testing.T) *Renderer {
	t.Helper()
	return New(Options{TempDir: t.TempDir()})
}

// The golden files hold everything the template prints.
func TestGoldenData(t *testing.T) {
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			p := loadFixture(t, name)
			if problems := docpayload.Validate(p); len(problems) != 0 {
				t.Fatalf("the fixture is no complete document: %v", problems)
			}
			src, err := BuildSource(p, false)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", "golden", name+".data.json")
			if *update {
				if err := os.WriteFile(path, src.Data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path) //nolint:gosec // A file of the repository.
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(src.Data)); diff != "" {
				t.Errorf("data (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRender(t *testing.T) {
	r := renderer(t)
	if err := r.CheckVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			p := loadFixture(t, name)
			var logo []byte
			if p.Seller.LogoSHA256 != "" {
				logo = pngLogo(t)
				p.Seller.LogoSHA256 = hash(logo)
			}
			first, err := r.RenderPayload(t.Context(), p, false, logo)
			if err != nil {
				t.Fatal(err)
			}
			second, err := r.RenderPayload(t.Context(), p, false, logo)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(first, []byte("%PDF-")) || !bytes.Contains(first, []byte("<pdfaid:part>3</pdfaid:part>")) {
				t.Error("no PDF/A-3")
			}
			if !bytes.Equal(first, second) {
				t.Error("two renders of one payload differ")
			}
		})
	}
}

// A render uses the temporary folder and nothing else, so the image can run with a read-only root.
func TestRenderNeedsOnlyTheTemporaryFolder(t *testing.T) {
	temp := t.TempDir()
	t.Chdir(t.TempDir())
	if err := os.Chmod(".", 0o500); err != nil { //nolint:gosec // A folder that cannot be written.
		t.Fatal(err)
	}
	t.Setenv("HOME", "/nonexistent")
	r := New(Options{TempDir: temp})
	p, err := docpayload.Marshal(version2(sample()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Render(t.Context(), p, false, nil); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(temp)
	if err != nil || len(left) != 0 {
		t.Errorf("left in the temporary folder: %v, %v", left, err)
	}
}

// version2 is a payload as it is frozen.
func version2(p docpayload.FrozenPayloadV2) docpayload.FrozenPayloadV2 {
	p.Version = docpayload.Version2
	return p
}

// sample is a small payload that needs no file of the repository.
func sample() docpayload.FrozenPayloadV2 {
	address := docpayload.Address{Street: "Ring 1", PostalCode: "10115", City: "Berlin", CountryCode: "DE"}
	return docpayload.FromV1(docpayload.FrozenPayloadV1{
		Version: 1, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman,
		VATRegime: docpayload.RegimeKleinunternehmer, TemplateVersion: docpayload.TemplateCurrent, Currency: "EUR",
		Number: "RE-20260001", NumberValue: 1, NumberYear: 2026, IssueDate: "2026-03-04",
		Seller:   docpayload.SellerSnapshot{LegalName: "Erika Muster", Address: address, TaxNumber: "1/2/3"},
		Customer: docpayload.CustomerSnapshot{Name: "Beispiel GmbH", Address: address},
		Lines: []docpayload.Line{{
			Position: 1, Description: "Beratung", QuantityThousandths: 1000, Unit: "hour", UnitPriceCents: 100,
			NetAfterLineDiscountCents: 100, NetAfterAllDiscountsCents: 100,
		}},
		Totals: docpayload.Totals{
			NetTotalCents: 100, NetAfterDocumentDiscountCents: 100, GrandTotalCents: 100,
			VAT: []docpayload.VATBucket{{NetCents: 100}},
		},
		TaxNote: "Gemäß § 19 UStG wird keine Umsatzsteuer berechnet.",
	})
}

// Customer text reaches Typst as data and is never read as markup or code.
func TestTextStaysData(t *testing.T) {
	p := sample()
	hostile := `#panic("x") $y$ [z] \ "q"`
	p.Customer.Name = hostile
	p.Lines[0].Description = hostile
	p.Number = "RE-20260001"
	src, err := BuildSource(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(src.Template, []byte("Erika")) || bytes.Contains(src.Template, []byte(p.Number)) {
		t.Error("payload text is part of the template")
	}
	if _, err := renderer(t).RenderPayload(t.Context(), p, false, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDraft(t *testing.T) {
	p := sample()
	p.Number, p.NumberValue, p.NumberYear = "", 0, 0
	in, err := BuildInput(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if !in.Draft || in.Watermark != "Entwurf" || strings.Contains(in.DocumentTitle, "RE-") {
		t.Errorf("draft input: %+v", in)
	}
	if _, err := renderer(t).RenderPayload(t.Context(), p, true, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPayload(t *testing.T) {
	r := renderer(t)
	if details, err := r.CheckPayload(t.Context(), sample()); err != nil || details != nil {
		t.Fatalf("a good payload: %v, %v", details, err)
	}
	for name, tt := range map[string]struct {
		change func(*docpayload.FrozenPayloadV2)
		field  string
	}{
		"no glyph":      {func(p *docpayload.FrozenPayloadV2) { p.Customer.Name = "漢" }, "customer.name"},
		"bidi":          {func(p *docpayload.FrozenPayloadV2) { p.Notes = "a\u202eb" }, "notes"},
		"too wide":      {func(p *docpayload.FrozenPayloadV2) { p.Seller.LegalName = strings.Repeat("W", 80) }, "seller.legal_name"},
		"too many rows": {func(p *docpayload.FrozenPayloadV2) { p.Notes = strings.Repeat("a\n", 30) + "a" }, "notes"},
	} {
		t.Run(name, func(t *testing.T) {
			p := sample()
			tt.change(&p)
			details, err := r.CheckPayload(t.Context(), p)
			if err != nil || details[tt.field] == "" {
				t.Errorf("details = %v, %v, want one for %s", details, err, tt.field)
			}
		})
	}
}

func TestBounds(t *testing.T) {
	payload, err := docpayload.Marshal(version2(sample()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Binary: "no-such-typst"}).Render(t.Context(), payload, false, nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Typst: %v", err)
	}
	if _, err := New(Options{MaxOutputBytes: 100}).Render(t.Context(), payload, false, nil); !errors.Is(err, ErrOutputTooLarge) {
		t.Errorf("small output limit: %v", err)
	}
	if _, err := New(Options{Timeout: time.Nanosecond}).Render(t.Context(), payload, false, nil); !errors.Is(err, ErrCompile) {
		t.Errorf("no time: %v", err)
	}
	// With every slot taken a render waits as long as its context allows.
	r := New(Options{MaxConcurrent: 1})
	release, err := r.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := r.Render(ctx, payload, false, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("no free slot: %v", err)
	}
}

func TestARenderDoesNotWaitForASlotForever(t *testing.T) {
	r := renderer(t)
	r.opts.MaxWait = time.Millisecond
	for range cap(r.slots) {
		r.slots <- struct{}{}
	}
	if _, err := r.RenderPayload(t.Context(), sample(), false, nil); !errors.Is(err, ErrBusy) {
		t.Errorf("error = %v, want ErrBusy", err)
	}
}

// document-v1 prints invoices only.
func TestTemplateV1PrintsInvoicesOnly(t *testing.T) {
	for _, name := range []string{"quote-standard-de", "correction-kleinunternehmer-en", "cancellation-standard-en"} {
		p := loadFixture(t, name)
		p.TemplateVersion = "document-v1"
		if _, err := BuildInput(p, false); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v, want ErrUnsupported", name, err)
		}
	}
}

// An invoice whose number leaves no room for the suffix of a correction is refused, so that every
// issued invoice can be corrected. document-v1 printed it and still does.
func TestNumberLeavesRoomForACorrection(t *testing.T) {
	r := renderer(t)
	p := sample()
	p.Number = "RE-2026-0000000000000000001"
	details, err := r.CheckPayload(t.Context(), p)
	if err != nil || details["number"] == "" {
		t.Errorf("details = %v, %v, want one for number", details, err)
	}
	p.TemplateVersion = "document-v1"
	if details, err := r.CheckPayload(t.Context(), p); err != nil || details != nil {
		t.Errorf("document-v1: %v, %v", details, err)
	}
}

// picture is a wide image whose left half is see-through.
func picture() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for y := range 100 {
		for x := range 300 {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 30, A: uint8(min(x*2, 255))}) //nolint:gosec // At most 255.
		}
	}
	return img
}

func pngLogo(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, picture()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func jpegLogo(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, picture(), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestLogo(t *testing.T) {
	r := renderer(t)
	without := sample()
	plain, err := r.RenderPayload(t.Context(), without, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, logo := range map[string][]byte{"a transparent PNG": pngLogo(t), "a JPEG": jpegLogo(t)} {
		t.Run(name, func(t *testing.T) {
			if err := r.CheckLogo(t.Context(), logo); err != nil {
				t.Fatal(err)
			}
			p := sample()
			p.Seller.LogoSHA256 = hash(logo)
			got, err := r.RenderPayload(t.Context(), p, false, logo)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(got, plain) || !bytes.Contains(got, []byte("/Subtype/Image")) {
				t.Error("the PDF has no image")
			}
			// The check of an issue prints without the logo, which the caller does not have.
			if details, err := r.CheckPayload(t.Context(), p); err != nil || details != nil {
				t.Errorf("check: %v, %v", details, err)
			}
			for name, other := range map[string][]byte{"other bytes": []byte("other"), "no bytes": nil} {
				if _, err := r.RenderPayload(t.Context(), p, false, other); !errors.Is(err, ErrLogo) {
					t.Errorf("%s: %v, want ErrLogo", name, err)
				}
			}
			for _, version := range []string{"document-v1", "document-v2"} {
				p.TemplateVersion = version
				if _, err := r.RenderPayload(t.Context(), p, false, logo); !errors.Is(err, ErrUnsupported) {
					t.Errorf("%s with a logo: %v, want ErrUnsupported", version, err)
				}
			}
		})
	}
	if err := r.CheckLogo(t.Context(), []byte("no image")); !errors.Is(err, ErrCompile) {
		t.Errorf("no image: %v", err)
	}
}
