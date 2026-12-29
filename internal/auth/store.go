// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// library is everything the store of accounts-go offers to the parts that solobill switches on.
type library interface {
	accounts.TOTPStore
	accounts.PasskeyStore
	accounts.OIDCReturnStore
	accounts.ProfileStore
	accounts.ProfileIdentityStore
	accounts.DeletionStore
}

// store adds the rules of solobill to the store of accounts-go.
type store struct {
	library
	s *Service
}

func newStore(s *Service) (*store, error) {
	made, err := db.Accounts.NewPostgres(s.o.Pool)
	if err != nil {
		return nil, fmt.Errorf("open the store of the accounts: %w", err)
	}
	l, ok := made.(library)
	if !ok {
		return nil, errors.New("this version of accounts-go lacks a part of the store")
	}
	return &store{library: l, s: s}, nil
}

// SaveAttempt starts a trip to the provider that ends in the answer of the callback instead of the
// return page. Only that page brings the address of the provider up to date, so a public
// installation takes no other way.
func (t *store) SaveAttempt(ctx context.Context, a accounts.OIDCAttempt, c accounts.Credential, h [32]byte, clock accounts.Clock, op accounts.CredentialOperation, auth accounts.Authorization) error {
	if !t.s.names.plain {
		return accounts.ErrInvalid
	}
	return t.library.SaveAttempt(ctx, a, c, h, clock, op, auth) //nolint:wrapcheck // The library reads its own errors.
}

// TakeReturn spends the result of a trip to the provider. For a sign-in it first gives the account
// the address the provider confirmed just now, so that nobody comes in through an old one.
func (t *store) TakeReturn(ctx context.Context, r accounts.OIDCReturn, now time.Time) error {
	if err := t.library.TakeReturn(ctx, r, now); err != nil {
		return err //nolint:wrapcheck // The library reads its own errors.
	}
	if r.Phase != "ready" || r.Attempt.Kind != "login" {
		return nil
	}
	if r.Email == "" {
		return accounts.ErrForbidden
	}
	if err := t.reconcile(ctx, r.Identity, r.Email, now); err != nil {
		return err
	}
	outcomeFrom(ctx).providerEmailKey = strings.ToLower(r.Email)
	return nil
}

// ChallengeCredential restores the address for this sign-in only. accounts-go checks the
// binding again and spends the challenge with the second factor before issuing a session.
func (t *store) ChallengeCredential(ctx context.Context, h [32]byte) (accounts.Credential, error) {
	c, err := t.library.ChallengeCredential(ctx, h)
	if err != nil {
		return c, err //nolint:wrapcheck // The library reads its own errors.
	}
	provider, err := sqlcgen.New(t.s.o.Pool).ProviderChallenge(ctx, sqlcgen.ProviderChallengeParams{
		ChallengeHash: h[:], ID: c.ID, Email: c.Email,
	})
	if err != nil {
		return accounts.Credential{}, fmt.Errorf("check the first factor: %w", err)
	}
	if provider {
		outcomeFrom(ctx).providerEmailKey = c.EmailKey
	}
	return c, nil
}

// CreateIdentityWithProfile makes the first account of an identity. When the address or the identity
// was taken meanwhile, for example by a parallel sign-in of the same person, that is a conflict as
// for every other taken address, not a failed sign-in.
func (t *store) CreateIdentityWithProfile(ctx context.Context, c accounts.Credential, i accounts.Identity, email string, session accounts.Session, name *string) error {
	err := t.library.CreateIdentityWithProfile(ctx, c, i, email, session, name)
	if errors.Is(err, accounts.ErrUnauthorized) {
		return accounts.ErrConflict
	}
	return err //nolint:wrapcheck // The library reads its own errors.
}

func (t *store) reconcile(ctx context.Context, i accounts.Identity, email string, now time.Time) error {
	err := db.InTx(ctx, t.s.o.Pool, func(q *sqlcgen.Queries) error {
		// A deletion locks the person before the account too. It does so on two connections, so
		// PostgreSQL would not notice that the two wait for each other.
		if err := q.LockUserOfIdentity(ctx, sqlcgen.LockUserOfIdentityParams{Issuer: i.Issuer, Subject: i.Subject}); err != nil {
			return fmt.Errorf("lock the person of the identity: %w", err)
		}
		a, err := q.LockAccountOfIdentity(ctx, sqlcgen.LockAccountOfIdentityParams{Issuer: i.Issuer, Subject: i.Subject})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the account of the identity: %w", err)
		}
		key := strings.ToLower(email)
		if key == a.EmailKey {
			return nil
		}
		if err := q.ChangeAccountEmail(ctx, sqlcgen.ChangeAccountEmailParams{ID: a.ID, Email: email, EmailKey: key, Now: now}); err != nil {
			return fmt.Errorf("change the address of the account: %w", err)
		}
		if err := q.ChangeUserEmail(ctx, sqlcgen.ChangeUserEmailParams{ID: a.ID, Email: key}); err != nil {
			return fmt.Errorf("change the address of the person: %w", err)
		}
		return nil
	})
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == "23505" {
		// The address belongs to another account. Which of the two is right is for the operator to say.
		t.s.o.Logger.WarnContext(ctx, "a sign-in failed: the new address of the account belongs to another account")
		return accounts.ErrConflict
	}
	return err
}

