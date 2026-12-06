// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/storage"
	"github.com/ostendorf-cloud/solobill/internal/storage/postgres"
)

// SQLSTATEs the tests below expect.
const (
	sqlstateIntegrityConstraint = "23000"
	sqlstateForeignKey          = "23503"
	sqlstateCheck               = "23514"
	sqlstateInsufficientPrivs   = "42501"
)

type membershipEnv struct {
	store *postgres.Store
	admin *pgxpool.Pool
	app   *pgxpool.Pool
}

func newMembershipEnv(t *testing.T) membershipEnv {
	t.Helper()

	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("DATABASE_URL not set; skipping the Postgres-backed membership tests")
	}

	ctx := context.Background()

	adminPool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	appPool, err := postgres.NewPool(ctx, setUpTestAppRole(ctx, t, adminPool, adminURL))
	if err != nil {
		t.Fatalf("open restricted pool as %s: %v", testAppRole, err)
	}
	t.Cleanup(appPool.Close)

	return membershipEnv{store: postgres.NewStore(appPool), admin: adminPool, app: appPool}
}

func (e membershipEnv) tenant(t *testing.T, name string) storage.Tenant {
	t.Helper()

	tenant, err := e.store.Tenants().Create(context.Background(), storage.Tenant{Slug: name + "-" + uuid.NewString(), Name: name})
	if err != nil {
		t.Fatalf("create tenant %s: %v", name, err)
	}

	return tenant
}

// account creates an account through the repository, in the tenant scope of
// its own tenant, the way every code path does today.
func (e membershipEnv) account(
	t *testing.T, tenant storage.Tenant, email string, role storage.AccountRole, status storage.AccountStatus,
) storage.Account {
	t.Helper()

	var created storage.Account

	if err := e.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
		var err error
		created, err = e.store.Accounts().Create(ctx, storage.Account{TenantID: tenant.ID, Email: email, Role: role, Status: status})

		return err
	}); err != nil {
		t.Fatalf("create account %s: %v", email, err)
	}

	return created
}

func (e membershipEnv) membership(t *testing.T, tenant storage.Tenant, accountID uuid.UUID) (storage.Membership, error) {
	t.Helper()

	var found storage.Membership

	err := e.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
		var err error
		found, err = e.store.Memberships().FindByAccountID(ctx, accountID)

		return err
	})

	return found, err
}

// addMembership gives accountID a membership in tenant through the repository.
func (e membershipEnv) addMembership(
	t *testing.T, tenant storage.Tenant, accountID uuid.UUID, role storage.MembershipRole,
) storage.Membership {
	t.Helper()

	var created storage.Membership

	if err := e.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
		var err error
		created, err = e.store.Memberships().Create(ctx, storage.Membership{
			TenantID: tenant.ID, AccountID: accountID, Role: role, Status: storage.MembershipStatusActive,
		})

		return err
	}); err != nil {
		t.Fatalf("add membership of %v to %s: %v", accountID, tenant.Name, err)
	}

	return created
}

func (e membershipEnv) updateMembership(
	tenant storage.Tenant, accountID uuid.UUID, role storage.MembershipRole, status storage.MembershipStatus,
) error {
	return e.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
		_, err := e.store.Memberships().Update(ctx, storage.Membership{AccountID: accountID, Role: role, Status: status})

		return err
	})
}

// scopedTx opens a transaction on the restricted pool with the given
// settings, a nil one left unset, and rolls it back at the end of the test.
func (e membershipEnv) scopedTx(t *testing.T, tenantID, accountID *uuid.UUID) pgx.Tx {
	t.Helper()

	ctx := context.Background()

	tx, err := e.app.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	for setting, id := range map[string]*uuid.UUID{"app.tenant_id": tenantID, "app.account_id": accountID} {
		if id == nil {
			continue
		}

		if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, setting, id.String()); err != nil {
			t.Fatalf("set_config %s: %v", setting, err)
		}
	}

	return tx
}

func queryIDs(t *testing.T, tx pgx.Tx, sql string, args ...any) []uuid.UUID {
	t.Helper()

	rows, err := tx.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}

	return ids
}

