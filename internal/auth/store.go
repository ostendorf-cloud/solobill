// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// library is everything the store of accounts-go offers to the parts that solobill switches on.
type library interface {
	accounts.TOTPStore
	accounts.APIKeyStore
	accounts.PasskeyStore
	accounts.OIDCReturnStore
	accounts.ProfileStore
	accounts.ProfileIdentityStore
	accounts.DeletionStore
	accounts.MailStore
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
		// Deletion locks the account before the person too.
		a, err := q.LockAccountOfIdentity(ctx, sqlcgen.LockAccountOfIdentityParams{Issuer: i.Issuer, Subject: i.Subject})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the account of the identity: %w", err)
		}
		if _, err := q.LockUser(ctx, a.ID); err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("lock the person: %w", err)
		}
		key := strings.ToLower(email)
		if key == a.EmailKey {
			return nil
		}
		if err := q.ChangeAccountEmail(ctx, sqlcgen.ChangeAccountEmailParams{ID: a.ID, Email: email, EmailKey: key, Now: now}); err != nil {
			return fmt.Errorf("change the address of the account: %w", err)
		}
		if err := q.DeleteAccountMailTokens(ctx, a.ID); err != nil {
			return fmt.Errorf("invalidate the old address links: %w", err)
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

const deletionBatch = 10

// DeletionImpact reads every business in the order used to compare confirmations.
func DeletionImpact(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) ([]sqlcgen.DeletionImpactRow, error) {
	var all []sqlcgen.DeletionImpactRow
	params := sqlcgen.DeletionImpactParams{UserID: id, MaxRows: deletionBatch}
	for {
		rows, err := q.DeletionImpact(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("read deletion impact page: %w", err)
		}
		all = append(all, rows...)
		if len(rows) < deletionBatch {
			return all, nil
		}
		params.After = rows[len(rows)-1].BusinessID
	}
}

// checkDeletion runs under the account lock at both the request and the click.
func (s *Service) checkDeletion(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	q := sqlcgen.New(tx)
	if _, err := q.LockUser(ctx, id); err != nil {
		return fmt.Errorf("lock the person: %w", err)
	}
	if _, err := q.LockSoleOwnerships(ctx, id); err != nil {
		return fmt.Errorf("lock the businesses: %w", err)
	}
	impact, err := DeletionImpact(ctx, q, id)
	if err != nil {
		return fmt.Errorf("read the deletion impact: %w", err)
	}
	remove := []uuid.UUID{}
	for _, b := range impact {
		switch b.Effect {
		case "blocked":
			return accounts.DeletionRefusal("last_owner")
		case "delete":
			remove = append(remove, b.BusinessID)
		}
	}
	if s.o.Mail != nil {
		verified, err := q.EmailConfirmed(ctx, id)
		if err != nil {
			return fmt.Errorf("check the address: %w", err)
		}
		if !verified {
			return accounts.DeletionRefusal("email_unconfirmed")
		}
	}
	o := outcomeFrom(ctx)
	if o == nil || o.confirmed == nil {
		saved, err := q.ConfirmedBusinesses(ctx, id)
		if db.IsNoRows(err) || err == nil && !slices.Equal(saved, remove) {
			return accounts.DeletionRefusal("businesses_changed")
		}
		if err != nil {
			return fmt.Errorf("read the confirmation: %w", err)
		}
		return nil
	}
	ids := o.confirmed.ids
	if ids == nil && len(remove) > 0 {
		return accounts.DeletionRefusal("businesses_unconfirmed")
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	if !slices.Equal(ids, remove) {
		return accounts.DeletionRefusal("businesses_changed")
	}
	if err := q.SaveDeletionConfirmation(ctx, sqlcgen.SaveDeletionConfirmationParams{
		ID: uuid.Must(uuid.NewV7()), UserID: id, BusinessIds: remove,
	}); err != nil {
		return fmt.Errorf("save the confirmation: %w", err)
	}
	return nil
}

func (t *store) RequestDeletion(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, v accounts.DeletionIntent) (bool, error) {
	pending, err := t.library.RequestDeletion(ctx, c, h, clock, v)
	if !pending && err == nil {
		t.wakeCleanup()
	}
	return pending, err
}

func (t *store) ConfirmDeletion(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, check accounts.DeletionCheck) error {
	err := t.library.ConfirmDeletion(ctx, c, h, clock, check)
	if err == nil {
		t.wakeCleanup()
	}
	return err
}

func (t *store) wakeCleanup() {
	select {
	case t.s.wake <- struct{}{}:
	default:
	}
}

// DeletionNeedsConfirmedEmail distinguishes an unconfirmed address from an installation without mail.
func (s *Service) DeletionNeedsConfirmedEmail(ctx context.Context, id uuid.UUID) (bool, error) {
	if s.o.Mail == nil {
		return false, nil
	}
	verified, err := sqlcgen.New(s.o.Pool).EmailConfirmed(ctx, id)
	if err != nil {
		return false, fmt.Errorf("check the address: %w", err)
	}
	return !verified, nil
}

// CleanUp finishes every accepted deletion.
func (s *Service) CleanUp(ctx context.Context) error {
	if err := sqlcgen.New(s.o.Pool).ExpireDeletionConfirmations(ctx, s.o.Now().Add(-time.Hour)); err != nil {
		return fmt.Errorf("expire old confirmations: %w", err)
	}
	if err := s.base.RunPendingDeletions(ctx); err != nil {
		return fmt.Errorf("finish the deletions: %w", err)
	}
	return nil
}

// cleanup takes a deleted person out of every business and forgets who it was. The row of the person
// stays without a name and an address, because the records of the businesses name its id. It can run
// again at any point.
func (s *Service) cleanup(ctx context.Context, id uuid.UUID, accepted time.Time) (bool, error) {
	q := sqlcgen.New(s.o.Pool)
	remove, err := q.ConfirmedBusinesses(ctx, id)
	if err != nil && !db.IsNoRows(err) {
		return false, fmt.Errorf("read the confirmed businesses: %w", err)
	}
	var failures []error
	failed := make(map[uuid.UUID]bool)
	memberships := sqlcgen.UserBusinessesParams{UserID: id, MaxRows: deletionBatch}
	for {
		left, err := q.UserBusinesses(ctx, memberships)
		if err != nil {
			return false, fmt.Errorf("list the businesses: %w", err)
		}
		for _, b := range left {
			memberships.After = b.BusinessID
			if err := s.leave(ctx, b.BusinessID, id); err != nil {
				failed[b.BusinessID] = true
				failures = append(failures, err)
			}
		}
		if len(left) < deletionBatch {
			break
		}
	}
	businesses := make(map[uuid.UUID]bool)
	params := sqlcgen.UserBankConsentsParams{UserID: id, MaxRows: deletionBatch}
	for {
		consents, err := q.UserBankConsents(ctx, params)
		if err != nil {
			return false, fmt.Errorf("list the bank consents: %w", err)
		}
		for _, b := range consents {
			businesses[b] = false
			params.After = b
		}
		if len(consents) < deletionBatch {
			break
		}
	}
	for _, b := range remove {
		businesses[b] = true
	}
	for b, whole := range businesses {
		if failed[b] {
			continue
		}
		if s.o.EndConsents == nil {
			failures = append(failures, errors.New("bank consent cleanup is unavailable"))
			continue
		}
		if err := s.o.EndConsents(ctx, b, id, whole, accepted); err != nil {
			failures = append(failures, err)
			continue
		}
		if whole {
			if err := s.deleteBusiness(ctx, b, id); err != nil {
				failures = append(failures, err)
			}
		}
	}
	if len(failures) != 0 {
		return false, errors.Join(failures...)
	}
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		if err := errors.Join(q.DeleteUserPushSubscriptions(ctx, id), q.DeleteUserIdentities(ctx, id), q.DeleteUserSessions(ctx, id),
			q.AnonymizeUser(ctx, id)); err != nil {
			return err
		}
		return q.RemoveDeletionConfirmation(ctx, id)
	})
	if err != nil {
		return false, fmt.Errorf("remove the data of the person: %w", err)
	}
	return true, nil
}

