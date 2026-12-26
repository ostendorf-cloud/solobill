// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

// books is a shop with a money account.
type books struct {
	shop
	account string
}

func (s shop) books() books {
	s.f.t.Helper()
	a := call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts",
		object{"type": "bank", "name": "Business account"}, http.StatusCreated)
	return books{shop: s, account: a.Id.String()}
}

// taxed is a shop that charges VAT, with a money account.
func (p person) taxed() books {
	p.f.t.Helper()
	b := call[gen.Business](p, http.MethodPost, "/v1/businesses", seller("standard"), http.StatusCreated)
	s := shop{person: p, id: b.Id.String(), base: "/v1/businesses/" + b.Id.String()}
	s.customer = call[gen.Customer](p, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated).Id.String()
	return s.books()
}

// twoRates is the input of an invoice with 100.00 at each of the rates.
func (b books) twoRates(rates ...int) object {
	in := b.input(0)
	lines := []object{}
	for _, rate := range rates {
		lines = append(lines, object{
			"description": "Work", "quantity_thousandths": 1000, "unit": "hour", "unit_price_cents": 10000, "vat_rate_permyriad": rate,
		})
	}
	in["lines"] = lines
	return in
}

func (b books) issued(input object) gen.Invoice {
	b.f.t.Helper()
	return b.issue(call[gen.Invoice](b.person, http.MethodPost, b.base+"/invoices", input, http.StatusCreated))
}

func (b books) path(i gen.Invoice) string { return b.base + "/invoices/" + i.Id.String() }

func (b books) payment(amount int64, refund bool) object {
	return object{"amount_cents": amount, "refund": refund, "payment_date": b.f.today(), "money_account_id": b.account}
}

func (b books) pay(i gen.Invoice, amount int64) gen.Booking {
	b.f.t.Helper()
	return call[gen.Booking](b.person, http.MethodPost, b.path(i)+"/payments", b.payment(amount, false), http.StatusCreated)
}

func (b books) refund(i gen.Invoice, amount int64) gen.Booking {
	b.f.t.Helper()
	return call[gen.Booking](b.person, http.MethodPost, b.path(i)+"/payments", b.payment(amount, true), http.StatusCreated)
}

func (b books) reverse(booking gen.Booking) gen.Booking {
	b.f.t.Helper()
	return call[gen.Booking](b.person, http.MethodPost, b.base+"/bookings/"+booking.Id.String()+"/reverse", nil, http.StatusCreated)
}

// state is the status and the amounts of an invoice as "status paid written open".
func state(s *gen.Settlement) string {
	if s == nil {
		return "none"
	}
	status := ""
	if s.Status != nil {
		status = string(*s.Status)
	}
	return strings.Join([]string{
		status, strconv.FormatInt(s.PaidCents, 10), strconv.FormatInt(s.WrittenOffCents, 10), strconv.FormatInt(s.OpenCents, 10),
	}, " ")
}

// is checks the settlement of a document, as it is read and as it is listed.
func (b books) is(i gen.Invoice, want string) {
	b.f.t.Helper()
	got := call[gen.Invoice](b.person, http.MethodGet, b.path(i), nil, http.StatusOK)
	if state(got.Settlement) != want {
		b.f.t.Errorf("%s is %q, want %q", got.Number, state(got.Settlement), want)
	}
	for _, listed := range call[gen.InvoiceList](b.person, http.MethodGet, b.base+"/invoices", nil, http.StatusOK).Items {
		if listed.Id == i.Id && state(listed.Settlement) != want {
			b.f.t.Errorf("%s is listed %q, want %q", got.Number, state(listed.Settlement), want)
		}
	}
}

// lines shows the lines of a booking as "rate net vat".
func lines(booking gen.Booking) []string {
	out := []string{}
	for _, l := range booking.Lines {
		out = append(out, strings.Join([]string{
			strconv.Itoa(int(l.VatRatePermyriad)), strconv.FormatInt(l.NetCents, 10), strconv.FormatInt(l.VatCents, 10),
		}, " "))
	}
	return out
}

func wantLines(t *testing.T, booking gen.Booking, want ...string) {
	t.Helper()
	if diff := cmp.Diff(want, lines(booking)); diff != "" {
		t.Errorf("lines of %d (-want +got):\n%s", booking.GrossCents, diff)
	}
}