func wantIDs(t *testing.T, what string, got []uuid.UUID, want ...uuid.UUID) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}

	seen := make(map[uuid.UUID]bool, len(got))
	for _, id := range got {
		seen[id] = true
	}

	for _, id := range want {
		if !seen[id] {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func wantSQLState(t *testing.T, err error, code string) {
	t.Helper()

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("error = %v, want SQLSTATE %s", err, code)
	}
}

func TestMembershipFollowsAccount(t *testing.T) {
	env := newMembershipEnv(t)
	tenant := env.tenant(t, "sync")

	owner := env.account(t, tenant, "owner@sync.example", storage.AccountRoleOwner, storage.AccountStatusActive)
	pending := env.account(t, tenant, "pending@sync.example", storage.AccountRoleMember, storage.AccountStatusPending)

	tests := []struct {
		name       string
		accountID  uuid.UUID
		wantRole   storage.MembershipRole
		wantStatus storage.MembershipStatus
	}{
		{"an active owner has an active owner membership", owner.ID, storage.MembershipRoleOwner, storage.MembershipStatusActive},
		{"a pending account has an active membership", pending.ID, storage.MembershipRoleMember, storage.MembershipStatusActive},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := env.membership(t, tenant, tt.accountID)
			if err != nil {
				t.Fatalf("FindByAccountID: %v", err)
			}

			if got.Role != tt.wantRole || got.Status != tt.wantStatus || got.TenantID != tenant.ID {
				t.Fatalf("membership = %+v, want role %s status %s in tenant %v", got, tt.wantRole, tt.wantStatus, tenant.ID)
			}
		})
	}

	t.Run("disabling the account disables the membership", func(t *testing.T) {
		if err := env.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
			pending.Status = storage.AccountStatusDisabled
			_, err := env.store.Accounts().Update(ctx, pending)

			return err
		}); err != nil {
			t.Fatalf("disable account: %v", err)
		}

		got, err := env.membership(t, tenant, pending.ID)
		if err != nil {
			t.Fatalf("FindByAccountID: %v", err)
		}

		if got.Status != storage.MembershipStatusDisabled {
			t.Fatalf("membership status = %s, want %s", got.Status, storage.MembershipStatusDisabled)
		}
	})

	t.Run("activating the account activates the membership again", func(t *testing.T) {
		if err := env.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
			pending.Status = storage.AccountStatusActive
			_, err := env.store.Accounts().Update(ctx, pending)

			return err
		}); err != nil {
			t.Fatalf("activate account: %v", err)
		}

		got, err := env.membership(t, tenant, pending.ID)
		if err != nil {
			t.Fatalf("FindByAccountID: %v", err)
		}

		if got.Status != storage.MembershipStatusActive {
			t.Fatalf("membership status = %s, want %s", got.Status, storage.MembershipStatusActive)
		}
	})

	t.Run("downgrading the sole owner through the account is refused", func(t *testing.T) {
		err := env.store.WithTenant(context.Background(), tenant.ID, func(ctx context.Context) error {
			owner.Role = storage.AccountRoleMember
			_, err := env.store.Accounts().Update(ctx, owner)

			return err
		})

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "memberships_last_owner" {
			t.Fatalf("Accounts().Update error = %v, want the memberships_last_owner refusal", err)
		}
	})
}

