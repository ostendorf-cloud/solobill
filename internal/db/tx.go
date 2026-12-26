// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// InTx runs fn in one transaction. It commits when fn returns nil and rolls
// back otherwise. It sets no business, so row-level security hides every row of one.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error { return fn(sqlcgen.New(tx)) })
}

// TxOption changes how a transaction of a business reads.
type TxOption func(*pgx.TxOptions)

// Snapshot reads everything as it was when the transaction started, so that several tables fit
// together. Such a transaction writes nothing.
func Snapshot() TxOption {
	return func(o *pgx.TxOptions) { o.IsoLevel, o.AccessMode = pgx.RepeatableRead, pgx.ReadOnly }
}

// InBusinessTx runs fn in one transaction that sees the rows of one business. It is the only place
// that sets the business. The setting ends with the transaction.
func InBusinessTx(ctx context.Context, pool *pgxpool.Pool, business uuid.UUID, fn func(q *sqlcgen.Queries) error, opts ...TxOption) error {
	var options pgx.TxOptions
	for _, o := range opts {
		o(&options)
	}
	return inTx(ctx, pool, options, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.business_id', $1, true)", business.String()); err != nil {
			return fmt.Errorf("set the business: %w", err)
		}
		return fn(sqlcgen.New(tx))
	})
}

func inTx(ctx context.Context, pool *pgxpool.Pool, options pgx.TxOptions, fn func(tx pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	// After a commit the rollback does nothing. It also runs when fn panics.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// IsNoRows reports whether a query found no row.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
