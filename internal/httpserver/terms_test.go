// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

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
