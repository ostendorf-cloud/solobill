// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

func (s shop) quoteInput() object {
	input := s.input(0)
	delete(input, "service_date_from")
	delete(input, "service_date_to")
	input["valid_until"] = s.f.today()
	return input
}

func (s shop) quote() gen.Quote {
	s.f.t.Helper()
	return call[gen.Quote](s.person, http.MethodPost, s.base+"/quotes", s.quoteInput(), http.StatusCreated)
}

func (s shop) issueQuote(q gen.Quote) gen.Quote {
	s.f.t.Helper()
	return call[gen.Quote](s.person, http.MethodPost, s.base+"/quotes/"+q.Id.String()+"/issue",
		object{"revision": q.Revision}, http.StatusOK)
}

func TestFromQuoteToInvoice(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	input := s.quoteInput()
	delete(input, "valid_until")
	input["notes"], input["customer_reference"] = "Nur im Angebot", "Projekt 7"
	input["discount"] = object{"percent_permyriad": 1000}
	draft := call[gen.Quote](s.person, http.MethodPost, s.base+"/quotes", input, http.StatusCreated)
	path := s.base + "/quotes/" + draft.Id.String()

	refused(s.person, http.MethodPost, path+"/issue", object{"revision": draft.Revision}, http.StatusBadRequest, gen.ValidationFailed)
	refused(s.person, http.MethodPost, path+"/convert", nil, http.StatusConflict, gen.NotIssued)
	input["valid_until"], input["revision"] = f.today(), draft.Revision
	draft = call[gen.Quote](s.person, http.MethodPut, path, input, http.StatusOK)
	quote := s.issueQuote(draft)
	if want := "AN-" + f.year() + "0001"; quote.Number != want || quote.Totals.GrossCents != 12150 || quote.Totals.DiscountCents != 1350 {
		t.Errorf("quote = %s %+v, want %s", quote.Number, quote.Totals, want)
	}
	w := s.do(http.MethodGet, path+"/pdf", nil)
	if w.Code != http.StatusOK || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("pdf = %d %s", w.Code, w.Body)
	}

	// Neither kind is found on the routes of the other.
	for _, p := range []string{"", "/pdf"} {
		refused(s.person, http.MethodGet, s.base+"/invoices/"+quote.Id.String()+p, nil, http.StatusNotFound, gen.NotFound)
	}
	refused(s.person, http.MethodPost, s.base+"/invoices/"+quote.Id.String()+"/correct", nil, http.StatusNotFound, gen.NotFound)

	// The invoice has its own number series, and a quote is used as often as asked.
	first := call[gen.Invoice](s.person, http.MethodPost, path+"/convert", nil, http.StatusCreated)
	second := call[gen.Invoice](s.person, http.MethodPost, path+"/convert", nil, http.StatusCreated)
	if first.SourceQuote == nil || first.SourceQuote.Number != quote.Number || first.Notes != "" ||
		first.CustomerReference != "Projekt 7" || first.Totals.GrossCents != 12150 || first.ServiceDateFrom != nil {
		t.Errorf("invoice = %+v", first)
	}
	if number := s.issue(first).Number; number != "RE-"+f.year()+"0001" {
		t.Errorf("number = %s", number)
	}
	refused(s.person, http.MethodGet, s.base+"/quotes/"+second.Id.String(), nil, http.StatusNotFound, gen.NotFound)
	read := call[gen.Quote](s.person, http.MethodGet, path, nil, http.StatusOK)
	if len(read.Invoices) != 2 || read.Invoices[0].Id != second.Id || read.Invoices[1].Number == "" {
		t.Errorf("invoices of the quote = %+v", read.Invoices)
	}
	list := call[gen.QuoteList](s.person, http.MethodGet, s.base+"/quotes", nil, http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].GrossCents != 12150 || list.Items[0].ValidUntil == nil {
		t.Errorf("quotes = %+v", list.Items)
	}

	call[gen.Customer](s.person, http.MethodPost, s.base+"/customers/"+s.customer+"/archive", nil, http.StatusOK)
	refused(s.person, http.MethodPost, path+"/convert", nil, http.StatusConflict, gen.Archived)
}