func (s *Service) deleteBusiness(ctx context.Context, businessID, id uuid.UUID) error {
	var deleted, found bool
	var files int64
	err := db.InBusinessTx(ctx, s.o.Pool, businessID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); db.IsNoRows(err) {
			return nil
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		var err error
		found = true
		files, err = q.CountBusinessFiles(ctx, businessID)
		if err != nil {
			return fmt.Errorf("count the files: %w", err)
		}
		deleted, err = q.DeleteBusiness(ctx, sqlcgen.DeleteBusinessParams{BusinessID: businessID, UserID: id})
		return err
	})
	if err != nil {
		return fmt.Errorf("delete the business: %w", err)
	}
	if deleted {
		s.o.Logger.InfoContext(ctx, "business deleted, stored objects stay", "business_id", businessID, "files", files)
	} else if found {
		s.o.Logger.WarnContext(ctx, "business still has members", "business_id", businessID)
	}
	return nil
}

func (s *Service) leave(ctx context.Context, businessID, id uuid.UUID) error {
	return db.InBusinessTx(ctx, s.o.Pool, businessID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); db.IsNoRows(err) {
			return nil
		} else if err != nil {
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

func parseScope(scope string) (string, uuid.UUID, bool) {
	right, raw, _ := strings.Cut(scope, ":")
	id, err := uuid.Parse(raw)
	if err != nil || raw != id.String() {
		return "", uuid.Nil, false
	}
	switch right {
	case "business-read", "business-draft", "business-full", "quote-handover":
		return right, id, true
	}
	return "", uuid.Nil, false
}

func (s *Service) ownsScope(ctx context.Context, user uuid.UUID, scope string) bool {
	_, id, ok := parseScope(scope)
	return ok && s.isOwner(ctx, user, id)
}

func (s *Service) isOwner(ctx context.Context, user, id uuid.UUID) bool {
	return db.InBusinessTx(ctx, s.o.Pool, id, func(q *sqlcgen.Queries) error {
		return business.Allow(id, user, business.Owner)(ctx, q)
	}) == nil
}

func (s *Service) grantKey(ctx context.Context, a accounts.Account, scope string, _ *time.Time) bool {
	return s.ownsScope(ctx, a.ID, scope)
}

func (s *Service) useKey(ctx context.Context, a accounts.Account, k accounts.APIKey, channel, permission string) bool {
	right, id, ok := parseScope(k.Scope)
	return ok && id.String() == channel && permits(right, permission) && s.isOwner(ctx, a.ID, id)
}

func permits(right, permission string) bool {
	switch permission {
	case "getCustomer", "listCustomers":
		return true
	case "createQuote":
		return right != "business-read"
	case "read":
		return right != "quote-handover"
	case "draft":
		return right == "business-draft" || right == "business-full"
	case "full":
		return right == "business-full"
	}
	return false
}

// RemoveAPIKey checks the stored scope because accounts-go only checks the creator.
func (t *store) RemoveAPIKey(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, id uuid.UUID) error {
	scope, err := sqlcgen.New(t.s.o.Pool).ActiveKeyScope(ctx, sqlcgen.ActiveKeyScopeParams{AccountID: c.ID, ID: id})
	switch {
	case db.IsNoRows(err):
		return nil
	case err != nil:
		return fmt.Errorf("read the key scope: %w", err)
	case !t.s.ownsScope(ctx, c.ID, scope):
		return accounts.ErrForbidden
	}
	return t.library.RemoveAPIKey(ctx, c, h, clock, id) //nolint:wrapcheck // The library reads its own errors.
}
