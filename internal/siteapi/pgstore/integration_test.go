// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

//go:build integration

// This file needs a real, reachable Postgres and is excluded from a plain
// "go test ./..." by the build tag above. DATABASE_URL names the app's
// database, with db/migrations applied, as for internal/storage/postgres's
// integration test, and its user must be allowed to create a database and
// a role. The test makes a scratch database for the waitlist, applies
// db/site-migrations to it, and drops it again. Without DATABASE_URL it
// skips.
package pgstore_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/govue/optin"

	"github.com/ostendorf-cloud/solobill/internal/siteapi/pgstore"
)

const (
	scratchDatabase = "solobill_site_itest"
	testSiteRole    = "solobill_site_itest_role"
	// A fixed, obviously fake password that only ever reaches a disposable
	// test Postgres. It is no credential for anything real.
	testSitePassword = "waitlist-test-only-password"

	sqlstateInsufficientPrivilege = "42501"
	sqlstateCheckViolation        = "23514"
)

// fixture is the scratch waitlist database with its restricted role.
type fixture struct {
	admin *pgxpool.Pool
	// site is the pool of the waitlist role on the scratch database, the
	// way cmd/site-api connects.
	site *pgxpool.Pool
	// siteOnAppDB is the same role on the app's database.
	siteOnAppDB *pgxpool.Pool
	// siteAdmin is the admin on the scratch database.
	siteAdmin *pgxpool.Pool
	store     *pgstore.Store
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx := context.Background()

	admin := openPool(ctx, t, adminURL)

	mustExec(ctx, t, admin, `DROP DATABASE IF EXISTS `+scratchDatabase+` WITH (FORCE)`)
	mustExec(ctx, t, admin, `CREATE DATABASE `+scratchDatabase)
	t.Cleanup(func() {
		// Pools close first (cleanups run last in, first out), so the
		// drop does not need FORCE, but a failed test may leave one open.
		if _, err := admin.Exec(context.Background(), `DROP DATABASE IF EXISTS `+scratchDatabase+` WITH (FORCE)`); err != nil {
			t.Errorf("drop %s: %v", scratchDatabase, err)
		}
	})

	mustExec(ctx, t, admin, `
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '`+testSiteRole+`') THEN
        CREATE ROLE `+testSiteRole+` LOGIN PASSWORD '`+testSitePassword+`' NOSUPERUSER NOBYPASSRLS;
    END IF;
END
$$`)

	siteAdmin := openPool(ctx, t, withDatabase(t, adminURL, scratchDatabase, "", ""))

	mustExec(ctx, t, siteAdmin, upSection(t, filepath.Join("..", "..", "..", "db", "site-migrations", "*.sql")))
	mustExec(ctx, t, siteAdmin, strings.ReplaceAll(
		grantSection(t, filepath.Join("..", "..", "..", "db", "site-grants", "*.sql")),
		"solobill_site", testSiteRole))

	site := openPool(ctx, t, withDatabase(t, adminURL, scratchDatabase, testSiteRole, testSitePassword))
	siteOnAppDB := openPool(ctx, t, withDatabase(t, adminURL, "", testSiteRole, testSitePassword))

	return fixture{admin: admin, site: site, siteOnAppDB: siteOnAppDB, siteAdmin: siteAdmin, store: pgstore.New(site)}
}

