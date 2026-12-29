// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Income is what a person enters about income without an invoice. The amount is gross.
type Income struct {
	ReceiptID              *uuid.UUID
	Description            string
	Category               string
	VATRatePermyriad       int32
	GrossCents             int64
	PaymentDate            time.Time
	MoneyAccountID         uuid.UUID
	ServiceFrom, ServiceTo *time.Time
	// BankTransactionID, when set, is the transaction the booking is matched with.
	BankTransactionID *uuid.UUID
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
	if err := checkServicePeriod(in.ServiceFrom, in.ServiceTo); err != nil {
		return err
	}
	return s.checkDate(in.PaymentDate)
}

// RecordIncome books income without an invoice. The server computes the tax from the gross.
func (s *Service) RecordIncome(ctx context.Context, businessID, user uuid.UUID, in Income) (Booking, error) {
	if err := s.checkIncome(&in); err != nil {
		return Booking{}, err
	}
	var out Booking
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		var err error
		out, err = recordIncome(ctx, q, businessID, user, in)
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

// RecordIncomeIn is RecordIncome inside a transaction of the caller, which has checked the role and
// locked the business.
func (s *Service) RecordIncomeIn(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, in Income) (Booking, error) {
	if err := s.checkIncome(&in); err != nil {
		return Booking{}, err
	}
	return recordIncome(ctx, q, businessID, user, in)
}

func recordIncome(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, in Income) (Booking, error) {
	if in.ReceiptID != nil {
		if err := usableReceipt(ctx, q, businessID, *in.ReceiptID); err != nil {
			return Booking{}, err
		}
	}
	var out Booking
	regime, err := regimeOfService(ctx, q, businessID, in.PaymentDate, in.ServiceTo)
	if err != nil {
		return Booking{}, err
	}
	rates, ok := incomeRates[regime][in.Category]
	if !ok {
		return Booking{}, problem.Invalid("category", "not possible with the VAT regime of the day")
	}
	if !slices.Contains(rates, in.VATRatePermyriad) {
		return Booking{}, problem.Invalid("vat_rate_permyriad", "not a rate of this category")
	}
	if err := usableAccount(ctx, q, businessID, in.MoneyAccountID); err != nil {
		return Booking{}, err
	}
	tax := int64(money.TaxInGross(money.Cents(in.GrossCents), money.Permyriad(in.VATRatePermyriad)))
	out, err = insert(ctx, q, businessID, user, "other_income.recorded", Booking{
		Kind: KindOtherIncome, MoneyAccountID: in.MoneyAccountID, PaymentDate: in.PaymentDate,
		ServiceFrom: in.ServiceFrom, ServiceTo: in.ServiceTo, GrossCents: in.GrossCents, Description: in.Description, ReceiptID: in.ReceiptID,
		Lines: []Line{{
			Category: in.Category, VATRatePermyriad: in.VATRatePermyriad,
			NetCents: in.GrossCents - tax, VATCents: tax, GrossCents: in.GrossCents,
		}},
	})
	if err != nil {
		return Booking{}, err
	}
	return out, matchNew(ctx, q, businessID, user, out, in.BankTransactionID)
}