func TestMembershipRepository(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tenantA := env.tenant(t, "repo-a")
	tenantB := env.tenant(t, "repo-b")

	ownerA := env.account(t, tenantA, "owner@repo-a.example", storage.AccountRoleOwner, storage.AccountStatusActive)
	ownerB := env.account(t, tenantB, "owner@repo-b.example", storage.AccountRoleOwner, storage.AccountStatusActive)

	t.Run("an account of tenant A joins tenant B", func(t *testing.T) {
		created := env.addMembership(t, tenantB, ownerA.ID, storage.MembershipRoleMember)

		if created.TenantID != tenantB.ID || created.AccountID != ownerA.ID || created.Role != storage.MembershipRoleMember ||
			created.Status != storage.MembershipStatusActive || created.CreatedAt.IsZero() {
			t.Fatalf("created = %+v", created)
		}
	})

	t.Run("a second membership of the same account in the same tenant conflicts", func(t *testing.T) {
		err := env.store.WithTenant(ctx, tenantB.ID, func(ctx context.Context) error {
			_, err := env.store.Memberships().Create(ctx, storage.Membership{
				TenantID: tenantB.ID, AccountID: ownerA.ID, Role: storage.MembershipRoleOwner,
			})

			return err
		})
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("Create error = %v, want storage.ErrConflict", err)
		}
	})

	t.Run("List shows the members of the active tenant only", func(t *testing.T) {
		var got []storage.Membership

		if err := env.store.WithTenant(ctx, tenantB.ID, func(ctx context.Context) error {
			var err error
			got, err = env.store.Memberships().List(ctx)

			return err
		}); err != nil {
			t.Fatalf("List: %v", err)
		}

		var ids []uuid.UUID
		for _, m := range got {
			if m.TenantID != tenantB.ID {
				t.Fatalf("List returned %+v from another tenant", m)
			}
			ids = append(ids, m.AccountID)
		}

		wantIDs(t, "List account ids", ids, ownerB.ID, ownerA.ID)
	})

	t.Run("a tenant does not see the membership of an account that is only a member elsewhere", func(t *testing.T) {
		if _, err := env.membership(t, tenantA, ownerB.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("FindByAccountID error = %v, want storage.ErrNotFound", err)
		}
	})

	t.Run("Update changes role and status", func(t *testing.T) {
		if err := env.updateMembership(tenantB, ownerA.ID, storage.MembershipRoleMember, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("Update: %v", err)
		}

		got, err := env.membership(t, tenantB, ownerA.ID)
		if err != nil {
			t.Fatalf("FindByAccountID: %v", err)
		}

		if got.Status != storage.MembershipStatusDisabled {
			t.Fatalf("status = %s, want %s", got.Status, storage.MembershipStatusDisabled)
		}
	})

	t.Run("Update of an account that is not a member is not found", func(t *testing.T) {
		err := env.updateMembership(tenantA, ownerB.ID, storage.MembershipRoleMember, storage.MembershipStatusActive)
		if !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("Update error = %v, want storage.ErrNotFound", err)
		}
	})

	t.Run("Delete removes the membership", func(t *testing.T) {
		if err := env.store.WithTenant(ctx, tenantB.ID, func(ctx context.Context) error {
			return env.store.Memberships().Delete(ctx, ownerA.ID)
		}); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		if _, err := env.membership(t, tenantB, ownerA.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("FindByAccountID after Delete error = %v, want storage.ErrNotFound", err)
		}
	})

	t.Run("Delete of an unknown membership is not found", func(t *testing.T) {
		err := env.store.WithTenant(ctx, tenantB.ID, func(ctx context.Context) error {
			return env.store.Memberships().Delete(ctx, uuid.New())
		})
		if !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("Delete error = %v, want storage.ErrNotFound", err)
		}
	})

	t.Run("Delete of a member that an invite still names is refused", func(t *testing.T) {
		member := env.account(t, tenantA, "inviter@repo-a.example", storage.AccountRoleMember, storage.AccountStatusActive)

		if _, err := env.admin.Exec(ctx,
			`INSERT INTO invites (tenant_id, email, role, token_hash, expires_at, created_by)
VALUES ($1, 'invitee@repo-a.example', 'member', $2, now() + interval '1 day', $3)`,
			tenantA.ID, "hash-"+uuid.NewString(), member.ID); err != nil {
			t.Fatalf("insert invite: %v", err)
		}

		err := env.store.WithTenant(ctx, tenantA.ID, func(ctx context.Context) error {
			return env.store.Memberships().Delete(ctx, member.ID)
		})
		if !errors.Is(err, storage.ErrMembershipInUse) {
			t.Fatalf("Delete error = %v, want storage.ErrMembershipInUse", err)
		}

		// Disabling is how such a member leaves.
		if err := env.updateMembership(tenantA, member.ID, storage.MembershipRoleMember, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("disable the member instead: %v", err)
		}
	})

	t.Run("an account write overwrites a membership write until the login step", func(t *testing.T) {
		member := env.account(t, tenantA, "sync@repo-a.example", storage.AccountRoleMember, storage.AccountStatusActive)

		if err := env.updateMembership(tenantA, member.ID, storage.MembershipRoleMember, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("disable membership: %v", err)
		}

		// Any account update writes role and status again.
		if err := env.store.WithTenant(ctx, tenantA.ID, func(ctx context.Context) error {
			_, err := env.store.Accounts().Update(ctx, member)

			return err
		}); err != nil {
			t.Fatalf("update account: %v", err)
		}

		got, err := env.membership(t, tenantA, member.ID)
		if err != nil {
			t.Fatalf("FindByAccountID: %v", err)
		}

		if got.Status != storage.MembershipStatusActive {
			t.Fatalf("membership status = %s, want %s: accounts is the source of truth", got.Status, storage.MembershipStatusActive)
		}
	})

	t.Run("a call without a tenant scope fails", func(t *testing.T) {
		if _, err := env.store.Memberships().List(ctx); !errors.Is(err, storage.ErrNoTenantScope) {
			t.Fatalf("List error = %v, want storage.ErrNoTenantScope", err)
		}
	})
}

