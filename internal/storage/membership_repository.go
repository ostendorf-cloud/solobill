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
	Update(ctx context.Context, membership Membership) (Membership, error)

	// Delete removes the membership of accountID from the active tenant.
	// ErrNotFound when there is none, ErrLastOwner when it is the last
	// active owner.
	Delete(ctx context.Context, accountID uuid.UUID) error
}
