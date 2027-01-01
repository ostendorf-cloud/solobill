// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
)

// Rank is rank, for the test of the order of the suggestions.
func Rank(t Row, open []invoice.OpenInvoice, bookings []bookkeeping.Booking) []Suggestion {
	out := []Suggestion{}
	for _, r := range prepare(open).rank(t, bookings, maxSuggestions) {
		out = append(out, r.Suggestion)
	}
	return out
}
