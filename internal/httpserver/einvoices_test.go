// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	pdfreader "github.com/speedata/pdfdisassembler"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

// eShop is a standard rated business and an authority that hold every field of an e-invoice.
func (p person) eShop() books {
	p.f.t.Helper()
	b := p.taxed()
	full := seller("standard")
	delete(full, "vat_regime_period")
	extra := object{
		"street": "Ring 1", "postal_code": "10115", "city": "Berlin", "country_code": "DE", "tax_number": "1/2/3",
		"vat_id": "DE123456789", "iban": "DE02120300000000202051", "email": "s@example.com", "phone": "+49 30 1234567",
		"contact_name": "Erika Muster",
	}
	for k, v := range extra {
		full[k] = v
	}
	call[gen.Business](p, http.MethodPut, b.base, full, http.StatusOK)
	b.customer = call[gen.Customer](p, http.MethodPost, b.base+"/customers", object{
		"name": "Amt für Beispiele", "street": "Weg 2", "postal_code": "20095", "city": "Hamburg", "country_code": "DE",
		"email": "amt@example.com", "buyer_reference": "04011000-1234512345-06", "vat_id": "DE987654321",
	}, http.StatusCreated).Id.String()
	return b
}

func (s shop) eDraft(change object) gen.Invoice {
	s.f.t.Helper()
	input := s.input(1900)
	input["payment_terms"], input["buyer_reference"] = "Zahlbar sofort.", "04011000-1234512345-06"
	for k, v := range change {
		input[k] = v
	}
	return call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", input, http.StatusCreated)
}

func xmlAttached(t *testing.T, content []byte) bool {
	t.Helper()
	r, err := pdfreader.Open(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	return len(r.EmbeddedFiles()) == 1
}

func (s shop) xrechnung(invoice gen.Invoice) []byte {
	s.f.t.Helper()
	w := s.download("/invoices/" + invoice.Id.String() + "/xrechnung")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/xml" ||
		!strings.Contains(w.Header().Get("Content-Disposition"), ".xml") {
		s.f.t.Fatalf("xrechnung: %d %v %s", w.Code, w.Header(), w.Body)
	}
	return w.Body.Bytes()
}

func TestAnInvoiceIsIssuedAsAnEInvoice(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).eShop().shop
	draft := s.eDraft(nil)
	all := &gen.EInvoiceFormats{
		Zugferd:   gen.EInvoiceFormat{Available: true, Missing: []string{}},
		Xrechnung: gen.EInvoiceFormat{Available: true, Missing: []string{}},
	}
	if diff := cmp.Diff(all, draft.EInvoice); diff != "" {
		t.Errorf("formats of the draft (-want +got):\n%s", diff)
	}
	refused(s.person, http.MethodGet, s.base+"/invoices/"+draft.Id.String()+"/xrechnung", nil, http.StatusConflict, gen.NotIssued)

	issued := s.issue(draft)
	if !xmlAttached(t, s.pdf(issued)) {
		t.Error("the PDF has no XML")
	}

	// Every download at the same time gets the one stored file.
	files := make([][]byte, 4)
	var wg sync.WaitGroup
	for i := range files {
		wg.Go(func() { files[i] = s.download("/invoices/" + issued.Id.String() + "/xrechnung").Body.Bytes() })
	}
	wg.Wait()
	first := s.xrechnung(issued)
	for _, got := range files {
		if !bytes.Equal(got, first) {
			t.Errorf("two downloads differ:\n%s\n%s", got, first)
		}
	}
	// Later data changes nothing of what was issued.
	call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, object{"name": "Other"}, http.StatusOK)
	if !bytes.Equal(s.xrechnung(issued), first) {
		t.Error("the XRechnung changed with the customer")
	}
	s.f.changes(s.id, "invoice.xrechnung_stored")
}

