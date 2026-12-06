// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package pgstore keeps govue's optin records in the site's own Postgres
// database: one table, waitlist_entries (db/site-migrations), read and
// written through sqlc code (sqlcgen). It implements optin.Store.
//
// optin holds every rule and the store keeps each method atomic. Update
// runs in one transaction: it locks the row of the key, hands it to the
// caller's function and writes the result. A row that does not exist yet
// cannot be locked, so two first writes of one key can both reach the
// insert. The loser fails with a unique violation, and Update then runs
// the whole transaction again, function included, a bounded number of
// times. Nothing that reaches an error text, and so the log, is an address
// or a token: a database error is reduced to its SQLSTATE and constraint.
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/govue/optin"

	"github.com/ostendorf-cloud/solobill/internal/siteapi/pgstore/sqlcgen"
)

// maxAttempts bounds how often Update runs its transaction again after a
// conflict with a concurrent writer of the same key.
const maxAttempts = 5

// SQLSTATE codes of a conflict that a second run of the transaction
// resolves: a unique violation, a serialization failure and a deadlock.
const (
	codeUniqueViolation      = "23505"
	codeSerializationFailure = "40001"
	codeDeadlockDetected     = "40P01"
)

// ErrTooManyConflicts is returned by Update when every attempt lost against
// a concurrent writer of the same key.
var ErrTooManyConflicts = errors.New("pgstore: too many concurrent writers")

// Store is the Postgres implementation of optin.Store.
type Store struct {
	pool *pgxpool.Pool
	q    *sqlcgen.Queries
}

var _ optin.Store = (*Store)(nil)

// Open opens a pool to the site database and checks it with a ping. User and
// password are set on the parsed config, never joined into one string, so no
// error text can echo the connection string with the secret in it. The site
// binary opens its own pool instead of importing the app's storage package,
// so it links none of the app's code.
func Open(ctx context.Context, databaseURL, user, password string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("pgstore: parse database url")
	}
	cfg.ConnConfig.User = user
	cfg.ConnConfig.Password = password

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("pgstore: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("pgstore: ping: %w", err)
	}

	return pool, nil
}

// New returns a Store over an open pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, q: sqlcgen.New(pool)}
}

// Get returns the record of key, or optin.ErrNotFound.
func (s *Store) Get(ctx context.Context, key optin.Key) (optin.Entry, error) {
	row, err := s.q.GetWaitlistEntry(ctx, key[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return optin.Entry{}, optin.ErrNotFound
	}
	if err != nil {
		return optin.Entry{}, storeError("get", err)
	}

	return fromRow(row)
}

// Update loads the record of key (State none when there is none), calls fn
// and writes the result in one transaction. An error from fn is returned
// unchanged and writes nothing.
func (s *Store) Update(ctx context.Context, key optin.Key, fn func(*optin.Entry) error) error {
	return retry(ctx, maxAttempts, func() error {
		return s.updateOnce(ctx, key, fn)
	})
}

func (s *Store) updateOnce(ctx context.Context, key optin.Key, fn func(*optin.Entry) error) (err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return storeError("begin", err)
	}
	defer func() {
		// A committed transaction answers ErrTxClosed, which is fine. Any
		// other rollback failure must not hide the error being returned.
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) && err == nil {
			err = storeError("rollback", rbErr)
		}
	}()

	q := s.q.WithTx(tx)

	exists := true
	entry := optin.Entry{Key: key}
	row, err := q.LockWaitlistEntry(ctx, key[:])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		exists = false
	case err != nil:
		return storeError("lock", err)
	default:
		if entry, err = fromRow(row); err != nil {
			return err
		}
	}

	if err := fn(&entry); err != nil {
		return err
	}
	entry.Key = key

	switch {
	case entry.State == optin.StateNone:
		if exists {
			if err := q.DeleteWaitlistEntry(ctx, key[:]); err != nil {
				return storeError("delete", err)
			}
		}
	case exists:
		p, err := toParams(entry)
		if err != nil {
			return err
		}
		if err := q.UpdateWaitlistEntry(ctx, sqlcgen.UpdateWaitlistEntryParams(p)); err != nil {
			return storeError("update", err)
		}
	default:
		p, err := toParams(entry)
		if err != nil {
			return err
		}
		if err := q.InsertWaitlistEntry(ctx, p); err != nil {
			return storeError("insert", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return storeError("commit", err)
	}

	return nil
}

// FindByConfirmHash returns the key of the pending record that holds h, or
// optin.ErrNotFound.
func (s *Store) FindByConfirmHash(ctx context.Context, h optin.TokenHash) (optin.Key, error) {
	raw, err := s.q.FindWaitlistKeyByConfirmHash(ctx, h[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return optin.Key{}, optin.ErrNotFound
	}
	if err != nil {
		return optin.Key{}, storeError("find by confirm hash", err)
	}

	var key optin.Key
	if len(raw) != len(key) {
		return optin.Key{}, errors.New("pgstore: stored key has the wrong length")
	}
	copy(key[:], raw)

	return key, nil
}

// DeleteUnconfirmedBefore deletes the pending records created at or before
// cutoff and the send counters that are as old and whose last mail left at
// or before lastSentCutoff.
func (s *Store) DeleteUnconfirmedBefore(ctx context.Context, cutoff, lastSentCutoff time.Time) (int, error) {
	n, err := s.q.DeleteUnconfirmedWaitlistEntries(ctx, sqlcgen.DeleteUnconfirmedWaitlistEntriesParams{
		CreatedCutoff:  timestamptz(cutoff),
		LastSentCutoff: timestamptz(lastSentCutoff),
	})
	if err != nil {
		return 0, storeError("delete unconfirmed", err)
	}

	return int(n), nil
}

// DeleteConfirmedBefore deletes the confirmed records confirmed at or
// before cutoff.
func (s *Store) DeleteConfirmedBefore(ctx context.Context, cutoff time.Time) (int, error) {
	n, err := s.q.DeleteConfirmedWaitlistEntries(ctx, timestamptz(cutoff))
	if err != nil {
		return 0, storeError("delete confirmed", err)
	}

	return int(n), nil
}

// EachConfirmed calls fn for every confirmed record, oldest confirmation
// first. It reads them all before the first call, so no transaction or
// connection is held while fn sends a mail.
func (s *Store) EachConfirmed(ctx context.Context, fn func(optin.Entry) error) error {
	rows, err := s.q.ListConfirmedWaitlistEntries(ctx)
	if err != nil {
		return storeError("list confirmed", err)
	}

	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		entry, err := fromRow(row)
		if err != nil {
			return err
		}
		if err := fn(entry); err != nil {
			return err
		}
	}

	return nil
}

// retry runs fn up to attempts times while it fails with a conflict a new
// run resolves. It stops at once on any other error and on a done context.
func retry(ctx context.Context, attempts int, fn func() error) error {
	for range attempts {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := fn()
		if err == nil || !isConflict(err) {
			return err
		}
	}

	return ErrTooManyConflicts
}

func isConflict(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	switch pgErr.Code {
	case codeUniqueViolation, codeSerializationFailure, codeDeadlockDetected:
		return true
	}

	return false
}

// storeError names the operation and the SQLSTATE of a database error and
// drops its text, which can quote a column value, an address included. The
// returned error still answers errors.As for *pgconn.PgError through
// sqlStateError, so retry and a test can read the code.
func storeError(op string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return &sqlStateError{op: op, pg: pgErr}
	}

	return fmt.Errorf("pgstore: %s: %w", op, err)
}

