// SPDX-License-Identifier: Elastic-2.0

package filestore

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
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
	mode, until, err := s.client.GetObjectRetention(ctx, s.bucket, o.Key, info.VersionID)
	if err != nil {
		return Stored{}, fmt.Errorf("read the lock back: %w", err)
	}
	if mode == nil || *mode != s.retention() || until == nil || until.Before(o.RetainUntil) {
		return Stored{}, errors.New("the file store did not confirm the lock")
	}
	return Stored{Version: info.VersionID, Lock: s.mode}, nil
}

// Get implements Store.
func (s *S3) Get(ctx context.Context, key, version string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{VersionID: version})
	if err != nil {
		return nil, readError(err)
	}
	defer func() { _ = object.Close() }()
	data, err := io.ReadAll(io.LimitReader(object, MaxSize+1))
	if err != nil {
		return nil, readError(err)
	}
	return data, nil
}

func readError(err error) error {
	switch minio.ToErrorResponse(err).Code {
	case minio.NoSuchKey, minio.NoSuchVersion:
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
