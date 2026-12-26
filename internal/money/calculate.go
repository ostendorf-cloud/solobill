// SPDX-License-Identifier: Elastic-2.0

package money

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

// DiscountTooHighError is an amount discount above what it is taken from: a line, or the net total
// of the document.
type DiscountTooHighError struct {
	// Line is the index of the line, or -1 for the discount of the document.
	Line int
}

func (e *DiscountTooHighError) Error() string {
	if e.Line < 0 {
		return "document discount exceeds the net total"
	}

	return fmt.Sprintf("line %d: discount exceeds the line's own net amount", e.Line)
}

// errAboveNet is roundLineNet's refusal, which Calculate turns into a DiscountTooHighError.
var errAboveNet = errors.New("discount exceeds the line's own net amount")

// Calculate computes a whole document's figures from its lines and the document's own discount, by
// the rounding rules of this package. It returns an error for an illegal input (a negative price, a
// discount that is both a percentage and an amount, a VAT rate outside [0, 10000], a non-zero VAT
// rate under regime VATRegimeKleinunternehmer); it never substitutes a default for one.
func Calculate(lines []Line, documentDiscount Discount, regime VATRegime) (Result, error) {
	if len(lines) == 0 {
		return Result{}, errors.New("at least one line is required")
	}

	if err := documentDiscount.validate(); err != nil {
		return Result{}, fmt.Errorf("document discount: %w", err)
	}

	lineNets := make([]Cents, len(lines))

	for i, line := range lines {
		if err := line.Discount.validate(); err != nil {
			return Result{}, fmt.Errorf("line %d discount: %w", i, err)
		}

		if line.QuantityThousandths <= 0 {
			return Result{}, fmt.Errorf("line %d: quantity must be positive", i)
		}

		if line.UnitPriceCents < 0 {
			return Result{}, fmt.Errorf("line %d: unit price must not be negative", i)
		}

		if line.VATRatePermyriad < 0 || line.VATRatePermyriad > 10000 {
			return Result{}, fmt.Errorf("line %d: vat rate %d permyriad out of range [0, 10000]", i, line.VATRatePermyriad)
		}

		// Section 19 UStG: a Kleinunternehmer charges no VAT at all, so
		// every line's own rate must be exactly 0. Refused here, not
		// silently zeroed: a non-zero rate on a line under this regime
		// is a caller bug (a catalog item's own standard rate carried
		// through unchanged, most likely), and freezing VAT onto a
		// document that is not allowed to charge it is a tax error this
		// package's own frozen-payload contract would otherwise make
		// permanent, correctable only by issuing a correction document.
		if regime == VATRegimeKleinunternehmer && line.VATRatePermyriad != 0 {
			return Result{}, fmt.Errorf("line %d: vat rate must be 0 under the kleinunternehmer regime, got %d permyriad", i, line.VATRatePermyriad)
		}

		net, err := roundLineNet(line)
		if errors.Is(err, errAboveNet) {
			return Result{}, &DiscountTooHighError{Line: i}
		}
		if err != nil {
			return Result{}, fmt.Errorf("line %d: %w", i, err)
		}

		lineNets[i] = net
	}

	netTotal := sumCents(lineNets)

	// A document-level percentage discount can never exceed netTotal on
	// its own, for the same reason a line-level percentage can never
	// exceed its own line's net: documentDiscount.validate already caps
	// PercentPermyriad at 10000 (100%). An amount discount has no such
	// relationship to this particular document's own net total, so it
	// needs the same explicit guard roundLineNet already applies at the
	// line level, one level up: without it, netAfterDocumentDiscount and
	// every VAT bucket allocateAmountAcrossBuckets produces from it can
	// go negative. Refuse, do not clamp, for the same reason roundLineNet
	// refuses.
	if documentDiscount.AmountCents != nil && *documentDiscount.AmountCents > netTotal {
		return Result{}, &DiscountTooHighError{Line: -1}
	}

	documentDiscountCents, lineShares := resolveLineShares(documentDiscount, lineNets)

	netAfterDocumentDiscount := netTotal - documentDiscountCents

	lineResults := make([]LineResult, len(lines))
	for i := range lines {
		lineResults[i] = LineResult{
			NetAfterLineDiscountCents:  lineNets[i],
			DocumentDiscountShareCents: lineShares[i],
			NetAfterAllDiscountsCents:  lineNets[i] - lineShares[i],
		}
	}

	vat, vatTotal := calculateVAT(lines, lineNets, lineShares, documentDiscount, documentDiscountCents, netTotal)

	return Result{
		Lines:                         lineResults,
		NetTotalCents:                 netTotal,
		DocumentDiscountCents:         documentDiscountCents,
		NetAfterDocumentDiscountCents: netAfterDocumentDiscount,
		VAT:                           vat,
		VATTotalCents:                 vatTotal,
		GrandTotalCents:               netAfterDocumentDiscount + vatTotal,
	}, nil
}