func TestMembershipLastOwner(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tests := []struct {
		name   string
		change func(env membershipEnv, tenant storage.Tenant, accountID uuid.UUID) error
	}{
		{
			name: "downgrade to member",
			change: func(env membershipEnv, tenant storage.Tenant, id uuid.UUID) error {
				return env.updateMembership(tenant, id, storage.MembershipRoleMember, storage.MembershipStatusActive)
			},
		},
		{
			name: "disable",
			change: func(env membershipEnv, tenant storage.Tenant, id uuid.UUID) error {
				return env.updateMembership(tenant, id, storage.MembershipRoleOwner, storage.MembershipStatusDisabled)
			},
		},
		{
			name: "remove",
			change: func(env membershipEnv, tenant storage.Tenant, id uuid.UUID) error {
				return env.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
					return env.store.Memberships().Delete(ctx, id)
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" of the sole owner is refused", func(t *testing.T) {
			tenant := env.tenant(t, "last-owner")
			owner := env.account(t, tenant, "owner@last-owner.example", storage.AccountRoleOwner, storage.AccountStatusActive)

			if err := tt.change(env, tenant, owner.ID); !errors.Is(err, storage.ErrLastOwner) {
				t.Fatalf("error = %v, want storage.ErrLastOwner", err)
			}

			got, err := env.membership(t, tenant, owner.ID)
			if err != nil {
				t.Fatalf("FindByAccountID: %v", err)
			}

			if got.Role != storage.MembershipRoleOwner || got.Status != storage.MembershipStatusActive {
				t.Fatalf("membership = %+v after a refused change, want an active owner", got)
			}
		})

		t.Run(tt.name+" of one of two owners passes, of the remaining one is refused", func(t *testing.T) {
			tenant := env.tenant(t, "two-owners")
			first := env.account(t, tenant, "first@two-owners.example", storage.AccountRoleOwner, storage.AccountStatusActive)
			second := env.account(t, tenant, "second@two-owners.example", storage.AccountRoleOwner, storage.AccountStatusActive)

			if err := tt.change(env, tenant, first.ID); err != nil {
				t.Fatalf("change of the first owner: %v", err)
			}

			if err := tt.change(env, tenant, second.ID); !errors.Is(err, storage.ErrLastOwner) {
				t.Fatalf("change of the remaining owner error = %v, want storage.ErrLastOwner", err)
			}
		})
	}

	t.Run("a member passes every change", func(t *testing.T) {
		tenant := env.tenant(t, "member-change")
		env.account(t, tenant, "owner@member-change.example", storage.AccountRoleOwner, storage.AccountStatusActive)
		member := env.account(t, tenant, "member@member-change.example", storage.AccountRoleMember, storage.AccountStatusActive)

		if err := env.updateMembership(tenant, member.ID, storage.MembershipRoleMember, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("disable member: %v", err)
		}

		if err := env.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			return env.store.Memberships().Delete(ctx, member.ID)
		}); err != nil {
			t.Fatalf("remove member: %v", err)
		}
	})

	t.Run("a disabled owner does not count as an owner", func(t *testing.T) {
		tenant := env.tenant(t, "disabled-owner")
		first := env.account(t, tenant, "first@disabled-owner.example", storage.AccountRoleOwner, storage.AccountStatusActive)
		second := env.account(t, tenant, "second@disabled-owner.example", storage.AccountRoleOwner, storage.AccountStatusActive)

		if err := env.updateMembership(tenant, second.ID, storage.MembershipRoleOwner, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("disable second owner: %v", err)
		}

		err := env.updateMembership(tenant, first.ID, storage.MembershipRoleMember, storage.MembershipStatusActive)
		if !errors.Is(err, storage.ErrLastOwner) {
			t.Fatalf("downgrade of the only active owner error = %v, want storage.ErrLastOwner", err)
		}
	})

	t.Run("a raw statement is refused the same way", func(t *testing.T) {
		tenant := env.tenant(t, "raw")
		owner := env.account(t, tenant, "owner@raw.example", storage.AccountRoleOwner, storage.AccountStatusActive)

		// The admin pool is a superuser: neither a grant nor row level
		// security stands in the way, only the trigger.
		_, err := env.admin.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1 AND account_id = $2`, tenant.ID, owner.ID)
		wantSQLState(t, err, sqlstateIntegrityConstraint)

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "memberships_last_owner" {
			t.Fatalf("DELETE error = %v, want constraint memberships_last_owner", err)
		}
	})

	t.Run("deleting the account of the sole owner is refused", func(t *testing.T) {
		tenant := env.tenant(t, "cascade")
		owner := env.account(t, tenant, "owner@cascade.example", storage.AccountRoleOwner, storage.AccountStatusActive)

		_, err := env.admin.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, owner.ID)
		wantSQLState(t, err, sqlstateIntegrityConstraint)
	})

	t.Run("a tenant without an active owner stays open to other changes", func(t *testing.T) {
		tenant := env.tenant(t, "ownerless")
		member := env.account(t, tenant, "member@ownerless.example", storage.AccountRoleMember, storage.AccountStatusActive)

		if err := env.updateMembership(tenant, member.ID, storage.MembershipRoleMember, storage.MembershipStatusDisabled); err != nil {
			t.Fatalf("disable member of a tenant without an owner: %v", err)
		}
	})
}

// TestMembershipLastOwnerConcurrentDowngrade: two owners of one tenant are
// downgraded by two transactions at the same moment. Without the advisory
// lock each would still see the other as an owner and both would pass.
// Exactly one may.
func TestMembershipLastOwnerConcurrentDowngrade(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	for round := range 10 {
		tenant := env.tenant(t, "concurrent")
		first := env.account(t, tenant, "first@concurrent.example", storage.AccountRoleOwner, storage.AccountStatusActive)
		second := env.account(t, tenant, "second@concurrent.example", storage.AccountRoleOwner, storage.AccountStatusActive)

		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			errs []error
		)

		start := make(chan struct{})

		for _, id := range []uuid.UUID{first.ID, second.ID} {
			wg.Go(func() {
				<-start

				err := env.updateMembership(tenant, id, storage.MembershipRoleMember, storage.MembershipStatusActive)

				mu.Lock()
				defer mu.Unlock()

				errs = append(errs, err)
			})
		}

		close(start)
		wg.Wait()

		var passed, refused int

		for _, err := range errs {
			switch {
			case err == nil:
				passed++
			case errors.Is(err, storage.ErrLastOwner):
				refused++
			default:
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}

		if passed != 1 || refused != 1 {
			t.Fatalf("round %d: %d downgrades passed and %d were refused, want 1 and 1", round, passed, refused)
		}

		var owners int
		if err := env.admin.QueryRow(ctx,
			`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND role = 'owner' AND status = 'active'`, tenant.ID,
		).Scan(&owners); err != nil {
			t.Fatalf("count owners: %v", err)
		}

		if owners != 1 {
			t.Fatalf("round %d: tenant has %d active owners, want 1", round, owners)
		}
	}
}

func TestMembershipRowLevelSecurity(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tenantA := env.tenant(t, "rls-a")
	tenantB := env.tenant(t, "rls-b")

	ownerA := env.account(t, tenantA, "owner@rls-a.example", storage.AccountRoleOwner, storage.AccountStatusActive)
	memberA := env.account(t, tenantA, "member@rls-a.example", storage.AccountRoleMember, storage.AccountStatusActive)
	ownerB := env.account(t, tenantB, "owner@rls-b.example", storage.AccountRoleOwner, storage.AccountStatusActive)

	// ownerA is also a member of tenant B. Its accounts row still names
	// tenant A: this is the shape the global account model allows.
	env.addMembership(t, tenantB, ownerA.ID, storage.MembershipRoleMember)

	t.Run("tenant scope sees the memberships of that tenant only", func(t *testing.T) {
		tx := env.scopedTx(t, &tenantA.ID, nil)

		wantIDs(t, "account ids of the memberships under tenant A",
			queryIDs(t, tx, `SELECT account_id FROM memberships`), ownerA.ID, memberA.ID)
	})

	t.Run("no scope at all sees no membership", func(t *testing.T) {
		tx := env.scopedTx(t, nil, nil)

		wantIDs(t, "memberships without a scope", queryIDs(t, tx, `SELECT account_id FROM memberships`))
	})

	t.Run("account scope sees the own memberships in every tenant and no other", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &ownerA.ID)

		wantIDs(t, "account ids of the memberships under account A",
			queryIDs(t, tx, `SELECT account_id FROM memberships`), ownerA.ID, ownerA.ID)

		wantIDs(t, "tenant ids of the memberships under account A",
			queryIDs(t, tx, `SELECT tenant_id FROM memberships`), tenantA.ID, tenantB.ID)
	})

	t.Run("account scope cannot write a membership into another tenant", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &ownerA.ID)

		_, err := tx.Exec(ctx, `INSERT INTO memberships (tenant_id, account_id, role) VALUES ($1, $2, 'member')`, tenantB.ID, memberA.ID)
		wantSQLState(t, err, sqlstateInsufficientPrivs)
	})

	t.Run("account scope cannot update a membership of another tenant, even with both settings", func(t *testing.T) {
		tx := env.scopedTx(t, &tenantA.ID, &ownerA.ID)

		tag, err := tx.Exec(ctx,
			`UPDATE memberships SET status = 'disabled' WHERE tenant_id = $1 AND account_id = $2`, tenantB.ID, ownerA.ID)
		if err != nil {
			t.Fatalf("UPDATE: %v", err)
		}

		// The UPDATE policy hides the row, so no row matches and no error is raised.
		if tag.RowsAffected() != 0 {
			t.Fatalf("UPDATE changed %d rows of another tenant, want 0", tag.RowsAffected())
		}
	})

	t.Run("account scope can leave a tenant through a DELETE", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &ownerA.ID)

		tag, err := tx.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1 AND account_id = $2`, tenantB.ID, ownerA.ID)
		if err != nil {
			t.Fatalf("DELETE: %v", err)
		}

		if tag.RowsAffected() != 1 {
			t.Fatalf("DELETE removed %d rows, want 1", tag.RowsAffected())
		}
	})

	t.Run("account scope sees only its own account", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &ownerA.ID)

		wantIDs(t, "accounts under account A", queryIDs(t, tx, `SELECT id FROM accounts`), ownerA.ID)
	})

	t.Run("tenant scope sees the accounts that are members, whatever their own tenant", func(t *testing.T) {
		tx := env.scopedTx(t, &tenantB.ID, nil)

		wantIDs(t, "accounts under tenant B", queryIDs(t, tx, `SELECT id FROM accounts`), ownerB.ID, ownerA.ID)
	})

	t.Run("tenant scope does not see an account that is a member of another tenant only", func(t *testing.T) {
		tx := env.scopedTx(t, &tenantB.ID, nil)

		wantIDs(t, "member of A under tenant B", queryIDs(t, tx, `SELECT id FROM accounts WHERE id = $1`, memberA.ID))
	})

	t.Run("tenant scope still cannot insert an account into another tenant", func(t *testing.T) {
		tx := env.scopedTx(t, &tenantB.ID, nil)

		_, err := tx.Exec(ctx,
			`INSERT INTO accounts (tenant_id, email, role, status) VALUES ($1, 'stranger@rls-a.example', 'member', 'active')`, tenantA.ID)
		wantSQLState(t, err, sqlstateInsufficientPrivs)
	})

	t.Run("no scope at all sees no account", func(t *testing.T) {
		tx := env.scopedTx(t, nil, nil)

		wantIDs(t, "accounts without a scope", queryIDs(t, tx, `SELECT id FROM accounts`))
	})
}

