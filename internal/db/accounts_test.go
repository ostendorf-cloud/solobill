// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	osexec "os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
)

const (
	memberID = "00000000-0000-7000-8000-000000000011"
	readerID = "00000000-0000-7000-8000-000000000012"
)

// seedPeople adds a member and a reader, a second identity of the owner, a revoked and a claimed
// invitation and a removed membership, with times that are not now.
const seedPeople = `
UPDATE users SET created_at = '2026-01-01T10:00:00.123456Z', updated_at = '2026-02-01T10:00:00.654321Z';
INSERT INTO users (id, email, name, created_at, updated_at) VALUES
    ('` + memberID + `', 'Member@Example.com', 'M', '2026-03-01T10:00:00Z', '2026-03-02T10:00:00Z'),
    ('` + readerID + `', 'reader@example.com', 'R', '2026-04-01T10:00:00Z', '2026-04-02T10:00:00Z');
INSERT INTO user_identities (id, user_id, issuer, subject, created_at) VALUES
    ('00000000-0000-7000-8000-000000000021', '` + memberID + `', 'https://id.example.com', 'member', '2026-03-01T10:00:00Z'),
    ('00000000-0000-7000-8000-000000000022', '` + readerID + `', 'https://id.example.com', 'reader', '2026-04-01T10:00:00Z'),
    ('00000000-0000-7000-8000-000000000023', '` + userID + `', 'https://id.example.com', 'second', '2026-05-01T10:00:00Z');
INSERT INTO memberships (id, business_id, user_id, role, removed_at) VALUES
    ('00000000-0000-7000-8000-000000000031', '` + bizA + `', '` + memberID + `', 'member', NULL),
    ('00000000-0000-7000-8000-000000000032', '` + bizA + `', '` + readerID + `', 'read_only', NULL),
    ('00000000-0000-7000-8000-000000000033', '` + bizB + `', '` + memberID + `', 'owner', now());
INSERT INTO invitations (id, business_id, email, role, claimed_at, revoked_at) VALUES
    ('00000000-0000-7000-8000-000000000041', '` + bizA + `', 'member@example.com', 'member', now(), NULL),
    ('00000000-0000-7000-8000-000000000042', '` + bizA + `', 'gone@example.com', 'member', NULL, now());
`

// contents is every row of the tables that the import must leave alone, as text.
func contents(t *testing.T, conn *pgx.Conn) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, table := range append([]string{"users", "user_identities", "web_sessions", "login_attempts"}, tenantTables...) {
		out[table] = column(t, conn, "SELECT r::text FROM "+table+" r ORDER BY 1")
	}
	return out
}

func importAll(t *testing.T, database dbtest.Database) (db.Import, error) {
	t.Helper()
	return db.ImportAccounts(t.Context(), database.Owner, slog.New(slog.DiscardHandler))
}

func ready(t *testing.T, database dbtest.Database) error {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	return db.CheckAccounts(t.Context(), pool)
}