// roundLineNet computes one line's net amount after its own line-level discount: quantity times
// unit price, at full (sub-cent) precision, minus that same line's exact, unrounded discount,
// rounded to the cent exactly once at this point. Rounding the raw net and the discount on their
// own before the subtraction would round twice, so this package subtracts first and rounds only the
// result.
//
// It returns an error when the discount exceeds rawNet: a percentage
// discount can never do that on its own, since line.Discount.validate
// already caps PercentPermyriad at 10000 (100%), but an amount discount
// is a caller-supplied number of cents with no such relationship to
// this particular line's own price and quantity, so nothing before this
// point rules out a discount larger than the line it is discounting.
// Accepting that would produce a negative NetAfterLineDiscountCents, an
// invoice line with a negative amount, and, for a document-level amount
// discount with more than one distinct VAT rate, a bucket allocation
// that can silently drop or misattribute VAT when a negative and a
// positive line's nets cancel inside the same bucket (see
// allocateAmountAcrossBuckets's netTotal == 0 guard). A discount larger
// than the line's own net is refused, never clamped to fit: this is
// this package's job to refuse, not to repair.
func roundLineNet(line Line) (Cents, error) {
	rawNet := new(big.Rat).Mul(
		new(big.Rat).SetFrac64(int64(line.QuantityThousandths), 1000),
		new(big.Rat).SetInt64(int64(line.UnitPriceCents)),
	)

	lineDiscountExact := new(big.Rat)

	switch {
	case line.Discount.PercentPermyriad != nil:
		lineDiscountExact.Mul(rawNet, permyriadRat(*line.Discount.PercentPermyriad))
	case line.Discount.AmountCents != nil:
		lineDiscountExact.SetInt64(int64(*line.Discount.AmountCents))
	}

	if lineDiscountExact.Cmp(rawNet) > 0 {
		return 0, errAboveNet
	}

	netAfterLineDiscountExact := new(big.Rat).Sub(rawNet, lineDiscountExact)

	return Cents(roundHalfAwayFromZero(netAfterLineDiscountExact)), nil
}

// resolveLineShares resolves the document-level discount to a whole number of cents, and, for a
// percentage discount only, allocates it across lineNets by largest remainder. Each line's exact
// share comes from its own, already rounded, NetAfterLineDiscountCents times the percentage, not
// from a share of the rounded document total. The worked example in the tests shows the figures.
//
// An amount discount is never divided across lines: it needs no
// allocation and shows as one amount of the document. Every returned share
// is 0 in that case, and the configured amount is returned unrounded,
// since it already is a whole number of cents.
func resolveLineShares(documentDiscount Discount, lineNets []Cents) (Cents, []Cents) {
	shares := make([]Cents, len(lineNets))

	switch {
	case documentDiscount.PercentPermyriad != nil:
		percent := permyriadRat(*documentDiscount.PercentPermyriad)
		exactShares := make([]*big.Rat, len(lineNets))
		exactTotal := new(big.Rat)

		for i, net := range lineNets {
			exactShares[i] = new(big.Rat).Mul(new(big.Rat).SetInt64(int64(net)), percent)
			exactTotal.Add(exactTotal, exactShares[i])
		}

		total := Cents(roundHalfAwayFromZero(exactTotal))

		return total, allocateLargestRemainder(exactShares, total)

	case documentDiscount.AmountCents != nil:
		return *documentDiscount.AmountCents, shares

	default:
		return 0, shares
	}
}

