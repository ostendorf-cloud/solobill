// SPDX-License-Identifier: Elastic-2.0

package einvoice_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
)

var update = flag.Bool("update", false, "write the golden files")

// The golden XML of every sample, and what solobill wrote reads back with the sums of the payload.
func TestWrite(t *testing.T) {
	for _, s := range sample.All([]byte("logo")) {
		t.Run(s.Name, func(t *testing.T) {
			got, err := einvoice.WriteDocument(s.Document(), docpayload.ProfileXRechnung)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", "golden", s.Name+".xml")
			if *update {
				if err := os.WriteFile(path, got, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path) //nolint:gosec // A file of the repository.
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("XML (-want +got):\n%s", diff)
			}
			read := read(t, got)
			if read.State != einvoice.StateRead || !read.RulesChecked || len(read.ViolatedRules) != 0 {
				t.Fatalf("state %s, checked %v, rules %v", read.State, read.RulesChecked, read.ViolatedRules)
			}
			c, totals := read.Invoice, s.Payload.Totals
			if c.Number != s.Payload.Number || c.Seller.Name != s.Payload.Seller.LegalName || c.Buyer.Name != s.Payload.Customer.Name {
				t.Errorf("number %q, seller %q, buyer %q", c.Number, c.Seller.Name, c.Buyer.Name)
			}
			if c.NetCents != totals.NetAfterDocumentDiscountCents || c.TaxCents != totals.VATTotalCents || c.GrossCents != totals.GrandTotalCents {
				t.Errorf("sums %d %d %d, want those of %+v", c.NetCents, c.TaxCents, c.GrossCents, totals)
			}
			var lines int64
			for _, l := range c.Lines {
				lines += l.NetCents
			}
			if lines != totals.NetTotalCents {
				t.Errorf("lines add to %d, want %d", lines, totals.NetTotalCents)
			}
		})
	}
}

func TestSpecification(t *testing.T) {
	p := sample.Base()
	zugferd, err := einvoice.Write(p, docpayload.ProfileZUGFeRD)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(zugferd, []byte("xrechnung")) || bytes.Contains(zugferd, []byte("peppol")) {
		t.Error("ZUGFeRD names the specification of XRechnung")
	}
}

// A service outside the EU is not subject to VAT: its XML names no VAT ID (BR-O-02).
func TestOutsideTheScopeHasNoVATID(t *testing.T) {
	for _, s := range sample.All(nil) {
		if s.Payload.TaxCase != docpayload.TaxCaseThirdCountryService {
			continue
		}
		got, err := einvoice.WriteDocument(s.Document(), docpayload.ProfileZUGFeRD)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), `schemeID="VA"`) {
			t.Errorf("%s names a VAT ID", s.Name)
		}
	}
}

