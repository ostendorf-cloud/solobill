// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

func (f *fixture) year() string { return f.today()[:4] }

func TestFromSignInToPDF(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	series := s.base + "/number-series/" + f.year()
	call[gen.NumberSeries](s.person, http.MethodPut, series, object{"last_number": 9}, http.StatusOK)

	draft := s.draft(0)
	if draft.Totals.GrossCents != 13500 || draft.VatRegime != "kleinunternehmer" || draft.Number != "" {
		t.Errorf("draft = %+v", draft)
	}
	if preview := s.pdf(draft); !bytes.HasPrefix(preview, []byte("%PDF-")) {
		t.Error("no preview")
	}
	issued := s.issue(draft)
	if want := "RE-" + f.year() + "0010"; issued.Number != want || issued.IssueDate == nil || issued.State != "issued" {
		t.Errorf("issued = %q %v %s, want %s", issued.Number, issued.IssueDate, issued.State, want)
	}
	first := s.pdf(issued)

	// Nothing that changes afterwards reaches the invoice.
	changed := seller("kleinunternehmer")
	delete(changed, "vat_regime_period")
	changed["street"] = "Anderer Weg 9"
	call[gen.Business](s.person, http.MethodPut, s.base, changed, http.StatusOK)
	call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, object{"name": "Neu AG"}, http.StatusOK)
	if !bytes.Equal(first, s.pdf(issued)) {
		t.Error("the PDF changed")
	}
	again := call[gen.Invoice](s.person, http.MethodGet, s.base+"/invoices/"+issued.Id.String(), nil, http.StatusOK)
	if again.CustomerName != "Beispiel GmbH" {
		t.Errorf("customer of the issued invoice = %q", again.CustomerName)
	}
	list := call[gen.InvoiceList](s.person, http.MethodGet, s.base+"/invoices", nil, http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].GrossCents != 13500 || list.Items[0].Number != issued.Number {
		t.Errorf("list = %+v", list.Items)
	}

	path := s.base + "/invoices/" + issued.Id.String()
	update := s.input(0)
	update["revision"] = issued.Revision
	refused(s.person, http.MethodPut, path, update, http.StatusConflict, gen.NotDraft)
	_, secret := s.token("business-full")
	if w := s.bearer(secret, "PUT", path, update, false); w.Code != 409 || problemCode(w) != "not_draft" {
		t.Errorf("token update = %d %s", w.Code, problemCode(w))
	}
	refused(s.person, http.MethodDelete, path, nil, http.StatusConflict, gen.NotDraft)
	refused(s.person, http.MethodPost, path+"/issue", object{"revision": issued.Revision}, http.StatusConflict, gen.NotDraft)
	refused(s.person, http.MethodPut, series, object{"last_number": 99}, http.StatusConflict, gen.NumberSeriesLocked)

	business := call[gen.Business](s.person, http.MethodGet, s.base, nil, http.StatusOK)
	format := seller("kleinunternehmer")
	delete(format, "vat_regime_period")
	format["invoice_number_format"] = "RE-{seq:4}-{year}"
	refused(s.person, http.MethodPut, s.base, format, http.StatusConflict, gen.NumberFormatLocked)
	if business.InvoiceNumberFormat != "RE-{year}{seq:4}" {
		t.Errorf("format = %q", business.InvoiceNumberFormat)
	}
	for _, secret := range []string{"Beispiel", "Hafen", "Erika", "ada@"} {
		if strings.Contains(f.logs.String(), secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

func TestNumbersHaveNoGapAndNoDouble(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	const count = 50
	drafts := make([]gen.Invoice, count)
	for i := range drafts {
		drafts[i] = s.draft(0)
	}
	numbers := make([]string, count)
	var wg sync.WaitGroup
	for i, d := range drafts {
		wg.Go(func() {
			w := s.do(http.MethodPost, s.base+"/invoices/"+d.Id.String()+"/issue", object{"revision": d.Revision})
			if w.Code != http.StatusOK {
				t.Errorf("issue = %d %s", w.Code, w.Body)
				return
			}
			_, after, _ := strings.Cut(w.Body.String(), `"number":"`)
			numbers[i], _, _ = strings.Cut(after, `"`)
		})
	}
	wg.Wait()
	slices.Sort(numbers)
	want := make([]string, count)
	for i := range want {
		want[i] = fmt.Sprintf("RE-%s%04d", f.year(), i+1)
	}
	if diff := cmp.Diff(want, numbers); diff != "" {
		t.Errorf("numbers (-want +got):\n%s", diff)
	}
}

func TestAFailedIssueUsesNoNumber(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	nameless := call[gen.Customer](s.person, http.MethodPost, s.base+"/customers", object{"name": "Ohne Anschrift"}, http.StatusCreated)
	input := s.input(0)
	input["customer_id"] = nameless.Id
	draft := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", input, http.StatusCreated)
	path := s.base + "/invoices/" + draft.Id.String() + "/issue"
	got := refused(s.person, http.MethodPost, path, object{"revision": draft.Revision}, http.StatusBadRequest, gen.ValidationFailed)
	fields := map[string]gen.FieldErrorCode{}
	for _, e := range *got.Errors {
		fields[e.Field] = e.Code
	}
	want := map[string]gen.FieldErrorCode{"customer.address.street": "required", "customer.address.city": "required"}
	for field, code := range want {
		if fields[field] != code {
			t.Errorf("errors = %v, want %s %s", fields, field, code)
		}
	}
	refused(s.person, http.MethodPost, path, object{"revision": draft.Revision + 1}, http.StatusConflict, gen.DraftChanged)

	if number := s.issue(s.draft(0)).Number; number != "RE-"+f.year()+"0001" {
		t.Errorf("the first number = %s", number)
	}
}

func TestACustomerChangedDuringTheIssueIsCheckedAgain(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	draft := s.draft(0)
	path := s.base + "/invoices/" + draft.Id.String() + "/issue"
	f.checked = func() {
		changed := object{"name": "Firma \U0001F600", "street": "Hafen 2", "postal_code": "20095", "city": "Hamburg"}
		call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, changed, http.StatusOK)
	}
	got := refused(s.person, http.MethodPost, path, object{"revision": draft.Revision}, http.StatusBadRequest, gen.ValidationFailed)
	if e := *got.Errors; len(e) != 1 || e[0].Field != "customer.name" || e[0].Code != gen.NotPrintable {
		t.Errorf("errors = %v", e)
	}
	call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, buyer, http.StatusOK)
	if number := s.issue(draft).Number; number != "RE-"+f.year()+"0001" {
		t.Errorf("the first number = %s", number)
	}
}

