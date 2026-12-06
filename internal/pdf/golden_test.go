// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

var update = flag.Bool("update", false, "rewrite the fixtures and golden files from the current code")

func writeOrCompare(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}

		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s (run go test ./internal/pdf -update to create it): %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the generated output (run go test ./internal/pdf -update and review the diff)\ngot:\n%s", path, got)
	}
}

// renderCase is one golden render: a fixture, issued or as a draft,
// with the test logo or without.
type renderCase struct {
	name    string
	fixture string
	draft   bool
	logo    bool
}

func renderCases() []renderCase {
	cases := make([]renderCase, 0, len(fixtures)+1)
	for _, f := range fixtures {
		cases = append(cases, renderCase{name: f.name, fixture: f.name, logo: f.logo})
	}

	return append(cases, renderCase{name: "offer-de-draft", fixture: "offer-de", draft: true})
}

// logoOf is the logo bytes a case renders with, nil without a logo.
func (c renderCase) logoOf(t *testing.T) []byte {
	t.Helper()
	if !c.logo {
		return nil
	}

	return readLogo(t)
}

// TestGoldenCells proves a golden case exists for every VAT regime,
// document type and language the templates print, issued with the
// current template.
func TestGoldenCells(t *testing.T) {
	covered := map[string]bool{}
	for _, f := range fixtures {
		p := loadFixture(t, f.name)
		if p.TemplateVersion == CurrentTemplateVersion {
			covered[p.VATRegime+"/"+p.Type+"/"+p.Language] = true
		}
	}
	for _, regime := range []string{docpayload.RegimeStandard, docpayload.RegimeKleinunternehmer} {
		for _, typ := range []string{docpayload.TypeInvoice, docpayload.TypeCorrection, docpayload.TypeOffer} {
			for lang := range labelsByLanguage {
				if cell := regime + "/" + typ + "/" + lang; !covered[cell] {
					t.Errorf("no golden case for %s", cell)
				}
			}
		}
	}
}

// TestFixtures keeps the payload fixtures in step with internal/money
// and proves each one is a valid frozen payload.
func TestFixtures(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			p := f.build(t)
			if problems := docpayload.Validate(p); len(problems) > 0 {
				t.Fatalf("fixture is not a valid payload: %v", problems)
			}
			if err := CheckPrintable(p); err != nil {
				t.Fatalf("fixture is not printable: %v", err)
			}
			data, err := docpayload.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			writeOrCompare(t, fixturePath(f.name), indentJSON(t, data))
		})
	}
}

// TestGolden compares the data file Typst reads, which holds every text
// the PDF prints, with a golden file per case.
func TestGolden(t *testing.T) {
	for _, c := range renderCases() {
		t.Run(c.name, func(t *testing.T) {
			src, err := BuildSourceWithLogo(loadFixture(t, c.fixture), c.draft, c.logoOf(t))
			if err != nil {
				t.Fatal(err)
			}
			writeOrCompare(t, goldenPath(c.name), src.Data)
		})
	}
}

// TestIssuingWritesTheCurrentTemplate keeps the version issuing freezes
// equal to the one this package renders new documents with.
func TestIssuingWritesTheCurrentTemplate(t *testing.T) {
	t.Parallel()
	if docpayload.TemplateCurrent != CurrentTemplateVersion {
		t.Errorf("docpayload.TemplateCurrent = %q, want %q", docpayload.TemplateCurrent, CurrentTemplateVersion)
	}
	if _, ok := templates[docpayload.TemplateDocumentV1]; !ok {
		t.Errorf("%s is not shipped any more", docpayload.TemplateDocumentV1)
	}
}

// templateHashes pins every shipped template version. A stored payload
// names its version forever, so a shipped template never changes.
var templateHashes = map[string]string{
	"document-v1": "7054e771c104f9298550f5cdbff4b4da84224022aa0091f51d4e13d579da857f",
	"document-v2": "e647dc56e1a4adcc0b7a1f0869b9b4e7e8cdb26bb655967d8b587505a8f26510",
}

func TestTemplateHashes(t *testing.T) {
	for version, file := range templates {
		b, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		got := hex.EncodeToString(sum[:])
		want, ok := templateHashes[version]
		if !ok {
			t.Errorf("template %s has no pinned hash: add %q to templateHashes", version, got)

			continue
		}
		if got != want {
			t.Errorf("template %s changed (sha256 %s, pinned %s). A shipped template version never changes: "+
				"add the change as a new version (document-v2) and keep %s as it is", version, got, want, version)
		}
	}
}

// renderAll renders every case once with the real Typst binary.
func renderAll(t *testing.T) map[string][]byte {
	t.Helper()
	bin := typstOrSkip(t)
	r := New(Options{Binary: bin, TempDir: t.TempDir()})
	out := map[string][]byte{}
	for _, c := range renderCases() {
		payload, err := os.ReadFile(fixturePath(c.fixture))
		if err != nil {
			t.Fatal(err)
		}
		pdf, err := r.RenderWithLogo(context.Background(), payload, c.draft, c.logoOf(t))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		out[c.name] = pdf
	}

	return out
}

// TestTextGolden compares the text pdftotext extracts in layout mode
// with a golden file per case: what a reader sees, not only the data.
func TestTextGolden(t *testing.T) {
	pdftotext := toolOrSkip(t, "pdftotext")
	pdfs := renderAll(t)
	dir := t.TempDir()
	for _, c := range renderCases() {
		t.Run(c.name, func(t *testing.T) {
			in := filepath.Join(dir, c.name+".pdf")
			if err := os.WriteFile(in, pdfs[c.name], 0o600); err != nil {
				t.Fatal(err)
			}
			text, err := exec.CommandContext(context.Background(), pdftotext, "-layout", "-enc", "UTF-8", in, "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			writeOrCompare(t, filepath.Join("testdata", "golden", c.name+".txt"), text)
		})
	}
}

// TestPDFHashes pins the bytes of every case to the Typst version, so a
// Typst bump, a font change or a layout change shows as a diff of
// testdata/golden/pdf-sha256.txt.
func TestPDFHashes(t *testing.T) {
	pdfs := renderAll(t)
	version, err := exec.CommandContext(context.Background(), typstOrSkip(t), "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", strings.TrimSpace(string(version)))
	for _, c := range renderCases() {
		sum := sha256.Sum256(pdfs[c.name])
		fmt.Fprintf(&b, "%s  %s.pdf\n", hex.EncodeToString(sum[:]), c.name)
	}
	writeOrCompare(t, filepath.Join("testdata", "golden", "pdf-sha256.txt"), []byte(b.String()))
}

func loadFixture(t *testing.T, name string) docpayload.FrozenPayloadV1 {
	t.Helper()
	data, err := os.ReadFile(fixturePath(name))
	if err != nil {
		t.Fatal(err)
	}
	p, err := docpayload.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}

	return p
}
