// SPDX-License-Identifier: Elastic-2.0

package business

import (
	"context"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Person is a member of a business.
type Person struct {
	MembershipID, UserID uuid.UUID
	Email, Name          string
	Role                 Role
}

// Invitation is an open invitation.
type Invitation struct {
	ID        uuid.UUID
	Email     string
	Role      Role
	CreatedAt time.Time
}

func checkRole(r Role) error {
	if ranks[r] == 0 {
		return problem.Invalid("role", "owner, member or read_only")
	}
	return nil
}

// Members returns up to limit members after the given membership.
func (s *Service) Members(ctx context.Context, business, user, after uuid.UUID, limit int32) ([]Person, error) {
	var out []Person
	err := s.tx(ctx, business, Allow(business, user, ReadOnly), func(q *sqlcgen.Queries) error {
		rows, err := q.ListMembers(ctx, sqlcgen.ListMembersParams{BusinessID: business, After: after, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the members: %w", err)
		}
		out = make([]Person, len(rows))
		for i, r := range rows {
			out[i] = Person{MembershipID: r.ID, UserID: r.UserID, Email: r.Email, Name: r.Name, Role: Role(r.Role)}
		}
		return nil
	})
	return out, err
}

// member reads a member and refuses to take the role of the last owner.
func member(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID, next Role) (sqlcgen.GetMemberRow, error) {
	m, err := q.GetMember(ctx, sqlcgen.GetMemberParams{BusinessID: business, UserID: id})
	if db.IsNoRows(err) {
		return m, problem.NotFoundError()
	}
	if err != nil {
		return m, fmt.Errorf("read the member: %w", err)
	}
	if Role(m.Role) != Owner || next == Owner {
		return m, nil
	}
	owners, err := q.CountOtherOwners(ctx, sqlcgen.CountOtherOwnersParams{BusinessID: business, UserID: id})
	if err != nil {
		return m, fmt.Errorf("count the owners: %w", err)
	}
	if owners == 0 {
		return m, problem.New(http.StatusConflict, problem.LastOwner, "A business needs an owner")
	}
	return m, nil
}

// SetRole changes the role of a member.
func (s *Service) SetRole(ctx context.Context, business, user, id uuid.UUID, role Role) (Person, error) {
	if err := checkRole(role); err != nil {
		return Person{}, err
	}
	var out Person
	err := s.lockedTx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		m, err := member(ctx, q, business, id, role)
		if err != nil {
			return err
		}
		if err := q.UpdateMemberRole(ctx, sqlcgen.UpdateMemberRoleParams{BusinessID: business, UserID: id, Role: string(role)}); err != nil {
			return fmt.Errorf("store the role: %w", err)
		}
		out = Person{MembershipID: m.ID, UserID: m.UserID, Email: m.Email, Name: m.Name, Role: role}
		return audit.Record(ctx, q, audit.Event{
			Business: business, Actor: user, Action: "member.role_changed", Entity: "member", EntityID: id,
			Changes: map[string]any{"role": role},
		})
	})
	return out, err
}

// Remove ends a membership.
func (s *Service) Remove(ctx context.Context, business, user, id uuid.UUID) error {
	return s.lockedTx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		if _, err := member(ctx, q, business, id, ""); err != nil {
			return err
		}
		return EndMembership(ctx, q, business, user, id)
	})
}

// Invitations returns up to limit open invitations after the given one.
func (s *Service) Invitations(ctx context.Context, business, user, after uuid.UUID, limit int32) ([]Invitation, error) {
	var out []Invitation
	err := s.tx(ctx, business, Allow(business, user, ReadOnly), func(q *sqlcgen.Queries) error {
		rows, err := q.ListInvitations(ctx, sqlcgen.ListInvitationsParams{BusinessID: business, After: after, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the invitations: %w", err)
		}
		out = make([]Invitation, len(rows))
		for i, r := range rows {
			out[i] = Invitation{ID: r.ID, Email: r.Email, Role: Role(r.Role), CreatedAt: r.CreatedAt}
		}
		return nil
	})
	return out, err
}

// Invite lets the person with an email address join at their next sign-in.
func (s *Service) Invite(ctx context.Context, business, user uuid.UUID, email string, role Role) (Invitation, error) {
	if err := checkRole(role); err != nil {
		return Invitation{}, err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 {
		return Invitation{}, problem.Invalid("email", "not an email address")
	}
	var out Invitation
	err := s.tx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		switch _, err := q.FindMemberByEmail(ctx, sqlcgen.FindMemberByEmailParams{BusinessID: business, Email: email}); {
		case err == nil:
			return problem.New(http.StatusConflict, problem.AlreadyMember, "This person is a member already")
		case !db.IsNoRows(err):
			return fmt.Errorf("look for the member: %w", err)
		}
		row, err := q.InsertInvitation(ctx, sqlcgen.InsertInvitationParams{
			ID: uuid.Must(uuid.NewV7()), BusinessID: business, Email: email, Role: string(role),
		})
		if db.IsNoRows(err) {
			return problem.New(http.StatusConflict, problem.AlreadyInvited, "This person is invited already")
		}
		if err != nil {
			return fmt.Errorf("store the invitation: %w", err)
		}
		out = Invitation{ID: row.ID, Email: row.Email, Role: Role(row.Role), CreatedAt: row.CreatedAt}
		// The address stays out of the record: the invitation holds it.
		return audit.Record(ctx, q, audit.Event{
			Business: business, Actor: user, Action: "invitation.created", Entity: "invitation", EntityID: row.ID,
			Changes: map[string]any{"role": role},
		})
	})
	return out, err
}

// Revoke ends an open invitation.
func (s *Service) Revoke(ctx context.Context, business, user, id uuid.UUID) error {
	return s.tx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		_, err := q.RevokeInvitation(ctx, sqlcgen.RevokeInvitationParams{BusinessID: business, ID: id})
		if db.IsNoRows(err) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("revoke the invitation: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{Business: business, Actor: user, Action: "invitation.revoked", Entity: "invitation", EntityID: id})
	})
}

// LockPerson holds the row of a person until the transaction ends and checks that the account is
// still there. Whoever gives a person a business calls it first, so that nobody becomes an owner
// while their account is being deleted.
func LockPerson(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID) error {
	if _, err := q.LockUser(ctx, user); err != nil {
		return fmt.Errorf("lock the person: %w", err)
	}
	active, err := q.AccountIsActive(ctx, user)
	if err != nil {
		return fmt.Errorf("read the account: %w", err)
	}
	if !active {
		return problem.New(http.StatusUnauthorized, problem.Unauthenticated, "Not signed in")
	}
	return nil
}

// EndMembership takes a person out of a business that the transaction has locked. The role stays in
// the row and in the record of changes.
func EndMembership(ctx context.Context, q *sqlcgen.Queries, business, actor, id uuid.UUID) error {
	if err := q.RemoveMember(ctx, sqlcgen.RemoveMemberParams{BusinessID: business, UserID: id}); err != nil {
		return fmt.Errorf("remove the member: %w", err)
	}
	return audit.Record(ctx, q, audit.Event{Business: business, Actor: actor, Action: "member.removed", Entity: "member", EntityID: id})
}
