// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Income is what a person enters about income without an invoice. The amount is gross.
type Income struct {
	Description            string
	Category               string
	VATRatePermyriad       int32
	GrossCents             int64
	PaymentDate            time.Time
	MoneyAccountID         uuid.UUID
	ServiceFrom, ServiceTo *time.Time
}

// incomeRates are the VAT rates of each category under each regime. A category that a regime does
// not list cannot be booked under it.
var incomeRates = map[string]map[string][]int32{
	docpayload.RegimeKleinunternehmer: {
		category.SmallBusinessIncome: {0},
		category.VATRefund:           {0},
		category.AssetSale:           {0},
	},
	docpayload.RegimeStandard: {
		category.TaxableIncome: {invoice.VATReduced, invoice.VATStandard},
		category.TaxFreeIncome: {0},
		category.VATRefund:     {0},
		category.AssetSale:     {0, invoice.VATReduced, invoice.VATStandard},
	},
}

func (s *Service) checkIncome(in *Income) error {
	in.Description = strings.TrimSpace(in.Description)
	if in.Description == "" {
		return problem.Invalid("description", "required")
	}
	if err := problem.Text("description", in.Description, maxText); err != nil {
		return err
	}
	if c, ok := category.Find(in.Category); !ok || c.Kind != category.Income {
		return problem.Invalid("category", "not a category of income")
	}
	if err := checkAmount("gross_cents", in.GrossCents); err != nil {
		return err
	}
	if (in.ServiceFrom == nil) != (in.ServiceTo == nil) {
		return problem.Invalid("service_date_to", "both dates of the service period or neither")
	}
	if in.ServiceFrom != nil {
		if err := errors.Join(checkCentury("service_date_from", *in.ServiceFrom), checkCentury("service_date_to", *in.ServiceTo)); err != nil {
			return err
		}
		if in.ServiceTo.Before(*in.ServiceFrom) {
			return problem.Invalid("service_date_to", "before the start of the service period")
		}
	}
	return s.checkDate(in.PaymentDate)
}

// RecordIncome books income without an invoice. The server computes the tax from the gross.
func (s *Service) RecordIncome(ctx context.Context, businessID, user uuid.UUID, in Income) (Booking, error) {
	if err := s.checkIncome(&in); err != nil {
		return Booking{}, err
	}
	var out Booking
	err := s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		// The regime of the end of the service counts, and of the payment without a period.
		on := in.PaymentDate
		if in.ServiceTo != nil {
			on = *in.ServiceTo
		}
		regime, err := q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: businessID, Day: on})
		if db.IsNoRows(err) {
			return problem.New(http.StatusBadRequest, problem.VatRegimeMissing, "No VAT period covers the day")
		}
		if err != nil {
			return fmt.Errorf("read the VAT regime: %w", err)
		}
		rates, ok := incomeRates[regime][in.Category]
		if !ok {
			return problem.Invalid("category", "not possible with the VAT regime of the day")
		}
		if !slices.Contains(rates, in.VATRatePermyriad) {
			return problem.Invalid("vat_rate_permyriad", "not a rate of this category")
		}
		if err := usableAccount(ctx, q, businessID, in.MoneyAccountID); err != nil {
			return err
		}
		tax := int64(money.TaxInGross(money.Cents(in.GrossCents), money.Permyriad(in.VATRatePermyriad)))
		out, err = insert(ctx, q, businessID, user, "other_income.recorded", Booking{
			Kind: KindOtherIncome, MoneyAccountID: in.MoneyAccountID, PaymentDate: in.PaymentDate,
			ServiceFrom: in.ServiceFrom, ServiceTo: in.ServiceTo, GrossCents: in.GrossCents, Description: in.Description,
			Lines: []Line{{
				Category: in.Category, VATRatePermyriad: in.VATRatePermyriad,
				NetCents: in.GrossCents - tax, VATCents: tax, GrossCents: in.GrossCents,
			}},
		})
		return err
	})
	return out, err
}

// OtherIncome returns up to limit bookings of income without an invoice older than before, the
// newest first.
func (s *Service) OtherIncome(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Booking, error) {
	var out []Booking
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListOtherIncome(ctx, sqlcgen.ListOtherIncomeParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the other income: %w", err)
		}
		out = make([]Booking, len(rows))
		for i, r := range rows {
			out[i] = booking(sqlcgen.GetBookingRow(r))
		}
		return withLines(ctx, q, businessID, out)
	})
	return out, err
}
