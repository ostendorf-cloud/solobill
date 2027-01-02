// SPDX-License-Identifier: Elastic-2.0

package docpayload_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

var update = flag.Bool("update", false, "rewrite the golden file from the current type")

// goldenPath pins every JSON field name of version 1. A stored payload
// is read forever, so a renamed, removed or added field fails here
// first. Regenerating it with -update is a deliberate change of the
// contract and needs a new payload version instead.
var goldenPath = filepath.Join("testdata", "frozen_payload_v1.golden.json")

// everyField sets every field of FrozenPayloadV1 to a non zero value, so
// no omitempty field is missing from the golden file. It is a shape
// fixture, not a valid document.
func everyField() docpayload.FrozenPayloadV1 {
	percent := int32(1000)
	amount := int64(500)

	return docpayload.FrozenPayloadV1{
		Version:         docpayload.Version1,
		Type:            docpayload.TypeCorrection,
		Language:        docpayload.LanguageEnglish,
		VATRegime:       docpayload.RegimeStandard,
		TemplateVersion: "document-v1",
		Currency:        docpayload.CurrencyEUR,
		Number:          "RE-20260009-1",
		NumberValue:     9,
		NumberYear:      2026,
		CorrectionSeq:   1,
		IssueDate:       "2026-12-05",
		ServicePeriod:   &docpayload.ServicePeriod{From: "2026-11-01", To: "2026-11-30"},
		DueDate:         "2026-12-19",
		ValidUntil:      "2026-12-31",
		Seller: docpayload.SellerSnapshot{
			LegalName:          "Example Trading",
			Address:            docpayload.Address{Street: "Main Street 1", Line2: "Building B", PostalCode: "12345", City: "Example City", CountryCode: "DE"},
			TaxNumber:          "12/345/67890",
			VATID:              "DE000000000",
			KleinunternehmerID: "DE-KU-0000000",
			BankName:           "Example Bank",
			IBAN:               "DE00000000000000000000",
			BIC:                "EXAMPLEXXX",
			Email:              "office@example.test",
			Phone:              "+49 000 000000",
			Website:            "https://example.test",
			FooterText:         "Footer",
			LogoSHA256:         "aa",
		},
		Customer: docpayload.CustomerSnapshot{
			ID:      "6f1c2a4e-0000-4000-8000-000000000001",
			Number:  "K-0042",
			Name:    "Customer Ltd",
			Address: docpayload.Address{Street: "Side Street 2", Line2: "c/o Accounts", PostalCode: "54321", City: "Other City", CountryCode: "DE"},
			VATID:   "DE111111111",
		},
		CustomerReference: "PO-7",
		Corrects:          &docpayload.DocumentReference{ID: "6f1c2a4e-0000-4000-8000-000000000003", Number: "RE-20260009", IssueDate: "2026-12-01"},
		Lines: []docpayload.Line{{
			Position:                   1,
			Description:                "Consulting",
			QuantityThousandths:        1000,
			Unit:                       "hour",
			UnitPriceCents:             10000,
			VATRatePermyriad:           1900,
			LineDiscount:               docpayload.Discount{PercentPermyriad: &percent, AmountCents: &amount},
			NetAfterLineDiscountCents:  9000,
			DocumentDiscountShareCents: 100,
			NetAfterAllDiscountsCents:  8900,
		}},
		DocumentDiscount: docpayload.Discount{PercentPermyriad: &percent, AmountCents: &amount},
		Totals: docpayload.Totals{
			NetTotalCents:                 9000,
			DocumentDiscountCents:         100,
			NetAfterDocumentDiscountCents: 8900,
			VAT:                           []docpayload.VATBucket{{RatePermyriad: 1900, NetCents: 8900, VATCents: 1691}},
			VATTotalCents:                 1691,
			GrandTotalCents:               10591,
		},
		TaxNote:      "Note",
		PaymentTerms: "14 days",
		Notes:        "Thanks",
		Imported:     true,
		Original:     &docpayload.OriginalDocument{FileID: "6f1c2a4e-0000-4000-8000-000000000002", SHA256: "bb"},
	}
}