func TestImportAccounts(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedPeople)
	before := contents(t, conn)

	if err := ready(t, database); !errors.Is(err, db.ErrNotImported) {
		t.Errorf("before the import the server starts: %v", err)
	}
	got, err := importAll(t, database)
	if err != nil || got != (db.Import{Accounts: 3, Identities: 4}) {
		t.Fatalf("import = %+v, %v", got, err)
	}
	if err := ready(t, database); err != nil {
		t.Errorf("after the import: %v", err)
	}
	want := []string{
		userID + " u@example.com u@example.com 2026-01-01 10:00:00.123456+00 2026-02-01 10:00:00.654321+00 t",
		memberID + " Member@Example.com member@example.com 2026-03-01 10:00:00+00 2026-03-02 10:00:00+00 t",
		readerID + " reader@example.com reader@example.com 2026-04-01 10:00:00+00 2026-04-02 10:00:00+00 t",
	}
	exec(t, conn, "SET timezone = 'UTC'")
	accounts := column(t, conn, `SELECT concat_ws(' ', id, email, email_key, created_at, updated_at,
		password_hash IS NULL AND email_verified_at IS NULL AND deleted_at IS NULL) FROM accounts_go.accounts ORDER BY id`)
	if diff := cmp.Diff(want, accounts); diff != "" {
		t.Errorf("accounts (-want +got):\n%s", diff)
	}
	const identities = "SELECT concat_ws(' ', issuer, subject, %s, created_at) FROM %s ORDER BY 1"
	if diff := cmp.Diff(column(t, conn, fmt.Sprintf(identities, "user_id", "user_identities")),
		column(t, conn, fmt.Sprintf(identities, "account_id", "accounts_go.oidc_identities"))); diff != "" {
		t.Errorf("identities (-want +got):\n%s", diff)
	}
	if left := column(t, conn, "SELECT id::text FROM accounts_go.sessions"); len(left) != 0 {
		t.Errorf("sessions were copied: %v", left)
	}
	exec(t, conn, "RESET timezone")
	if diff := cmp.Diff(before, contents(t, conn)); diff != "" {
		t.Errorf("the import changed the records (-before +after):\n%s", diff)
	}

	// The same snapshot again.
	if again, err := importAll(t, database); err != nil || again != (db.Import{}) {
		t.Errorf("second import = %+v, %v", again, err)
	}
	// A deleted account stays away, and a late write of the old version blocks the start until it is
	// imported too.
	exec(t, conn, `DELETE FROM accounts_go.oidc_identities WHERE account_id = '`+readerID+`';
		DELETE FROM accounts_go.accounts WHERE id = '`+readerID+`';
		INSERT INTO accounts_go.account_deletions (account_id, requested_at, completed_at) VALUES ('`+readerID+`', now(), now());`)
	if err := ready(t, database); err != nil {
		t.Errorf("with a deleted account: %v", err)
	}
	exec(t, conn, `INSERT INTO users (id, email, name) VALUES ('00000000-0000-7000-8000-000000000013', 'late@example.com', 'L');
		INSERT INTO user_identities (id, user_id, issuer, subject)
		VALUES ('00000000-0000-7000-8000-000000000024', '00000000-0000-7000-8000-000000000013', 'i', 'late');`)
	if err := ready(t, database); !errors.Is(err, db.ErrNotImported) {
		t.Errorf("after a late write: %v", err)
	}
	if late, err := importAll(t, database); err != nil || late != (db.Import{Accounts: 1, Identities: 1}) {
		t.Errorf("late import = %+v, %v", late, err)
	}
	if back := column(t, conn, "SELECT id::text FROM accounts_go.accounts WHERE id = '"+readerID+"'"); len(back) != 0 {
		t.Error("a deleted account came back")
	}
}

func TestImportAccountsRefusesWhatIsAmbiguous(t *testing.T) {
	t.Parallel()
	const other = "00000000-0000-7000-8000-0000000000ff"
	account := func(email string) string {
		return `INSERT INTO accounts_go.accounts (id, email, email_key, created_at, updated_at) VALUES ('` + other + `', '` + email + `', '` + email + `', now(), now());`
	}
	for name, tt := range map[string]struct{ sql, want, id string }{
		"an address twice":   {"UPDATE users SET email = ' MEMBER@example.com' WHERE id = '" + readerID + "'", "who share an address", readerID},
		"no address":         {"UPDATE users SET email = '' WHERE id = '" + readerID + "'", "with an empty or invalid address", readerID},
		"a broken address":   {"UPDATE users SET email = 'reader' WHERE id = '" + readerID + "'", "with an empty or invalid address", readerID},
		"no identity":        {"DELETE FROM user_identities WHERE user_id = '" + readerID + "'", "without an identity", readerID},
		"a taken address":    {account("member@example.com"), "whose address belongs to another account", memberID},
		"a taken identity":   {account("z@example.com") + `INSERT INTO accounts_go.oidc_identities VALUES ('https://id.example.com', 'reader', '` + other + `', now())`, "whose identity belongs to another account", readerID},
		"a write that fails": {"ALTER TABLE accounts_go.oidc_identities ADD CONSTRAINT refuse CHECK (subject <> 'reader')", "write the identities", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			database := seeded(t)
			conn := connect(t, database.Owner)
			exec(t, conn, seedPeople+tt.sql)
			const accounts = "SELECT id::text FROM accounts_go.accounts ORDER BY 1"
			before, records := column(t, conn, accounts), contents(t, conn)
			_, err := importAll(t, database)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), tt.id) {
				t.Errorf("import = %v, want %q with %s", err, tt.want, tt.id)
			}
			if err != nil && strings.Contains(err.Error(), "example.com") {
				t.Errorf("the error shows an address: %v", err)
			}
			if diff := cmp.Diff(before, column(t, conn, accounts)); diff != "" {
				t.Errorf("a part was imported:\n%s", diff)
			}
			if diff := cmp.Diff(records, contents(t, conn)); diff != "" {
				t.Errorf("the records changed:\n%s", diff)
			}
		})
	}
}

