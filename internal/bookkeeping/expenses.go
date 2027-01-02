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
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// The limits of an expense.
const (
	MaxExpenseLines = 50
	// TaxTolerance is how far the entered tax of a line may be from the computed one, in cents.
	// Receipts that round each item differ by a few.
	TaxTolerance = 5
)

// ExpenseLine is one line a person enters. The amounts are positive.
type ExpenseLine struct {
	Description      *string
	Category         string
	VATRatePermyriad int32
	GrossCents       int64
	// VATCents is the tax as the receipt shows it, nil for the computed one.
	VATCents *int64
}

// Expense is what a person enters about money paid out, with its receipt.
type Expense struct {
	Payee                  *string
	Description            string
	PaymentDate            time.Time
	MoneyAccountID         uuid.UUID
	ReceiptID              uuid.UUID
	ServiceFrom, ServiceTo *time.Time
	Lines                  []ExpenseLine
	// BankTransactionID, when set, is the transaction the booking is matched with.
	BankTransactionID *uuid.UUID
}

// noInputVAT are the categories whose input VAT cannot be deducted (section 15 (1a) UStG), so the
// whole amount is the expense. Meals are not among them: their input VAT stays deductible.
var noInputVAT = []string{"vat_payment", "gifts_non_deductible", "other_limited_non_deductible"}

// expenseRates are the VAT rates of a category under a regime.
func expenseRates(regime, key string) []int32 {
	if regime == docpayload.RegimeStandard && !slices.Contains(noInputVAT, key) {
		return []int32{0, invoice.VATReduced, invoice.VATStandard}
	}
	return []int32{0}
}

func expenseText(field string, value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil, problem.Invalid(field, "required")
	}
	return &text, problem.Text(field, text, maxText)
}

func (s *Service) checkExpense(e *Expense) error {
	var err error
	if e.Payee, err = expenseText("payee", e.Payee); err != nil {
		return err
	}
	e.Description = strings.TrimSpace(e.Description)
	if e.Description == "" {
		return problem.Invalid("description", "required")
	}
	if err := problem.Text("description", e.Description, maxText); err != nil {
		return err
	}
	if len(e.Lines) == 0 || len(e.Lines) > MaxExpenseLines {
		return problem.Invalid("lines", fmt.Sprintf("1 to %d lines", MaxExpenseLines))
	}
	seen := map[string]bool{}
	var sum int64
	for i, l := range e.Lines {
		field := fmt.Sprintf("lines[%d].", i)
		if e.Lines[i].Description, err = expenseText(field+"description", l.Description); err != nil {
			return err
		}
		if c, ok := category.Find(l.Category); !ok || (c.Kind != category.Expense && c.Kind != category.Asset) {
			return problem.Invalid(field+"category", "not a category of expenses")
		}
		key := fmt.Sprintf("%s %d", l.Category, l.VATRatePermyriad)
		if seen[key] {
			return problem.Invalid(field+"category", "one line for each category and rate")
		}
		seen[key] = true
		if err := checkAmount(field+"gross_cents", l.GrossCents); err != nil {
			return err
		}
		sum += l.GrossCents
	}
	if err := checkAmount("lines", sum); err != nil {
		return err
	}
	if err := checkServicePeriod(e.ServiceFrom, e.ServiceTo); err != nil {
		return err
	}
	return s.checkDate(e.PaymentDate)
}

// expenseLine computes the booked line of an entered one. The amounts are negative: money goes out.
func expenseLine(regime string, i int, l ExpenseLine) (Line, error) {
	field := fmt.Sprintf("lines[%d].", i)
	if !slices.Contains(expenseRates(regime, l.Category), l.VATRatePermyriad) {
		return Line{}, problem.Invalid(field+"vat_rate_permyriad", "not a rate of this category with the VAT regime of the day")
	}
	tax := int64(money.TaxInGross(money.Cents(l.GrossCents), money.Permyriad(l.VATRatePermyriad)))
	if l.VATCents != nil {
		entered := *l.VATCents
		allowed := int64(TaxTolerance)
		// A rate of zero has no tax.
		if l.VATRatePermyriad == 0 {
			allowed = 0
		}
		if entered < 0 || entered > l.GrossCents || entered < tax-allowed || entered > tax+allowed {
			return Line{}, problem.Invalid(field+"vat_cents", fmt.Sprintf("at most %d cents from %d", allowed, tax))
		}
		tax = entered
	}
	return Line{
		Description: l.Description, Category: l.Category, VATRatePermyriad: l.VATRatePermyriad,
		NetCents: tax - l.GrossCents, VATCents: -tax, GrossCents: -l.GrossCents,
	}, nil
}