func TestPaymentsRefundsAndCorrections(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	input := s.twoRates(700, 1900)
	input["due_date"] = f.clock.Now().AddDate(0, 0, -2).Format(time.DateOnly)
	invoice := s.issued(input)
	s.is(invoice, "overdue 0 0 22600")

	first := s.pay(invoice, 10000)
	wantLines(t, first, "700 4425 310", "1900 4424 841")
	if first.DocumentId == nil || *first.DocumentId != invoice.Id || first.ServiceDateFrom == nil || first.Lines[0].Category != "taxable_income" {
		t.Errorf("first = %+v", first)
	}
	s.is(invoice, "overdue 10000 0 12600")
	rest := s.pay(invoice, 12600)
	wantLines(t, rest, "700 5575 390", "1900 5576 1059")
	s.is(invoice, "paid 22600 0 0")

	// A correction without the 7 % line: the original has no status any more.
	draft := s.follow(invoice, "correct")
	change := s.twoRates(1900)
	change["revision"] = draft.Revision
	refused(s.person, http.MethodPost, s.path(draft)+"/payments", s.payment(1, false), http.StatusConflict, gen.NotIssued)
	correction := s.issue(call[gen.Invoice](s.person, http.MethodPut, s.path(draft), change, http.StatusOK))
	s.is(invoice, "none")
	s.is(correction, "refund_due 22600 0 -10700")

	// A payment recorded from the correction counts for the original.
	refund := s.refund(correction, 10700)
	wantLines(t, refund, "700 -10000 -700")
	if refund.DocumentId == nil || *refund.DocumentId != invoice.Id {
		t.Errorf("refund = %+v", refund)
	}
	s.is(correction, "paid 11900 0 0")

	cancellation := s.issue(s.follow(invoice, "cancel"))
	s.is(cancellation, "refund_due 11900 0 -11900")
	wantLines(t, s.refund(cancellation, 11900), "1900 -10000 -1900")
	s.is(cancellation, " 0 0 0")
	list := call[gen.BookingList](s.person, http.MethodGet, s.path(invoice)+"/payments", nil, http.StatusOK)
	var amounts []int64
	for _, b := range list.Items {
		amounts = append(amounts, b.GrossCents)
	}
	if !slices.Equal(amounts, []int64{-11900, -10700, 12600, 10000}) {
		t.Errorf("payments = %v", amounts)
	}
}

// byCategory sums the bookings of an invoice as net and tax per category.
func (b books) byCategory(i gen.Invoice) map[string][2]int64 {
	b.f.t.Helper()
	out := map[string][2]int64{}
	for _, booking := range call[gen.BookingList](b.person, http.MethodGet, b.path(i)+"/payments", nil, http.StatusOK).Items {
		for _, l := range booking.Lines {
			sum := out[string(l.Category)]
			out[string(l.Category)] = [2]int64{sum[0] + l.NetCents, sum[1] + l.VatCents}
		}
	}
	return out
}

