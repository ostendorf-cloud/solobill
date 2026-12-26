// SPDX-License-Identifier: Elastic-2.0

package money

import (
	"errors"
	"math/big"
	"slices"
)

// RateAmount is what a document charges, or what is booked, at one rate. The net is the gross
// minus the tax.
type RateAmount struct {
	RatePermyriad Permyriad
	VATCents      Cents
	GrossCents    Cents
}

// ErrNothingToSplit is a document whose total is not above 0: it gives no shares for a payment.
var ErrNothingToSplit = errors.New("the document has no amount to split a payment by")

// SplitPayment divides a payment, or a refund as a negative amount, over the VAT rates. document
// holds the VAT totals of the document and booked what the invoice has booked so far, reversals
// included. The result brings the booked amount of every rate to its share of the document: rows
// that are booked stay, so a payment also carries what a correction moved between the rates. It
// is sorted by rate, without rates that get nothing.
func SplitPayment(document, booked []RateAmount, amount Cents) ([]RateAmount, error) {
	var total Cents
	for _, d := range document {
		total += d.GrossCents
	}
	if total <= 0 {
		return nil, ErrNothingToSplit
	}

	rates := []Permyriad{}
	for _, list := range [][]RateAmount{document, booked} {
		for _, a := range list {
			if !slices.Contains(rates, a.RatePermyriad) {
				rates = append(rates, a.RatePermyriad)
			}
		}
	}
	slices.Sort(rates)

	doc, before := byRate(document), byRate(booked)
	target := amount
	for _, b := range booked {
		target += b.GrossCents
	}
	shares := make([]*big.Rat, len(rates))
	for i, rate := range rates {
		shares[i] = fraction(int64(doc[rate].GrossCents), int64(target), int64(total))
	}
	gross := allocateLargestRemainder(shares, target)

	out := []RateAmount{}
	for i, rate := range rates {
		var tax Cents
		if d := doc[rate]; d.GrossCents != 0 {
			tax = Cents(roundHalfAwayFromZero(fraction(int64(gross[i]), int64(d.VATCents), int64(d.GrossCents))))
		}
		line := RateAmount{RatePermyriad: rate, GrossCents: gross[i] - before[rate].GrossCents, VATCents: tax - before[rate].VATCents}
		if line.GrossCents != 0 || line.VATCents != 0 {
			out = append(out, line)
		}
	}
	return out, nil
}

// TaxInGross is the tax that a gross amount holds at a rate: gross times rate divided by 100 %
// plus rate, rounded half away from zero.
func TaxInGross(gross Cents, rate Permyriad) Cents {
	return Cents(roundHalfAwayFromZero(fraction(int64(gross), int64(rate), 10000+int64(rate))))
}

// fraction is a times b divided by c, exactly.
func fraction(a, b, c int64) *big.Rat {
	return new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(a), big.NewInt(b)), big.NewInt(c))
}

func byRate(list []RateAmount) map[Permyriad]RateAmount {
	out := map[Permyriad]RateAmount{}
	for _, a := range list {
		sum := out[a.RatePermyriad]
		sum.RatePermyriad = a.RatePermyriad
		sum.VATCents += a.VATCents
		sum.GrossCents += a.GrossCents
		out[a.RatePermyriad] = sum
	}
	return out
}
