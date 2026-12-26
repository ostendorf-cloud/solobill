// SPDX-License-Identifier: Elastic-2.0

package vault

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
)

// verifyPage is how many rows one transaction reads.
const verifyPage = 500

// Report counts the files that were read again.
type Report struct{ Files, Bad int }

// VerifyAll reads the recorded version of every file that the database knows and compares its size
// and hash. It logs one line for each bad file, without its name. It does not look for objects
// without a row.
func VerifyAll(ctx context.Context, pool *pgxpool.Pool, store filestore.Store, logger *slog.Logger) (Report, error) {
	var report Report
	var businesses []uuid.UUID
	err := db.InTx(ctx, pool, func(q *sqlcgen.Queries) error {
		var err error
		businesses, err = q.BusinessesWithFiles(ctx)
		return err
	})
	if err != nil {
		return report, fmt.Errorf("list the businesses with files: %w", err)
	}
	for _, businessID := range businesses {
		if err := verifyBusiness(ctx, pool, store, logger, businessID, &report); err != nil {
			return report, err
		}
	}
	return report, nil
}

func verifyBusiness(ctx context.Context, pool *pgxpool.Pool, store filestore.Store, logger *slog.Logger,
	businessID uuid.UUID, report *Report,
) error {
	after := uuid.Nil
	for {
		var rows []sqlcgen.ListFilesToVerifyRow
		err := db.InBusinessTx(ctx, pool, businessID, func(q *sqlcgen.Queries) error {
			var err error
			rows, err = q.ListFilesToVerify(ctx, sqlcgen.ListFilesToVerifyParams{BusinessID: businessID, After: after, MaxRows: verifyPage})
			return err
		})
		if err != nil {
			return fmt.Errorf("list the files of business %s: %w", businessID, err)
		}
		if len(rows) == 0 {
			return nil
		}
		// The files are read outside the transaction: that takes long.
		for _, r := range rows {
			after = r.ID
			bad := ""
			content, err := store.Get(ctx, r.ObjectKey, r.ObjectVersion)
			switch {
			case ctx.Err() != nil:
				return fmt.Errorf("verify the files: %w", ctx.Err())
			case errors.Is(err, filestore.ErrNotFound):
				bad = BadMissing
			case err != nil:
				bad = BadUnreadable
			case Verify(File{Size: r.SizeBytes, SHA256: r.Sha256}, content) != nil:
				bad = BadChanged
			}
			report.Files++
			if bad != "" {
				report.Bad++
				logger.ErrorContext(ctx, "bad file", "business_id", businessID, "file_id", r.ID, "problem", bad)
			}
		}
	}
}