func TestGoldenFieldNames(t *testing.T) {
	t.Parallel()

	// Version 1 is no longer written, so its encoding is the one of its type.
	data, err := json.Marshal(everyField())
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var got bytes.Buffer
	if err := json.Indent(&got, data, "", "  "); err != nil {
		t.Fatalf("indent: %v", err)
	}
	got.WriteByte('\n')

	if *update {
		if err := os.WriteFile(goldenPath, got.Bytes(), 0o600); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}

	want, err := os.ReadFile(goldenPath) //nolint:gosec // A file of the repository.
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("FrozenPayloadV1 JSON differs from %s; a version 1 field must never change\n got: %s\nwant: %s", goldenPath, got.Bytes(), want)
	}

	if _, err := docpayload.Unmarshal(want); err != nil {
		t.Errorf("Unmarshal(golden) error = %v", err)
	}
}

func TestGoldenFieldNamesOfVersion2(t *testing.T) {
	t.Parallel()

	every := docpayload.FrozenPayloadV2{
		FrozenPayloadV1: everyField(), TaxCase: docpayload.TaxCaseExempt, TaxExemptionReason: "reason",
		EInvoice: docpayload.EInvoice{
			Profiles: []string{docpayload.ProfileZUGFeRD, docpayload.ProfileXRechnung}, BuyerReference: "04011000-1234512345-06",
			SellerContact: "Erika Muster",
			SellerAddress: docpayload.ElectronicAddress{Scheme: docpayload.SchemeEmail, Address: "seller@example.com"},
			BuyerAddress:  docpayload.ElectronicAddress{Scheme: docpayload.SchemeLeitwegID, Address: "04011000-1234512345-06"},
		},
	}
	every.Version = docpayload.Version2
	data, err := docpayload.MarshalV2(every)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var got bytes.Buffer
	if err := json.Indent(&got, data, "", "  "); err != nil {
		t.Fatalf("indent: %v", err)
	}
	got.WriteByte('\n')

	const path = "testdata/frozen_payload_v2.golden.json"
	if *update {
		if err := os.WriteFile(path, got.Bytes(), 0o600); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("FrozenPayloadV2 JSON differs from %s; a version 2 field must never change\n got: %s\nwant: %s", path, got.Bytes(), want)
	}
	read, err := docpayload.Unmarshal(want)
	if err != nil {
		t.Fatalf("Unmarshal(golden) error = %v", err)
	}
	if diff := cmp.Diff(every, read.FrozenPayloadV2); diff != "" {
		t.Errorf("Unmarshal(golden) differs (-want +got):\n%s", diff)
	}
}

func TestVersion1ReadsAsDomesticWithoutFormats(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(goldenPath) //nolint:gosec // A file of the repository.
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	got, err := docpayload.Unmarshal(data)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Version != docpayload.Version1 || got.TaxCase != docpayload.TaxCaseDomestic || len(got.EInvoice.Profiles) != 0 {
		t.Errorf("version %d, case %q, formats %v", got.Version, got.TaxCase, got.EInvoice.Profiles)
	}
}