func TestAnIssueHoldsNoConnectionWhileItRenders(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	drafts := make([]gen.Invoice, f.conns+1)
	for i := range drafts {
		drafts[i] = s.draft(0)
	}
	entered, release := make(chan struct{}, len(drafts)), make(chan struct{})
	f.check = func() error {
		entered <- struct{}{}
		<-release
		return nil
	}
	var wg sync.WaitGroup
	// Runs also when the test fails, before the pool closes.
	free := sync.OnceFunc(func() { close(release); wg.Wait() })
	defer free()
	for _, d := range drafts {
		wg.Go(func() {
			w := s.do(http.MethodPost, s.base+"/invoices/"+d.Id.String()+"/issue", object{"revision": d.Revision})
			if w.Code != http.StatusOK {
				t.Errorf("issue = %d %s", w.Code, w.Body)
			}
		})
	}
	deadline := time.After(time.Minute)
	for i := range drafts {
		select {
		case <-entered:
		case <-deadline:
			t.Fatalf("%d of %d issues reached the renderer with %d connections", i, len(drafts), f.conns)
		}
	}

	answered := make(chan int, 1)
	go func() { answered <- s.do(http.MethodGet, "/v1/me", nil).Code }()
	select {
	case code := <-answered:
		if code != http.StatusOK {
			t.Errorf("/v1/me = %d", code)
		}
	case <-deadline:
		t.Fatal("/v1/me does not answer while invoices render")
	}
	free()
}

func TestABusyRendererUsesNoNumber(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	draft := s.draft(0)
	f.check = func() error { return pdf.ErrBusy }
	refused(s.person, http.MethodPost, s.base+"/invoices/"+draft.Id.String()+"/issue", object{"revision": draft.Revision},
		http.StatusServiceUnavailable, gen.Unavailable)
	f.check = nil
	if number := s.issue(draft).Number; number != "RE-"+f.year()+"0001" {
		t.Errorf("the first number = %s", number)
	}
}

func TestAnIssueGivesUpOnContentThatKeepsChanging(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	draft := s.draft(0)
	changes := 0
	var change func()
	change = func() {
		changes++
		changed := object{"name": fmt.Sprintf("Firma %d", changes), "street": "Hafen 2", "postal_code": "20095", "city": "Hamburg"}
		call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, changed, http.StatusOK)
		f.checked = change
	}
	f.checked = change
	refused(s.person, http.MethodPost, s.base+"/invoices/"+draft.Id.String()+"/issue", object{"revision": draft.Revision},
		http.StatusConflict, gen.Conflict)
	f.checked = nil
	if changes != 3 {
		t.Errorf("checks = %d, want 3", changes)
	}
	if number := s.issue(draft).Number; number != "RE-"+f.year()+"0001" {
		t.Errorf("the first number = %s", number)
	}
}

