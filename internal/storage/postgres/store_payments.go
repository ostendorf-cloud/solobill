// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import "github.com/ostendorf-cloud/solobill/internal/storage"

// Payments returns the payment repository. Every method on it requires a
// context WithTenant produced; see storage.PaymentRepository.
func (s *Store) Payments() storage.PaymentRepository {
	return &paymentRepository{}
}
