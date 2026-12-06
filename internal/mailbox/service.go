// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/govue/ratelimit"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// ErrRateLimited is returned when a tenant runs connection tests faster than
// the limit allows. RetryAfter on RateLimitError says when to try again.
var ErrRateLimited = errors.New("too many connection tests")

// RateLimitError wraps ErrRateLimited with the wait until the next test.
type RateLimitError struct{ RetryAfter time.Duration }

// Error implements error.
func (e *RateLimitError) Error() string { return ErrRateLimited.Error() }

// Is makes errors.Is(err, ErrRateLimited) true.
func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

// Connection test budget per tenant: a burst of five, refilled over a
// minute. A test opens an outgoing connection to a host the tenant chose, so
// it is limited like a login. The budget lives in the process: with several
// replicas it is per replica, which is a looser bound and still finite.
const (
	testBurst   = 5
	testPeriod  = time.Minute
	testMaxKeys = 10_000
)

// ConnectionTester is what the Service needs from Tester.
type ConnectionTester interface {
	TestIMAP(ctx context.Context, s Server, folder string) error
	TestSMTP(ctx context.Context, s Server) error
}

// Service saves, reads and tests the mailbox settings of a tenant.
//
// Passwords are write only. Save seals them, Get reports whether one is set,
// and no method returns a password to its caller. Only the connection test
// and the later worker open a sealed password, in memory, for one connection.
type Service struct {
	scope   storage.TenantScope
	repo    storage.MailboxRepository
	sealer  *Sealer
	tester  ConnectionTester
	limiter *ratelimit.Limiter
}

// NewService returns a Service. sealer must not be nil: a installation
// without a credential key does not build a Service at all.
func NewService(scope storage.TenantScope, repo storage.MailboxRepository, sealer *Sealer, tester ConnectionTester) *Service {
	return &Service{
		scope:   scope,
		repo:    repo,
		sealer:  sealer,
		tester:  tester,
		limiter: ratelimit.New(testBurst, testPeriod, testMaxKeys),
	}
}

// Get returns the tenant's settings, or storage.ErrNotFound when none are
// saved. No password is part of it.
func (s *Service) Get(ctx context.Context, tenantID uuid.UUID) (storage.MailboxSettings, error) {
	var out storage.MailboxSettings
	err := s.scope.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		var err error
		out, err = s.repo.Get(ctx)

		return err
	})
	if err != nil {
		return storage.MailboxSettings{}, fmt.Errorf("get mailbox settings: %w", err)
	}

	return out, nil
}

// Save validates in and stores it as the tenant's settings, replacing the
// previous ones. A nil Password keeps the stored one. A value of in that is
// not valid gives a *ValidationError and changes nothing.
func (s *Service) Save(ctx context.Context, tenantID uuid.UUID, in SettingsInput) (storage.MailboxSettings, error) {
	var out storage.MailboxSettings
	err := s.scope.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		stored, err := s.repo.Get(ctx)
		var current *storage.MailboxSettings
		switch {
		case err == nil:
			current = &stored
		case !errors.Is(err, storage.ErrNotFound):
			return err
		}

		settings, p := validateSettings(in, current)
		if err := p.err(); err != nil {
			return err
		}
		settings.TenantID = tenantID

		var pw storage.MailboxPasswords
		if in.IMAP != nil && in.IMAP.Password != nil {
			if pw.IMAP, err = s.sealer.Seal(tenantID, PurposeIMAP, *in.IMAP.Password); err != nil {
				return err
			}
		}
		if in.SMTP != nil && in.SMTP.Password != nil {
			if pw.SMTP, err = s.sealer.Seal(tenantID, PurposeSMTP, *in.SMTP.Password); err != nil {
				return err
			}
		}
		if err := s.repo.Put(ctx, settings, pw); err != nil {
			return err
		}
		out, err = s.repo.Get(ctx)

		return err
	})
	if err != nil {
		return storage.MailboxSettings{}, fmt.Errorf("save mailbox settings: %w", err)
	}

	return out, nil
}

// Delete removes the tenant's settings and with them every stored password.
func (s *Service) Delete(ctx context.Context, tenantID uuid.UUID) error {
	err := s.scope.WithTenant(ctx, tenantID, s.repo.Delete)
	if err != nil {
		return fmt.Errorf("delete mailbox settings: %w", err)
	}

	return nil
}

// Kind selects the server of a connection test.
type Kind string

// The two servers a tenant can test.
const (
	KindIMAP Kind = "imap"
	KindSMTP Kind = "smtp"
)

// TestConnection checks the server in as the tenant entered it, without
// saving it. A nil Password uses the stored one, so a tenant can test a
// saved server again without typing the password. The folder is the IMAP
// folder to open and may be empty.
//
// The result is nil, a *ValidationError, a *RateLimitError, or a *TestError
// with a code and no text of the server.
func (s *Service) TestConnection(ctx context.Context, tenantID uuid.UUID, kind Kind, in ServerInput, folder string) error {
	prefix := string(kind)
	if kind != KindIMAP && kind != KindSMTP {
		return &ValidationError{Problems: map[string]string{"kind": "invalid"}}
	}

	var stored storage.MailboxPasswords
	var current storage.MailboxSettings
	var haveStored bool
	err := s.scope.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		settings, err := s.repo.Get(ctx)
		switch {
		case errors.Is(err, storage.ErrNotFound):
			return nil
		case err != nil:
			return err
		}
		sealed, err := s.repo.GetSealedPasswords(ctx)
		if err != nil {
			return err
		}
		current, stored, haveStored = settings, sealed, true

		return nil
	})
	if err != nil {
		return fmt.Errorf("read stored mailbox settings: %w", err)
	}

	sealedPW, storedServer, purpose := stored.IMAP, current.IMAP, PurposeIMAP
	if kind == KindSMTP {
		sealedPW, storedServer, purpose = stored.SMTP, current.SMTP, PurposeSMTP
	}
	p := problems{}
	validateServer(p, prefix, in, haveStored && sealedPW != nil && keepsPassword(storedServer, in))
	if err := p.err(); err != nil {
		return err
	}

	password := ""
	if in.Password != nil {
		password = *in.Password
	} else if password, err = s.sealer.Open(tenantID, purpose, sealedPW); err != nil {
		return fmt.Errorf("open stored mailbox password: %w", err)
	}

	if ok, wait := s.limiter.Take(tenantID.String()); !ok {
		return &RateLimitError{RetryAfter: wait}
	}

	srv := Server{Host: in.Host, Port: in.Port, TLSMode: in.TLSMode, Username: in.Username, Password: password}
	if kind == KindSMTP {
		return s.tester.TestSMTP(ctx, srv)
	}

	return s.tester.TestIMAP(ctx, srv, folder)
}