func TestWhatIsMissingLeavesAPlainPDF(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	draft := s.draft(0)
	if draft.EInvoice == nil || draft.EInvoice.Zugferd.Available || len(draft.EInvoice.Zugferd.Missing) == 0 {
		t.Fatalf("formats = %+v", draft.EInvoice)
	}
	issued := s.issue(draft)
	if xmlAttached(t, s.pdf(issued)) {
		t.Error("the PDF has an XML")
	}
	refused(s.person, http.MethodGet, s.base+"/invoices/"+issued.Id.String()+"/xrechnung", nil, http.StatusConflict, gen.NotAnEInvoice)
}

func TestATaxCaseStaysWithItsDocuments(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).eShop()
	s := b.shop

	// A rate in reverse charge is refused.
	input := s.input(1900)
	input["tax_case"] = "reverse_charge"
	refused(s.person, http.MethodPost, s.base+"/invoices", input, http.StatusBadRequest, gen.InvalidRequest)

	quoteInput := object{
		"customer_id": s.customer, "valid_until": s.f.today(), "tax_case": "exempt", "tax_exemption_reason": "Steuerfrei nach § 4 Nr. 21 UStG.",
		"lines": []object{{"description": "Kurs", "quantity_thousandths": 1000, "unit": "hour", "unit_price_cents": 9000, "vat_rate_permyriad": 0}},
	}
	quote := s.issueQuote(call[gen.Quote](s.person, http.MethodPost, s.base+"/quotes", quoteInput, http.StatusCreated))
	converted := call[gen.Invoice](s.person, http.MethodPost, s.base+"/quotes/"+quote.Id.String()+"/convert", nil, http.StatusCreated)
	if converted.TaxCase != "exempt" || converted.TaxExemptionReason == "" || converted.BuyerReference == "" {
		t.Errorf("converted: case %q, reason %q, reference %q", converted.TaxCase, converted.TaxExemptionReason, converted.BuyerReference)
	}

	issued := s.issue(s.eDraft(object{"tax_case": "reverse_charge", "lines": s.input(0)["lines"]}))
	if issued.TaxCase != "reverse_charge" || issued.Totals.VatCents != 0 {
		t.Fatalf("issued: case %q, VAT %d", issued.TaxCase, issued.Totals.VatCents)
	}
	if xml := s.xrechnung(issued); !bytes.Contains(xml, []byte(">AE<")) {
		t.Error("the XML has no reverse charge")
	}
	correction := s.follow(issued, "correct")
	if correction.TaxCase != "reverse_charge" {
		t.Errorf("correction: case %q", correction.TaxCase)
	}
	cancellation := s.follow(issued, "cancel")
	if cancellation.TaxCase != "reverse_charge" {
		t.Errorf("cancellation: case %q", cancellation.TaxCase)
	}

	// Its payment is tax free income.
	other := s.issue(s.eDraft(object{"tax_case": "reverse_charge", "lines": s.input(0)["lines"]}))
	paid := call[gen.Booking](s.person, http.MethodPost, s.base+"/invoices/"+other.Id.String()+"/payments", object{
		"amount_cents": other.Totals.GrossCents, "payment_date": s.f.today(), "money_account_id": b.account,
	}, http.StatusCreated)
	if len(paid.Lines) != 1 || paid.Lines[0].Category != "tax_free_income" {
		t.Errorf("payment = %+v", paid.Lines)
	}
}