// sqlStateError is a database error reduced to what is safe to log.
type sqlStateError struct {
	op string
	pg *pgconn.PgError
}

func (e *sqlStateError) Error() string {
	if e.pg.ConstraintName != "" {
		return fmt.Sprintf("pgstore: %s: sqlstate %s constraint %s", e.op, e.pg.Code, e.pg.ConstraintName)
	}

	return fmt.Sprintf("pgstore: %s: sqlstate %s", e.op, e.pg.Code)
}

// Unwrap lets errors.As reach the *pgconn.PgError. Its own Error text is
// never printed by this type.
func (e *sqlStateError) Unwrap() error { return e.pg }

func timestamptz(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func fromTimestamptz(t pgtype.Timestamptz) time.Time {
	if !t.Valid {
		return time.Time{}
	}

	return t.Time
}

func fromRow(row sqlcgen.WaitlistEntry) (optin.Entry, error) {
	e := optin.Entry{
		State:          optin.State(row.State),
		Address:        row.Address,
		Language:       row.Language,
		ConsentVersion: row.ConsentVersion,
		Created:        row.CreatedAt.Time,
		Confirmed:      fromTimestamptz(row.ConfirmedAt),
		Sends:          int(row.Sends),
		LastSent:       fromTimestamptz(row.LastSentAt),
	}
	if len(row.Key) != len(e.Key) {
		return optin.Entry{}, errors.New("pgstore: stored key has the wrong length")
	}
	copy(e.Key[:], row.Key)
	if row.ConfirmHash != nil {
		if len(row.ConfirmHash) != len(e.ConfirmHash) {
			return optin.Entry{}, errors.New("pgstore: stored token hash has the wrong length")
		}
		copy(e.ConfirmHash[:], row.ConfirmHash)
	}

	return e, nil
}

// toParams maps a record to the columns of its state. A pending record
// keeps its token hash, every other state stores none, so a used token
// leaves no trace.
func toParams(e optin.Entry) (sqlcgen.InsertWaitlistEntryParams, error) {
	switch e.State {
	case optin.StatePending, optin.StateConfirmed, optin.StateCounter:
	case optin.StateNone:
		return sqlcgen.InsertWaitlistEntryParams{}, errors.New("pgstore: a record with state none is not stored")
	default:
		return sqlcgen.InsertWaitlistEntryParams{}, fmt.Errorf("pgstore: unknown state %d", e.State)
	}

	p := sqlcgen.InsertWaitlistEntryParams{
		Key:            e.Key[:],
		State:          int16(e.State),
		Address:        e.Address,
		Language:       e.Language,
		ConsentVersion: e.ConsentVersion,
		CreatedAt:      timestamptz(e.Created),
		ConfirmedAt:    timestamptz(e.Confirmed),
		Sends:          int32(e.Sends), //nolint:gosec // the send counter is bounded by optin's per mailbox limit
		LastSentAt:     timestamptz(e.LastSent),
	}
	if e.State == optin.StatePending {
		p.ConfirmHash = e.ConfirmHash[:]
	}

	return p, nil
}
