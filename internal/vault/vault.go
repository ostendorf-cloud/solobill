// SPDX-License-Identifier: Elastic-2.0

// Package vault holds the files of the businesses: the object in the file store and its row. A file
// is added and read, never changed and never removed.
package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The purposes of a file.
const (
	PurposeReceipt = "receipt"
	PurposeLogo    = "logo"
)

const maxName = 255

// File is the row of a stored file.
type File struct {
	ID      uuid.UUID
	Purpose string
	// Key and Version find the object. Version is empty for a folder.
	Key, Version string
	SHA256       []byte
	Size         int64
	ContentType  string
	// Name is the name the file had when it was uploaded. It is data only.
	Name                   string
	Lock                   string
	RetainUntil, CreatedAt time.Time
}

// FromRow turns the row of a query into a File.
func FromRow(r sqlcgen.GetFileRow) File {
	return File{
		ID: r.ID, Purpose: r.Purpose, Key: r.ObjectKey, Version: r.ObjectVersion, SHA256: r.Sha256, Size: r.SizeBytes,
		ContentType: r.ContentType, Name: r.OriginalName, Lock: r.LockMode, RetainUntil: r.RetainUntil, CreatedAt: r.CreatedAt,
	}
}

// Vault adds and reads files.
type Vault struct {
	Pool    *pgxpool.Pool
	Monitor *filestore.Monitor
	Logger  *slog.Logger
	Now     func() time.Time
}

func unavailable() error {
	return problem.New(http.StatusServiceUnavailable, problem.FileStoreDown, "Files cannot be stored or read right now")
}

// Ready refuses with the answer of an unavailable store unless the store is ready.
func (v *Vault) Ready(ctx context.Context) error {
	if v.Monitor.State(ctx) != filestore.Ready {
		return unavailable()
	}
	return nil
}

// Allowed checks that the user has at least the role need and that the store is ready, in this
// order: a person who does not belong to the business learns nothing.
func (v *Vault) Allowed(ctx context.Context, businessID, user uuid.UUID, need business.Role) error {
	check := business.Allow(businessID, user, need)
	if err := db.InBusinessTx(ctx, v.Pool, businessID, func(q *sqlcgen.Queries) error { return check(ctx, q) }); err != nil {
		return err
	}
	return v.Ready(ctx)
}

// CleanName keeps the base name of what a client sends: no folders, no control or bidi characters,
// at most 255 characters.
func CleanName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxName {
		name = string([]rune(name)[:maxName])
	}
	return name
}

// Upload is a file a person adds.
type Upload struct {
	Purpose, Name, ContentType string
	Content                    []byte
}

// Add stores the object, outside a transaction, and then its row. record runs in the transaction of
// the row, for the event of the upload and what goes with it. When the row cannot be written, the
// object stays in the store, which nothing can remove it from: its key is logged.
func (v *Vault) Add(ctx context.Context, businessID, user uuid.UUID, need business.Role, up Upload,
	record func(q *sqlcgen.Queries, f File) error,
) (File, error) {
	if err := v.Allowed(ctx, businessID, user, need); err != nil {
		return File{}, err
	}
	// A client that goes away must not leave the question open whether the file is stored.
	ctx = context.WithoutCancel(ctx)
	f, err := v.Put(ctx, businessID, up)
	if err != nil {
		return File{}, err
	}
	check := business.Allow(businessID, user, need)
	err = db.InBusinessTx(ctx, v.Pool, businessID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); db.IsNoRows(err) {
			return business.Allow(businessID, user, need)(ctx, q)
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		if err := check(ctx, q); err != nil {
			return err
		}
		if f, err = Insert(ctx, q, businessID, user, f); err != nil {
			return err
		}
		return record(q, f)
	})
	if err != nil {
		v.Logger.WarnContext(ctx, "an object without a row stays in the file store", "object_key", f.Key)
		return File{}, err
	}
	return f, nil
}