// AcceptDeletion refuses while a business would lose its last owner. The check and the acceptance
// are one step for everyone else: the person and the businesses stay locked until the account is
// disabled. A refusal spends no proof.
//
// The library accepts on a connection of its own. From the shared pool it could wait forever: the
// requests that hold the other connections may wait for the locks of this deletion.
func (t *store) AcceptDeletion(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, challenge *[32]byte, v accounts.FactorVerifier) error {
	own, closeOwn, err := t.ownConnection(ctx)
	if err != nil {
		return err
	}
	defer closeOwn()
	err = db.InTx(ctx, t.s.o.Pool, func(q *sqlcgen.Queries) error {
		if _, err := q.LockUser(ctx, c.ID); err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("lock the person: %w", err)
		}
		sole, err := q.LockSoleOwnerships(ctx, c.ID)
		if err != nil {
			return fmt.Errorf("lock the businesses: %w", err)
		}
		if len(sole) > 0 {
			if o := outcomeFrom(ctx); o != nil {
				o.lastOwner = true
			}
			return accounts.ErrConflict
		}
		return own.AcceptDeletion(ctx, c, h, clock, challenge, v)
	})
	if err == nil {
		select {
		case t.s.wake <- struct{}{}:
		default:
		}
	}
	return err
}

// ownConnection is the store of the library on one connection outside the shared pool. It connects
// when it is first used.
func (t *store) ownConnection(ctx context.Context) (accounts.DeletionStore, func(), error) {
	config := t.s.o.Pool.Config()
	config.MaxConns, config.MinConns, config.MinIdleConns = 1, 0, 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, nil, fmt.Errorf("open a connection for the deletion: %w", err)
	}
	made, err := db.Accounts.NewPostgres(pool)
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("open the store of the accounts: %w", err)
	}
	own, ok := made.(accounts.DeletionStore)
	if !ok {
		pool.Close()
		return nil, nil, errors.New("this version of accounts-go lacks a part of the store")
	}
	return own, pool.Close, nil
}

// CleanUp finishes every accepted deletion.
func (s *Service) CleanUp(ctx context.Context) error {
	if err := s.base.RunPendingDeletions(ctx); err != nil {
		return fmt.Errorf("finish the deletions: %w", err)
	}
	return nil
}

// cleanup takes a deleted person out of every business and forgets who it was. The row of the person
// stays without a name and an address, because the records of the businesses name its id. It can run
// again at any point.
func (s *Service) cleanup(ctx context.Context, id uuid.UUID, _ time.Time) (bool, error) {
	for {
		left, err := sqlcgen.New(s.o.Pool).UserBusinesses(ctx, sqlcgen.UserBusinessesParams{UserID: id, MaxRows: 100})
		if err != nil {
			return false, fmt.Errorf("list the businesses: %w", err)
		}
		if len(left) == 0 {
			break
		}
		for _, b := range left {
			if err := s.leave(ctx, b.BusinessID, id); err != nil {
				return false, err
			}
		}
	}
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		return errors.Join(q.DeleteUserPushSubscriptions(ctx, id), q.DeleteUserIdentities(ctx, id), q.DeleteUserSessions(ctx, id),
			q.AnonymizeUser(ctx, id))
	})
	if err != nil {
		return false, fmt.Errorf("remove the data of the person: %w", err)
	}
	return true, nil
}

func (s *Service) leave(ctx context.Context, businessID, id uuid.UUID) error {
	return db.InBusinessTx(ctx, s.o.Pool, businessID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		m, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{BusinessID: businessID, UserID: id})
		if db.IsNoRows(err) || (err == nil && m.RemovedAt != nil) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the membership: %w", err)
		}
		return business.EndMembership(ctx, q, businessID, id, id)
	})
}
