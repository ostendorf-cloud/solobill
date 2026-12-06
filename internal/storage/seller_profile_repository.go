// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"context"
	"time"
)

// SellerProfileRepository persists the one seller profile of a tenant.
// Every method must run inside a context TenantScope.WithTenant
// produced; see ErrNoTenantScope. Implemented by issue #68 (I2).
type SellerProfileRepository interface {
	// Get returns the tenant's profile, or ErrNotFound when none was
	// saved yet.
	Get(ctx context.Context) (SellerProfile, error)

	// GetForUpdate is Get and also locks the profile row until the
	// transaction ends. A concurrent SellerProfileForIssue or
	// GetForUpdate of the same tenant waits for it, so a save reads which
	// document types were issued only after no issue is in flight. It
	// locks nothing when no profile was saved yet, which no issue can
	// run without: ErrNotFound then.
	GetForUpdate(ctx context.Context) (SellerProfile, error)

	// Put creates or replaces the tenant's profile as a whole, except
	// LogoFileID: the query never writes the logo column, so saving the
	// profile never drops the logo (see SellerProfileLogoRepository).
	Put(ctx context.Context, profile SellerProfile) (SellerProfile, error)
}

// VATRegimePeriodRepository persists the VAT regime history of a tenant.
// Every method must run inside a context TenantScope.WithTenant
// produced. Implemented by issue #68 (I2).
type VATRegimePeriodRepository interface {
	// List returns every period, superseded ones included, ordered by
	// ValidFrom, then CreatedAt.
	List(ctx context.Context) ([]VATRegimePeriod, error)

	// Create adds a period. ErrConflict when an effective period with the
	// same ValidFrom exists and is not the one superseded, or when the
	// superseded row is superseded already.
	Create(ctx context.Context, period VATRegimePeriod) (VATRegimePeriod, error)

	// RegimeOn returns the effective period that applies on date, or
	// ErrNotFound when date lies before the first effective period.
	RegimeOn(ctx context.Context, date time.Time) (VATRegimePeriod, error)
}