func TestStore_roundTripOfThePendingToConfirmedFlow(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	created := time.Date(2026, time.November, 28, 10, 0, 0, 0, time.UTC)
	key := optin.Key{1}
	hash := optin.TokenHash{9}

	if _, err := f.store.Get(ctx, key); !errors.Is(err, optin.ErrNotFound) {
		t.Fatalf("Get on an empty store: got %v, want ErrNotFound", err)
	}

	err := f.store.Update(ctx, key, func(e *optin.Entry) error {
		if e.State != optin.StateNone {
			t.Errorf("a missing record arrived with state %v", e.State)
		}
		*e = optin.Entry{
			Key: key, State: optin.StatePending, Address: "ada@example.org", Language: "de",
			ConsentVersion: "2026-11", Created: created, ConfirmHash: hash,
		}

		return nil
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	found, err := f.store.FindByConfirmHash(ctx, hash)
	if err != nil || found != key {
		t.Fatalf("FindByConfirmHash: got %v, %v, want %v", found, err, key)
	}

	confirmed := created.Add(time.Hour)
	err = f.store.Update(ctx, key, func(e *optin.Entry) error {
		e.State, e.Confirmed, e.ConfirmHash = optin.StateConfirmed, confirmed, optin.TokenHash{}

		return nil
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}

	// The used token finds nothing any more.
	if _, err := f.store.FindByConfirmHash(ctx, hash); !errors.Is(err, optin.ErrNotFound) {
		t.Errorf("FindByConfirmHash after confirm: got %v, want ErrNotFound", err)
	}

	got, err := f.store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := optin.Entry{
		Key: key, State: optin.StateConfirmed, Address: "ada@example.org", Language: "de",
		ConsentVersion: "2026-11", Created: created, Confirmed: confirmed,
	}
	if !entriesEqual(got, want) {
		t.Errorf("Get: got %+v, want %+v", got, want)
	}

	var listed []optin.Entry
	if err := f.store.EachConfirmed(ctx, func(e optin.Entry) error { listed = append(listed, e); return nil }); err != nil {
		t.Fatalf("EachConfirmed: %v", err)
	}
	if len(listed) != 1 || listed[0].Key != key {
		t.Errorf("EachConfirmed: got %d entries, want the one confirmed entry", len(listed))
	}

	// An unsubscribe leaves nothing: the fn sets the state to none.
	if err := f.store.Update(ctx, key, func(e *optin.Entry) error { e.State = optin.StateNone; return nil }); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := f.store.Get(ctx, key); !errors.Is(err, optin.ErrNotFound) {
		t.Errorf("Get after delete: got %v, want ErrNotFound", err)
	}
	if n := countRows(ctx, t, f.siteAdmin); n != 0 {
		t.Errorf("%d rows left after the delete, want 0", n)
	}
}

func TestStore_updateWritesNothingWhenTheFunctionFails(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	boom := errors.New("refused")
	err := f.store.Update(ctx, optin.Key{2}, func(e *optin.Entry) error {
		*e = optin.Entry{State: optin.StateCounter, Created: time.Now(), Sends: 1}

		return boom
	})

	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the function's own error", err)
	}
	if n := countRows(ctx, t, f.siteAdmin); n != 0 {
		t.Errorf("%d rows after a failed update, want 0", n)
	}
}

func TestStore_concurrentFirstWritesOfOneKeyAllCount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	const writers = 8
	key := optin.Key{3}
	now := time.Date(2026, time.November, 28, 10, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f.store.Update(ctx, key, func(e *optin.Entry) error {
				if e.State != optin.StateCounter {
					*e = optin.Entry{Key: key, State: optin.StateCounter, Created: now}
				}
				e.Sends++
				e.LastSent = now

				return nil
			})
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}

	got, err := f.store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Sends != writers {
		t.Errorf("counter holds %d sends, want %d: a concurrent first write was lost", got.Sends, writers)
	}
}

func TestStore_purgeAndRetention(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	now := time.Date(2026, time.November, 28, 10, 0, 0, 0, time.UTC)
	old := now.Add(-49 * time.Hour)
	fresh := now.Add(-time.Hour)

	put := func(e optin.Entry) {
		t.Helper()
		if err := f.store.Update(ctx, e.Key, func(cur *optin.Entry) error { *cur = e; return nil }); err != nil {
			t.Fatalf("seed %v: %v", e.Key[0], err)
		}
	}
	pending := func(k byte, created time.Time) optin.Entry {
		return optin.Entry{Key: optin.Key{k}, State: optin.StatePending, Address: "a@example.org", ConsentVersion: "v1", Created: created, ConfirmHash: optin.TokenHash{k}}
	}
	counter := func(k byte, created, last time.Time) optin.Entry {
		return optin.Entry{Key: optin.Key{k}, State: optin.StateCounter, Created: created, Sends: 1, LastSent: last}
	}

	put(pending(10, old))                                                                                                                           // purged
	put(pending(11, fresh))                                                                                                                         // kept
	put(counter(12, old, old))                                                                                                                      // purged
	put(counter(13, old, now.Add(-time.Minute)))                                                                                                    // kept: last mail too recent
	put(counter(14, fresh, old))                                                                                                                    // kept: period still runs
	put(optin.Entry{Key: optin.Key{15}, State: optin.StateConfirmed, Address: "b@example.org", ConsentVersion: "v1", Created: old, Confirmed: old}) // kept by the unconfirmed purge

	n, err := f.store.DeleteUnconfirmedBefore(ctx, now.Add(-48*time.Hour), now.Add(-10*time.Minute))
	if err != nil {
		t.Fatalf("DeleteUnconfirmedBefore: %v", err)
	}
	if n != 2 {
		t.Errorf("purged %d records, want 2", n)
	}

	left := keysLeft(ctx, t, f.siteAdmin)
	if want := []byte{11, 13, 14, 15}; string(left) != string(want) {
		t.Errorf("records left: got %v, want %v", left, want)
	}

	n, err = f.store.DeleteConfirmedBefore(ctx, now)
	if err != nil {
		t.Fatalf("DeleteConfirmedBefore: %v", err)
	}
	if n != 1 {
		t.Errorf("deleted %d confirmed records, want 1", n)
	}
	if left := keysLeft(ctx, t, f.siteAdmin); string(left) != string([]byte{11, 13, 14}) {
		t.Errorf("records left after the retention: got %v, want [11 13 14]", left)
	}
}

func TestSchema_refusesARecordThatBreaksItsStateShape(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	// A counter must hold no address. The privileged path inserts it
	// directly, so only the table's own check can refuse it.
	_, err := f.siteAdmin.Exec(ctx, `
INSERT INTO waitlist_entries (key, state, address, created_at, sends)
VALUES (decode(repeat('ab', 32), 'hex'), 3, 'ada@example.org', now(), 1)`)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != sqlstateCheckViolation || pgErr.ConstraintName != "waitlist_entries_shape" {
		t.Fatalf("got %v, want check violation %s on waitlist_entries_shape", err, sqlstateCheckViolation)
	}
}

// TestRole_cannotReadTheAppsTables proves the waitlist role has no grant on
// the app's database. It covers every table of the public schema, read from
// pg_tables through the admin connection, so a new app table needs no edit
// here. The role holds no privilege on any of them (checked in the
// catalogue) and a query as the role is refused with 42501.
func TestRole_cannotReadTheAppsTables(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	rows, err := f.admin.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`)
	if err != nil {
		t.Fatalf("list the app's tables: %v", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read the app's tables: %v", err)
	}
	if len(tables) == 0 {
		t.Fatal("the app database has no table in the public schema: apply db/migrations first")
	}

	for _, table := range tables {
		t.Run(table, func(t *testing.T) {
			qualified := pgx.Identifier{"public", table}.Sanitize()

			var privileged bool
			err := f.admin.QueryRow(ctx, `SELECT has_table_privilege($1::name, $2::text, 'SELECT')`,
				testSiteRole, qualified).Scan(&privileged)
			if err != nil {
				t.Fatalf("catalogue lookup: %v", err)
			}
			if privileged {
				t.Fatalf("%s has SELECT for %s in the catalogue", table, testSiteRole)
			}

			_, err = f.siteOnAppDB.Exec(ctx, `SELECT count(*) FROM `+qualified)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != sqlstateInsufficientPrivilege {
				t.Fatalf("got %v, want SQLSTATE %s", err, sqlstateInsufficientPrivilege)
			}
		})
	}
}

// TestRole_hasNoMoreThanTheStoreNeeds proves the role cannot truncate the
// waitlist table or create an object next to it.
func TestRole_hasNoMoreThanTheStoreNeeds(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	for name, stmt := range map[string]string{
		"truncate":     `TRUNCATE waitlist_entries`,
		"create table": `CREATE TABLE stray (id int)`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.site.Exec(ctx, stmt)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != sqlstateInsufficientPrivilege {
				t.Fatalf("got %v, want SQLSTATE %s", err, sqlstateInsufficientPrivilege)
			}
		})
	}
}

func entriesEqual(a, b optin.Entry) bool {
	return a.Key == b.Key && a.State == b.State && a.Address == b.Address && a.Language == b.Language &&
		a.ConsentVersion == b.ConsentVersion && a.Created.Equal(b.Created) && a.Confirmed.Equal(b.Confirmed) &&
		a.ConfirmHash == b.ConfirmHash && a.Sends == b.Sends && a.LastSent.Equal(b.LastSent)
}

func countRows(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM waitlist_entries`).Scan(&n); err != nil {
		t.Fatalf("count rows: %v", err)
	}

	return n
}

