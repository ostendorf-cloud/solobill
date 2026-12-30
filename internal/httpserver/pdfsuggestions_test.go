// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"slices"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
)

func TestPDFSuggestions(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"lexoffice", "papierkram"} {
		t.Run(source, func(t *testing.T) {
			t.Parallel()
			d := suggestPDF(einvoice.Received{PDFText: "Rechnung RE-9\nDatum: 04.03.2025\nGesamtbetrag: 119,00", Invoice: &einvoice.Content{Number: "RE-9", TypeCode: "380", Currency: "EUR", GrossCents: 10000}}, "id")
			if d.Fields["gross"] != "100.00" || d.Sources["gross"] != "xml" || d.Fields["issue_date"] != "2025-03-04" || !slices.Contains(d.Warnings, "conflict:gross") {
				t.Fatal(d)
			}
			list := "Belegtyp;Belegnummer;due_date\nRechnung;RE-9;01.04.2025\n"
			if source == "papierkram" {
				list = "Rechnungsnummer;due_date\nRE-9;01.04.2025\n"
			}
			u := pdfUpload{source: source, review: []gen.PdfReview{d}, lists: [][]byte{[]byte(list)}}
			if err := u.matchLists(); err != nil || d.Fields["due_date"] != "2025-04-01" {
				t.Fatalf("match: %+v %v", u.review, err)
			}
			u.lists = append(u.lists, []byte(list))
			if err := u.matchLists(); err != nil || !slices.Contains(u.review[0].Warnings, "unmatched") {
				t.Fatalf("ambiguity: %+v %v", u.review, err)
			}
		})
	}
}
