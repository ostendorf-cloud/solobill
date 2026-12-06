// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/storage"
	"github.com/ostendorf-cloud/solobill/internal/storage/postgres/sqlcgen"
)

// lastOwnerConstraint is the constraint name memberships_keep_last_owner
// (db/migrations/20261206100001_memberships_last_owner.sql) puts on its
// refusal.
const lastOwnerConstraint = "memberships_last_owner"

// membershipRepository satisfies storage.MembershipRepository. Every method
// requires a context storage.TenantScope.WithTenant produced; see
// txFromContext.
//
// accounts stays the source of truth for role and status until the login
// step. The trigger accounts_sync_membership
// (db/migrations/20261206100000_create_memberships.sql) copies every account
// write into its membership, so Update and Delete here are overwritten or
// undone by the next account write. Nothing calls them before the login step.
type membershipRepository struct{}

// Create implements storage.MembershipRepository.
func (r *membershipRepository) Create(ctx context.Context, membership storage.Membership) (storage.Membership, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return storage.Membership{}, err
	}

	row, err := sqlcgen.New(tx).CreateMembership(ctx, sqlcgen.CreateMembershipParams{
		TenantID:  membership.TenantID,
		AccountID: membership.AccountID,
		Role:      string(membership.Role),
		Status:    statusOrActive(membership.Status),
	})
	if err != nil {
		return storage.Membership{}, mapMembershipWriteError(err)
	}

	return membershipFromRow(row), nil
}

// FindByAccountID implements storage.MembershipRepository.
func (r *membershipRepository) FindByAccountID(ctx context.Context, accountID uuid.UUID) (storage.Membership, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return storage.Membership{}, err
	}

	row, err := sqlcgen.New(tx).GetMembership(ctx, accountID)
	if err != nil {
		return storage.Membership{}, mapReadError(err)
	}

	return membershipFromRow(row), nil
}

// List implements storage.MembershipRepository.
func (r *membershipRepository) List(ctx context.Context) ([]storage.Membership, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := sqlcgen.New(tx).ListMemberships(ctx)
	if err != nil {
		return nil, mapReadError(err)
	}

	memberships := make([]storage.Membership, len(rows))
	for i, row := range rows {
		memberships[i] = membershipFromRow(row)
	}

	return memberships, nil
}

// Update implements storage.MembershipRepository.
func (r *membershipRepository) Update(ctx context.Context, membership storage.Membership) (storage.Membership, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return storage.Membership{}, err
	}

	row, err := sqlcgen.New(tx).UpdateMembership(ctx, sqlcgen.UpdateMembershipParams{
		AccountID: membership.AccountID,
		Role:      string(membership.Role),
		Status:    statusOrActive(membership.Status),
	})
	if err != nil {
		// A zero row result is an account that is not a member, and
		// nothing in this update can fail on uniqueness.
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.Membership{}, storage.ErrNotFound
		}

		return storage.Membership{}, mapMembershipWriteError(err)
	}

	return membershipFromRow(row), nil
}

// Delete implements storage.MembershipRepository.
func (r *membershipRepository) Delete(ctx context.Context, accountID uuid.UUID) error {
	tx, err := txFromContext(ctx)
	if err != nil {
		return err
	}

	affected, err := sqlcgen.New(tx).DeleteMembership(ctx, accountID)
	if err != nil {
		// A foreign key violation is a row of the tenant that still names
		// the member (migration 20261206100003).
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation {
			return storage.ErrMembershipInUse
		}

		return mapMembershipWriteError(err)
	}

	if affected == 0 {
		return storage.ErrNotFound
	}

	return nil
}

// statusOrActive maps the unset zero value to the column's own DEFAULT.
func statusOrActive(s storage.MembershipStatus) string {
	if s == "" {
		return string(storage.MembershipStatusActive)
	}

	return string(s)
}

// mapMembershipWriteError is mapWriteError plus the refusal of the last
// owner trigger.
func mapMembershipWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == lastOwnerConstraint {
		return storage.ErrLastOwner
	}

	return mapWriteError(err)
}

func membershipFromRow(row sqlcgen.Membership) storage.Membership {
	return storage.Membership{
		TenantID:  row.TenantID,
		AccountID: row.AccountID,
		Role:      storage.MembershipRole(row.Role),
		Status:    storage.MembershipStatus(row.Status),
		CreatedAt: timeFromTimestamptz(row.CreatedAt),
		UpdatedAt: timeFromTimestamptz(row.UpdatedAt),
	}
}