// calculateVAT groups lines by VATRatePermyriad and computes each
// bucket's VAT once, on that rate's own net total after every discount
// attributable to it, rounded half away from zero exactly once per
// bucket.
//
// For a percentage document discount, a bucket's attributable share is
// simply the sum of its own lines' DocumentDiscountShareCents, which
// resolveLineShares already allocated exactly (the per-line shares sum
// to documentDiscountCents exactly, so the per-bucket sums do too).
//
// An amount discount is never divided across lines. With a single VAT rate, that rate absorbs the
// whole amount. With more than one, this package allocates the amount across the rate buckets
// (every line's DocumentDiscountShareCents stays 0) by largest remainder, weighted by each bucket's
// share of the net total, so that the VAT of each rate comes out right and the bucket shares add up
// to the amount.
func calculateVAT(lines []Line, lineNets, lineShares []Cents, documentDiscount Discount, documentDiscountCents, netTotal Cents) ([]VATBucket, Cents) {
	rates := distinctSortedRates(lines)

	bucketNetBefore := make(map[Permyriad]Cents, len(rates))
	for i, line := range lines {
		bucketNetBefore[line.VATRatePermyriad] += lineNets[i]
	}

	bucketShare := make(map[Permyriad]Cents, len(rates))

	switch {
	case documentDiscount.PercentPermyriad != nil:
		for i, line := range lines {
			bucketShare[line.VATRatePermyriad] += lineShares[i]
		}

	case documentDiscount.AmountCents != nil:
		switch len(rates) {
		case 0:
			// No lines reach here at all (Calculate already requires
			// at least one), so this is unreachable in practice; left
			// out of the switch below only to avoid a spurious
			// division.
		case 1:
			bucketShare[rates[0]] = documentDiscountCents
		default:
			allocateAmountAcrossBuckets(rates, bucketNetBefore, netTotal, documentDiscountCents, bucketShare)
		}
	}

	buckets := make([]VATBucket, len(rates))

	var vatTotal Cents

	for i, rate := range rates {
		netAfter := bucketNetBefore[rate] - bucketShare[rate]
		vatExact := new(big.Rat).Mul(new(big.Rat).SetInt64(int64(netAfter)), permyriadRat(rate))
		vat := Cents(roundHalfAwayFromZero(vatExact))

		buckets[i] = VATBucket{RatePermyriad: rate, NetCents: netAfter, VATCents: vat}
		vatTotal += vat
	}

	return buckets, vatTotal
}

// allocateAmountAcrossBuckets is calculateVAT's multi-rate, amount-discount
// case: see that function's own doc comment for why and when this runs.
//
// Its tie-break is by ascending VAT rate, not by line order: rates comes from distinctSortedRates,
// and allocateLargestRemainder gives a leftover cent of a tie to the earlier index of exactShares,
// so a tie always goes to the bucket with the lower rate.
func allocateAmountAcrossBuckets(rates []Permyriad, bucketNetBefore map[Permyriad]Cents, netTotal, documentDiscountCents Cents, bucketShare map[Permyriad]Cents) {
	if netTotal == 0 {
		// Every bucket's own net is 0 too; there is no meaningful
		// proportion to allocate by, so there is nothing to allocate at
		// all (bucketShare is left at its zero value for every rate).
		return
	}

	netTotalRat := new(big.Rat).SetInt64(int64(netTotal))
	amountRat := new(big.Rat).SetInt64(int64(documentDiscountCents))

	exactShares := make([]*big.Rat, len(rates))
	for i, rate := range rates {
		share := new(big.Rat).SetInt64(int64(bucketNetBefore[rate]))
		share.Mul(share, amountRat)
		share.Quo(share, netTotalRat)
		exactShares[i] = share
	}

	allocated := allocateLargestRemainder(exactShares, documentDiscountCents)
	for i, rate := range rates {
		bucketShare[rate] = allocated[i]
	}
}

func distinctSortedRates(lines []Line) []Permyriad {
	seen := make(map[Permyriad]bool, len(lines))

	rates := make([]Permyriad, 0, len(lines))

	for _, line := range lines {
		if !seen[line.VATRatePermyriad] {
			seen[line.VATRatePermyriad] = true

			rates = append(rates, line.VATRatePermyriad)
		}
	}

	sort.Slice(rates, func(i, j int) bool { return rates[i] < rates[j] })

	return rates
}

func permyriadRat(p Permyriad) *big.Rat {
	return new(big.Rat).SetFrac64(int64(p), 10000)
}

func sumCents(cs []Cents) Cents {
	var total Cents
	for _, c := range cs {
		total += c
	}

	return total
}