// keysLeft returns the first byte of every key, sorted. The tests seed keys
// that differ in their first byte only.
func keysLeft(ctx context.Context, t *testing.T, pool *pgxpool.Pool) []byte {
	t.Helper()

	rows, err := pool.Query(ctx, `SELECT get_byte(key, 0) FROM waitlist_entries`)
	if err != nil {
		t.Fatalf("list keys: %v", err)
	}
	defer rows.Close()

	var keys []byte
	for rows.Next() {
		var b int16
		if err := rows.Scan(&b); err != nil {
			t.Fatalf("scan key: %v", err)
		}
		keys = append(keys, byte(b))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read keys: %v", err)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	return keys
}

func openPool(ctx context.Context, t *testing.T, connString string) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	return pool
}

func mustExec(ctx context.Context, t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()

	if _, err := pool.Exec(ctx, sql); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

// withDatabase returns adminURL with another database and, when user is set,
// another role.
func withDatabase(t *testing.T, adminURL, database, user, password string) string {
	t.Helper()

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	if database != "" {
		u.Path = "/" + database
	}
	if user != "" {
		u.User = url.UserPassword(user, password)
	}

	return u.String()
}

// upSection returns the migrate:up part of every migration the glob matches,
// in file name order, the way dbmate applies them.
func upSection(t *testing.T, glob string) string {
	t.Helper()

	var all strings.Builder
	for _, sql := range readGlob(t, glob) {
		up, _, _ := strings.Cut(sql, "-- migrate:down")
		all.WriteString(strings.Replace(up, "-- migrate:up", "", 1))
		all.WriteString("\n")
	}

	return all.String()
}

// grantSection returns every file the glob matches as one script.
func grantSection(t *testing.T, glob string) string {
	t.Helper()

	return strings.Join(readGlob(t, glob), "\n")
}

func readGlob(t *testing.T, glob string) []string {
	t.Helper()

	files, err := filepath.Glob(glob)
	if err != nil || len(files) == 0 {
		t.Fatalf("find %s: %v (found %d)", glob, err, len(files))
	}
	sort.Strings(files)

	contents := make([]string, len(files))
	for i, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		contents[i] = string(b)
	}

	return contents
}