func TestBusinessesAndYearsCountOnTheirOwn(t *testing.T) {
	f := newFixture(t)
	p := f.person(ada)
	one, two := p.shop(), p.shop()
	thisYear := f.year()
	for _, got := range []string{one.issue(one.draft(0)).Number, two.issue(two.draft(0)).Number} {
		if got != "RE-"+thisYear+"0001" {
			t.Errorf("number = %s", got)
		}
	}
	f.clock.Advance(366 * 24 * time.Hour)
	if f.year() == thisYear {
		t.Fatal("still the same year")
	}
	// The start value works before the first invoice of a year, and only upward.
	series := one.base + "/number-series/" + f.year()
	call[gen.NumberSeries](p, http.MethodPut, series, object{"last_number": 41}, http.StatusOK)
	refused(p, http.MethodPut, series, object{"last_number": 7}, http.StatusConflict, gen.NumberSeriesLower)
	if got := one.issue(one.draft(0)).Number; got != "RE-"+f.year()+"0042" {
		t.Errorf("number = %s", got)
	}
	if got := two.issue(two.draft(0)).Number; got != "RE-"+f.year()+"0001" {
		t.Errorf("number = %s", got)
	}
	list := call[gen.NumberSeriesList](p, http.MethodGet, one.base+"/number-series?limit=1", nil, http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].LastNumber != 42 || list.NextCursor != f.year() {
		t.Errorf("series = %+v", list)
	}
}

func TestVATRegime(t *testing.T) {
	f := newFixture(t)
	p := f.person(ada)
	without := seller("standard")
	delete(without, "vat_regime_period")
	b := call[gen.Business](p, http.MethodPost, "/v1/businesses", without, http.StatusCreated)
	s := shop{person: p, id: b.Id.String(), base: "/v1/businesses/" + b.Id.String()}
	s.customer = call[gen.Customer](p, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated).Id.String()
	refused(p, http.MethodPost, s.base+"/invoices", s.input(1900), http.StatusBadRequest, gen.VatRegimeMissing)

	periods := s.base + "/vat-regime-periods"
	call[gen.VatRegimePeriod](p, http.MethodPost, periods, object{"valid_from": "2020-01-01", "regime": "standard"}, http.StatusCreated)
	refused(p, http.MethodPost, s.base+"/invoices", s.input(0), http.StatusBadRequest, gen.InvalidRequest)
	draft := s.draft(1900)
	if draft.Totals.VatCents != 2565 || draft.Totals.GrossCents != 16065 {
		t.Errorf("totals = %+v", draft.Totals)
	}
	call[gen.VatRegimePeriod](p, http.MethodPost, periods, object{"valid_from": f.today(), "regime": "kleinunternehmer"}, http.StatusCreated)
	refused(p, http.MethodPost, s.base+"/invoices/"+draft.Id.String()+"/issue", object{"revision": draft.Revision},
		http.StatusConflict, gen.VatRegimeMismatch)
}

func TestTheRecordSaysWhatChanged(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	business := seller("kleinunternehmer")
	delete(business, "vat_regime_period")
	business["iban"] = "DE02120300000000202051"
	call[gen.Business](s.person, http.MethodPut, s.base, business, http.StatusOK)
	moved := object{"name": "Beispiel GmbH", "street": "Kai 3", "postal_code": "20095", "city": "Hamburg"}
	call[gen.Customer](s.person, http.MethodPut, s.base+"/customers/"+s.customer, moved, http.StatusOK)
	draft := s.draft(0)
	input := s.input(0)
	input["revision"], input["notes"] = draft.Revision, "Danke"
	call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+draft.Id.String(), input, http.StatusOK)

	for action, want := range map[string]string{
		"business.updated": `{"iban": "DE02120300000000202051"}`,
		"customer.updated": `{"fields": ["street"]}`,
		"invoice.updated": `{"lines": 1, "fields": ["notes"], "vat_regime": "kleinunternehmer", "customer_id": "` +
			s.customer + `"}`,
	} {
		var got, expected map[string]any
		if err := json.Unmarshal(f.changes(s.id, action), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(want), &expected); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(expected, got); diff != "" {
			t.Errorf("%s (-want +got):\n%s", action, diff)
		}
	}
}

func TestTheLastNumberLeavesRoomForTheNext(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	format := seller("kleinunternehmer")
	delete(format, "vat_regime_period")
	// The longest format there is.
	format["invoice_number_format"] = strings.Repeat("I", 23) + "{year}{seq}"
	call[gen.Business](s.person, http.MethodPut, s.base, format, http.StatusOK)
	series := s.base + "/number-series/" + f.year()
	refused(s.person, http.MethodPut, series, object{"last_number": 999_999_999}, http.StatusBadRequest, gen.InvalidRequest)
	call[gen.NumberSeries](s.person, http.MethodPut, series, object{"last_number": 99_999_999}, http.StatusOK)
	call[gen.NumberSeriesList](s.person, http.MethodGet, s.base+"/number-series", nil, http.StatusOK)
}
