// SPDX-License-Identifier: Elastic-2.0

// Package auth connects the shared accounts of accounts-go with the people of solobill: who may come
// in, which session a request has, and what the deletion of an account does to the businesses. No
// error of this package holds the client secret, a code or a token.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

const (
	// ProviderID names the OpenID provider in the addresses of the API.
	ProviderID = "oidc"
	// CallbackPath is the path of the redirect address at the provider.
	CallbackPath = "/v1/oidc/" + ProviderID + "/callback"
	// ReturnPath is the page of the web app where every trip to the provider ends.
	ReturnPath = "/account/return"
	// csrfHeader carries the proof of a writing request.
	csrfHeader = "X-CSRF-Token"
)

var (
	// ErrUnauthenticated says that there is no valid session.
	ErrUnauthenticated = errors.New("not signed in")
	// ErrNotAllowed says that nobody let this address in.
	ErrNotAllowed = errors.New("this address may not sign in")
)

// Keys encrypt the secrets of the second factors. Old versions stay readable.
type Keys struct {
	Current string
	ByName  map[string][]byte
}

// Options are the inputs of a Service.
type Options struct {
	Mail        *accounts.MailConfig
	EndConsents func(context.Context, uuid.UUID, uuid.UUID, bool, time.Time) error
	Pool        *pgxpool.Pool
	Logger      *slog.Logger
	// Issuer, ClientID and ClientSecret belong to the OpenID provider. ProviderName is what people read.
	Issuer       string
	ClientID     string
	ClientSecret secret.String
	ProviderName string
	ProviderKind string
	// AuthMethod is client_secret_basic, the default, or client_secret_post.
	AuthMethod string
	// PlainProvider reaches the provider over plain HTTP although its addresses say HTTPS. It is for a
	// provider on this machine or in the same Compose project only.
	PlainProvider bool
	// AllowedEmails are the verified addresses that may sign in without an invitation and may
	// create businesses.
	AllowedEmails []string
	// AppURL is the one origin of the web app and the API. Plain HTTP is for a loopback address only.
	AppURL     string
	SessionTTL time.Duration
	Keys       Keys
	Now        func() time.Time
	// Transport reaches the provider, http.DefaultTransport when nil.
	Transport http.RoundTripper
}

// Service holds the sign-in and the sessions.
type Service struct {
	o       Options
	allowed []string
	names   cookieNames
	store   *store
	limits  limits
	base    *accounts.Service
	// current is the service with the provider once the provider answered, and base until then.
	current atomic.Pointer[served]
	// wake starts the cleanup of a deletion that was just accepted.
	wake     chan struct{}
	discover sync.Mutex
}

type served struct {
	service  *accounts.Service
	handler  http.Handler
	provider bool
}

type clock func() time.Time

func (c clock) Now() time.Time { return c() }

// New builds a Service. It does not call the provider: Discover and Run do, so the server also starts
// while the provider is down.
func New(o Options) (*Service, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Transport == nil {
		o.Transport = http.DefaultTransport
	}
	if o.AuthMethod == "" {
		o.AuthMethod = "client_secret_basic"
	}
	origin, err := url.Parse(o.AppURL)
	if err != nil || origin.Host == "" {
		return nil, errors.New("the address of the web app is not valid")
	}
	s := &Service{o: o, limits: newLimits(o.Now), wake: make(chan struct{}, 1), names: namesFor(origin.Scheme == "http")}
	for _, e := range o.AllowedEmails {
		s.allowed = append(s.allowed, strings.ToLower(strings.TrimSpace(e)))
	}
	if s.store, err = newStore(s); err != nil {
		return nil, err
	}
	config := accounts.Config{Store: s.store, Clock: clock(o.Now), Lifetime: o.SessionTTL, Admit: s.admit, Allow: s.limits.allow}
	service, err := accounts.NewWithTOTP(config, accounts.TOTPConfig{
		Issuer: "Solobill", CurrentVersion: o.Keys.Current, Key: func(version string) []byte { return o.Keys.ByName[version] },
	})
	if err != nil {
		return nil, fmt.Errorf("set up the accounts: %w", err)
	}
	service, err = service.WithAPIKeys(accounts.APIKeyConfig{Prefix: "solobill_", Create: s.grantKey, Use: s.useKey})
	if err != nil {
		return nil, fmt.Errorf("set up API keys: %w", err)
	}
	// Nobody else sees a name or a picture.
	service, err = service.WithProfiles(func(_ context.Context, viewer accounts.Account, target uuid.UUID) bool { return viewer.ID == target })
	if err != nil {
		return nil, fmt.Errorf("set up the profiles: %w", err)
	}
	if !s.names.plain {
		// A browser offers passkeys to a secure page. The library takes HTTPS only.
		service, err = service.WithPasskeys(accounts.PasskeyConfig{
			RPID: origin.Hostname(), DisplayName: "Solobill", CookieName: "__Host-solobill_passkey", Origins: []string{o.AppURL},
		})
		if err != nil {
			return nil, fmt.Errorf("set up the passkeys: %w", err)
		}
	}
	if o.Mail != nil {
		service, err = service.WithMail(*o.Mail)
		if err != nil {
			return nil, fmt.Errorf("set up account mail: %w", err)
		}
	}
	if s.base, err = service.WithDeletion(accounts.DeletionConfig{Cleanup: s.cleanup, Check: s.checkDeletion}); err != nil {
		return nil, fmt.Errorf("set up the deletion: %w", err)
	}
	return s, s.serve(s.base, false)
}