func TestAccountIdentitiesRowLevelSecurity(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tenant := env.tenant(t, "identities")
	accountA := env.account(t, tenant, "a@identities.example", storage.AccountRoleOwner, storage.AccountStatusActive)
	accountB := env.account(t, tenant, "b@identities.example", storage.AccountRoleMember, storage.AccountStatusActive)

	issuer := "https://idp.example/" + uuid.NewString()

	t.Cleanup(func() {
		if _, err := env.admin.Exec(context.Background(), `DELETE FROM account_identities WHERE issuer = $1`, issuer); err != nil {
			t.Errorf("remove test identities: %v", err)
		}
	})

	t.Run("the own account links an identity", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &accountA.ID)

		if _, err := tx.Exec(ctx,
			`INSERT INTO account_identities (issuer, subject, account_id) VALUES ($1, 'subject-a', $2)`, issuer, accountA.ID); err != nil {
			t.Fatalf("link identity: %v", err)
		}

		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
	})

	t.Run("another account cannot link an identity to it", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &accountB.ID)

		_, err := tx.Exec(ctx,
			`INSERT INTO account_identities (issuer, subject, account_id) VALUES ($1, 'subject-for-a', $2)`, issuer, accountA.ID)
		wantSQLState(t, err, sqlstateInsufficientPrivs)
	})

	t.Run("another account sees nothing of it", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &accountB.ID)

		wantIDs(t, "identities under account B", queryIDs(t, tx, `SELECT account_id FROM account_identities`))
	})

	t.Run("the own account sees it", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &accountA.ID)

		wantIDs(t, "identities under account A", queryIDs(t, tx, `SELECT account_id FROM account_identities`), accountA.ID)
	})

	t.Run("a tenant scope sees no identity", func(t *testing.T) {
		tx := env.scopedTx(t, &tenant.ID, nil)

		wantIDs(t, "identities under the tenant", queryIDs(t, tx, `SELECT account_id FROM account_identities`))
	})

	t.Run("no scope at all sees no identity", func(t *testing.T) {
		tx := env.scopedTx(t, nil, nil)

		wantIDs(t, "identities without a scope", queryIDs(t, tx, `SELECT account_id FROM account_identities`))
	})

	t.Run("the pair of issuer and subject is unique across accounts", func(t *testing.T) {
		_, err := env.admin.Exec(ctx,
			`INSERT INTO account_identities (issuer, subject, account_id) VALUES ($1, 'subject-a', $2)`, issuer, accountB.ID)
		wantSQLState(t, err, "23505")
	})

	t.Run("the application role cannot update an identity", func(t *testing.T) {
		tx := env.scopedTx(t, nil, &accountA.ID)

		_, err := tx.Exec(ctx, `UPDATE account_identities SET subject = 'moved' WHERE account_id = $1`, accountA.ID)
		wantSQLState(t, err, sqlstateInsufficientPrivs)
	})
}

