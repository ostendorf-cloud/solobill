// SPDX-License-Identifier: Elastic-2.0

// Package db opens the connection pool of PostgreSQL and applies the migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/ostendorf-cloud/solobill/internal/dbwait"
)

// The directory holds the SQL files. A new one is named YYYYMMDDHHMMSS_name.sql,
// with the time in UTC. Existing files keep their names.
//
//go:embed migrations
var migrationFiles embed.FS

// Option changes how Connect and Migrate reach the database.
type Option func(*dbwait.Wait)

// WithWait makes Connect and Migrate retry the first ping.
func WithWait(w dbwait.Wait) Option { return func(o *dbwait.Wait) { *o = w } }

// Connect opens a pool and checks that the database answers. The URL is a
// secret. pgx hides the password in its errors.
func Connect(ctx context.Context, url string, opts ...Option) (*pgxpool.Pool, error) {
	var wait dbwait.Wait
	for _, o := range opts {
		o(&wait)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	if err := dbwait.For(ctx, pool.Ping, wait); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Migrate applies every migration that is not applied yet, then those of the shared
// accounts, and grants the role of the server what it needs of them. Two processes that migrate at once take turns
// through an advisory lock.
func Migrate(ctx context.Context, url string, logger *slog.Logger, opts ...Option) error {
	var wait dbwait.Wait
	for _, o := range opts {
		o(&wait)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse database URL: %w", err)
	}
	conn := sql.OpenDB(stdlib.GetConnector(*cfg.ConnConfig))
	defer func() { _ = conn.Close() }()

	if err := dbwait.For(ctx, conn.PingContext, wait); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	return inTurn(ctx, conn, func() error {
		if err := applyMigrations(ctx, conn, files, logger); err != nil {
			return err
		}
		if err := migrateAccounts(ctx, url); err != nil {
			return err
		}
		return grantAccounts(ctx, conn)
	})
}

// applyMigrations applies every migration in files that conn does not have yet.
func applyMigrations(ctx context.Context, conn *sql.DB, files fs.FS, logger *slog.Logger) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("create migration lock: %w", err)
	}
	// Branches merge in another order than their versions, so a database can
	// have a higher version than a migration that is new to it.
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files, goose.WithSessionLocker(locker),
		goose.WithAllowOutofOrder(true))
	if errors.Is(err, goose.ErrNoMigrations) {
		logger.InfoContext(ctx, "migrations done", "applied", 0)
		return nil
	}
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		logger.InfoContext(ctx, "migration applied", "version", r.Source.Version, "file", r.Source.Path,
			"duration_ms", r.Duration.Milliseconds())
	}
	logger.InfoContext(ctx, "migrations done", "applied", len(results))
	return nil
}

// CheckAppRole checks that the role of the server is bound by row-level security: it is no
// superuser, does not bypass the policies and owns no table.
func CheckAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	var role string
	var super, bypass, owns bool
	err := pool.QueryRow(ctx, `
SELECT r.rolname, r.rolsuper, r.rolbypassrls,
       EXISTS (SELECT FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
               AND pg_has_role(r.oid, c.relowner, 'MEMBER'))
FROM pg_roles r
WHERE r.rolname = current_user`).Scan(&role, &super, &bypass, &owns)
	if err != nil {
		return fmt.Errorf("read the role of the database URL: %w", err)
	}
	const use = ": use the role solobill_app"
	switch {
	case super:
		return fmt.Errorf("the role %q is a superuser%s", role, use)
	case bypass:
		return fmt.Errorf("the role %q has BYPASSRLS, so row-level security does not bind it%s", role, use)
	case owns:
		return fmt.Errorf("the role %q owns tables or belongs to their owner%s", role, use)
	}
	return nil
}

// MigrateDown rolls back to the given version. It is for tests of the down sections.
func MigrateDown(ctx context.Context, url string, version int64) error {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse database URL: %w", err)
	}
	conn := sql.OpenDB(stdlib.GetConnector(*cfg.ConnConfig))
	defer func() { _ = conn.Close() }()
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}
	if _, err := provider.DownTo(ctx, version); err != nil {
		return fmt.Errorf("roll back the migrations: %w", err)
	}
	return nil
}
