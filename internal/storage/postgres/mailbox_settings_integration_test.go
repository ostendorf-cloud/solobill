// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/storage"
	"github.com/ostendorf-cloud/solobill/internal/storage/postgres"
)

type mailboxTestEnv struct {
	store *postgres.Store
	pool  *pgxpool.Pool
	a, b  storage.Tenant
}

func newMailboxTestEnv(t *testing.T) mailboxTestEnv {
	t.Helper()

	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("DATABASE_URL not set; skipping the Postgres-backed mailbox settings test")
	}

	ctx := context.Background()

	adminPool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	restrictedURL := setUpTestAppRole(ctx, t, adminPool, adminURL)

	pool, err := postgres.NewPool(ctx, restrictedURL)
	if err != nil {
		t.Fatalf("open restricted pool as %s: %v", testAppRole, err)
	}
	t.Cleanup(pool.Close)

	store := postgres.NewStore(pool)

	a, err := store.Tenants().Create(ctx, storage.Tenant{Slug: "mailbox-a-" + uuid.NewString(), Name: "A"})
	if err != nil {
		t.Fatalf("create tenant A: %v", err)
	}
	b, err := store.Tenants().Create(ctx, storage.Tenant{Slug: "mailbox-b-" + uuid.NewString(), Name: "B"})
	if err != nil {
		t.Fatalf("create tenant B: %v", err)
	}

	return mailboxTestEnv{store: store, pool: pool, a: a, b: b}
}

// sealedFor stands in for the output of internal/mailbox's Sealer. The
// repository stores bytes and never looks inside, so a marker is enough.
func sealedFor(marker string) []byte { return []byte("sealed:" + marker) }

func mailboxFor(tenant storage.Tenant) storage.MailboxSettings {
	return storage.MailboxSettings{
		TenantID: tenant.ID,
		IMAP: &storage.MailServer{
			Host: "imap.example.org", Port: 993, TLSMode: storage.MailTLSModeImplicit, Username: "inbox-user",
		},
		SMTP: &storage.MailServer{
			Host: "smtp.example.org", Port: 587, TLSMode: storage.MailTLSModeStartTLS, Username: "send-user",
		},
		SenderAddress: "billing@example.org",
		SenderName:    "Example Billing",
		Folder:        "INBOX",
		Action:        storage.ProcessedMailLeave,
	}
}