func TestImportAccountsWaitsForNobody(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	server := connect(t, database.App)
	if _, err := importAll(t, database); err == nil || !strings.Contains(err.Error(), "stop it first") {
		t.Errorf("import beside a running server = %v", err)
	}
	if err := server.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The import and the migration may start twice at once. One of the imports does the work.
	var turns sync.WaitGroup
	var mu sync.Mutex
	var total db.Import
	for range 3 {
		turns.Go(func() {
			if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
				t.Error(err)
			}
			// The connection of the server can take a moment to end.
			for {
				got, err := importAll(t, database)
				if err != nil && strings.Contains(err.Error(), "stop it first") && t.Context().Err() == nil {
					continue
				}
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				total.Accounts, total.Identities = total.Accounts+got.Accounts, total.Identities+got.Identities
				mu.Unlock()
				return
			}
		})
	}
	turns.Wait()
	if total != (db.Import{Accounts: 1, Identities: 1}) {
		t.Errorf("three imports at once = %+v", total)
	}
}

// The version before the shared accounts keeps working on the prepared schema until the cutover.
func TestTheOldVersionWritesOnThePreparedSchema(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.App)
	exec(t, conn, strings.NewReplacer("000000000001'", "000000000051'", "000000000002'", "000000000052'", "000000000003'", "000000000053'",
		"000000000004'", "000000000054'", "'s'", "'s2'", "'t'", "'t2'", "u@example.com", "v@example.com").Replace(seedUsers))
	exec(t, conn, `UPDATE users SET email = 'w@example.com' WHERE id = '00000000-0000-7000-8000-000000000051';
		DELETE FROM login_attempts; DELETE FROM web_sessions;`)
}