// serve makes a service the one that answers.
func (s *Service) serve(service *accounts.Service, provider bool) error {
	handler, err := service.Handler(s.secureOrigin(), sessionCookie, csrfCookie)
	if err != nil {
		return fmt.Errorf("build the handler of the accounts: %w", err)
	}
	s.current.Store(&served{service, handler, provider})
	return nil
}

// secureOrigin is the origin the library knows. For plain HTTP on this machine the service
// translates between the two, because the library speaks to a provider for HTTPS origins only.
func (s *Service) secureOrigin() string {
	if rest, plain := strings.CutPrefix(s.o.AppURL, "http://"); plain {
		return "https://" + rest
	}
	return s.o.AppURL
}

// Discover reads the configuration of the provider and offers it from then on. It does nothing when
// that is done.
func (s *Service) Discover(ctx context.Context) error {
	s.discover.Lock()
	defer s.discover.Unlock()
	if s.current.Load().provider {
		return nil
	}
	// The library keeps the context for the keys of the provider, so it outlives the call.
	ctx = context.WithValue(context.WithoutCancel(ctx), httpClientKey, &http.Client{Transport: s.providerTransport()})
	// accounts-go detects standard issuers itself and only accepts a Keycloak override.
	kind := ""
	if s.o.ProviderKind == "keycloak" {
		kind = s.o.ProviderKind
	}
	service, err := s.base.WithOIDC(ctx, oidcCookie, accounts.OIDCProvider{
		ID: ProviderID, Kind: kind, DisplayName: s.o.ProviderName, Issuer: s.o.Issuer, ClientID: s.o.ClientID, ClientSecret: s.o.ClientSecret.Reveal(),
		AuthMethod: s.o.AuthMethod, RedirectURI: s.secureOrigin() + CallbackPath,
	})
	if err != nil {
		return fmt.Errorf("read the configuration of the OpenID provider: %w", err)
	}
	if service, err = service.WithOIDCReturn(ReturnPath); err != nil {
		return fmt.Errorf("set up the return from the provider: %w", err)
	}
	return s.serve(service, true)
}

const (
	// maxDiscoveryPause is the longest time between two tries to reach the provider.
	maxDiscoveryPause = time.Minute
	cleanupInterval   = 10 * time.Minute
)

