// SPDX-License-Identifier: Elastic-2.0

package money

import (
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func rate(r Permyriad, net, vat Cents) RateAmount {
	return RateAmount{RatePermyriad: r, VATCents: vat, GrossCents: net + vat}
}

func TestSplitPayment(t *testing.T) {
	t.Parallel()
	both := []RateAmount{rate(700, 10000, 700), rate(1900, 10000, 1900)}
	only19 := []RateAmount{rate(1900, 10000, 1900)}
	only7 := []RateAmount{rate(700, 10000, 700)}
	first := []RateAmount{rate(700, 4425, 310), rate(1900, 4424, 841)}
	// One booked list per step of the invoice with two rates.
	var booked []RateAmount
	for _, step := range []struct {
		name     string
		document []RateAmount
		amount   Cents
		want     []RateAmount
	}{
		{"a first payment", both, 10000, first},
		{"the rest", both, 12600, []RateAmount{rate(700, 5575, 390), rate(1900, 5576, 1059)}},
		{"a refund after a correction without 7 %", only19, -10700, []RateAmount{rate(700, -10000, -700)}},
		{"a refund after the cancellation", only19, -11900, []RateAmount{rate(1900, -10000, -1900)}},
	} {
		got, err := SplitPayment(step.document, booked, step.amount)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(step.want, got); diff != "" {
			t.Errorf("%s (-want +got):\n%s", step.name, diff)
		}
		booked = append(booked, got...)
	}

	got, err := SplitPayment(only7, only19, -1200)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]RateAmount{rate(700, 10000, 700), rate(1900, -10000, -1900)}, got); diff != "" {
		t.Errorf("a refund after a correction to another rate (-want +got):\n%s", diff)
	}
}

func TestSplitPaymentWithNothingToSplit(t *testing.T) {
	t.Parallel()
	for name, document := range map[string][]RateAmount{"a cancellation": {}, "a free invoice": {rate(1900, 0, 0)}} {
		if _, err := SplitPayment(document, nil, 100); !errors.Is(err, ErrNothingToSplit) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Every booking adds up to its amount, a full payment gives the VAT totals of the invoice, and a
// full refund gives 0.
func TestSplitPaymentProperties(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // A repeatable test.
	for range 5000 {
		net7, net19 := Cents(random.Int64N(1_000_000)+1), Cents(random.Int64N(1_000_000)+1)
		document := []RateAmount{
			rate(700, net7, Cents(roundHalfAwayFromZero(fraction(int64(net7), 700, 10000)))),
			rate(1900, net19, Cents(roundHalfAwayFromZero(fraction(int64(net19), 1900, 10000)))),
		}
		total := document[0].GrossCents + document[1].GrossCents
		var booked []RateAmount
		var paid Cents
		pay := func(amount Cents) {
			lines, err := SplitPayment(document, booked, amount)
			if err != nil {
				t.Fatal(err)
			}
			var sum Cents
			for _, l := range lines {
				sum += l.GrossCents
			}
			if sum != amount {
				t.Fatalf("%+v: a booking of %d adds up to %d", document, amount, sum)
			}
			booked, paid = append(booked, lines...), paid+amount
		}
		for range random.IntN(4) {
			if paid < total {
				pay(Cents(random.Int64N(int64(total-paid)) + 1))
			}
		}
		if paid < total {
			pay(total - paid)
		}
		if diff := cmp.Diff(byRate(document), byRate(booked)); diff != "" {
			t.Fatalf("a full payment (-document +booked):\n%s", diff)
		}
		pay(-total)
		for _, sum := range byRate(booked) {
			if sum.GrossCents != 0 || sum.VATCents != 0 {
				t.Fatalf("%+v: after a full refund %+v", document, sum)
			}
		}
	}
}

func TestTaxInGross(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		gross Cents
		rate  Permyriad
		want  Cents
	}{{11900, 1900, 1900}, {10700, 700, 700}, {100, 1900, 16}, {-100, 1900, -16}, {100, 0, 0}} {
		if got := TaxInGross(tt.gross, tt.rate); got != tt.want {
			t.Errorf("TaxInGross(%d, %d) = %d, want %d", tt.gross, tt.rate, got, tt.want)
		}
	}
}
