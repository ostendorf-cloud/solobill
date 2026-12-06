// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"context"

	"github.com/google/uuid"
)

// MembershipRepository persists and queries the memberships of the active
// tenant. Every method must run inside a context TenantScope.WithTenant
// produced; see ErrNoTenantScope.
//
// Listing the memberships of one account across tenants, the tenant list
// after a login, needs an account scope that does not exist yet. It comes
// with the login step and is not part of this interface.
//
// A tenant keeps at least one active owner. Update and Delete return
// ErrLastOwner when the change would leave none. The database enforces it,
// so a raw statement is refused the same way.
type MembershipRepository interface {
	// Create adds a membership to the active tenant. The membership's
	// TenantID must be the active tenant. ErrConflict when the account
	// already has one.
	Create(ctx context.Context, membership Membership) (Membership, error)

	// FindByAccountID returns the membership of accountID in the active
	// tenant, or ErrNotFound.
	FindByAccountID(ctx context.Context, accountID uuid.UUID) (Membership, error)

	// List returns every membership of the active tenant, oldest first.
	List(ctx context.Context) ([]Membership, error)

	// Update writes the role and the status of the membership of
	// membership.AccountID, and nothing else. ErrNotFound when the account
	// is not a member of the active tenant, ErrLastOwner when the change
	// would leave the tenant without an active owner.
	//
	// Until the login step, accounts stays the source of truth for role
	// and status: login and the session still read accounts.role and
	// accounts.status. A trigger copies every write of an account into its
	// membership, so the next account write overwrites what Update set.
	// Nothing may rely on Update before the login step moves that source.
	Update(ctx context.Context, membership Membership) (Membership, error)

	// Delete removes the membership of accountID from the active tenant.
	// ErrNotFound when there is none, ErrLastOwner when it is the last
	// active owner, ErrMembershipInUse when an invite, a file or an EÜR
	// assignment of the tenant still names the member. A member that wrote
	// such a row leaves by being disabled, not removed. The same source of
	// truth note as on Update applies.
	Delete(ctx context.Context, accountID uuid.UUID) error
}
