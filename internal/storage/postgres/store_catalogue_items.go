// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import "github.com/ostendorf-cloud/solobill/internal/storage"

// CatalogueItems returns the catalogue item repository. Every method on
// it requires a context WithTenant produced; see
// storage.CatalogueItemRepository.
func (s *Store) CatalogueItems() storage.CatalogueItemRepository {
	return &catalogueItemRepository{}
}
