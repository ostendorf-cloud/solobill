// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// AccountFields are what a person enters about a money account.
type AccountFields struct {
	// Type is bank, cash or other.
	Type, Name string
}

func (f *AccountFields) check() error {
	f.Name = strings.TrimSpace(f.Name)
	if !slices.Contains([]string{"bank", "cash", "other"}, f.Type) {
		return problem.Invalid("type", "bank, cash or other")
	}
	if f.Name == "" {
		return problem.Invalid("name", "a money account needs a name")
	}
	return problem.Text("name", f.Name, maxName)
}

// audited are the fields by their names in the record of changes.
func (f AccountFields) audited() map[string]any {
	return map[string]any{"type": f.Type, "name": f.Name}
}

// Account is where money is: a bank account, a cash box or another place.
type Account struct {
	ID       uuid.UUID
	Archived bool
	Fields   AccountFields
}

func account(r sqlcgen.GetMoneyAccountRow) Account {
	return Account{ID: r.ID, Archived: r.ArchivedAt != nil, Fields: AccountFields{Type: r.Type, Name: r.Name}}
}

func getAccount(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Account, error) {
	r, err := q.GetMoneyAccount(ctx, sqlcgen.GetMoneyAccountParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return Account{}, problem.NotFoundError()
	}
	if err != nil {
		return Account{}, fmt.Errorf("read the money account: %w", err)
	}
	return account(r), nil
}

// usableAccount is the account a new booking names: one of the business that is not archived.
func usableAccount(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) error {
	r, err := q.GetMoneyAccount(ctx, sqlcgen.GetMoneyAccountParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return problem.Invalid("money_account_id", "no such money account")
	}
	if err != nil {
		return fmt.Errorf("read the money account: %w", err)
	}
	if r.ArchivedAt != nil {
		return conflict(problem.Archived, "The money account is archived")
	}
	return nil
}

// Accounts returns up to limit money accounts older than before, the newest first.
func (s *Service) Accounts(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Account, error) {
	var out []Account
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListMoneyAccounts(ctx, sqlcgen.ListMoneyAccountsParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the money accounts: %w", err)
		}
		out = make([]Account, len(rows))
		for i, r := range rows {
			out[i] = account(sqlcgen.GetMoneyAccountRow(r))
		}
		return nil
	})
	return out, err
}

// CreateAccount adds a money account.
func (s *Service) CreateAccount(ctx context.Context, businessID, user uuid.UUID, f AccountFields) (Account, error) {
	return s.saveAccount(ctx, businessID, user, uuid.Nil, f)
}

// UpdateAccount replaces the fields of a money account.
func (s *Service) UpdateAccount(ctx context.Context, businessID, user, id uuid.UUID, f AccountFields) (Account, error) {
	return s.saveAccount(ctx, businessID, user, id, f)
}

func (s *Service) saveAccount(ctx context.Context, businessID, user, id uuid.UUID, f AccountFields) (Account, error) {
	if err := f.check(); err != nil {
		return Account{}, err
	}
	var out Account
	err := s.tx(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		var before Account
		action, target := "money_account.created", id
		var err error
		if id == uuid.Nil {
			if target, err = newID(); err != nil {
				return err
			}
			err = q.InsertMoneyAccount(ctx, sqlcgen.InsertMoneyAccountParams{ID: target, BusinessID: businessID, Type: f.Type, Name: f.Name})
		} else {
			if before, err = getAccount(ctx, q, businessID, id); err != nil {
				return err
			}
			action = "money_account.updated"
			err = q.UpdateMoneyAccount(ctx, sqlcgen.UpdateMoneyAccountParams{BusinessID: businessID, ID: id, Type: f.Type, Name: f.Name})
		}
		if err != nil {
			return fmt.Errorf("store the money account: %w", err)
		}
		// The name is free text, so the record only says which fields changed.
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: action, Entity: "money_account", EntityID: target,
			Changes: map[string]any{"fields": audit.Names(before.Fields.audited(), f.audited())},
		})
		if err != nil {
			return err
		}
		out, err = getAccount(ctx, q, businessID, target)
		return err
	})
	return out, err
}

// SetAccountArchived takes a money account out of the choice for new bookings, or puts it back.
func (s *Service) SetAccountArchived(ctx context.Context, businessID, user, id uuid.UUID, archived bool) (Account, error) {
	var out Account
	err := s.tx(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		if _, err := getAccount(ctx, q, businessID, id); err != nil {
			return err
		}
		err := q.SetMoneyAccountArchived(ctx, sqlcgen.SetMoneyAccountArchivedParams{BusinessID: businessID, ID: id, Archived: archived})
		if err != nil {
			return fmt.Errorf("archive the money account: %w", err)
		}
		action := "money_account.archived"
		if !archived {
			action = "money_account.unarchived"
		}
		event := audit.Event{Business: businessID, Actor: user, Action: action, Entity: "money_account", EntityID: id}
		if err := audit.Record(ctx, q, event); err != nil {
			return err
		}
		out, err = getAccount(ctx, q, businessID, id)
		return err
	})
	return out, err
}
