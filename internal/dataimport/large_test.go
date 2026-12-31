// SPDX-License-Identifier: Elastic-2.0

package dataimport_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/dataimport"
)

func TestLargePayments(t *testing.T) {
	for _, n := range []int{300, 10000} {
		for _, booked := range []bool{false, true} {
			name := "historical"
			if booked {
				name = "booked"
			}
			t.Run(name+itoa(n), func(t *testing.T) {
				b := newBooks(t)
				s := historicalSource()
				s.tables[dataimport.Invoices] = []string{"RE-20230001;;;C1;2023-03-01;;;;;200;38;;;;238;;;a.pdf"}
				if _, err := b.add(s.zip(t)); err != nil {
					t.Fatal(err)
				}
				rows := make([]string, n)
				for i := range rows {
					rows[i] = "H" + itoa(i) + ";RE-20230001;2023-12-01;0.01;;;"
				}
				s.tables[dataimport.Payments] = rows
				if booked {
					if setup, err := b.add(s.zip(t)); err != nil || int(setup.Added) != n {
						t.Fatalf("historical setup added %d, import %v", setup.Added, err)
					}
					for i := range rows {
						rows[i] = "P" + itoa(i) + ";RE-20230001;2024-01-11;0.01;Bank;;"
					}
				}
				content := s.zip(t)
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
				defer cancel()
				start := time.Now()
				result, err := b.service.Import(ctx, business, person, "large.zip", bytes.NewReader(content))
				t.Log(time.Since(start))
				// Import finishes an in-flight commit even if the caller disconnects.
				if err != nil || ctx.Err() != nil || int(result.Added) != n {
					t.Fatalf("added %d, import %v, deadline %v", result.Added, err, ctx.Err())
				}
				var count, total int
				if err := b.owner.QueryRow(t.Context(), "SELECT count(*),sum(amount_cents) FROM historical_payments").Scan(&count, &total); err != nil || count != n || total != n {
					t.Fatal(count, total, err)
				}
				if booked {
					var vat int
					wantVAT := map[int]int{300: 48, 10000: 1596}
					if err := b.owner.QueryRow(t.Context(), "SELECT count(*),sum(gross_cents),sum(vat_cents) FROM booking_lines").Scan(&count, &total, &vat); err != nil || count != n || total != n || vat != wantVAT[n] {
						t.Fatal(count, total, vat, err)
					}
				}
			})
		}
	}
}
