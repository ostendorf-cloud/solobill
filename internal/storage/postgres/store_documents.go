// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import "github.com/ostendorf-cloud/solobill/internal/storage"

// Documents returns the document repository. Every method on it
// requires a context WithTenant produced; see storage.DocumentRepository.
func (s *Store) Documents() storage.DocumentRepository {
	return &documentRepository{}
}