func TestAccountEmailConflicts(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tenantA := env.tenant(t, "conflict-a")
	tenantB := env.tenant(t, "conflict-b")

	shared := "Shared-" + uuid.NewString() + "@conflict.example"
	single := "single-" + uuid.NewString() + "@conflict.example"

	env.account(t, tenantA, shared, storage.AccountRoleMember, storage.AccountStatusActive)
	env.account(t, tenantB, shared, storage.AccountRoleMember, storage.AccountStatusActive)
	env.account(t, tenantA, single, storage.AccountRoleMember, storage.AccountStatusActive)

	type conflict struct {
		Email       string `db:"email"`
		TenantCount int64  `db:"tenant_count"`
	}

	t.Run("an address in two tenants is listed once, lower case, with its count", func(t *testing.T) {
		rows, err := env.admin.Query(ctx, `SELECT email, tenant_count FROM account_email_conflicts() WHERE email = lower($1)`, shared)
		if err != nil {
			t.Fatalf("account_email_conflicts: %v", err)
		}

		got, err := pgx.CollectRows(rows, pgx.RowToStructByName[conflict])
		if err != nil {
			t.Fatalf("scan: %v", err)
		}

		if len(got) != 1 || got[0].TenantCount != 2 {
			t.Fatalf("conflicts = %+v, want one row with tenant_count 2", got)
		}
	})

	t.Run("an address in one tenant is not listed", func(t *testing.T) {
		var count int
		if err := env.admin.QueryRow(ctx, `SELECT count(*) FROM account_email_conflicts() WHERE email = lower($1)`, single).Scan(&count); err != nil {
			t.Fatalf("account_email_conflicts: %v", err)
		}

		if count != 0 {
			t.Fatalf("%d rows for an address in one tenant, want 0", count)
		}
	})

	t.Run("the application role may not call it", func(t *testing.T) {
		_, err := env.app.Exec(ctx, `SELECT * FROM account_email_conflicts()`)
		wantSQLState(t, err, sqlstateInsufficientPrivs)
	})
}