func TestAReceivedEInvoiceProposesItsExpense(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).eShop().shop
	issued := s.issue(s.eDraft(nil))
	for name, content := range map[string][]byte{"r.pdf": s.pdf(issued), "r.xml": s.xrechnung(issued)} {
		r := s.receipt(name, content)
		got := call[gen.ReceivedEInvoice](s.person, http.MethodGet, s.base+"/receipts/"+r.Id.String()+"/e-invoice", nil, http.StatusOK)
		if got.State != "read" || got.Invoice == nil || got.Proposal == nil || got.Invoice.Seller.Name == "" || len(got.Proposal.Lines) == 0 || got.Invoice.GrossCents != issued.Totals.GrossCents {
			t.Errorf("%s = %+v", name, got)
		}
	}
	plain := s.receipt("p.pdf", aPDF)
	got := call[gen.ReceivedEInvoice](s.person, http.MethodGet, s.base+"/receipts/"+plain.Id.String()+"/e-invoice", nil, http.StatusOK)
	if got.State != "unreadable" || got.Invoice != nil {
		t.Errorf("a broken PDF = %+v", got)
	}

	theirs := f.person(bob).shop()
	refused(theirs.person, http.MethodGet, theirs.base+"/receipts/"+plain.Id.String()+"/e-invoice", nil, http.StatusNotFound, gen.NotFound)
	refused(theirs.person, http.MethodGet, theirs.base+"/invoices/"+issued.Id.String()+"/xrechnung", nil, http.StatusNotFound, gen.NotFound)
}

// A change of the regime after the issue must not leave an invoice that cannot be canceled.
func TestACancellationKeepsACaseTheNewRegimeDoesNotKnow(t *testing.T) {
	for _, taxCase := range []string{"reverse_charge", "exempt"} {
		t.Run(taxCase, func(t *testing.T) {
			f := newFixture(t)
			s := f.person(ada).eShop().shop
			change := object{"tax_case": taxCase, "lines": s.input(0)["lines"]}
			if taxCase == "exempt" {
				change["tax_exemption_reason"] = "Steuerfrei nach § 4 Nr. 21 UStG."
			}
			issued := s.issue(s.eDraft(change))
			call[gen.VatRegimePeriod](s.person, http.MethodPost, s.base+"/vat-regime-periods",
				object{"valid_from": s.f.today(), "regime": "kleinunternehmer"}, http.StatusCreated)

			draft := s.follow(issued, "cancel")
			if draft.VatRegime != "standard" || draft.SaveVatRegime == nil || *draft.SaveVatRegime != "standard" {
				t.Fatalf("regime %s, on save %v", draft.VatRegime, draft.SaveVatRegime)
			}
			saved := call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+draft.Id.String(), object{
				"customer_id": s.customer, "tax_case": taxCase, "tax_exemption_reason": issued.TaxExemptionReason,
				"service_date_from": s.f.today(), "service_date_to": s.f.today(), "buyer_reference": issued.BuyerReference,
				"lines": []object{}, "revision": draft.Revision,
			}, http.StatusOK)
			if canceled := s.issue(saved); string(canceled.TaxCase) != taxCase || canceled.VatRegime != "standard" {
				t.Errorf("canceled: case %s, regime %s", canceled.TaxCase, canceled.VatRegime)
			}
		})
	}
}

// The proposal takes the VAT regime of the end of the service, as the booking does.
func TestAProposalTakesTheRegimeOfTheService(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).eShop().shop
	old := s.xrechnung(s.issue(s.eDraft(object{"service_date_from": "2025-12-01", "service_date_to": "2025-12-31"})))
	current := s.xrechnung(s.issue(s.eDraft(nil)))
	call[gen.VatRegimePeriod](s.person, http.MethodPost, s.base+"/vat-regime-periods",
		object{"valid_from": s.f.today(), "regime": "kleinunternehmer"}, http.StatusCreated)

	for name, tt := range map[string]struct {
		content []byte
		rate    int32
	}{"old.xml": {old, 1900}, "current.xml": {current, 0}} {
		r := s.receipt(name, tt.content)
		got := call[gen.ReceivedEInvoice](s.person, http.MethodGet, s.base+"/receipts/"+r.Id.String()+"/e-invoice", nil, http.StatusOK)
		if got.Proposal == nil || len(got.Proposal.Lines) != 1 || got.Proposal.Lines[0].VatRatePermyriad != tt.rate {
			t.Errorf("%s: proposal = %+v", name, got.Proposal)
		}
	}
}