// Describe is the row a file will have, before its object is stored.
func (v *Vault) Describe(businessID uuid.UUID, up Upload) (File, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return File{}, fmt.Errorf("make an id: %w", err)
	}
	sum := sha256.Sum256(up.Content)
	return File{
		ID: id, Purpose: up.Purpose, Key: businessID.String() + "/" + id.String(), SHA256: sum[:], Size: int64(len(up.Content)),
		ContentType: up.ContentType, Name: CleanName(up.Name), Lock: string(filestore.LockNone),
		RetainUntil: filestore.RetainUntil(v.Now()),
	}, nil
}

// Store stores the object of a described file and returns it with what the store confirmed. The
// caller has checked the role and the state of the store.
func (v *Vault) Store(ctx context.Context, f File, content []byte) (File, error) {
	stored, err := v.Monitor.Store().Put(ctx, filestore.Object{
		Key: f.Key, Body: content, ContentType: f.ContentType, SHA256: f.SHA256, RetainUntil: f.RetainUntil,
	})
	if err != nil {
		v.Logger.ErrorContext(ctx, "upload failed, the store may hold an object without a row", "object_key", f.Key, "error", err)
		return File{}, unavailable()
	}
	f.Version, f.Lock = stored.Version, string(stored.Lock)
	return f, nil
}

// Put describes a file and stores its object. Its row is written with Insert.
func (v *Vault) Put(ctx context.Context, businessID uuid.UUID, up Upload) (File, error) {
	f, err := v.Describe(businessID, up)
	if err != nil {
		return File{}, err
	}
	return v.Store(ctx, f, up.Content)
}

// Insert writes the row of a file inside a transaction of the business, and returns it with the
// time it was written.
func Insert(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, f File) (File, error) {
	var err error
	f.CreatedAt, err = q.InsertFile(ctx, sqlcgen.InsertFileParams{
		ID: f.ID, BusinessID: businessID, Purpose: f.Purpose, ObjectKey: f.Key, ObjectVersion: f.Version, Sha256: f.SHA256,
		SizeBytes: f.Size, ContentType: f.ContentType, OriginalName: f.Name, LockMode: f.Lock, RetainUntil: f.RetainUntil,
		UploadedBy: user,
	})
	if err != nil {
		return f, fmt.Errorf("store the row of the file: %w", err)
	}
	return f, nil
}

// ErrChanged is a stored file whose bytes are no longer those that were uploaded.
var ErrChanged = errors.New("the stored file does not match its size and hash")

// Read returns the whole file, and only when its size and hash are those of the row.
func (v *Vault) Read(ctx context.Context, f File) ([]byte, error) {
	if err := v.Ready(ctx); err != nil {
		return nil, err
	}
	content, err := v.Monitor.Store().Get(ctx, f.Key, f.Version)
	if errors.Is(err, filestore.ErrNotFound) {
		return nil, fmt.Errorf("file %s: %w", f.ID, err)
	}
	if err != nil {
		v.Logger.ErrorContext(ctx, "the file store cannot be read", "file_id", f.ID, "error", err)
		return nil, unavailable()
	}
	if err := Verify(f, content.Body); err != nil {
		return nil, fmt.Errorf("file %s: %w", f.ID, err)
	}
	return content.Body, nil
}

// Verify compares the bytes with the row.
func Verify(f File, content []byte) error {
	sum := sha256.Sum256(content)
	if int64(len(content)) != f.Size || !bytes.Equal(sum[:], f.SHA256) {
		return ErrChanged
	}
	return nil
}

// Logo returns the bytes of the logo a payload names by its hash.
func (v *Vault) Logo(ctx context.Context, businessID uuid.UUID, hash string) ([]byte, error) {
	sum, err := hex.DecodeString(hash)
	if err != nil {
		return nil, fmt.Errorf("read the hash of the logo: %w", err)
	}
	var f File
	err = db.InBusinessTx(ctx, v.Pool, businessID, func(q *sqlcgen.Queries) error {
		r, err := q.GetLogoByHash(ctx, sqlcgen.GetLogoByHashParams{BusinessID: businessID, Sha256: sum})
		if err != nil {
			return fmt.Errorf("find the logo: %w", err)
		}
		f = FromRow(sqlcgen.GetFileRow(r))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return v.Read(ctx, f)
}
