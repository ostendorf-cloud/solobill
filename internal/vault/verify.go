// SPDX-License-Identifier: Elastic-2.0

package vault

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
)

// What is wrong with a bad file.
const (
	BadChanged    = "changed"
	BadMissing    = "missing"
	BadUnreadable = "unreadable"
	BadNotLocked  = "not_locked"
)

// verifyPage is how many rows one transaction reads.
const verifyPage = 500

// Report counts the files that were read again. Restored are the good ones that were read from
// another version than the recorded one.
type Report struct{ Files, Bad, Restored int }

// LockReport counts the files that LockAll looked at, and those it newly locked.
type LockReport struct{ Files, Locked, Bad int }

// goodFile is called for a file whose size and hash match, with the version that was read.
type goodFile func(row sqlcgen.ListFilesToVerifyRow, version string) error

// VerifyAll reads every file that the database knows and compares its size and hash. It logs one
// line for each bad file, without its name. It does not look for objects without a row.
func VerifyAll(ctx context.Context, pool *pgxpool.Pool, store filestore.Store, logger *slog.Logger) (Report, error) {
	restored := 0
	files, bad, err := readAll(ctx, pool, store, logger, func(r sqlcgen.ListFilesToVerifyRow, version string) error {
		if r.ObjectVersion != "" && version != r.ObjectVersion {
			restored++
		}
		return nil
	})
	return Report{Files: files, Bad: bad, Restored: restored}, err
}

// LockAll reads every file as VerifyAll does and locks each good one again as its row says. A file
// whose row has no lock, or whose date is not after now, is left alone. A lock that fails counts the
// file as bad.
func LockAll(ctx context.Context, pool *pgxpool.Pool, store filestore.Store, logger *slog.Logger, now time.Time,
) (LockReport, error) {
	locked := 0
	files, bad, err := readAll(ctx, pool, store, logger, func(r sqlcgen.ListFilesToVerifyRow, version string) error {
		lock := filestore.Lock(r.LockMode)
		if lock == filestore.LockNone || !r.RetainUntil.After(now) {
			return nil
		}
		changed, err := store.Retain(ctx, r.ObjectKey, version, lock, r.RetainUntil)
		if changed {
			locked++
		}
		return err
	})
	return LockReport{Files: files, Locked: locked, Bad: bad}, err
}

// readAll reads the files of every business, calls good for each one whose size and hash match and
// logs the others. An error of good is a file that is not locked.
func readAll(ctx context.Context, pool *pgxpool.Pool, store filestore.Store, logger *slog.Logger, good goodFile,
) (files, bad int, err error) {
	var businesses []uuid.UUID
	err = db.InTx(ctx, pool, func(q *sqlcgen.Queries) error {
		var err error
		businesses, err = q.BusinessesWithFiles(ctx)
		return err
	})
	if err != nil {
		return 0, 0, fmt.Errorf("list the businesses with files: %w", err)
	}
	for _, businessID := range businesses {
		after := uuid.Nil
		for {
			var rows []sqlcgen.ListFilesToVerifyRow
			err := db.InBusinessTx(ctx, pool, businessID, func(q *sqlcgen.Queries) error {
				var err error
				rows, err = q.ListFilesToVerify(ctx, sqlcgen.ListFilesToVerifyParams{BusinessID: businessID, After: after, MaxRows: verifyPage})
				return err
			})
			if err != nil {
				return files, bad, fmt.Errorf("list the files of business %s: %w", businessID, err)
			}
			if len(rows) == 0 {
				break
			}
			// The files are read outside the transaction: that takes long.
			for _, r := range rows {
				after = r.ID
				problem, cause := readOne(ctx, store, r, good)
				if ctx.Err() != nil {
					return files, bad, fmt.Errorf("read the files: %w", ctx.Err())
				}
				files++
				if problem == "" {
					continue
				}
				bad++
				attrs := []any{"business_id", businessID, "file_id", r.ID, "problem", problem}
				if cause != nil {
					attrs = append(attrs, "error", cause)
				}
				logger.ErrorContext(ctx, "bad file", attrs...)
			}
		}
	}
	return files, bad, nil
}

// readOne returns what is wrong with one file, empty for nothing. cause is set for a failed lock.
func readOne(ctx context.Context, store filestore.Store, r sqlcgen.ListFilesToVerifyRow, good goodFile) (problem string, cause error) {
	content, err := store.Get(ctx, r.ObjectKey, r.ObjectVersion)
	switch {
	case errors.Is(err, filestore.ErrNotFound):
		return BadMissing, nil
	case err != nil:
		return BadUnreadable, nil
	case Verify(File{Size: r.SizeBytes, SHA256: r.Sha256}, content.Body) != nil:
		return BadChanged, nil
	}
	if err := good(r, content.Version); err != nil {
		return BadNotLocked, err
	}
	return "", nil
}
