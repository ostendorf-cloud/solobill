// SPDX-License-Identifier: Elastic-2.0

package filestore

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// The time of one call of the store.
const (
	transferTimeout = 60 * time.Second
	checkTimeout    = 10 * time.Second
	// A store of several servers copies a new object to the others with a delay, and the next request
	// may reach one that does not have it yet.
	settleTimeout  = 15 * time.Second
	settleInterval = 50 * time.Millisecond
)

// S3Options name a bucket with versioning and object lock.
type S3Options struct {
	// Endpoint is the address of the store, for example "https://s3.example.com".
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     secret.String
	// Mode is LockGovernance or LockCompliance.
	Mode Lock
}

// S3 keeps files in a bucket, each one locked until its date.
type S3 struct {
	client *minio.Client
	bucket string
	mode   Lock
}

var _ Store = (*S3)(nil)

// NewS3 makes the client. It does not call the store.
func NewS3(o S3Options) (*S3, error) {
	u, err := url.Parse(o.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("the endpoint of the file store is no address")
	}
	if o.Mode != LockGovernance && o.Mode != LockCompliance {
		return nil, fmt.Errorf("the lock mode %q is unknown", o.Mode)
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(o.AccessKey.Reveal(), o.SecretKey.Reveal(), ""),
		Secure: u.Scheme == "https",
		Region: o.Region,
		// Path style works with every store, also with one that has no name per bucket.
		BucketLookup: minio.BucketLookupPath,
		MaxRetries:   1,
		// The client asks for it before it sends a checksum header.
		TrailingHeaders: true,
	})
	if err != nil {
		return nil, fmt.Errorf("make the client of the file store: %w", err)
	}
	return &S3{client: client, bucket: o.Bucket, mode: o.Mode}, nil
}

// Lock implements Store.
func (s *S3) Lock() Lock { return s.mode }

func (s *S3) retention() minio.RetentionMode {
	if s.mode == LockCompliance {
		return minio.Compliance
	}
	return minio.Governance
}

// Put implements Store: one request with the checksum and the lock, then the lock is read back. A
// store that drops a header it does not know would otherwise leave a file unlocked unnoticed.
func (s *S3) Put(ctx context.Context, o Object) (Stored, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	info, err := s.client.PutObject(ctx, s.bucket, o.Key, bytes.NewReader(o.Body), int64(len(o.Body)), minio.PutObjectOptions{
		ContentType:      o.ContentType,
		Mode:             s.retention(),
		RetainUntilDate:  o.RetainUntil,
		DisableMultipart: true,
		// The checksum header covers the body, so the body is not signed a second time.
		DisableContentSha256: true,
		UserMetadata:         map[string]string{"x-amz-checksum-sha256": base64.StdEncoding.EncodeToString(o.SHA256)},
	})
	if err != nil {
		return Stored{}, fmt.Errorf("upload to the file store: %w", err)
	}
	if info.VersionID == "" || info.VersionID == "null" {
		return Stored{}, errors.New("the file store gave no version: is versioning on?")
	}
	if err := s.confirmLock(ctx, o.Key, info.VersionID, s.retention(), o.RetainUntil); err != nil {
		return Stored{}, err
	}
	return Stored{Version: info.VersionID, Lock: s.mode}, nil
}

// confirmLock reads the lock of a version back. It waits for a version the store does not show yet.
func (s *S3) confirmLock(ctx context.Context, key, version string, want minio.RetentionMode, atLeast time.Time) error {
	mode, until, err := s.client.GetObjectRetention(ctx, s.bucket, key, version)
	end := time.Now().Add(settleTimeout)
	for wait := settleInterval; versionMissing(err) && time.Now().Before(end); wait = min(2*wait, time.Second) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("read the lock back: %w", ctx.Err())
		case <-time.After(wait):
		}
		mode, until, err = s.client.GetObjectRetention(ctx, s.bucket, key, version)
	}
	if err != nil {
		return fmt.Errorf("read the lock back: %w", err)
	}
	if mode == nil || *mode != want || until == nil || until.Before(atLeast) {
		return errors.New("the file store did not confirm the lock")
	}
	return nil
}