func TestProfiles(t *testing.T) {
	type payload = docpayload.FrozenPayloadV3
	for name, tt := range map[string]struct {
		change             func(*payload)
		zugferd, xrechnung []string
	}{
		"complete": {func(*payload) {}, nil, nil},
		"no tax identity": {
			func(p *payload) { p.Seller.TaxNumber, p.Seller.VATID = "", "" },
			[]string{"seller.tax_number"},
			[]string{"seller.tax_number"},
		},
		"a VAT ID without a country": {func(p *payload) { p.Customer.VATID = "123" }, []string{"customer.vat_id"}, []string{"customer.vat_id"}},
		"a VAT ID of no country":     {func(p *payload) { p.Customer.VATID = "ZZ1" }, []string{"customer.vat_id"}, []string{"customer.vat_id"}},
		"a VAT ID of Greece":         {func(p *payload) { p.Customer.VATID = "EL123456789" }, nil, nil},
		"a cash discount":            {func(p *payload) { p.PaymentTerms = "Zahlbar in 14 Tagen.\n#SKONTO#TAGE=7#PROZENT=2.00#" }, nil, nil},
		"a malformed cash discount": {
			func(p *payload) { p.PaymentTerms = "#SKONTO#TAGE=7#PROZENT=2#" },
			nil,
			[]string{"payment_terms"},
		},
		"nothing says when to pay": {func(p *payload) { p.DueDate, p.PaymentTerms = "", "" }, []string{"due_date"}, []string{"due_date"}},
		"no phone":                 {func(p *payload) { p.Seller.Phone = "" }, nil, []string{"seller.phone"}},
		"no email of the seller":   {func(p *payload) { p.Seller.Email = "" }, nil, []string{"seller.email"}},
		"no email of the buyer": {
			func(p *payload) { p.EInvoice.BuyerAddress = docpayload.ElectronicAddress{} },
			nil,
			[]string{"customer.email"},
		},
		"no buyer reference": {func(p *payload) { p.EInvoice.BuyerReference = "" }, nil, []string{"buyer_reference"}},
		"no IBAN":            {func(p *payload) { p.Seller.IBAN = "" }, nil, []string{"seller.iban"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := sample.Base()
			tt.change(&p)
			got := einvoice.Profiles(p)
			want := []einvoice.Availability{
				{Profile: docpayload.ProfileZUGFeRD, Available: tt.zugferd == nil, Missing: tt.zugferd},
				{Profile: docpayload.ProfileXRechnung, Available: tt.xrechnung == nil, Missing: tt.xrechnung},
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Profiles() (-want +got):\n%s", diff)
			}
		})
	}
}

// A rule that no field check foresees is named by its code.
func TestProfilesNameABrokenRule(t *testing.T) {
	p := sample.Base()
	p.Lines[0].Unit = "unknown" // No unit code (BR-23).
	got := einvoice.Profiles(p)
	if got[0].Available || got[1].Available || !slices.ContainsFunc(got[1].Missing, func(s string) bool { return strings.HasPrefix(s, "BR-") }) {
		t.Errorf("Profiles() = %+v", got)
	}
}

func TestQuoteHasNoFormat(t *testing.T) {
	p := sample.Base()
	p.Type = docpayload.TypeOffer
	if got := einvoice.Profiles(p); got != nil {
		t.Errorf("Profiles() = %+v", got)
	}
}

func TestLeitwegID(t *testing.T) {
	for id, want := range map[string]bool{
		"04011000-1234512345-06": true,
		"04011000-1234512345-07": false,
		"991-33333TEST-33":       true,
		"04011000":               false,
		"PO-7":                   false,
		"":                       false,
	} {
		if got := einvoice.IsLeitwegID(id); got != want {
			t.Errorf("IsLeitwegID(%q) = %v", id, got)
		}
	}
	_, buyer := einvoice.Addresses("", "04011000-1234512345-07", "b@example.com")
	if buyer.Scheme != docpayload.SchemeEmail {
		t.Errorf("a wrong check digit gives the scheme %q", buyer.Scheme)
	}
}

// The introduction is a note of its own, between the subject and the closing text, and decides
// nothing about the formats. A payload that lost it is no e-invoice at all.
func TestTheIntroductionIsANote(t *testing.T) {
	t.Parallel()
	all := sample.All(nil)
	s := all[slices.IndexFunc(all, func(s sample.Sample) bool { return s.Introduction != "" })]
	p := s.Document()
	data, err := einvoice.WriteDocument(p, docpayload.ProfileZUGFeRD)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{p.Subject, p.Introduction, p.Notes}, read(t, data).Invoice.Notes); diff != "" {
		t.Errorf("notes (-want +got):\n%s", diff)
	}
	plain := p.FrozenPayloadV3
	plain.Version, plain.TemplateVersion = docpayload.Version3, docpayload.TemplateCurrent
	if diff := cmp.Diff(einvoice.Profiles(plain), einvoice.ProfilesOf(p)); diff != "" {
		t.Errorf("formats (-without +with):\n%s", diff)
	}
	if _, err := einvoice.Write(p.FrozenPayloadV3, docpayload.ProfileXRechnung); err == nil {
		t.Error("an e-invoice dropped its introduction")
	}
}
