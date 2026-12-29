// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"database/sql"
	_ "embed" // The grants of the shared accounts.
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/dbwait"
)

// Accounts selects the schema of the shared accounts. The migration and the server use the same.
var Accounts = accounts.PostgresConfig{} //nolint:gochecknoglobals // A constant that Go cannot express as one.

//go:embed accounts_grants.sql
var accountsGrants string

// migrationTurn is the advisory lock around all migrations. Goose and the library each have one of
// their own or none, which does not order the two.
const migrationTurn = 7_301_120_534

// inTurn runs fn while this process holds the lock of the migrations.
func inTurn(ctx context.Context, pool *sql.DB, fn func() error) (err error) {
	conn, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open the connection of the migration lock: %w", err)
	}
	// The lock ends with its connection at the latest.
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationTurn); err != nil {
		return fmt.Errorf("wait for the migration lock: %w", err)
	}
	defer func() {
		_, unlock := conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationTurn)
		err = errors.Join(err, unlock)
	}()
	return fn()
}

func migrateAccounts(ctx context.Context, url string) error {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("open database pool: %w", err)
	}
	defer pool.Close()
	if err := Accounts.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("apply the migrations of the accounts: %w", err)
	}
	return nil
}

func grantAccounts(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, accountsGrants); err != nil {
		return fmt.Errorf("grant the server its rights on the accounts: %w", err)
	}
	return nil
}

// ErrNotImported says that people of an earlier version have no account yet.
var ErrNotImported = errors.New("accounts are not imported yet: stop the server and run `solobill migrate --import-accounts`")

// CheckAccounts checks that the accounts are ready to serve: their tables are there and every person
// has an account, or had one that was deleted.
func CheckAccounts(ctx context.Context, pool *pgxpool.Pool) error {
	waiting, err := sqlcgen.New(pool).CountUnimportedUsers(ctx)
	if err != nil {
		return fmt.Errorf("read the accounts, does `solobill migrate` have to run first: %w", err)
	}
	if waiting > 0 {
		return fmt.Errorf("%d people: %w", waiting, ErrNotImported)
	}
	return nil
}

// Import is what ImportAccounts did.
type Import struct{ Accounts, Identities int64 }

// ImportAccounts gives every person of an earlier version an account with the same id, address,
// identities and times. It imports all of them or nobody: the first doubt ends it before it writes.
// It never merges people by their address. A second run finds nobody left and changes nothing, and a
// person whose account was deleted since does not come back.
func ImportAccounts(ctx context.Context, url string, logger *slog.Logger, opts ...Option) (Import, error) {
	var wait dbwait.Wait
	for _, o := range opts {
		o(&wait)
	}
	pool, err := Connect(ctx, url, WithWait(wait))
	if err != nil {
		return Import{}, err
	}
	defer pool.Close()
	var done Import
	err = inTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		done, err = importAccounts(ctx, tx)
		return err
	})
	if err != nil {
		return Import{}, fmt.Errorf("import the accounts: %w", err)
	}
	logger.InfoContext(ctx, "accounts imported", "accounts", done.Accounts, "identities", done.Identities)
	return done, nil
}

func importAccounts(ctx context.Context, tx pgx.Tx) (Import, error) {
	// A server that still runs could write after the import.
	var connected int64
	err := tx.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND usename = 'solobill_app'").Scan(&connected)
	if err != nil {
		return Import{}, fmt.Errorf("look for a running server: %w", err)
	}
	if connected > 0 {
		return Import{}, fmt.Errorf("the server still holds %d connections: stop it first", connected)
	}
	q := sqlcgen.New(tx)
	if err := q.LockLegacyAccounts(ctx); err != nil {
		return Import{}, fmt.Errorf("lock the accounts: %w", err)
	}
	people, err := q.UnimportedUsers(ctx)
	if err != nil {
		return Import{}, fmt.Errorf("read the people: %w", err)
	}
	if len(people) == 0 {
		return Import{}, nil
	}
	ids, keys, identities, err := checkPeople(ctx, q, people)
	if err != nil {
		return Import{}, err
	}
	var done Import
	if done.Accounts, err = q.ImportAccounts(ctx, sqlcgen.ImportAccountsParams{UserIds: ids, EmailKeys: keys}); err != nil {
		return Import{}, fmt.Errorf("write the accounts: %w", err)
	}
	if done.Identities, err = q.ImportIdentities(ctx, ids); err != nil {
		return Import{}, fmt.Errorf("write the identities: %w", err)
	}
	differences, err := q.CountImportDifferences(ctx, ids)
	if err != nil {
		return Import{}, fmt.Errorf("compare the accounts: %w", err)
	}
	if done.Accounts != int64(len(ids)) || done.Identities != identities || differences != 0 {
		return Import{}, fmt.Errorf("%d of %d accounts and %d of %d identities arrived, with %d differences",
			done.Accounts, len(ids), done.Identities, identities, differences)
	}
	return done, nil
}

// checkPeople looks for everything that would make the import ambiguous. The error names the ids and
// no address.
func checkPeople(ctx context.Context, q *sqlcgen.Queries, people []sqlcgen.UnimportedUsersRow) (ids []uuid.UUID, keys []string, identities int64, err error) {
	var orphans, invalid []uuid.UUID
	owners := map[string][]uuid.UUID{}
	for _, p := range people {
		key := strings.ToLower(strings.TrimSpace(p.Email))
		if p.Identities == 0 {
			orphans = append(orphans, p.ID)
		}
		if !validAddress(p.Email) {
			invalid = append(invalid, p.ID)
		}
		owners[key] = append(owners[key], p.ID)
		ids, keys, identities = append(ids, p.ID), append(keys, key), identities+p.Identities
	}
	taken, err := q.TakenEmailKeys(ctx, keys)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("look for addresses in use: %w", err)
	}
	linked, err := q.TakenIdentities(ctx, ids)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("look for identities in use: %w", err)
	}
	var duplicates, conflicts []uuid.UUID
	for _, p := range people {
		if key := strings.ToLower(strings.TrimSpace(p.Email)); len(owners[key]) > 1 {
			duplicates = append(duplicates, p.ID)
		}
	}
	for _, key := range taken {
		conflicts = append(conflicts, owners[key]...)
	}
	var found []error
	for _, f := range []struct {
		what string
		ids  []uuid.UUID
	}{
		{"without an identity of the provider", orphans},
		{"with an empty or invalid address", invalid},
		{"who share an address with another person", duplicates},
		{"whose address belongs to another account", conflicts},
		{"whose identity belongs to another account", linked},
	} {
		if len(f.ids) > 0 {
			found = append(found, fmt.Errorf("%d people %s: %v", len(f.ids), f.what, f.ids))
		}
	}
	return ids, keys, identities, errors.Join(found...)
}

// validAddress is the rule of accounts-go for an address, which must also have no space around it.
func validAddress(email string) bool {
	for _, r := range email {
		if r == 0 || (r > unicode.MaxASCII && unicode.ToLower(r) <= unicode.MaxASCII) {
			return false
		}
	}
	parsed, err := mail.ParseAddress(email)
	at := strings.LastIndex(email, "@")
	return err == nil && parsed.Address == email && len(email) <= 254 && at > 0 && strings.Contains(email[at:], ".")
}