// versionMissing reports whether the store answered that it does not know the object or its version.
func versionMissing(err error) bool {
	switch minio.ToErrorResponse(err).Code {
	case minio.NoSuchKey, minio.NoSuchVersion:
		return true
	}
	return false
}

// Retain implements Store. It does not ask to bypass governance, so the store refuses whatever
// would weaken a lock.
func (s *S3) Retain(ctx context.Context, key, version string, lock Lock, until time.Time) (bool, error) {
	if version == "" {
		return false, errors.New("a lock needs a version")
	}
	if lock != LockGovernance && lock != LockCompliance {
		return false, fmt.Errorf("the lock mode %q is unknown", lock)
	}
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	mode, date, err := s.client.GetObjectRetention(ctx, s.bucket, key, version)
	switch {
	case minio.ToErrorResponse(err).Code == "NoSuchObjectLockConfiguration":
		mode, date = nil, nil
	case err != nil:
		return false, fmt.Errorf("read the lock: %w", err)
	case mode == nil || *mode == "":
		mode, date = nil, nil
	}
	want := minio.Governance
	if lock == LockCompliance || (mode != nil && *mode == minio.Compliance) {
		want = minio.Compliance
	}
	end := until
	if date != nil && date.After(end) {
		end = *date
	}
	if mode != nil && *mode == want && date != nil && !date.Before(end) {
		return false, nil
	}
	end = end.UTC()
	err = s.client.PutObjectRetention(ctx, s.bucket, key, minio.PutObjectRetentionOptions{
		VersionID: version, Mode: &want, RetainUntilDate: &end,
	})
	if err != nil {
		return false, fmt.Errorf("lock the file: %w", err)
	}
	if err := s.confirmLock(ctx, key, version, want, end); err != nil {
		return false, err
	}
	return true, nil
}

// Get implements Store.
func (s *S3) Get(ctx context.Context, key, version string) (Content, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	content, err := s.read(ctx, key, version)
	if err == nil {
		content.Version = version
		return content, nil
	}
	if version == "" || !mayBeGone(err) {
		return Content{}, readError(err)
	}
	// A copy of a bucket has version IDs of its own.
	latest, latestErr := s.read(ctx, key, "")
	switch {
	case latestErr == nil:
		return latest, nil
	case mayBeGone(latestErr) && (errors.Is(readError(err), ErrNotFound) || errors.Is(readError(latestErr), ErrNotFound)):
		return Content{}, ErrNotFound
	}
	return Content{}, readError(latestErr)
}

// read reads one version of a key, or the latest one when version is empty. Its error is the one of
// the client.
func (s *S3) read(ctx context.Context, key, version string) (Content, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{VersionID: version})
	if err != nil {
		return Content{}, err
	}
	defer func() { _ = object.Close() }()
	data, err := io.ReadAll(io.LimitReader(object, maxStoredSize+1))
	if err != nil {
		return Content{}, err
	}
	// The headers of the response that carried the body: no second request goes out.
	info, err := object.Stat()
	if err != nil {
		return Content{}, err
	}
	return Content{Body: data, Version: info.VersionID}, nil
}

// mayBeGone reports whether a failed read can mean that the version is not there. A store may
// answer 403 for something missing when the user may not list the bucket, and 400 for a version ID
// in the format of another provider.
func mayBeGone(err error) bool {
	switch minio.ToErrorResponse(err).StatusCode {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound:
		return true
	}
	return false
}

func readError(err error) error {
	if versionMissing(err) {
		return ErrNotFound
	}
	return fmt.Errorf("read from the file store: %w", err)
}

// Check implements Store.
func (s *S3) Check(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	versioning, err := s.client.GetBucketVersioning(ctx, s.bucket)
	if err != nil {
		return Unreachable
	}
	if !versioning.Enabled() {
		return NoVersioning
	}
	enabled, _, _, _, err := s.client.GetObjectLockConfig(ctx, s.bucket)
	switch {
	case minio.ToErrorResponse(err).Code == "ObjectLockConfigurationNotFoundError":
		return NoObjectLock
	case err != nil:
		return Unreachable
	case enabled != "Enabled":
		return NoObjectLock
	}
	return Ready
}