func TestTenantTermsRecord(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tests := []struct {
		name    string
		set     string
		wantErr string
	}{
		{"a tenant without a record", `terms_version = NULL, privacy_version = NULL, terms_accepted_at = NULL`, ""},
		{"a complete record", `terms_version = '2026-12', privacy_version = '2026-12', terms_accepted_at = now()`, ""},
		{"only the terms version", `terms_version = '2026-12', privacy_version = NULL, terms_accepted_at = NULL`, sqlstateCheck},
		{"no time", `terms_version = '2026-12', privacy_version = '2026-12', terms_accepted_at = NULL`, sqlstateCheck},
		{"an empty version", `terms_version = '', privacy_version = '2026-12', terms_accepted_at = now()`, sqlstateCheck},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenant := env.tenant(t, "terms")

			_, err := env.admin.Exec(ctx, `UPDATE tenants SET `+tt.set+` WHERE id = $1`, tenant.ID)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("UPDATE: %v", err)
				}

				return
			}

			wantSQLState(t, err, tt.wantErr)
		})
	}

	t.Run("the repository still reads a tenant that has a record", func(t *testing.T) {
		tenant := env.tenant(t, "terms-read")

		if _, err := env.admin.Exec(ctx,
			`UPDATE tenants SET terms_version = 'v1', privacy_version = 'v1', terms_accepted_at = $2 WHERE id = $1`,
			tenant.ID, time.Now()); err != nil {
			t.Fatalf("UPDATE: %v", err)
		}

		got, err := env.store.Tenants().FindByID(ctx, tenant.ID)
		if err != nil || got.ID != tenant.ID {
			t.Fatalf("FindByID = %+v, %v", got, err)
		}
	})
}

