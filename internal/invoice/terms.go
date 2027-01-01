// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/db"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Choice keeps a copy of the selected template independent of later settings.
type Choice struct {
	PaymentTermID, CashAccountID                       *uuid.UUID
	PaymentDays                                        *int32
	PaymentDate                                        *time.Time
	PaymentTextOverride, PaymentDateOverride, Reselect bool
	PaymentTemplate                                    string
}

func (d *Draft) selectTerm(t sqlcgen.PaymentTerm) {
	d.PaymentTermID = &t.ID
	d.PaymentDays = t.Days
	if !d.PaymentTextOverride {
		d.PaymentTerms = t.TextDe
		if d.Language == docpayload.LanguageEnglish {
			d.PaymentTerms = t.TextEn
		}
	}
}

func (d *Draft) choose(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, old sqlcgen.LockDocumentRow) error {
	if d.PaymentTermID == nil {
		if d.PaymentDate != nil || d.CashAccountID != nil || d.PaymentDateOverride || d.PaymentTextOverride {
			return problem.Invalid("payment_term_id", "select a term first")
		}
		return nil
	}
	if old.Type != docpayload.TypeInvoice {
		return problem.Invalid("payment_term_id", "only an invoice can select a term")
	}
	if !d.Reselect && old.PaymentTermID != nil && *old.PaymentTermID == *d.PaymentTermID && old.Language == d.Language {
		d.PaymentDays = old.PaymentDays
		if !d.PaymentTextOverride {
			if old.PaymentTextOverride {
				return problem.Invalid("payment_terms", "reselect the term to restore its text")
			}
			d.PaymentTerms = old.PaymentTerms
		}
	} else {
		t, err := business.ActiveTerm(ctx, q, b, d.PaymentTermID)
		if err != nil {
			return err
		}
		d.selectTerm(t)
	}
	if d.PaymentDays == nil {
		if d.DueDate != nil {
			return problem.Invalid("due_date", "cash has no due date")
		}
		if !d.PaymentDateOverride {
			d.PaymentDate = nil
		} else if d.PaymentDate == nil {
			return problem.Invalid("payment_date", "choose a payment date")
		}
		if d.CashAccountID != nil {
			return checkCash(ctx, q, b, d.CashAccountID)
		}
	} else {
		if d.CashAccountID != nil || d.PaymentDate != nil {
			return problem.Invalid("payment_date", "only for cash")
		}
		if !d.PaymentDateOverride {
			d.DueDate = nil
		} else if d.DueDate == nil {
			return problem.Invalid("due_date", "choose a due date")
		}
	}
	return nil
}

func checkCash(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return problem.Invalid("cash_account_id", "choose a cash account")
	}
	_, err := q.LockCashAccount(ctx, sqlcgen.LockCashAccountParams{BusinessID: b, ID: *id})
	if err != nil && !db.IsNoRows(err) {
		return fmt.Errorf("lock cash account: %w", err)
	}
	if db.IsNoRows(err) {
		return problem.Invalid("cash_account_id", "choose an active cash account")
	}
	return nil
}

// dueOn is the due date of a draft that is issued on a day: counted from its term unless a person
// set the date.
func dueOn(day time.Time, term *uuid.UUID, days *int32, override bool, due *time.Time) *time.Time {
	if term == nil || days == nil || override {
		return due
	}
	counted := day.AddDate(0, 0, int(*days))
	return &counted
}

// resolve uses the day of this preview or issue. It never writes a preview back.
func (d *Draft) resolve(day time.Time) error {
	if d.PaymentTermID == nil {
		return nil
	}
	d.PaymentTemplate = d.PaymentTerms
	if d.PaymentDays == nil {
		if !d.PaymentDateOverride {
			d.PaymentDate = &day
		}
		return nil
	}
	d.DueDate = dueOn(day, d.PaymentTermID, d.PaymentDays, d.PaymentDateOverride, d.DueDate)
	if d.DueDate == nil || d.DueDate.Year() > 2999 {
		return problem.Invalid("due_date", "outside supported range")
	}
	if !d.PaymentTextOverride {
		d.PaymentTerms = strings.NewReplacer("{days}", strconv.Itoa(int(*d.PaymentDays)), "{due_date}", docpayload.PrintedDate(date(d.DueDate), d.Language)).Replace(d.PaymentTerms)
	}
	return problem.Text("payment_terms", d.PaymentTerms, maxText)
}
