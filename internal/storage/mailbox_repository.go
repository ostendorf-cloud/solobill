// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import "context"

// MailboxRepository persists the one mailbox of a tenant. Every method must
// run inside a context TenantScope.WithTenant produced; see
// ErrNoTenantScope. Implemented by issue #46.
//
// The repository stores sealed passwords and never sees a plain one.
type MailboxRepository interface {
	// Get returns the tenant's settings, or ErrNotFound when none were
	// saved. It never returns a password, sealed or not.
	Get(ctx context.Context) (MailboxSettings, error)

	// GetSealedPasswords returns the sealed passwords of the tenant's
	// servers. A server that is not set has a nil entry. ErrNotFound when
	// no settings were saved. The one reader of the sealed columns.
	GetSealedPasswords(ctx context.Context) (MailboxPasswords, error)

	// Put creates or replaces the settings as a whole. A nil entry in
	// passwords keeps the password already stored for that server, and a
	// server that is nil in settings drops its password. A server that is
	// set needs a sealed password in passwords or an already stored one,
	// else the write fails.
	Put(ctx context.Context, settings MailboxSettings, passwords MailboxPasswords) error

	// Delete removes the settings and with them every stored password.
	// ErrNotFound when none were saved.
	Delete(ctx context.Context) error
}
