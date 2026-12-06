// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// fakeScope runs fn with a context and records the tenant. Like the real
// scope it keeps every tenant's row apart: the fake repository below keys
// its rows by the tenant of the context.
type fakeScope struct{}

type tenantKey struct{}

func (fakeScope) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(ctx context.Context) error) error {
	return fn(context.WithValue(ctx, tenantKey{}, tenantID))
}

type fakeRow struct {
	settings storage.MailboxSettings
	sealed   storage.MailboxPasswords
}

// fakeRepo mirrors the repository contract in memory, including the rule
// that a nil sealed password keeps the stored one.
type fakeRepo struct {
	mu   sync.Mutex
	rows map[uuid.UUID]fakeRow
}

func newFakeRepo() *fakeRepo { return &fakeRepo{rows: map[uuid.UUID]fakeRow{}} }

func tenantOf(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(tenantKey{}).(uuid.UUID)

	return id
}

func (r *fakeRepo) Get(ctx context.Context) (storage.MailboxSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	row, ok := r.rows[tenantOf(ctx)]
	if !ok {
		return storage.MailboxSettings{}, storage.ErrNotFound
	}
	s := row.settings
	if s.IMAP != nil {
		c := *s.IMAP
		c.PasswordSet = row.sealed.IMAP != nil
		s.IMAP = &c
	}
	if s.SMTP != nil {
		c := *s.SMTP
		c.PasswordSet = row.sealed.SMTP != nil
		s.SMTP = &c
	}

	return s, nil
}

func (r *fakeRepo) GetSealedPasswords(ctx context.Context) (storage.MailboxPasswords, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	row, ok := r.rows[tenantOf(ctx)]
	if !ok {
		return storage.MailboxPasswords{}, storage.ErrNotFound
	}

	return row.sealed, nil
}

func (r *fakeRepo) Put(ctx context.Context, settings storage.MailboxSettings, pw storage.MailboxPasswords) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	old := r.rows[tenantOf(ctx)]
	next := fakeRow{settings: settings}
	if settings.IMAP != nil {
		next.sealed.IMAP = pw.IMAP
		if pw.IMAP == nil {
			next.sealed.IMAP = old.sealed.IMAP
		}
	}
	if settings.SMTP != nil {
		next.sealed.SMTP = pw.SMTP
		if pw.SMTP == nil {
			next.sealed.SMTP = old.sealed.SMTP
		}
	}
	r.rows[tenantOf(ctx)] = next

	return nil
}

func (r *fakeRepo) Delete(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.rows[tenantOf(ctx)]; !ok {
		return storage.ErrNotFound
	}
	delete(r.rows, tenantOf(ctx))

	return nil
}

// fakeTester records what it was asked to test.
type fakeTester struct {
	mu      sync.Mutex
	servers []Server
	folders []string
	result  error
}

func (f *fakeTester) TestIMAP(_ context.Context, s Server, folder string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.servers, f.folders = append(f.servers, s), append(f.folders, folder)

	return f.result
}

func (f *fakeTester) TestSMTP(_ context.Context, s Server) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.servers = append(f.servers, s)

	return f.result
}

func newTestService(t *testing.T) (*Service, *fakeRepo, *fakeTester) {
	t.Helper()

	repo, tester := newFakeRepo(), &fakeTester{}

	return NewService(fakeScope{}, repo, mustSealer(t, testKey(1), nil), tester), repo, tester
}

func TestService_Save(t *testing.T) {
	t.Parallel()

	svc, repo, _ := newTestService(t)
	tenant := uuid.New()

	got, err := svc.Save(context.Background(), tenant, goodInput())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got.IMAP == nil || !got.IMAP.PasswordSet || got.SMTP == nil || !got.SMTP.PasswordSet {
		t.Fatalf("a read must report both passwords as set: %+v", got)
	}

	sealed := repo.rows[tenant].sealed
	if bytes.Contains(sealed.IMAP, []byte(placeholderPassword)) || bytes.Contains(sealed.SMTP, []byte(placeholderPassword)) {
		t.Fatal("a stored password is not sealed")
	}
	if plain, err := svc.sealer.Open(tenant, PurposeIMAP, sealed.IMAP); err != nil || plain != placeholderPassword {
		t.Fatalf("the sealed IMAP password does not open for its tenant: %v", err)
	}
	if _, err := svc.sealer.Open(tenant, PurposeSMTP, sealed.IMAP); !errors.Is(err, ErrCannotOpen) {
		t.Fatalf("the IMAP password opened as the SMTP one: %v", err)
	}
}

func TestService_Save_invalid(t *testing.T) {
	t.Parallel()

	svc, repo, _ := newTestService(t)
	tenant := uuid.New()
	in := goodInput()
	in.Action = ""

	_, err := svc.Save(context.Background(), tenant, in)
	var ve *ValidationError
	if !errors.As(err, &ve) || !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want a ValidationError", err)
	}
	if _, ok := repo.rows[tenant]; ok {
		t.Fatal("an invalid save stored something")
	}
}

func TestService_Save_keepsAndReplacesPassword(t *testing.T) {
	t.Parallel()

	svc, repo, _ := newTestService(t)
	tenant := uuid.New()
	if _, err := svc.Save(context.Background(), tenant, goodInput()); err != nil {
		t.Fatal(err)
	}
	first := bytes.Clone(repo.rows[tenant].sealed.IMAP)

	// Same endpoint, no password: the stored one stays.
	in := goodInput()
	in.IMAP.Password = nil
	in.Action = storage.ProcessedMailMarkRead
	if _, err := svc.Save(context.Background(), tenant, in); err != nil {
		t.Fatalf("Save without a password: %v", err)
	}
	if !bytes.Equal(repo.rows[tenant].sealed.IMAP, first) {
		t.Fatal("the stored password changed")
	}

	// A new password replaces it.
	in.IMAP.Password = ptr("another placeholder")
	if _, err := svc.Save(context.Background(), tenant, in); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(repo.rows[tenant].sealed.IMAP, first) {
		t.Fatal("the password was not replaced")
	}

	// Dropping the IMAP server drops its password.
	in.IMAP, in.Action = nil, ""
	if _, err := svc.Save(context.Background(), tenant, in); err != nil {
		t.Fatal(err)
	}
	if repo.rows[tenant].sealed.IMAP != nil {
		t.Fatal("a dropped server kept its password")
	}
}