func TestGoldenVersion3(t *testing.T) {
	t.Parallel()
	p := docpayload.FromV1(everyField())
	p.Version = docpayload.Version3
	p.TemplateVersion = "document-v5"
	p.Subject = "Workshop"
	p.SellerOwner = "Example"
	p.Cash = &docpayload.CashSettlement{PaidCents: p.Totals.GrandTotalCents, PaymentDate: p.IssueDate, AccountID: "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e"}
	data, err := docpayload.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/frozen_payload_v3.golden.json"
	if *update {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := docpayload.Unmarshal(want)
	if err != nil || !bytes.Equal(data, want) || !cmp.Equal(p, got) {
		t.Fatalf("version 3 changed: %v", err)
	}
}

func TestGoldenVersion4(t *testing.T) {
	t.Parallel()
	base := docpayload.FromV1(everyField())
	base.Imported = false
	base.Type, base.Version, base.TemplateVersion = docpayload.TypeOffer, docpayload.Version4, docpayload.QuoteTemplate
	base.DocumentDiscount.PercentPermyriad = nil
	base.Lines[0].LineDiscount.AmountCents = nil
	doc, line := "Volume", "Service"
	p := docpayload.FrozenPayloadV4{FrozenPayloadV3: base, Reasons: &docpayload.DiscountReasons{Document: &doc, Lines: []*string{&line}}}
	data, err := docpayload.Encode(docpayload.FrozenPayloadV5{FrozenPayloadV4: p})
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/frozen_payload_v4.golden.json"
	if *update {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := docpayload.Read(want)
	if err != nil || !bytes.Equal(data, want) || !cmp.Equal(p, got.FrozenPayloadV4) || got.Introduction != "" {
		t.Fatalf("version 4 changed: %v", err)
	}
}

func TestGoldenVersion5(t *testing.T) {
	t.Parallel()
	base := docpayload.FromV1(everyField())
	base.Imported = false
	base.Type, base.Version, base.TemplateVersion = docpayload.TypeOffer, docpayload.Version5, docpayload.IntroductionTemplate
	base.DocumentDiscount.PercentPermyriad = nil
	base.Lines[0].LineDiscount.AmountCents = nil
	doc, line := "Volume", "Service"
	p := docpayload.FrozenPayloadV5{
		FrozenPayloadV4: docpayload.FrozenPayloadV4{FrozenPayloadV3: base, Reasons: &docpayload.DiscountReasons{Document: &doc, Lines: []*string{&line}}},
		Introduction:    "Thank you for your order.\nThis is what we agreed:",
	}
	data, err := docpayload.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/frozen_payload_v5.golden.json"
	if *update {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := docpayload.Read(want)
	if err != nil || !bytes.Equal(data, want) || !cmp.Equal(p, got) {
		t.Fatalf("version 5 changed: %v", err)
	}
	if _, err := docpayload.Unmarshal(want); !errors.Is(err, docpayload.ErrUnsupportedVersion) {
		t.Errorf("a reader without the introduction took version 5: %v", err)
	}
	if _, err := docpayload.Read(bytes.Replace(want, []byte(`"introduction"`), []byte(`"intro"`), 1)); err == nil {
		t.Error("an unknown field was read")
	}
}

func TestVersion5HoldsItsIntroduction(t *testing.T) {
	t.Parallel()
	valid := func() docpayload.FrozenPayloadV5 {
		base := docpayload.FromV1(everyField())
		base.Imported = false
		base.Version, base.TemplateVersion = docpayload.Version5, docpayload.IntroductionTemplate
		p := docpayload.Current(base)
		p.Introduction = "Hello"
		return p
	}
	if _, err := docpayload.Encode(valid()); err != nil {
		t.Fatal(err)
	}
	reason := "Volume"
	for name, change := range map[string]func(*docpayload.FrozenPayloadV5){
		"lost":                  func(p *docpayload.FrozenPayloadV5) { *p = docpayload.Current(p.FrozenPayloadV3) },
		"blank":                 func(p *docpayload.FrozenPayloadV5) { p.Introduction = " \n" },
		"too long":              func(p *docpayload.FrozenPayloadV5) { p.Introduction = strings.Repeat("ä", 1001) },
		"in an earlier version": func(p *docpayload.FrozenPayloadV5) { p.Version = docpayload.Version3 },
		"another template":      func(p *docpayload.FrozenPayloadV5) { p.TemplateVersion = "document-v5" },
		"reasons on an invoice": func(p *docpayload.FrozenPayloadV5) {
			p.Reasons = &docpayload.DiscountReasons{Document: &reason, Lines: make([]*string, len(p.Lines))}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := valid()
			change(&p)
			if _, err := docpayload.Encode(p); err == nil {
				t.Error("encoded")
			}
		})
	}
}

// A stored payload stays readable with the template it was issued with.
func TestVersions4And5ReadTheirTemplates(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		version  int
		template string
		valid    bool
	}{
		{docpayload.Version4, "document-v6", true},
		{docpayload.Version4, "document-v8", true},
		{docpayload.Version4, "document-v5", false},
		{docpayload.Version4, "document-v7", false},
		{docpayload.Version5, "document-v7", true},
		{docpayload.Version5, "document-v8", true},
		{docpayload.Version5, "document-v5", false},
		{docpayload.Version5, "document-v6", false},
	} {
		t.Run(fmt.Sprintf("version %d with %s", tt.version, tt.template), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(fmt.Sprintf("testdata/frozen_payload_v%d.golden.json", tt.version))
			if err != nil {
				t.Fatal(err)
			}
			old := regexp.MustCompile(`"template_version":\s*"document-v\d"`)
			if !old.Match(data) {
				t.Fatal("the golden file names no template")
			}
			data = old.ReplaceAll(data, []byte(`"template_version":"`+tt.template+`"`))
			p, err := docpayload.Read(data)
			if (err == nil) != tt.valid {
				t.Fatalf("Read() error = %v, valid %v", err, tt.valid)
			}
			if _, err := docpayload.Encode(p); (err == nil) != tt.valid {
				t.Errorf("Encode() error = %v, valid %v", err, tt.valid)
			}
		})
	}
}
