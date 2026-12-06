// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// VersionedObjectReader reads one stored version of an object. A reader of
// a files row with an ObjectVersionID reads that version, so a later
// overwrite of the key in a versioned bucket never replaces what the row
// recorded. objectstore.Client and objectstore.Guarded implement it. It is
// an interface of its own because ObjectStore is the year end contract and
// has no version parameter.
type VersionedObjectReader interface {
	// GetVersion opens versionID of key. ErrNotFound when the key or the
	// version does not exist.
	GetVersion(ctx context.Context, key, versionID string) (io.ReadCloser, ObjectInfo, error)
}

// ErrObjectStoreUnavailable is returned by an ObjectStore that refuses a
// call because the bucket is gated: unreachable, without versioning while
// versioning is required, or without object lock while object lock is
// requested. The HTTP layer answers it with 503 object_store_unavailable.
// See docs/concepts/solobill.md, "Receipt storage and GoBD".
var ErrObjectStoreUnavailable = errors.New("object store unavailable")

// ObjectStoreStatus is the result of the last periodic check of the
// bucket. The zero value is "never checked", which gates the file routes.
type ObjectStoreStatus struct {
	// Reachable is true when the last check could talk to the bucket.
	Reachable bool
	// Versioning is true when the bucket reports versioning enabled.
	Versioning bool
	// ObjectLock is true when the bucket reports object lock enabled.
	ObjectLock bool
	// RequireVersioning mirrors S3_REQUIRE_VERSIONING.
	RequireVersioning bool
	// RequireObjectLock mirrors S3_OBJECT_LOCK.
	RequireObjectLock bool
	// CheckedAt is when the check ran, zero when it never ran.
	CheckedAt time.Time
}

// FileRoutesAvailable reports whether the file routes may run: the bucket
// was checked, is reachable, and carries what the configuration requires.
func (s ObjectStoreStatus) FileRoutesAvailable() bool {
	if s.CheckedAt.IsZero() || !s.Reachable {
		return false
	}
	if s.RequireVersioning && !s.Versioning {
		return false
	}
	if s.RequireObjectLock && !s.ObjectLock {
		return false
	}

	return true
}

// GoBDProtectionActive reports whether the store side protection the
// concept requires is in place: reachable, versioned and locked. It is
// independent of the configuration: a bucket without lock is never
// protected, whatever S3_OBJECT_LOCK says.
func (s ObjectStoreStatus) GoBDProtectionActive() bool {
	return !s.CheckedAt.IsZero() && s.Reachable && s.Versioning && s.ObjectLock
}
