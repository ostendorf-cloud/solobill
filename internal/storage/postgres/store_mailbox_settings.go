// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import "github.com/ostendorf-cloud/solobill/internal/storage"

// Mailbox returns the tenant mailbox repository. Every method on it
// requires a context WithTenant produced; see storage.MailboxRepository.
func (s *Store) Mailbox() storage.MailboxRepository {
	return &mailboxRepository{}
}