// Run looks for the provider until it answers, and finishes the deletions, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	var done sync.WaitGroup
	defer done.Wait()
	done.Go(func() {
		for pause := time.Second; ; pause = min(2*pause, maxDiscoveryPause) {
			err := s.Discover(ctx)
			if err == nil {
				return
			}
			s.o.Logger.WarnContext(ctx, "nobody can sign in with the provider yet", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
		}
	})
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		if err := s.CleanUp(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "the cleanup of a deleted account failed, it runs again", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

// Allowed reports whether an address is on the list.
func (s *Service) Allowed(email string) bool {
	return email != "" && slices.Contains(s.allowed, strings.ToLower(email))
}

// belongs reports whether a person may stay: on the list or in a business.
func (s *Service) belongs(ctx context.Context, id uuid.UUID, email string) (bool, error) {
	if s.Allowed(email) {
		return true, nil
	}
	businesses, err := sqlcgen.New(s.o.Pool).CountUserBusinesses(ctx, id)
	if err != nil {
		return false, fmt.Errorf("count the businesses: %w", err)
	}
	return businesses > 0, nil
}

// confirmed reports whether the provider confirmed this address in this sign-in.
func confirmed(ctx context.Context, email string) bool {
	o := outcomeFrom(ctx)
	return o != nil && o.providerEmailKey != "" && o.providerEmailKey == strings.ToLower(email)
}

// admit is the policy of the library. The library knows only yes and no, so the outcome of the
// request keeps apart a no and a check that failed.
func (s *Service) admit(ctx context.Context, a accounts.Account) bool {
	ok, err := s.admitted(ctx, a)
	if err != nil {
		s.o.Logger.ErrorContext(ctx, "checking who may sign in failed", "error", err)
	}
	if o := outcomeFrom(ctx); o != nil {
		o.refused, o.unchecked = err == nil && !ok, err != nil
	}
	return err == nil && ok
}

func (s *Service) admitted(ctx context.Context, a accounts.Account) (bool, error) {
	if o := outcomeFrom(ctx); o != nil && o.providerEmailKey != "" && !confirmed(ctx, a.Email) {
		// Another sign-in changed the address while this one was in progress.
		return false, nil
	}
	if s.Allowed(a.Email) {
		return true, nil
	}
	if !confirmed(ctx, a.Email) {
		return s.belongs(ctx, a.ID, a.Email)
	}
	q := sqlcgen.New(s.o.Pool)
	// The invitations come first. A parallel sign-in can turn the invitation into a membership between
	// the two reads. In the other order both would come back empty.
	open, err := q.OpenInvitations(ctx, a.Email)
	if err != nil {
		return false, fmt.Errorf("find the invitations: %w", err)
	}
	if len(open) > 0 {
		return true, nil
	}
	if ok, err := s.belongs(ctx, a.ID, a.Email); ok || err != nil {
		return ok, err
	}
	// Of two first sign-ins at once, the later one has a new id, and the other one has the invitation.
	// It may go on to the library, which answers with a conflict because the address is taken.
	other, err := q.OtherAccountOfAddress(ctx, sqlcgen.OtherAccountOfAddressParams{EmailKey: strings.ToLower(a.Email), ID: a.ID})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find the account of the address: %w", err)
	}
	return s.belongs(ctx, other, a.Email)
}

// enter makes an account a person of solobill, with the same id, and turns the open invitations into
// memberships. It runs after the whole proof, the second factor included, and can run again.
func (s *Service) enter(ctx context.Context, a accounts.Account) error {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	var invitations []sqlcgen.OpenInvitationsRow
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		if err := q.EnsureUser(ctx, sqlcgen.EnsureUserParams{ID: a.ID, Email: email}); err != nil {
			return fmt.Errorf("store the person: %w", err)
		}
		if err := business.LockPerson(ctx, q, a.ID); err != nil {
			return err
		}
		if !confirmed(ctx, email) {
			return nil
		}
		var err error
		if invitations, err = q.OpenInvitations(ctx, email); err != nil {
			return fmt.Errorf("find the invitations: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, i := range invitations {
		if err := s.join(ctx, a.ID, i); err != nil {
			return err
		}
	}
	// The invitation that let the person in can be revoked meanwhile.
	ok, err := s.belongs(ctx, a.ID, email)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// join turns one invitation into a membership. It never lowers the role of an active member, so
// no invitation can take away the last owner.
func (s *Service) join(ctx context.Context, userID uuid.UUID, i sqlcgen.OpenInvitationsRow) error {
	return db.InBusinessTx(ctx, s.o.Pool, i.BusinessID, func(q *sqlcgen.Queries) error {
		if err := business.LockPerson(ctx, q, userID); err != nil {
			return err
		}
		// Once the last owner is disabled the invitation cannot reopen the business.
		if _, err := q.LockBusiness(ctx, i.BusinessID); db.IsNoRows(err) {
			return nil
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		owner, err := q.HasWorkingOwner(ctx, i.BusinessID)
		if err != nil {
			return fmt.Errorf("check the owners: %w", err)
		}
		if !owner {
			return nil
		}
		role, err := q.ClaimInvitation(ctx, sqlcgen.ClaimInvitationParams{BusinessID: i.BusinessID, ID: i.InvitationID})
		if db.IsNoRows(err) {
			// Revoked or claimed meanwhile.
			return nil
		}
		if err != nil {
			return fmt.Errorf("claim the invitation: %w", err)
		}
		m, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{BusinessID: i.BusinessID, UserID: userID})
		switch {
		case err == nil && m.RemovedAt == nil && business.Role(m.Role).Allows(business.Role(role)):
			role = m.Role
		case err != nil && !db.IsNoRows(err):
			return fmt.Errorf("read the membership: %w", err)
		}
		err = q.UpsertMembership(ctx, sqlcgen.UpsertMembershipParams{ID: uuid.Must(uuid.NewV7()), BusinessID: i.BusinessID, UserID: userID, Role: role})
		if err != nil {
			return fmt.Errorf("store the membership: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			Business: i.BusinessID, Actor: userID, Action: "invitation.claimed", Entity: "invitation", EntityID: i.InvitationID,
			Changes: map[string]any{"role": role},
		})
	})
}

// User is a signed-in person.
type User struct {
	Handover bool
	ID       uuid.UUID
	Email    string
	// Name is what the provider said before the shared accounts, empty for everyone who came later.
	Name string
	csrf [sha256.Size]byte
}

// Authenticate finds the person of the session of a request. Whether the person may still be here is
// checked every time: off the list and without a business, the session ends at once.
func (s *Service) Authenticate(r *http.Request) (User, error) {
	value := s.sessionOf(r)
	if value == "" {
		return User{}, ErrUnauthenticated
	}
	ctx, digest := r.Context(), sha256.Sum256([]byte(value))
	c, csrf, err := s.store.Active(ctx, digest, s.o.Now())
	if errors.Is(err, accounts.ErrUnauthorized) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("find the session: %w", err)
	}
	user, err := sqlcgen.New(s.o.Pool).GetUser(ctx, c.ID)
	if db.IsNoRows(err) {
		// The process ended between the start of the session and this step.
		if err = s.enter(ctx, c.Account); err == nil {
			user, err = sqlcgen.New(s.o.Pool).GetUser(ctx, c.ID)
		}
	}
	if err != nil && !errors.Is(err, ErrNotAllowed) {
		return User{}, fmt.Errorf("find the person: %w", err)
	}
	stays := false
	if err == nil {
		if stays, err = s.belongs(ctx, c.ID, c.Email); err != nil {
			return User{}, err
		}
	}
	if !stays {
		if err := s.store.Revoke(ctx, digest, s.o.Now()); err != nil {
			return User{}, fmt.Errorf("end the session: %w", err)
		}
		return User{}, ErrUnauthenticated
	}
	return User{ID: c.ID, Email: c.Email, Name: user.Name, csrf: csrf}, nil
}

// ProvesOrigin reports whether a writing request carries the token of its session, which a page of
// another origin cannot read.
func (s *Service) ProvesOrigin(r *http.Request, u User) bool {
	headers, cookie := r.Header.Values(csrfHeader), one(r, s.names.csrf)
	if len(headers) != 1 || cookie == "" || subtle.ConstantTimeCompare([]byte(headers[0]), []byte(cookie)) != 1 {
		return false
	}
	sum := sha256.Sum256([]byte(cookie))
	return subtle.ConstantTimeCompare(sum[:], u.csrf[:]) == 1
}

// Profile is what the person chose to show, for the download of the own data.
func (s *Service) Profile(ctx context.Context, id uuid.UUID) (accounts.ProfileExport, error) {
	p, err := s.base.ExportProfile(ctx, id)
	if err != nil {
		return p, fmt.Errorf("read the profile: %w", err)
	}
	return p, nil
}

// AuthenticateKey accepts one bearer without a browser session.
func (s *Service) AuthenticateKey(r *http.Request, permission string) (User, error) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 || len(r.CookiesNamed(s.names.session)) != 0 || len(r.CookiesNamed(sessionCookie)) != 0 {
		return User{}, ErrUnauthenticated
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return User{}, ErrUnauthenticated
	}
	p, err := s.current.Load().service.VerifyAPIKey(r.Context(), token, r.PathValue("business_id"), permission)
	if errors.Is(err, accounts.ErrUnauthorized) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("verify API key: %w", err)
	}
	return User{ID: p.Account.ID, Handover: true}, nil
}