func TestTheQuoteNumberFormat(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	business := seller("kleinunternehmer")
	delete(business, "vat_regime_period")

	for _, format := range []string{"RE-{year}{seq}", "R{year}{seq}", "nothing"} {
		business["quote_number_format"] = format
		got := refused(s.person, http.MethodPut, s.base, business, http.StatusBadRequest, gen.InvalidRequest)
		if e := *got.Errors; e[0].Field != "quote_number_format" {
			t.Errorf("%s: errors = %v", format, e)
		}
	}
	delete(business, "quote_number_format")
	business["invoice_number_format"] = "A-{year}{seq:4}"
	if b := call[gen.Business](s.person, http.MethodPut, s.base, business, http.StatusOK); b.QuoteNumberFormat != "Q-{year}{seq:4}" {
		t.Errorf("default = %q", b.QuoteNumberFormat)
	}

	// After the first issued quote only the prefix changes.
	s.issueQuote(s.quote())
	business["quote_number_format"] = "Q-{seq}-{year}"
	refused(s.person, http.MethodPut, s.base, business, http.StatusConflict, gen.NumberFormatLocked)
	business["quote_number_format"] = "ANG-{year}{seq:4}"
	business["invoice_number_format"] = "RE-{seq}-{year}"
	call[gen.Business](s.person, http.MethodPut, s.base, business, http.StatusOK)
	if number := s.issueQuote(s.quote()).Number; number != "ANG-"+f.year()+"0002" {
		t.Errorf("number = %s", number)
	}
}

func TestDiscounts(t *testing.T) {
	f := newFixture(t)
	p := f.person(ada)
	b := call[gen.Business](p, http.MethodPost, "/v1/businesses", seller("standard"), http.StatusCreated)
	s := shop{person: p, id: b.Id.String(), base: "/v1/businesses/" + b.Id.String()}
	s.customer = call[gen.Customer](p, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated).Id.String()
	line := func(price, rate int, discount object) object {
		l := object{"description": "x", "quantity_thousandths": 1000, "unit": "piece", "unit_price_cents": price, "vat_rate_permyriad": rate}
		if discount != nil {
			l["discount"] = discount
		}
		return l
	}
	input := s.input(1900)
	input["lines"] = []object{line(10_000, 1900, object{"percent_permyriad": 1000}), line(2_000, 700, object{"amount_cents": 500})}
	input["discount"] = object{"amount_cents": 1050}
	draft := call[gen.Invoice](p, http.MethodPost, s.base+"/invoices", input, http.StatusCreated)
	want := gen.Totals{
		NetCents: 10_500, DiscountCents: 1050, NetAfterDiscountCents: 9450, VatCents: 1540 + 95, GrossCents: 11_085,
		Vat: []gen.VatTotal{{RatePermyriad: 700, NetCents: 1350, VatCents: 95}, {RatePermyriad: 1900, NetCents: 8100, VatCents: 1539}},
	}
	want.VatCents, want.GrossCents = 95+1539, 9450+95+1539
	if diff := cmp.Diff(want, draft.Totals); diff != "" {
		t.Errorf("totals (-want +got):\n%s", diff)
	}
	issued := s.issue(draft)
	if diff := cmp.Diff(want, issued.Totals); diff != "" || issued.Discount == nil || issued.Lines[0].Discount == nil ||
		issued.Lines[0].NetCents != 9000 {
		t.Errorf("issued = %+v %s", issued, diff)
	}
	s.pdf(issued)

	for field, change := range map[string]func(object){
		"discount.amount_cents":          func(o object) { o["discount"] = object{"amount_cents": 13_501} },
		"lines[0].discount.amount_cents": func(o object) { o["lines"] = []object{line(100, 1900, object{"amount_cents": 101})} },
		"discount":                       func(o object) { o["discount"] = object{"amount_cents": 1, "percent_permyriad": 1} },
		"lines[0].discount.percent_permyriad": func(o object) {
			o["lines"] = []object{line(100, 1900, object{"percent_permyriad": 10_001})}
		},
	} {
		wrong := s.input(1900)
		change(wrong)
		got := refused(p, http.MethodPost, s.base+"/invoices", wrong, http.StatusBadRequest, gen.InvalidRequest)
		if e := *got.Errors; e[0].Field != field {
			t.Errorf("errors = %v, want %s", e, field)
		}
	}
}