func TestAccountMigrationsUpDownUp(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	if _, err := importAll(t, database); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	conn := connect(t, database.Owner)
	const applied = "SELECT version_id::text FROM accounts_go.accounts_go_version WHERE is_applied AND version_id > 0 ORDER BY 1"
	const rows = "SELECT a::text || i::text FROM accounts_go.accounts a JOIN accounts_go.oidc_identities i ON i.account_id = a.id"
	versions, before := column(t, conn, applied), column(t, conn, rows)
	for range versions {
		if err := db.Accounts.Rollback(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
	}
	if left := column(t, conn, "SELECT tablename::text FROM pg_tables WHERE schemaname = 'accounts_go' AND tablename <> 'accounts_go_version'"); len(left) != 0 {
		t.Errorf("tables left after the way down: %v", left)
	}
	open := column(t, conn, `SELECT nspname::text FROM pg_namespace WHERE nspname LIKE 'ag\_rb\_%'
		AND has_schema_privilege('solobill_app', oid, 'USAGE')`)
	if len(open) != 0 {
		t.Errorf("the server may read what was rolled back: %v", open)
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, column(t, conn, rows)); diff != "" || len(before) == 0 {
		t.Errorf("rows after up, down and up (-want +got):\n%s", diff)
	}
	if err := ready(t, database); err != nil {
		t.Errorf("the server after up, down and up: %v", err)
	}
}

// accounts_go.sql tells sqlc about tables of the library, so it has to say the same.
func TestTheAccountTablesForSQLC(t *testing.T) {
	t.Parallel()
	copied, err := os.ReadFile("accounts_go.sql")
	if err != nil {
		t.Fatal(err)
	}
	mine := connect(t, dbtest.NewEmpty(t).Owner)
	exec(t, mine, string(copied))
	const columns = `SELECT concat_ws(' ', table_name, column_name, data_type, is_nullable) FROM information_schema.columns
		WHERE table_schema = 'accounts_go' AND table_name IN ('api_keys', 'accounts', 'oidc_identities', 'account_deletions', 'totp_enrollments', 'totp_challenges', 'account_mail_tokens') ORDER BY 1`
	library := connect(t, dbtest.NewMigrated(t).Owner)
	if diff := cmp.Diff(column(t, library, columns), column(t, mine, columns)); diff != "" {
		t.Errorf("the library and accounts_go.sql differ (-library +file):\n%s", diff)
	}
}

// The library has no policies: what it stores names a person and never a business.
func TestTheAccountSchema(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	conn := connect(t, database.Owner)
	if got := column(t, conn, "SELECT table_name::text FROM information_schema.columns WHERE table_schema = 'accounts_go' AND column_name = 'business_id'"); len(got) != 0 {
		t.Errorf("account tables with a business: %v", got)
	}
	missing := column(t, conn, `SELECT relname::text FROM pg_class WHERE relnamespace = 'accounts_go'::regnamespace AND relkind = 'r'
		AND relname <> 'accounts_go_version' AND NOT has_table_privilege('solobill_app', oid, 'SELECT')`)
	if len(missing) != 0 {
		t.Errorf("the server cannot read %v: compare accounts_grants.sql with docs/serve.sql of the library", missing)
	}
	app := connect(t, database.App)
	if _, err := app.Exec(t.Context(), "DELETE FROM accounts_go.apple_refresh_tokens WHERE false"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Exec(t.Context(), "DELETE FROM accounts_go.account_deletions"); err == nil {
		t.Error("the server may forget a deletion")
	}
}

// program runs a client program of PostgreSQL and returns its output.
func program(t *testing.T, input []byte, name string, args ...string) []byte {
	t.Helper()
	cmd := osexec.CommandContext(t.Context(), name, args...) //nolint:gosec // A program of the pinned PostgreSQL.
	var out, problems bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), &out, &problems
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, problems.String())
	}
	return out.Bytes()
}

// A restore of a backup from before the import brings the old state back, documents included.
func TestRestoreAfterAFailedCutover(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedPeople)
	const sums = "SELECT id::text || encode(sha256(content), 'hex') || encode(sha256, 'hex') FROM document_pdfs ORDER BY 1"
	before, documents := contents(t, conn), column(t, conn, sums)
	archive := program(t, nil, "pg_dump", "--dbname="+database.Admin)
	got, err := importAll(t, database)
	if err != nil {
		t.Fatal(err)
	}
	restored := dbtest.NewEmpty(t)
	program(t, archive, "psql", "--quiet", "--set=ON_ERROR_STOP=1", "--dbname="+restored.Admin)
	after := connect(t, restored.Owner)
	if diff := cmp.Diff(before, contents(t, after)); diff != "" {
		t.Errorf("the restored records differ:\n%s", diff)
	}
	if diff := cmp.Diff(documents, column(t, after, sums)); diff != "" || len(documents) == 0 {
		t.Errorf("the restored documents differ:\n%s", diff)
	}
	if left := column(t, after, "SELECT id::text FROM accounts_go.accounts"); len(left) != 0 {
		t.Errorf("the restored database has accounts: %v", left)
	}
	again, err := importAll(t, restored)
	if err != nil || again != got {
		t.Errorf("import after the restore = %+v, %v, want %+v", again, err, got)
	}
	t.Logf("imported %+v, restored, imported again %+v, %d PDFs with the same SHA-256: %v", got, again, len(documents), documents)
}
