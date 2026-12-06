// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"time"

	"github.com/google/uuid"
)

// MembershipRole is the role an account holds in one tenant. The values
// match AccountRole's, but the type is its own: once accounts are global,
// a role belongs to a membership and not to an account.
type MembershipRole string

const (
	// MembershipRoleOwner can invite other accounts. A tenant always keeps
	// at least one active owner, see ErrLastOwner.
	MembershipRoleOwner MembershipRole = "owner"
	// MembershipRoleMember cannot invite other accounts.
	MembershipRoleMember MembershipRole = "member"
)

// MembershipStatus is the state of a membership.
type MembershipStatus string

const (
	// MembershipStatusActive lets the account open the tenant. An account
	// that is still pending, an invitee without both factors, has an
	// active membership: the pending state belongs to the account.
	MembershipStatusActive MembershipStatus = "active"
	// MembershipStatusDisabled keeps the row and blocks the access.
	MembershipStatusDisabled MembershipStatus = "disabled"
)

// Membership says that an account may open a tenant, and in which role.
// The pair TenantID and AccountID is its key.
type Membership struct {
	TenantID  uuid.UUID
	AccountID uuid.UUID
	Role      MembershipRole
	Status    MembershipStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}