// TestMemberForeignKeysFollowMemberships: invites.created_by names an
// account through memberships (tenant_id, account_id), so an account that
// is a member of another tenant only cannot be named.
func TestMemberForeignKeysFollowMemberships(t *testing.T) {
	env := newMembershipEnv(t)
	ctx := context.Background()

	tenantA := env.tenant(t, "fk-a")
	tenantB := env.tenant(t, "fk-b")
	ownerA := env.account(t, tenantA, "owner@fk-a.example", storage.AccountRoleOwner, storage.AccountStatusActive)

	const insertInvite = `INSERT INTO invites (tenant_id, email, role, token_hash, expires_at, created_by)
VALUES ($1, 'invitee@fk.example', 'member', $2, now() + interval '1 day', $3)`

	t.Run("an account without a membership in the tenant cannot be named", func(t *testing.T) {
		_, err := env.admin.Exec(ctx, insertInvite, tenantB.ID, "hash-"+uuid.NewString(), ownerA.ID)
		wantSQLState(t, err, sqlstateForeignKey)
	})

	t.Run("a member can be named, whatever the tenant of its own account row", func(t *testing.T) {
		env.addMembership(t, tenantB, ownerA.ID, storage.MembershipRoleMember)

		if _, err := env.admin.Exec(ctx, insertInvite, tenantB.ID, "hash-"+uuid.NewString(), ownerA.ID); err != nil {
			t.Fatalf("insert invite: %v", err)
		}
	})
}