// An owner replaces a wrong VAT period and corrects the invoice. What was booked under the old
// regime is taken back in the category it was booked in.
func TestCorrectionsWithAnotherVATRegime(t *testing.T) {
	for name, tt := range map[string]struct {
		from, to         string
		fromRate, toRate int
		paid, next       int64
		refund           bool
		before, after    map[string][2]int64
	}{
		"standard to small business": {
			from: "standard", to: "kleinunternehmer", fromRate: 1900, toRate: 0, paid: 11900, next: 1900, refund: true,
			before: map[string][2]int64{"taxable_income": {10000, 1900}},
			after:  map[string][2]int64{"taxable_income": {0, 0}, "small_business_income": {10000, 0}},
		},
		"small business to standard": {
			from: "kleinunternehmer", to: "standard", fromRate: 0, toRate: 1900, paid: 10000, next: 1900,
			before: map[string][2]int64{"small_business_income": {10000, 0}},
			after:  map[string][2]int64{"small_business_income": {0, 0}, "taxable_income": {10000, 1900}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			owner := f.person(ada)
			business := call[gen.Business](owner, http.MethodPost, "/v1/businesses", seller(tt.from), http.StatusCreated)
			s := shop{person: owner, id: business.Id.String(), base: "/v1/businesses/" + business.Id.String()}
			s.customer = call[gen.Customer](owner, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated).Id.String()
			b := s.books()
			invoice := b.issued(b.twoRates(tt.fromRate))
			b.pay(invoice, tt.paid)
			if diff := cmp.Diff(tt.before, b.byCategory(invoice)); diff != "" {
				t.Errorf("before (-want +got):\n%s", diff)
			}

			periods := call[gen.VatRegimePeriodList](owner, http.MethodGet, s.base+"/vat-regime-periods", nil, http.StatusOK)
			call[gen.VatRegimePeriod](owner, http.MethodPost, s.base+"/vat-regime-periods", object{
				"valid_from": "2020-01-01", "regime": tt.to, "supersedes_id": periods.Items[0].Id.String(),
			}, http.StatusCreated)
			draft := b.follow(invoice, "correct")
			change := b.twoRates(tt.toRate)
			change["revision"] = draft.Revision
			b.issue(call[gen.Invoice](owner, http.MethodPut, b.path(draft), change, http.StatusOK))

			if tt.refund {
				b.refund(invoice, tt.next)
			} else {
				b.pay(invoice, tt.next)
			}
			if diff := cmp.Diff(tt.after, b.byCategory(invoice)); diff != "" {
				t.Errorf("after (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReversalsRefundsAndRefusals(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop().books()
	invoice := s.issued(s.input(0))
	s.is(invoice, "open 0 0 13500")
	part := s.pay(invoice, 3500)
	s.is(invoice, "partly_paid 3500 0 10000")
	if part.Lines[0].Category != "small_business_income" {
		t.Errorf("category = %s", part.Lines[0].Category)
	}
	payments := s.path(invoice) + "/payments"
	refused(s.person, http.MethodPost, payments, s.payment(3501, true), http.StatusConflict, gen.RefundTooHigh)

	refund := s.refund(invoice, 3500)
	// The payment cannot go while the refund of it stays.
	refused(s.person, http.MethodPost, s.base+"/bookings/"+part.Id.String()+"/reverse", nil, http.StatusConflict, gen.RefundTooHigh)
	back := s.reverse(refund)
	if back.GrossCents != 3500 || back.ReversesId == nil || *back.ReversesId != refund.Id || back.PaymentDate != refund.PaymentDate {
		t.Errorf("reversal = %+v", back)
	}
	refused(s.person, http.MethodPost, s.base+"/bookings/"+refund.Id.String()+"/reverse", nil, http.StatusConflict, gen.AlreadyReversed)
	refused(s.person, http.MethodPost, s.base+"/bookings/"+back.Id.String()+"/reverse", nil, http.StatusConflict, gen.Conflict)
	s.is(invoice, "partly_paid 3500 0 10000")

	tomorrow := s.payment(1, false)
	tomorrow["payment_date"] = f.clock.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	refused(s.person, http.MethodPost, payments, tomorrow, http.StatusBadRequest, gen.InvalidRequest)
	refused(s.person, http.MethodPost, payments, s.payment(0, false), http.StatusBadRequest, gen.InvalidRequest)
	// A year typed as "26" is a slip.
	for _, date := range []string{"0026-03-04", "1999-12-31"} {
		early := s.payment(1, false)
		early["payment_date"] = date
		refused(s.person, http.MethodPost, payments, early, http.StatusBadRequest, gen.InvalidRequest)
	}

	// An archived account takes no new booking, but still a reversal.
	call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts/"+s.account+"/archive", nil, http.StatusOK)
	refused(s.person, http.MethodPost, payments, s.payment(1, false), http.StatusConflict, gen.Archived)
	s.reverse(part)
	s.is(invoice, "open 0 0 13500")

	// Another business's account is none of this one.
	other := f.person(bob).shop().books()
	foreign := s.payment(1, false)
	foreign["money_account_id"] = other.account
	refused(s.person, http.MethodPost, payments, foreign, http.StatusBadRequest, gen.InvalidRequest)
	refused(other.person, http.MethodPost, other.base+"/bookings/"+part.Id.String()+"/reverse", nil, http.StatusNotFound, gen.NotFound)
	refused(other.person, http.MethodPost, other.path(invoice)+"/payments", other.payment(1, false), http.StatusNotFound, gen.NotFound)
	refused(other.person, http.MethodPut, other.base+"/money-accounts/"+s.account,
		object{"type": "cash", "name": "x"}, http.StatusNotFound, gen.NotFound)

	// A free invoice has nothing to pay.
	free := s.input(0)
	free["lines"] = []object{{"description": "Gift", "quantity_thousandths": 1000, "unit": "piece", "unit_price_cents": 0, "vat_rate_permyriad": 0}}
	call[gen.MoneyAccount](s.person, http.MethodPost, s.base+"/money-accounts/"+s.account+"/unarchive", nil, http.StatusOK)
	refused(s.person, http.MethodPost, s.path(s.issued(free))+"/payments", s.payment(1, false), http.StatusConflict, gen.Conflict)
}

func TestWriteOffs(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop().books()
	invoice := s.issued(s.input(0))
	s.pay(invoice, 10000)
	writeOffs := s.path(invoice) + "/write-offs"
	input := func(amount int64) object { return object{"amount_cents": amount, "reason": "Bank fee"} }
	refused(s.person, http.MethodPost, writeOffs, input(13500), http.StatusConflict, gen.OpenAmountChanged)
	refused(s.person, http.MethodPost, writeOffs, object{"amount_cents": 3500, "reason": " "}, http.StatusBadRequest, gen.InvalidRequest)
	w := call[gen.WriteOff](s.person, http.MethodPost, writeOffs, input(3500), http.StatusCreated)
	s.is(invoice, "written_off 10000 3500 0")
	refused(s.person, http.MethodPost, writeOffs, input(3500), http.StatusConflict, gen.Conflict)

	reverse := s.base + "/write-offs/" + w.Id.String() + "/reverse"
	back := call[gen.WriteOff](s.person, http.MethodPost, reverse, nil, http.StatusCreated)
	if back.AmountCents != -3500 || back.Reason != "" || back.ReversesId == nil || *back.ReversesId != w.Id {
		t.Errorf("reversal = %+v", back)
	}
	s.is(invoice, "partly_paid 10000 0 3500")
	refused(s.person, http.MethodPost, reverse, nil, http.StatusConflict, gen.AlreadyReversed)
	refused(s.person, http.MethodPost, s.base+"/write-offs/"+back.Id.String()+"/reverse", nil, http.StatusConflict, gen.Conflict)
	list := call[gen.WriteOffList](s.person, http.MethodGet, writeOffs, nil, http.StatusOK)
	if len(list.Items) != 2 || !list.Items[1].Reversed || list.Items[0].Reversed {
		t.Errorf("write-offs = %+v", list.Items)
	}
}

func TestPaymentsAtTheSameTime(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	invoice := s.issued(s.twoRates(700, 1900))
	var wg sync.WaitGroup
	for _, amount := range []int64{10000, 12600} {
		wg.Go(func() {
			w := s.do(http.MethodPost, s.path(invoice)+"/payments", s.payment(amount, false))
			if w.Code != http.StatusCreated {
				t.Errorf("payment = %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	bookings := call[gen.BookingList](s.person, http.MethodGet, s.path(invoice)+"/payments", nil, http.StatusOK).Items
	tax := map[int32]int64{}
	for _, b := range bookings {
		for _, l := range b.Lines {
			tax[l.VatRatePermyriad] += l.VatCents
		}
	}
	// Neither read the balance of before the other: together they are the invoice exactly.
	if diff := cmp.Diff(map[int32]int64{700: 700, 1900: 1900}, tax); diff != "" {
		t.Errorf("tax (-want +got):\n%s", diff)
	}
}

func TestOtherIncome(t *testing.T) {
	f := newFixture(t)
	small := f.person(ada).shop().books()
	standard := f.person(bob).taxed()
	for _, tt := range []struct {
		s        books
		category string
		rate     int
		ok       bool
	}{
		{small, "small_business_income", 0, true},
		{small, "small_business_income", 1900, false},
		{small, "taxable_income", 1900, false},
		{small, "tax_free_income", 0, false},
		{small, "vat_refund", 0, true},
		{small, "asset_sale", 0, true},
		{small, "asset_sale", 1900, false},
		{standard, "small_business_income", 0, false},
		{standard, "taxable_income", 700, true},
		{standard, "taxable_income", 1900, true},
		{standard, "taxable_income", 0, false},
		{standard, "tax_free_income", 0, true},
		{standard, "tax_free_income", 700, false},
		{standard, "vat_refund", 0, true},
		{standard, "vat_refund", 1900, false},
		{standard, "asset_sale", 0, true},
		{standard, "asset_sale", 700, true},
		{standard, "asset_sale", 1900, true},
		{standard, "goods", 0, false},
		{standard, "vat_received", 0, false},
	} {
		input := object{
			"description": "Secret text", "category": tt.category, "vat_rate_permyriad": tt.rate, "gross_cents": 11900,
			"payment_date": f.today(), "money_account_id": tt.s.account,
		}
		want := http.StatusBadRequest
		if tt.ok {
			want = http.StatusCreated
		}
		if w := tt.s.do(http.MethodPost, tt.s.base+"/other-income", input); w.Code != want {
			t.Errorf("%s at %d = %d %s, want %d", tt.category, tt.rate, w.Code, w.Body, want)
		}
	}

	input := object{
		"description": "Secret text", "category": "taxable_income", "vat_rate_permyriad": 1900, "gross_cents": 100,
		"payment_date": f.today(), "money_account_id": standard.account,
		"service_date_from": "2025-01-01", "service_date_to": "2025-01-31",
	}
	got := call[gen.Booking](standard.person, http.MethodPost, standard.base+"/other-income", input, http.StatusCreated)
	wantLines(t, got, "1900 84 16")
	back := standard.reverse(got)
	wantLines(t, back, "1900 -84 -16")
	if back.ServiceDateFrom == nil || back.Description != "Secret text" {
		t.Errorf("reversal = %+v", back)
	}
	for _, dates := range [][3]string{
		{"0026-03-04", "2025-01-01", "2025-01-31"},
		{f.today(), "0025-01-01", "2025-01-31"},
		{f.today(), "2025-01-01", "9999-12-31"},
	} {
		wrong := object{
			"description": "Work", "category": "taxable_income", "vat_rate_permyriad": 1900, "gross_cents": 100,
			"money_account_id": standard.account,
			"payment_date":     dates[0], "service_date_from": dates[1], "service_date_to": dates[2],
		}
		refused(standard.person, http.MethodPost, standard.base+"/other-income", wrong, http.StatusBadRequest, gen.InvalidRequest)
	}
	// The regime of the end of the service period counts, and 2019 has none.
	input["service_date_from"], input["service_date_to"] = "2019-01-01", "2019-01-31"
	refused(standard.person, http.MethodPost, standard.base+"/other-income", input, http.StatusBadRequest, gen.VatRegimeMissing)
	delete(input, "service_date_to")
	refused(standard.person, http.MethodPost, standard.base+"/other-income", input, http.StatusBadRequest, gen.InvalidRequest)

	list := call[gen.BookingList](standard.person, http.MethodGet, standard.base+"/other-income?limit=2", nil, http.StatusOK)
	if len(list.Items) != 2 || list.NextCursor == "" || !list.Items[1].Reversed {
		t.Errorf("list = %+v", list)
	}
}

func TestTheRecordOfBookingsHoldsNoFreeText(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop().books()
	invoice := s.issued(s.input(0))
	payment := s.payment(100, false)
	payment["note"] = "Secret note"
	call[gen.Booking](s.person, http.MethodPost, s.path(invoice)+"/payments", payment, http.StatusCreated)
	call[gen.WriteOff](s.person, http.MethodPost, s.path(invoice)+"/write-offs",
		object{"amount_cents": 13400, "reason": "Secret reason"}, http.StatusCreated)
	call[gen.Booking](s.person, http.MethodPost, s.base+"/other-income", object{
		"description": "Secret income", "category": "vat_refund", "vat_rate_permyriad": 0, "gross_cents": 100,
		"payment_date": f.today(), "money_account_id": s.account,
	}, http.StatusCreated)
	for _, action := range []string{"money_account.created", "payment.recorded", "write_off.recorded", "other_income.recorded"} {
		changes := string(f.changes(s.id, action))
		if strings.Contains(changes, "Secret") || strings.Contains(changes, "Business account") {
			t.Errorf("%s: %s", action, changes)
		}
	}
}
