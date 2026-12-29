// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

func TestPaymentChoices(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	path := s.base + "/payment-terms"
	list := call[gen.PaymentTerms](s.person, http.MethodGet, path, nil, 200)
	if len(list.Items) != 5 || !list.Items[0].IsDefault {
		t.Fatal(list)
	}
	input := s.input(0)
	input["payment_term_id"] = list.Items[0].Id
	input["language"] = "en-US"
	input["subject"] = "Workshop"
	d := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", input, 201)
	if d.DueDate == nil || !strings.Contains(d.PaymentTerms, "14 days") || *d.Subject != "Workshop" {
		t.Fatal(d)
	}
	cash := call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts", object{"type": "cash", "name": "Till"}, 201)
	input["payment_term_id"] = list.Items[4].Id
	input["cash_account_id"] = cash.Id
	input["revision"] = d.Revision
	d = call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+d.Id.String(), input, 200)
	issued := s.issue(d)
	if issued.Settlement.OpenCents != 0 || issued.Settlement.PaidCents != 13500 || issued.DueDate != nil || issued.PaymentTerms != "Already received in cash." {
		t.Fatal(issued)
	}
	pdf := s.pdf(issued)
	list.Items = list.Items[:1]
	call[gen.PaymentTerms](s.person, http.MethodPut, path, list, 200)
	if !bytes.Equal(pdf, s.pdf(issued)) {
		t.Fatal("stored PDF changed")
	}
	delete(input, "revision")
	refused(s.person, http.MethodPost, s.base+"/invoices", input, 400, gen.InvalidRequest)
}

func TestAtomicCashIssue(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	list := call[gen.PaymentTerms](s.person, http.MethodGet, s.base+"/payment-terms", nil, 200)
	input := s.twoRates(700, 1900)
	input["payment_term_id"] = list.Items[4].Id
	input["cash_account_id"] = s.account
	refused(s.person, http.MethodPost, s.base+"/invoices", input, 400, gen.InvalidRequest)
	delete(input, "cash_account_id")
	draft := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", input, 201)
	path := s.path(draft)
	refused(s.person, http.MethodPost, path+"/issue", object{"revision": draft.Revision}, 400, gen.InvalidRequest)
	cash := call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts", object{"type": "cash", "name": "Till"}, 201)
	input["cash_account_id"] = cash.Id
	input["revision"] = draft.Revision
	input["payment_date"] = "2025-05-01"
	input["payment_date_override"] = true
	draft = call[gen.Invoice](s.person, http.MethodPut, path, input, 200)
	s.closeYear(2025)
	refused(s.person, http.MethodPost, path+"/issue", object{"revision": draft.Revision}, 409, gen.YearClosed)
	input["revision"] = draft.Revision
	input["payment_date_override"] = false
	draft = call[gen.Invoice](s.person, http.MethodPut, path, input, 200)
	f.clock.Advance(24 * time.Hour)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for range 2 {
		wg.Go(func() { results <- s.do(http.MethodPost, path+"/issue", object{"revision": draft.Revision}).Code })
	}
	wg.Wait()
	a, b := <-results, <-results
	if min(a, b) != 200 || max(a, b) != 409 {
		t.Fatalf("concurrent issues %d, %d", a, b)
	}
	got := call[gen.Invoice](s.person, http.MethodGet, path, nil, 200)
	if !strings.HasSuffix(got.Number, "0001") || got.Settlement.OpenCents != 0 || got.PaymentDate.String() != f.today() {
		t.Fatal(got)
	}
	bookings := call[gen.BookingList](s.person, http.MethodGet, path+"/payments", nil, 200).Items
	if len(bookings) != 1 || bookings[0].GrossCents != 22600 || len(bookings[0].Lines) != 2 || bookings[0].PaymentDate.String() != f.today() {
		t.Fatal(bookings)
	}
}

func TestTermPreferences(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	path := s.base + "/payment-terms"
	list := call[gen.PaymentTerms](s.person, http.MethodGet, path, nil, 200)
	customer := s.base + "/customers/" + s.customer
	call[gen.Customer](s.person, http.MethodPut, customer, object{"name": "Sample", "payment_term_id": list.Items[1].Id}, 200)
	list.Items[1].IsDefault = true
	refused(s.person, http.MethodPut, path, list, 400, gen.InvalidRequest)
	list.Items[1].IsDefault = false
	list.Items[1].TextDe = "{unknown}"
	refused(s.person, http.MethodPut, path, list, 400, gen.InvalidRequest)
	input := s.input(0)
	input["payment_term_id"] = list.Items[1].Id
	input["payment_date_override"] = true
	input["due_date"] = "2027-01-01"
	d := call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", input, 201)
	if !strings.Contains(d.PaymentTerms, "01.01.2027") {
		t.Fatal(d.PaymentTerms)
	}
	list.Items = list.Items[:1]
	call[gen.PaymentTerms](s.person, http.MethodPut, path, list, 200)
	if call[gen.Customer](s.person, http.MethodGet, customer, nil, 200).PaymentTermId != nil {
		t.Fatal("preference not cleared")
	}
	input["revision"] = d.Revision
	input["payment_text_override"] = true
	input["payment_terms"] = "Wie vereinbart."
	saved := call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+d.Id.String(), input, 200)
	if saved.PaymentTerms != "Wie vereinbart." || saved.DueDate.String() != "2027-01-01" {
		t.Fatal(saved)
	}
}
