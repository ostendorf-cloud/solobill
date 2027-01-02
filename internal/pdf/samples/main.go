// SPDX-License-Identifier: Elastic-2.0

// Command samples writes the PDFs that the mock API of the web app shows beside the forms of its
// invented drafts: an invoice, a quote, a correction and a cancellation. Every name is made up.
//
//	go run ./internal/pdf/samples apps/app/e2e/samples
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "samples:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("give the folder to write into")
	}
	renderer := pdf.New(pdf.Options{})
	for name, p := range drafts() {
		content, err := renderer.RenderDocument(ctx, p, true, nil)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		path := filepath.Join(args[0], name+".pdf")
		if err := os.WriteFile(path, content, 0o644); err != nil { //nolint:gosec // A file of the repository.
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// drafts are the documents of the demo data in apps/app/e2e/mock-api.ts.
func drafts() map[string]docpayload.FrozenPayloadV5 {
	line := func(text string, quantity int64, unit string, price int64) docpayload.Line {
		return docpayload.Line{Description: text, QuantityThousandths: quantity, Unit: unit, UnitPriceCents: price, VATRatePermyriad: 1900}
	}
	base := docpayload.FrozenPayloadV3{FrozenPayloadV2: docpayload.FrozenPayloadV2{
		FrozenPayloadV1: docpayload.FrozenPayloadV1{
			Version: docpayload.Version5, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman,
			VATRegime: docpayload.RegimeStandard, TemplateVersion: docpayload.IntroductionTemplate, Currency: docpayload.CurrencyEUR,
			IssueDate: "2026-12-31", DueDate: "2027-01-14",
			ServicePeriod: &docpayload.ServicePeriod{From: "2026-12-01", To: "2026-12-31"},
			Seller: docpayload.SellerSnapshot{
				LegalName: "Erika Muster IT", Email: "erika@example.com", TaxNumber: "12/345/67890",
				Address: docpayload.Address{Street: "Musterweg 1", PostalCode: "12345", City: "Musterstadt", CountryCode: "DE"},
			},
			Customer: docpayload.CustomerSnapshot{
				Name:    "Beispiel GmbH",
				Address: docpayload.Address{Street: "Ring 2", PostalCode: "20095", City: "Hamburg", CountryCode: "DE"},
			},
			PaymentTerms: "Zahlbar bis 14.01.2027.", Notes: "Vielen Dank für die gute Zusammenarbeit.",
		},
		TaxCase: docpayload.TaxCaseDomestic,
	}, Subject: "Wartung Dezember"}
	servers := line("Wartung der Server", 8000, "hour", 11000)
	backup := line("Einrichtung Backup", 1000, "piece", 20000)
	with := func(p docpayload.FrozenPayloadV3, introduction string) docpayload.FrozenPayloadV5 {
		out := docpayload.Current(p)
		out.Introduction = introduction
		return out
	}

	invoice := sample.Calculate(base, []docpayload.Line{servers, backup}, docpayload.Discount{})
	quote := invoice
	quote.Type, quote.ServicePeriod, quote.DueDate, quote.PaymentTerms = docpayload.TypeOffer, nil, "", ""
	quote.ValidUntil, quote.Subject, quote.Notes = "2027-01-31", "Wartung 2027", "Ich freue mich auf deine Antwort."
	corrected := base
	corrected.Type, corrected.Corrects = docpayload.TypeCorrection, &docpayload.DocumentReference{
		ID: "0199f3a2-7c10-7b3e-9d52-000000000001", Number: "RE-20260002", IssueDate: "2026-11-02",
	}
	corrected.Subject = "Projekt Alpen"
	corrected.ServicePeriod = &docpayload.ServicePeriod{From: "2026-10-01", To: "2026-10-31"}
	correction := sample.Calculate(corrected, []docpayload.Line{line("Entwicklung", 38000, "hour", 9000)}, docpayload.Discount{})
	cancellation := corrected
	cancellation.DueDate, cancellation.PaymentTerms, cancellation.Notes = "", "", ""
	cancellation.Lines = []docpayload.Line{}
	cancellation.Totals = docpayload.Totals{VAT: []docpayload.VATBucket{}}
	return map[string]docpayload.FrozenPayloadV5{
		"invoice":      with(invoice, "Vielen Dank für den Auftrag. Ich berechne wie vereinbart:"),
		"quote":        with(quote, "Vielen Dank für die Anfrage. Gern biete ich an:"),
		"correction":   with(correction, "Die Rechnung enthielt zwei Stunden zu viel."),
		"cancellation": with(cancellation, "Das Projekt ist abgesagt."),
	}
}
