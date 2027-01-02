// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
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
		NetCents: 10_500, DiscountCents: 1050, NetAfterDiscountCents: 9450, VatCents: 95 + 1539, GrossCents: 9450 + 95 + 1539,
		Vat: []gen.VatTotal{{RatePermyriad: 700, NetCents: 1350, VatCents: 95}, {RatePermyriad: 1900, NetCents: 8100, VatCents: 1539}},
	}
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

func (s shop) handover(token, key string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(s.f.t.Context(), http.MethodPost, appURL+s.base+"/quotes", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	s.f.handler.ServeHTTP(w, r)
	return w
}

func TestQuoteHandover(t *testing.T) {
	testQuoteToken(t, "quote-handover")
}
func TestDraftQuoteToken(t *testing.T) { testQuoteToken(t, "business-draft") }
func testQuoteToken(t *testing.T, scope string) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	id, token := s.token(scope)
	key := uuid.NewString()
	in := s.quoteInput()
	delete(in, "valid_until")
	in["language"] = "en-US"
	line := in["lines"].([]object)[0]
	line["discount"] = object{"amount_cents": 500, "reason": "  Service  "}
	in["discount"] = object{"percent_permyriad": 1000, "reason": "Volume"}
	data := func() []byte {
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	original := data()
	for _, k := range []string{"", "bad", uuid.Nil.String()} {
		if w := s.handover(token, k, original); w.Code != 400 || !bytes.Contains(w.Body.Bytes(), []byte("Idempotency-Key")) {
			t.Errorf("header = %d %s", w.Code, w.Body)
		}
	}
	invalid := func(w *httptest.ResponseRecorder, path string) {
		t.Helper()
		var got gen.Problem
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 400 || got.Code != gen.InvalidRequest || got.Errors == nil || len(*got.Errors) != 1 || (*got.Errors)[0].Field != path || (*got.Errors)[0].Code != "invalid" {
			t.Fatalf("want invalid %s, got %d %s", path, w.Code, w.Body)
		}
	}
	lines := in["lines"]
	delete(in, "lines")
	invalid(s.handover(token, key, data()), "lines")
	in["lines"] = nil
	invalid(s.handover(token, key, data()), "lines")
	in["lines"] = lines
	for path, target := range map[string]object{"discount": in, "lines[0].discount": line} {
		saved := target["discount"]
		for _, tc := range []struct {
			discount object
			suffix   string
		}{
			{object{"reason": "X"}, ""},
			{object{"amount_cents": 5}, ".reason"},
			{object{"amount_cents": 5, "reason": " "}, ".reason"},
			{object{"amount_cents": 10, "percent_permyriad": 100, "reason": "X"}, ""},
			{object{"amount_cents": 999999, "reason": "X"}, ".amount_cents"},
		} {
			target["discount"] = tc.discount
			invalid(s.handover(token, key, data()), path+tc.suffix)
			if tc.discount["reason"] == " " {
				invalid(s.do("POST", s.base+"/quotes", in), path+tc.suffix)
			}
		}
		target["discount"] = saved
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- s.handover(token, key, original) }()
	}
	first, second := <-results, <-results
	if first.Code != 200 || second.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatalf("concurrent handover = %d %s, %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(original, &fields); err != nil {
		t.Fatal(err)
	}
	reordered := []byte(`{"lines":` + string(fields["lines"]) + `,"language":"en-US","customer_id":` + string(fields["customer_id"]) + `,"discount":{"reason":"Volume","percent_permyriad":1000}}`)
	if w := s.handover(token, key, reordered); w.Code != 200 || w.Body.String() != first.Body.String() {
		t.Fatalf("reordered input = %d %s", w.Code, w.Body)
	}
	var receipt map[string]string
	if err := json.Unmarshal(first.Body.Bytes(), &receipt); err != nil || len(receipt) != 2 {
		t.Fatalf("receipt = %s", first.Body)
	}
	path := s.base + "/quotes/" + receipt["quote_id"]
	if receipt["review_url"] != appURL+"/en-US"+path[len("/v1"):] {
		t.Fatal("wrong review link")
	}
	if got := f.rows("SELECT count(*)::text FROM audit_events WHERE action='quote.created'"); got[0] != "1" {
		t.Errorf("created = %v", got)
	}
	draft := call[gen.Quote](s.person, "GET", path, nil, 200)
	if draft.Number != "" || draft.Totals.GrossCents != 11700 || *draft.Discount.Reason != "Volume" || *draft.Lines[0].Discount.Reason != "Service" {
		t.Fatalf("draft = %+v", draft)
	}
	in["discount"] = object{"percent_permyriad": 1000, "reason": "Updated"}
	if w := s.handover(token, key, data()); w.Code != 409 || problemCode(w) != "idempotency_conflict" {
		t.Fatalf("changed reason = %d %s", w.Code, w.Body)
	}
	in["valid_until"], in["revision"] = f.today(), draft.Revision
	edited := call[gen.Quote](s.person, "PUT", path, in, 200)
	replay := func() {
		t.Helper()
		if w := s.handover(token, key, original); w.Code != 200 || w.Body.String() != first.Body.String() {
			t.Fatalf("replay = %d %s", w.Code, w.Body)
		}
	}
	replay()
	issued := s.issueQuote(edited)
	if *issued.Discount.Reason != "Updated" || *issued.Lines[0].Discount.Reason != "Service" {
		t.Fatal("issue lost reasons")
	}
	pdf := s.do("GET", path+"/pdf", nil)
	if pdf.Code != 200 || !bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF-")) || !bytes.Equal(pdf.Body.Bytes(), s.do("GET", path+"/pdf", nil).Body.Bytes()) {
		t.Fatal("PDF not stable")
	}
	if got := f.rows("SELECT template_version FROM document_pdfs WHERE document_id=$1", issued.Id); len(got) != 1 || got[0] != docpayload.TemplateCurrent {
		t.Errorf("templates of the quote with reasons = %v", got)
	}
	converted := call[gen.Invoice](s.person, "POST", path+"/convert", nil, 201)
	if converted.Totals.GrossCents != 11700 || f.rows("SELECT count(*)::text FROM document_lines WHERE document_id=$1 AND discount_reason IS NOT NULL", converted.Id)[0] != "0" {
		t.Error("invoice conversion changed discounts or copied reasons")
	}
	replay()
	gone := uuid.NewString()
	var deleted gen.QuoteReceipt
	if err := json.Unmarshal(s.handover(token, gone, original).Body.Bytes(), &deleted); err != nil {
		t.Fatal(err)
	}
	if got := s.do("DELETE", s.base+"/quotes/"+deleted.QuoteId.String(), nil).Code; got != 204 {
		t.Fatalf("delete = %d", got)
	}
	if w := s.handover(token, gone, original); w.Code != 410 || problemCode(w) != "quote_gone" {
		t.Errorf("deleted = %d %s", w.Code, w.Body)
	}
	if w := s.handover(token, gone, data()); w.Code != 409 {
		t.Error("changed input after deletion")
	}
	if got := s.do("POST", s.base+"/customers/"+s.customer+"/archive", nil).Code; got >= 300 {
		t.Fatalf("archive customer = %d", got)
	}
	replay()
	if got := s.do("DELETE", keysPath+"/"+id, nil).Code; got != http.StatusNoContent {
		t.Fatalf("revoke = %d", got)
	}
	if s.handover(token, key, original).Code != 401 {
		t.Error("replayed with revoked key")
	}
}

func TestConcurrentDifferentQuoteInputs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	_, token := s.key()
	key := uuid.NewString()
	results := make(chan int, 2)
	for _, language := range []string{"de-DE", "en-US"} {
		input := s.quoteInput()
		input["language"] = language
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		go func() { results <- s.handover(token, key, data).Code }()
	}
	first, second := <-results, <-results
	if min(first, second) != http.StatusOK || max(first, second) != http.StatusConflict {
		t.Fatalf("different inputs = %d and %d", first, second)
	}
	other := s.shop()
	_, secondKey := other.key()
	input := other.quoteInput()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if w := other.handover(secondKey, key, data); w.Code != 200 {
		t.Fatalf("second business = %d", w.Code)
	}
	if f.rows("SELECT count(*)::text FROM documents WHERE type='offer'")[0] != "2" {
		t.Fatal("expected one draft per business")
	}
}

func TestEmptyQuoteLines(t *testing.T) {
	t.Parallel()
	s := newFixture(t).person(ada).shop()
	_, token := s.key()
	in := s.quoteInput()
	in["lines"] = []object{}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if w := s.handover(token, uuid.NewString(), raw); w.Code != 200 {
		t.Fatalf("empty array = %d %s", w.Code, w.Body)
	}
}
