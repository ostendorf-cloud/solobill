// SPDX-License-Identifier: Elastic-2.0

// Package bookkeeping holds the rules of the money accounts, of payments, refunds, other income
// and expenses, of write-offs and of the bank transaction a booking belongs to. It is single entry on
// a cash basis: the payment date decides the tax year. Bookings and write-offs are never changed: a
// new row reverses one.
package bookkeeping

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The limits of what a person enters.
const (
	MaxAmount = 1_000_000_000_000
	maxText   = 500
	maxName   = 200
)

// Service works on the bookkeeping of the businesses.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// write is tx for a member who adds a booking, with the business locked before anything else. A
// closing of a year takes the same lock, so no booking slips in while it runs, and the trigger of a
// booking finds the lock taken. What fn reads is the state after the lock.
func (s *Service) write(ctx context.Context, businessID, user uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		return fn(q)
	})
}

func (s *Service) today() time.Time { return invoice.Today(s.Now()) }

// checkCentury refuses a year that is a slip, such as 26 for 2026. Drafts have the same limits.
func checkCentury(field string, day time.Time) error {
	if day.Year() < 2000 || day.Year() > 2999 {
		return problem.Invalid(field, "not a date of this century")
	}
	return nil
}

func (s *Service) checkDate(day time.Time) error {
	if err := checkCentury("payment_date", day); err != nil {
		return err
	}
	if day.After(s.today()) {
		return problem.Invalid("payment_date", "not after today")
	}
	return nil
}

func checkAmount(field string, cents int64) error {
	if cents < 1 || cents > MaxAmount {
		return problem.Invalid(field, fmt.Sprintf("1 to %d", int64(MaxAmount)))
	}
	return nil
}

func conflict(code, title string) error { return problem.New(http.StatusConflict, code, title) }

func alreadyReversed() error {
	return conflict(problem.AlreadyReversed, "This entry is reversed already")
}

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("make an id: %w", err)
	}
	return id, nil
}

func day(t time.Time) string { return t.Format(time.DateOnly) }