// usableReceipt refuses what is no receipt of the business.
func usableReceipt(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) error {
	f, err := q.GetFile(ctx, sqlcgen.GetFileParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) || (err == nil && f.Purpose != vault.PurposeReceipt) {
		return problem.Invalid("receipt_id", "no such receipt")
	}
	if err != nil {
		return fmt.Errorf("read the receipt: %w", err)
	}
	return nil
}

// RecordExpense books money paid out with its receipt.
func (s *Service) RecordExpense(ctx context.Context, businessID, user uuid.UUID, e Expense) (Booking, error) {
	if err := s.checkExpense(&e); err != nil {
		return Booking{}, err
	}
	var out Booking
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		var err error
		out, err = recordExpense(ctx, q, businessID, user, e)
		return err
	})
	return out, err
}

// regimeOfService is the VAT regime of the end of the service period, or of the payment date
// without one.
func regimeOfService(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, paid time.Time, serviceTo *time.Time) (string, error) {
	on := paid
	if serviceTo != nil {
		on = *serviceTo
	}
	regime, err := q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: businessID, Day: on})
	if db.IsNoRows(err) {
		return "", problem.New(http.StatusBadRequest, problem.VatRegimeMissing, "No VAT period covers the day")
	}
	if err != nil {
		return "", fmt.Errorf("read the VAT regime: %w", err)
	}
	return regime, nil
}

// checkServicePeriod refuses half a period and one that ends before it starts.
func checkServicePeriod(from, to *time.Time) error {
	if (from == nil) != (to == nil) {
		return problem.Invalid("service_date_to", "both dates of the service period or neither")
	}
	if from == nil {
		return nil
	}
	if err := errors.Join(checkCentury("service_date_from", *from), checkCentury("service_date_to", *to)); err != nil {
		return err
	}
	if to.Before(*from) {
		return problem.Invalid("service_date_to", "before the start of the service period")
	}
	return nil
}

// Expenses returns up to limit expenses older than before, the newest first.
func (s *Service) Expenses(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Booking, error) {
	var out []Booking
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListExpenses(ctx, sqlcgen.ListExpensesParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the expenses: %w", err)
		}
		out = make([]Booking, len(rows))
		for i, r := range rows {
			out[i] = booking(sqlcgen.GetBookingRow(r))
		}
		return withLines(ctx, q, businessID, out)
	})
	return out, err
}

// RecordExpenseIn is RecordExpense inside a transaction of the caller, which has checked the role
// and locked the business.
func (s *Service) RecordExpenseIn(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, e Expense) (Booking, error) {
	if err := s.checkExpense(&e); err != nil {
		return Booking{}, err
	}
	return recordExpense(ctx, q, businessID, user, e)
}

func recordExpense(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, e Expense) (Booking, error) {
	var out Booking
	regime, err := regimeOfService(ctx, q, businessID, e.PaymentDate, e.ServiceTo)
	if err != nil {
		return Booking{}, err
	}
	lines := make([]Line, len(e.Lines))
	var gross int64
	for i, l := range e.Lines {
		if lines[i], err = expenseLine(regime, i, l); err != nil {
			return Booking{}, err
		}
		gross += lines[i].GrossCents
	}
	if err := usableAccount(ctx, q, businessID, e.MoneyAccountID); err != nil {
		return Booking{}, err
	}
	if err := usableReceipt(ctx, q, businessID, e.ReceiptID); err != nil {
		return Booking{}, err
	}
	out, err = insert(ctx, q, businessID, user, "expense.recorded", Booking{
		Kind: KindExpense, MoneyAccountID: e.MoneyAccountID, ReceiptID: &e.ReceiptID, PaymentDate: e.PaymentDate,
		ServiceFrom: e.ServiceFrom, ServiceTo: e.ServiceTo, GrossCents: gross, Payee: e.Payee, Description: e.Description, Lines: lines,
	})
	if err != nil {
		return Booking{}, err
	}
	return out, matchNew(ctx, q, businessID, user, out, e.BankTransactionID)
}
