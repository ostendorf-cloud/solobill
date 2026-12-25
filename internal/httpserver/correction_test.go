// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

// follow starts a correction or a cancellation of an issued document.
func (s shop) follow(of gen.Invoice, action string) gen.Invoice {
	s.f.t.Helper()
	return call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices/"+of.Id.String()+"/"+action, nil, http.StatusCreated)
}

func TestCorrectionsAndCancellation(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	invoice := s.issue(s.draft(0))
	before := s.pdf(invoice)
	number := invoice.Number
	path := func(i gen.Invoice) string { return s.base + "/invoices/" + i.Id.String() }

	draft := s.follow(invoice, "correct")
	if draft.Type != "correction" || draft.Cancellation || draft.Corrects == nil || draft.Corrects.Number != number ||
		len(draft.Lines) != 1 || draft.Totals.GrossCents != 13500 || draft.Number != "" {
		t.Errorf("draft = %+v", draft)
	}
	s.pdf(draft)

	// A correction keeps its customer, and one without lines is no cancellation.
	other := call[gen.Customer](s.person, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated)
	input := s.input(0)
	input["customer_id"], input["revision"] = other.Id, draft.Revision
	refused(s.person, http.MethodPut, path(draft), input, http.StatusBadRequest, gen.InvalidRequest)
	input["customer_id"], input["lines"] = s.customer, []object{}
	empty := call[gen.Invoice](s.person, http.MethodPut, path(draft), input, http.StatusOK)
	refused(s.person, http.MethodGet, path(empty)+"/pdf", nil, http.StatusBadRequest, gen.ValidationFailed)
	refused(s.person, http.MethodPost, path(empty)+"/issue", object{"revision": empty.Revision},
		http.StatusBadRequest, gen.ValidationFailed)
	input = s.input(0)
	input["revision"] = empty.Revision
	draft = call[gen.Invoice](s.person, http.MethodPut, path(draft), input, http.StatusOK)

	// An archived customer can still be corrected.
	call[gen.Customer](s.person, http.MethodPost, s.base+"/customers/"+s.customer+"/archive", nil, http.StatusOK)
	first := s.issue(draft)
	if first.Number != number+"-1" || first.Corrects == nil || first.Corrects.Id != invoice.Id {
		t.Errorf("first = %s %+v", first.Number, first.Corrects)
	}
	old := call[gen.Invoice](s.person, http.MethodGet, path(invoice), nil, http.StatusOK)
	if old.SupersededBy == nil || old.SupersededBy.Id != first.Id || old.Number != number {
		t.Errorf("original = %+v", old)
	}

	// Starting from the original takes the newest document.
	second := s.issue(s.follow(invoice, "correct"))
	if second.Number != number+"-2" || second.SupersededBy != nil {
		t.Errorf("second = %s %+v", second.Number, second.SupersededBy)
	}
	cancellation := s.follow(first, "cancel")
	if !cancellation.Cancellation || len(cancellation.Lines) != 0 || cancellation.Totals.GrossCents != 0 {
		t.Errorf("cancellation = %+v", cancellation)
	}
	input = s.input(0)
	input["revision"] = cancellation.Revision
	refused(s.person, http.MethodPut, path(cancellation), input, http.StatusBadRequest, gen.InvalidRequest)
	input["lines"] = []object{}
	input["notes"] = "Storniert"
	cancellation = call[gen.Invoice](s.person, http.MethodPut, path(cancellation), input, http.StatusOK)
	s.pdf(cancellation)
	cancellation = s.issue(cancellation)
	if cancellation.Number != number+"-3" || cancellation.Totals.GrossCents != 0 {
		t.Errorf("cancellation = %s %+v", cancellation.Number, cancellation.Totals)
	}
	s.pdf(cancellation)
	for _, from := range []gen.Invoice{invoice, second, cancellation} {
		refused(s.person, http.MethodPost, path(from)+"/correct", nil, http.StatusConflict, gen.InvoiceCanceled)
		refused(s.person, http.MethodPost, path(from)+"/cancel", nil, http.StatusConflict, gen.InvoiceCanceled)
	}

	list := call[gen.InvoiceList](s.person, http.MethodGet, s.base+"/invoices", nil, http.StatusOK)
	var shown []string
	for _, i := range list.Items {
		mark := i.Number + " " + string(i.Type)
		if i.Superseded {
			mark += " superseded"
		}
		if i.Cancellation {
			mark += " cancellation"
		}
		shown = append(shown, mark)
	}
	want := []string{
		number + "-3 correction cancellation", number + "-2 correction superseded",
		number + "-1 correction superseded", number + " invoice superseded",
	}
	if !slices.Equal(shown, want) {
		t.Errorf("list = %v, want %v", shown, want)
	}

	// The original is what it was, and no invoice number was used.
	if !bytes.Equal(before, s.pdf(invoice)) {
		t.Error("the PDF of the original changed")
	}
	call[gen.Customer](s.person, http.MethodPost, s.base+"/customers/"+s.customer+"/unarchive", nil, http.StatusOK)
	if next := s.issue(s.draft(0)).Number; next != "RE-"+f.year()+"0002" {
		t.Errorf("next = %s", next)
	}
}

func TestADraftHasNoCorrectionAndItsSecondOneIsRefused(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	draft := s.draft(0)
	refused(s.person, http.MethodPost, s.base+"/invoices/"+draft.Id.String()+"/correct", nil, http.StatusConflict, gen.NotIssued)
	invoice := s.issue(draft)

	issue := func(c gen.Invoice) int {
		return s.do(http.MethodPost, s.base+"/invoices/"+c.Id.String()+"/issue", object{"revision": c.Revision}).Code
	}
	one, two := s.follow(invoice, "correct"), s.follow(invoice, "correct")
	s.issue(one)
	refused(s.person, http.MethodPost, s.base+"/invoices/"+two.Id.String()+"/issue", object{"revision": two.Revision},
		http.StatusConflict, gen.CorrectionBaseChanged)

	// Also when both are issued at once.
	drafts := []gen.Invoice{s.follow(invoice, "correct"), s.follow(invoice, "cancel")}
	codes := make([]int, len(drafts))
	var wg sync.WaitGroup
	for i, d := range drafts {
		wg.Go(func() { codes[i] = issue(d) })
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Errorf("codes = %v", codes)
	}
}

// A change of the VAT regime after the original does not tax its correction again.
func TestACorrectionKeepsTheRegimeOfTheOriginal(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	invoice := s.issue(s.draft(0))
	f.clock.Advance(30 * 24 * time.Hour)
	call[gen.VatRegimePeriod](s.person, http.MethodPost, s.base+"/vat-regime-periods",
		object{"valid_from": f.today(), "regime": "standard"}, http.StatusCreated)

	draft := s.follow(invoice, "correct")
	if draft.VatRegime != "kleinunternehmer" || draft.SaveVatRegime == nil || *draft.SaveVatRegime != "kleinunternehmer" {
		t.Errorf("draft = %s %v", draft.VatRegime, draft.SaveVatRegime)
	}
	input := s.input(0)
	input["revision"] = draft.Revision
	draft = call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+draft.Id.String(), input, http.StatusOK)
	if issued := s.issue(draft); issued.VatRegime != "kleinunternehmer" || issued.Totals.VatCents != 0 {
		t.Errorf("issued = %s %+v", issued.VatRegime, issued.Totals)
	}
}