func TestService_Save_endpointChangeNeedsPassword(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService(t)
	tenant := uuid.New()
	if _, err := svc.Save(context.Background(), tenant, goodInput()); err != nil {
		t.Fatal(err)
	}

	in := goodInput()
	in.IMAP.Host, in.IMAP.Password = "imap.example.net", nil
	_, err := svc.Save(context.Background(), tenant, in)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid: the password must not follow a new host", err)
	}
}

func TestService_Get_tenantsAreApart(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService(t)
	a, b := uuid.New(), uuid.New()
	if _, err := svc.Save(context.Background(), a, goodInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(context.Background(), b); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("tenant B read: err = %v, want ErrNotFound", err)
	}
}

func TestService_Delete(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService(t)
	tenant := uuid.New()
	if err := svc.Delete(context.Background(), tenant); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("delete of nothing: err = %v, want ErrNotFound", err)
	}
	if _, err := svc.Save(context.Background(), tenant, goodInput()); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(context.Background(), tenant); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("after delete: err = %v, want ErrNotFound", err)
	}
}

func TestService_TestConnection(t *testing.T) {
	t.Parallel()

	svc, _, tester := newTestService(t)
	ctx := context.Background()
	tenant := uuid.New()

	// Without saved settings the password has to come with the request.
	in := *goodIMAP()
	in.Password = nil
	if err := svc.TestConnection(ctx, tenant, KindIMAP, in, "INBOX"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no password, nothing stored: err = %v, want ErrInvalid", err)
	}

	in.Password = ptr("typed placeholder")
	if err := svc.TestConnection(ctx, tenant, KindIMAP, in, "INBOX"); err != nil {
		t.Fatal(err)
	}
	if got := tester.servers[0].Password; got != "typed placeholder" {
		t.Fatalf("the tester got another password")
	}

	// Saved settings let the test reuse the stored password for the same
	// endpoint, and only for that.
	if _, err := svc.Save(ctx, tenant, goodInput()); err != nil {
		t.Fatal(err)
	}
	same := *goodIMAP()
	same.Password = nil
	if err := svc.TestConnection(ctx, tenant, KindIMAP, same, ""); err != nil {
		t.Fatal(err)
	}
	if got := tester.servers[1].Password; got != placeholderPassword {
		t.Fatal("the stored password was not used")
	}
	elsewhere := same
	elsewhere.Host = "elsewhere.example.net"
	if err := svc.TestConnection(ctx, tenant, KindIMAP, elsewhere, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("stored password for another host: err = %v, want ErrInvalid", err)
	}
	if len(tester.servers) != 2 {
		t.Fatal("a refused test still reached the tester")
	}

	// An SMTP test uses the SMTP password, not the IMAP one.
	smtp := *goodSMTP()
	smtp.Password = nil
	if err := svc.TestConnection(ctx, tenant, KindSMTP, smtp, ""); err != nil {
		t.Fatal(err)
	}

	if err := svc.TestConnection(ctx, tenant, "pop3", same, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown kind: err = %v, want ErrInvalid", err)
	}
}

func TestService_TestConnection_resultPassesThrough(t *testing.T) {
	t.Parallel()

	svc, _, tester := newTestService(t)
	tester.result = fail(FailureAuth, nil)

	err := svc.TestConnection(context.Background(), uuid.New(), KindSMTP, *goodSMTP(), "")
	var te *TestError
	if !errors.As(err, &te) || te.Code != FailureAuth {
		t.Fatalf("err = %v, want a TestError with the auth code", err)
	}
}

func TestService_TestConnection_rateLimit(t *testing.T) {
	t.Parallel()

	svc, _, tester := newTestService(t)
	ctx := context.Background()
	busy, other := uuid.New(), uuid.New()

	for range testBurst {
		if err := svc.TestConnection(ctx, busy, KindSMTP, *goodSMTP(), ""); err != nil {
			t.Fatal(err)
		}
	}
	err := svc.TestConnection(ctx, busy, KindSMTP, *goodSMTP(), "")
	var rl *RateLimitError
	if !errors.As(err, &rl) || !errors.Is(err, ErrRateLimited) || rl.RetryAfter <= 0 {
		t.Fatalf("err = %v, want a RateLimitError with a wait", err)
	}
	if len(tester.servers) != testBurst {
		t.Fatal("a limited test still reached the tester")
	}

	// The budget is per tenant.
	if err := svc.TestConnection(ctx, other, KindSMTP, *goodSMTP(), ""); err != nil {
		t.Fatalf("another tenant was limited: %v", err)
	}
}

func TestService_TestConnection_invalidInputIsFree(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService(t)
	bad := *goodSMTP()
	bad.Host = "smtp.example.org:25"
	tenant := uuid.New()
	for range testBurst + 2 {
		if err := svc.TestConnection(context.Background(), tenant, KindSMTP, bad, ""); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	}
	if err := svc.TestConnection(context.Background(), tenant, KindSMTP, *goodSMTP(), ""); err != nil {
		t.Fatalf("invalid input used up the budget: %v", err)
	}
}