func TestMailboxSettingsAreIsolatedPerTenant(t *testing.T) {
	env := newMailboxTestEnv(t)
	ctx := context.Background()

	if err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		return env.store.Mailbox().Put(ctx, mailboxFor(env.a), storage.MailboxPasswords{IMAP: sealedFor("imap-a"), SMTP: sealedFor("smtp-a")})
	}); err != nil {
		t.Fatalf("put settings A: %v", err)
	}

	// Another tenant reads nothing, neither the settings nor a sealed value.
	err := env.store.WithTenant(ctx, env.b.ID, func(ctx context.Context) error {
		_, err := env.store.Mailbox().Get(ctx)

		return err
	})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("tenant B Get() error = %v, want ErrNotFound", err)
	}
	err = env.store.WithTenant(ctx, env.b.ID, func(ctx context.Context) error {
		_, err := env.store.Mailbox().GetSealedPasswords(ctx)

		return err
	})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("tenant B GetSealedPasswords() error = %v, want ErrNotFound", err)
	}

	// Another tenant cannot delete A's row: it sees none.
	err = env.store.WithTenant(ctx, env.b.ID, env.store.Mailbox().Delete)
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("tenant B Delete() error = %v, want ErrNotFound", err)
	}

	// Another tenant cannot write a row for tenant A, whatever the row says.
	err = env.store.WithTenant(ctx, env.b.ID, func(ctx context.Context) error {
		return env.store.Mailbox().Put(ctx, mailboxFor(env.a), storage.MailboxPasswords{IMAP: sealedFor("imap-b"), SMTP: sealedFor("smtp-b")})
	})
	requireSQLState(t, err, sqlStateInsufficientPrivilege, "tenant B wrote a mailbox row for tenant A")

	// A's row is untouched.
	if err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		pw, err := env.store.Mailbox().GetSealedPasswords(ctx)
		if err != nil {
			return err
		}
		if !bytes.Equal(pw.IMAP, sealedFor("imap-a")) || !bytes.Equal(pw.SMTP, sealedFor("smtp-a")) {
			t.Error("tenant A's sealed passwords changed")
		}

		return nil
	}); err != nil {
		t.Fatalf("tenant A read: %v", err)
	}

	// Without a tenant scope the repository refuses, and a raw unscoped
	// SELECT through the restricted role sees no row at all.
	if _, err := env.store.Mailbox().Get(ctx); !errors.Is(err, storage.ErrNoTenantScope) {
		t.Errorf("unscoped Get() error = %v, want ErrNoTenantScope", err)
	}
	if _, err := env.store.Mailbox().GetSealedPasswords(ctx); !errors.Is(err, storage.ErrNoTenantScope) {
		t.Errorf("unscoped GetSealedPasswords() error = %v, want ErrNoTenantScope", err)
	}
	var count int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM mailbox_settings`).Scan(&count); err != nil {
		t.Fatalf("raw count: %v", err)
	}
	if count != 0 {
		t.Errorf("unscoped SELECT saw %d rows, want 0", count)
	}
}

func TestMailboxSettingsReadNeverReturnsAPassword(t *testing.T) {
	env := newMailboxTestEnv(t)
	ctx := context.Background()

	if err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		if err := env.store.Mailbox().Put(ctx, mailboxFor(env.a), storage.MailboxPasswords{IMAP: sealedFor("imap"), SMTP: sealedFor("smtp")}); err != nil {
			return err
		}
		got, err := env.store.Mailbox().Get(ctx)
		if err != nil {
			return err
		}
		if got.IMAP == nil || !got.IMAP.PasswordSet || got.SMTP == nil || !got.SMTP.PasswordSet {
			t.Errorf("Get() = %+v, want both passwords reported as set", got)
		}
		if got.IMAP.Host != "imap.example.org" || got.IMAP.Port != 993 || got.IMAP.TLSMode != storage.MailTLSModeImplicit {
			t.Errorf("IMAP server = %+v", got.IMAP)
		}

		return nil
	}); err != nil {
		t.Fatalf("tenant A: %v", err)
	}
}

func TestMailboxSettingsKeepAndDropPasswords(t *testing.T) {
	env := newMailboxTestEnv(t)
	ctx := context.Background()

	err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		repo := env.store.Mailbox()
		if err := repo.Put(ctx, mailboxFor(env.a), storage.MailboxPasswords{IMAP: sealedFor("imap-1"), SMTP: sealedFor("smtp-1")}); err != nil {
			return err
		}

		// A nil sealed password keeps the stored one.
		changed := mailboxFor(env.a)
		changed.Action = storage.ProcessedMailMarkRead
		if err := repo.Put(ctx, changed, storage.MailboxPasswords{}); err != nil {
			return err
		}
		pw, err := repo.GetSealedPasswords(ctx)
		if err != nil {
			return err
		}
		if !bytes.Equal(pw.IMAP, sealedFor("imap-1")) || !bytes.Equal(pw.SMTP, sealedFor("smtp-1")) {
			t.Error("a save without passwords did not keep the stored ones")
		}
		got, err := repo.Get(ctx)
		if err != nil {
			return err
		}
		if got.Action != storage.ProcessedMailMarkRead {
			t.Errorf("Action = %q, want mark_read", got.Action)
		}

		// A new sealed password replaces it.
		if err := repo.Put(ctx, changed, storage.MailboxPasswords{IMAP: sealedFor("imap-2")}); err != nil {
			return err
		}
		if pw, err = repo.GetSealedPasswords(ctx); err != nil {
			return err
		}
		if !bytes.Equal(pw.IMAP, sealedFor("imap-2")) || !bytes.Equal(pw.SMTP, sealedFor("smtp-1")) {
			t.Error("a new IMAP password did not replace only the IMAP one")
		}

		// A server dropped from the settings drops its password with it.
		onlySMTP := changed
		onlySMTP.IMAP = nil
		onlySMTP.Action = storage.ProcessedMailLeave
		if err := repo.Put(ctx, onlySMTP, storage.MailboxPasswords{}); err != nil {
			return err
		}
		if pw, err = repo.GetSealedPasswords(ctx); err != nil {
			return err
		}
		if pw.IMAP != nil || !bytes.Equal(pw.SMTP, sealedFor("smtp-1")) {
			t.Error("dropping the IMAP server did not drop exactly its password")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("tenant A: %v", err)
	}
}

func TestMailboxSettingsTableRules(t *testing.T) {
	env := newMailboxTestEnv(t)
	ctx := context.Background()

	tests := []struct {
		name   string
		mutate func(*storage.MailboxSettings)
		// noSMTPPassword sends the SMTP server without a sealed password.
		noSMTPPassword bool
	}{
		{name: "new server without a password", mutate: func(*storage.MailboxSettings) {}, noSMTPPassword: true},
		{name: "move without folders", mutate: func(s *storage.MailboxSettings) { s.Action = storage.ProcessedMailMove }},
		{name: "unknown action", mutate: func(s *storage.MailboxSettings) { s.Action = "archive" }},
		{name: "no action", mutate: func(s *storage.MailboxSettings) { s.Action = "" }},
		{name: "port zero", mutate: func(s *storage.MailboxSettings) { s.IMAP.Port = 0 }},
		{name: "plain text mode", mutate: func(s *storage.MailboxSettings) { s.IMAP.TLSMode = "plain" }},
		{name: "sender without smtp", mutate: func(s *storage.MailboxSettings) { s.SMTP = nil }},
		{name: "smtp without sender", mutate: func(s *storage.MailboxSettings) { s.SenderAddress = "" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := mailboxFor(env.a)
			s.IMAP = &storage.MailServer{Host: "imap.example.org", Port: 993, TLSMode: storage.MailTLSModeImplicit, Username: "inbox-user"}
			tc.mutate(&s)
			pw := storage.MailboxPasswords{IMAP: sealedFor("imap"), SMTP: sealedFor("smtp")}
			if tc.noSMTPPassword {
				pw.SMTP = nil
			}

			err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
				return env.store.Mailbox().Put(ctx, s, pw)
			})
			requireSQLState(t, err, sqlStateCheckViolation, tc.name)
		})
	}
}

func TestMailboxSettingsDelete(t *testing.T) {
	env := newMailboxTestEnv(t)
	ctx := context.Background()

	if err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		return env.store.Mailbox().Put(ctx, mailboxFor(env.a), storage.MailboxPasswords{IMAP: sealedFor("imap"), SMTP: sealedFor("smtp")})
	}); err != nil {
		t.Fatalf("put: %v", err)
	}

	// The application role may delete: removing a mailbox removes its
	// passwords, and nothing else is kept of them.
	if err := env.store.WithTenant(ctx, env.a.ID, env.store.Mailbox().Delete); err != nil {
		t.Fatalf("delete: %v", err)
	}
	err := env.store.WithTenant(ctx, env.a.ID, func(ctx context.Context) error {
		_, err := env.store.Mailbox().Get(ctx)

		return err
	})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Get() after delete error = %v, want ErrNotFound", err)
	}
	err = env.store.WithTenant(ctx, env.a.ID, env.store.Mailbox().Delete)
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("second Delete() error = %v, want ErrNotFound", err)
	}
}
