// SPDX-License-Identifier: Elastic-2.0

package einvoice_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

func written(t testing.TB) string {
	t.Helper()
	data, err := einvoice.Write(sample.Base(), docpayload.ProfileZUGFeRD)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name) //nolint:gosec // A file of the repository.
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func utf16With(order binary.AppendByteOrder, s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune("\ufeff" + s)) {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestReadProposes(t *testing.T) {
	zugferd := written(t)
	renderer := pdf.New(pdf.Options{TempDir: t.TempDir()})
	hybrid, err := renderer.RenderPayload(t.Context(), sample.Base(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(zugferd, "?>")
	want := &einvoice.Proposal{
		Description: "Erika Beispiel Design RE-20260001",
		Lines: []einvoice.ProposalLine{
			{RatePermyriad: 700, GrossCents: 6417, VATCents: 420},
			{RatePermyriad: 1900, GrossCents: 26775, VATCents: 4275},
		},
	}
	for name, content := range map[string][]byte{
		"CII":               []byte(zugferd),
		"PDF":               hybrid,
		"no declaration":    []byte(strings.TrimSpace(body)),
		"byte order mark":   []byte("\ufeff" + zugferd),
		"UTF-16 big endian": utf16With(binary.BigEndian, zugferd),
		"UTF-16 little":     utf16With(binary.LittleEndian, zugferd),
	} {
		t.Run(name, func(t *testing.T) {
			got := read(t, content)
			if got.State != einvoice.StateRead || got.Proposal == nil {
				t.Fatalf("state %s, reason %s", got.State, got.Reason)
			}
			got.Proposal.ServiceFrom, got.Proposal.ServiceTo = nil, nil
			if diff := cmp.Diff(want, got.Proposal); diff != "" {
				t.Errorf("proposal (-want +got):\n%s", diff)
			}
		})
	}
	small := read(t, []byte(zugferd)).ForSmallBusiness()
	if diff := cmp.Diff([]einvoice.ProposalLine{{GrossCents: 33192}}, small.Proposal.Lines); diff != "" {
		t.Errorf("proposal of a Kleinunternehmer (-want +got):\n%s", diff)
	}
}

func TestReadUBL(t *testing.T) {
	got := read(t, fixture(t, "ubl-invoice.xml"))
	if got.State != einvoice.StateRead || got.Proposal == nil {
		t.Fatalf("state %s, reason %s", got.State, got.Reason)
	}
	if got.Proposal.Description != "Beispiel Lieferant UBL-1" || len(got.Proposal.Lines) != 1 || got.Proposal.Lines[0].GrossCents != 11900 {
		t.Errorf("proposal = %+v", got.Proposal)
	}
}

func TestReadWithoutProposal(t *testing.T) {
	base := written(t)
	replace := func(from, to string) []byte {
		if !strings.Contains(base, from) {
			t.Fatalf("the XML has no %s", from)
		}
		return []byte(strings.ReplaceAll(base, from, to))
	}
	for name, tt := range map[string]struct {
		content []byte
		want    string
	}{
		"reverse charge":  {replace("<ram:CategoryCode>S<", "<ram:CategoryCode>AE<"), einvoice.ReasonReverseCharge},
		"intra community": {replace("<ram:CategoryCode>S<", "<ram:CategoryCode>K<"), einvoice.ReasonIntraCommunity},
		"foreign VAT":     {replace("<ram:CountryID>DE<", "<ram:CountryID>AT<"), einvoice.ReasonForeignVAT},
		"currency":        {replace(">EUR<", ">CHF<"), einvoice.ReasonCurrency},
		"VAT rate":        {replace(">7</ram:RateApplicablePercent>", ">5</ram:RateApplicablePercent>"), einvoice.ReasonVATRate},
		"credit note":     {replace("<ram:TypeCode>380<", "<ram:TypeCode>381<"), einvoice.ReasonCreditNote},
		"self billed":     {replace("<ram:TypeCode>380<", "<ram:TypeCode>389<"), einvoice.ReasonSelfBilled},
	} {
		t.Run(name, func(t *testing.T) {
			got := read(t, tt.content)
			if got.State != einvoice.StateRead || got.Proposal != nil || got.Reason != tt.want {
				t.Errorf("state %s, reason %q, want %q", got.State, got.Reason, tt.want)
			}
		})
	}
}

func TestMain(m *testing.M) {
	einvoice.ServeWorker()
	os.Exit(m.Run())
}

// The race detector makes the process that reads a file many times slower, so the deadline of the
// program would make a test depend on the speed of the host. The tests of the deadline set their own.
var reader = einvoice.NewReader(einvoice.Options{Timeout: 5 * time.Minute})

func read(t testing.TB, content []byte) einvoice.Received {
	t.Helper()
	got, err := reader.Read(t.Context(), content)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The attacks and accidents of an incoming file end as unreadable, never as a long or large read.
func TestReadUnreadable(t *testing.T) {
	_, body, _ := strings.Cut(written(t), "?>")
	doctype := func(dtd, entity string) []byte {
		return []byte(`<?xml version="1.0"?><!DOCTYPE x [` + dtd + `]>` +
			strings.Replace(body, ">RE-20260001<", ">"+entity+"<", 1))
	}
	padding := "<!--" + strings.Repeat("x", einvoice.MaxXMLSize) + "-->"
	// grown adds elements to a valid invoice, which alone makes it costly to read.
	grown := func(elements string) []byte {
		return []byte(strings.Replace(written(t), "</rsm:CrossIndustryInvoice>", elements+"</rsm:CrossIndustryInvoice>", 1))
	}
	var declared strings.Builder
	for i := range 100 {
		fmt.Fprintf(&declared, " xmlns:n%d=%q", i, "urn:x")
	}
	for name, content := range map[string][]byte{
		"an external entity": doctype(`<!ENTITY e SYSTEM "file:///etc/passwd">`, "&e;"),
		"nested entities":    doctype(`<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;">`, "&b;"),
		"more than 5 MiB":    []byte(written(t) + padding),
		"a large attachment": pdfWith(t, []byte(written(t)+padding)),
		"a broken PDF":       []byte("%PDF-1.7\nbroken"),
		"HTML":               []byte("<html><body>x</body></html>"),
		"cut off":            []byte(written(t)[:400]),
		"no XML":             []byte("text"),
		"deep nesting":       grown(strings.Repeat("<a>", 20_000) + strings.Repeat("</a>", 20_000)),
		"very many elements": grown(strings.Repeat("<a/>", 1_200_000)),
		"many namespaces":    grown("<a" + declared.String() + "/>"),
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, content); got.State != einvoice.StateUnreadable {
				t.Errorf("state = %s", got.State)
			}
		})
	}
}

// The check of the rules grows with the square of the number of allowances, so it is left out.
func TestReadDoesNotCheckTheRulesOfARepetitiveInvoice(t *testing.T) {
	const end = "</ram:ApplicableHeaderTradeSettlement>"
	content := strings.Replace(written(t), end, strings.Repeat("<ram:SpecifiedTradeAllowanceCharge/>", 20_000)+end, 1)
	if got := read(t, []byte(content)); got.State != einvoice.StateRead || got.RulesChecked {
		t.Errorf("state %s, rules checked %v", got.State, got.RulesChecked)
	}
}

// pdfWith is a small PDF with a compressed attachment, built by hand.
func pdfWith(t *testing.T, content []byte, more ...string) []byte {
	t.Helper()
	var compressed bytes.Buffer
	w := zlib.NewWriter(&compressed)
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	objects := []string{
		"<</Type/Catalog/Names<</EmbeddedFiles<</Names[(factur-x.xml) 2 0 R]>>>>>>",
		"<</Type/Filespec/F(factur-x.xml)/EF<</F 3 0 R>>>>",
		fmt.Sprintf("<</Type/EmbeddedFile/Filter/FlateDecode/Length %d>>\nstream\n%s\nendstream", compressed.Len(), compressed.String()),
	}
	objects = append(objects, more...)
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, o := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f\r\n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n\r\n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

func TestReadFromAHandMadePDF(t *testing.T) {
	if got := read(t, pdfWith(t, []byte(written(t)))); got.State != einvoice.StateRead {
		t.Errorf("state = %s", got.State)
	}
}

// The largest receipt with the largest XML stays inside the limits of the process that reads a file.
func TestReadTheLargestPDF(t *testing.T) {
	xml := written(t)
	xml += "<!--" + strings.Repeat("x", einvoice.MaxXMLSize-len(xml)-7) + "-->"
	scan := strings.Repeat("s", filestore.MaxSize-1<<20)
	content := pdfWith(t, []byte(xml), fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(scan), scan))
	if got := read(t, content); got.State != einvoice.StateRead {
		t.Errorf("state = %s", got.State)
	}
}

// An invoice of many lines needs far more memory than its bytes, and stays inside that limit too.
func TestReadAnInvoiceOfManyLines(t *testing.T) {
	const start, end = "<ram:IncludedSupplyChainTradeLineItem>", "</ram:IncludedSupplyChainTradeLineItem>"
	xml := written(t)
	from, to := strings.Index(xml, start), strings.Index(xml, end)+len(end)
	if from < 0 || to < len(end) {
		t.Fatal("the sample has no line")
	}
	lines := strings.Repeat(xml[from:to], (einvoice.MaxXMLSize-len(xml))/(to-from))
	got := read(t, []byte(xml[:to]+lines+xml[to:]))
	if got.State != einvoice.StateRead || got.Invoice.LineCount < 2_000 {
		t.Errorf("state = %q", got.State)
	}
}

func TestReadNone(t *testing.T) {
	plain, err := pdf.New(pdf.Options{TempDir: t.TempDir()}).RenderPayload(t.Context(), docpayload.FromV1(sample.Base().FrozenPayloadV1), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"a PDF without an attachment": plain, "an image": []byte("\x89PNG\r\n\x1a\n")} {
		if got := read(t, content); got.State != einvoice.StateNone {
			t.Errorf("%s: state = %s", name, got.State)
		}
	}
}

func TestIsInvoiceXML(t *testing.T) {
	const ubl = `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`
	for content, want := range map[string]bool{
		ubl:                  true,
		"  <!-- x -->" + ubl: true,
		`<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`: true,
		`<Invoice/>`:         false,
		`<html></html>`:      false,
		`<!DOCTYPE html><a>`: false,
		"text " + ubl:        false,
		"":                   false,
	} {
		if got := einvoice.IsInvoiceXML([]byte(content)); got != want {
			t.Errorf("IsInvoiceXML(%q) = %v", content, got)
		}
	}
}

// A seed run of the parser of untrusted files: no input panics or takes a state of its own.
func FuzzRead(f *testing.F) {
	f.Add([]byte(written(f)))
	f.Add([]byte("%PDF-1.7\n"))
	f.Add([]byte("\xff\xfe<\x00a\x00"))
	f.Add([]byte(`<?xml version="1.0"?><a/>`))
	f.Fuzz(func(t *testing.T, content []byte) {
		// In this process: the fuzzer sees no coverage of the one that Read starts.
		switch got := einvoice.Parse(content); got.State {
		case einvoice.StateNone, einvoice.StateUnreadable, einvoice.StateRead:
		default:
			t.Errorf("state = %q", got.State)
		}
	})
}
