// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
)

// The last migration before the bank connection.
const beforeConnection = 20261226180759

func seedBankApplication(business string) string {
	n := business[len(business)-1:]
	return "INSERT INTO bank_applications (id, business_id, application_id, private_key, key_id, created_by) VALUES " +
		"('80000000-0000-7000-8000-00000000000" + n + "', '" + business + "', 'app', 'sealed', 'k', '" + userID + "');\n"
}

// seedBankConnection adds an application, an active connection with an assigned account and a
// queued sync, on top of the rows of seededAssets.
func seedBankConnection(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return seedBankApplication(business) + `
INSERT INTO bank_connections (id, business_id, bank_application_id, bank_name, bank_country, psu_type, state, session_id, key_id, consent_by)
    VALUES (` + id("81") + `, ` + b + `, ` + id("80") + `, 'Bank', 'DE', 'business', 'active', 'sealed', 'k', '` + userID + `');
INSERT INTO bank_connection_accounts (id, business_id, bank_connection_id, provider_uid, identification_hash, iban, name, currency, money_account_id)
    VALUES (` + id("82") + `, ` + b + `, ` + id("81") + `, 'u', 'h', 'DE02', 'Main', 'EUR', ` + id("30") + `);
INSERT INTO bank_sync_runs (id, business_id, bank_connection_id) VALUES (` + id("83") + `, ` + b + `, ` + id("81") + `);
`
}

// seededConnections is seededAssets with the rows of the bank connection.
func seededConnections(t *testing.T) dbtest.Database {
	t.Helper()
	database := seededAssets(t)
	exec(t, connect(t, database.Owner), seedBankConnection(bizA)+seedBankConnection(bizB))
	return database
}

func TestBankConnectionMigrationUpDownUp(t *testing.T) {
	t.Parallel()
	database := seededAssets(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedBankApplication(bizA))
	if err := db.MigrateDown(t.Context(), database.Owner, beforeConnection); err != nil {
		t.Fatal(err)
	}
	// The imports of files stay, and the old checks are back.
	if got := column(t, conn, "SELECT count(*)::text FROM bank_transactions"); got[0] != "2" {
		t.Errorf("transactions after down = %v", got)
	}
	if _, err := conn.Exec(t.Context(), "UPDATE bank_applications SET key_id = 'x'"); err == nil {
		t.Error("the applications are still there")
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, seedBankConnection(bizA))
}

func TestTheBankConnectionStopsTheWayDown(t *testing.T) {
	t.Parallel()
	const refusal = "the schema cannot go back"
	for name, rows := range map[string]string{
		"a connection": seedBankConnection(bizA),
		"a fetched import": `INSERT INTO bank_imports (id, business_id, money_account_id, source, original_name, content, content_sha256,
    account_identifier, added_count, known_count, skipped_count, created_by)
    VALUES ('84000000-0000-7000-8000-00000000000a', '` + bizA + `', '30000000-0000-7000-8000-00000000000a', 'enable_banking', 'Bank',
    'y', sha256('y'), '', 0, 0, 0, '` + userID + `');`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			database := seededAssets(t)
			exec(t, connect(t, database.Owner), rows)
			err := db.MigrateDown(t.Context(), database.Owner, beforeConnection)
			if err == nil || !strings.Contains(err.Error(), refusal) {
				t.Errorf("the way down: %v", err)
			}
		})
	}
}

// The worker knows no business, so two functions show it ids across the businesses and nothing else.
func TestTheFunctionsOfTheBankWorker(t *testing.T) {
	t.Parallel()
	database := seededConnections(t)
	owner, app := connect(t, database.Owner), connect(t, database.App)

	for _, function := range []string{"solobill_claim_bank_sync", "solobill_idle_bank_connections"} {
		got := column(t, owner, "SELECT pg_get_function_result('"+function+"(integer)'::regprocedure)")
		if diff := cmp.Diff([]string{"TABLE(id uuid, business_id uuid)"}, got); diff != "" {
			t.Errorf("%s returns:\n%s", function, diff)
		}
	}
	// A connection with a queued sync is not idle.
	idle := "SELECT business_id::text FROM solobill_idle_bank_connections(0) ORDER BY 1"
	if got := column(t, app, idle); len(got) != 0 {
		t.Errorf("idle with a queued sync: %v", got)
	}
	claim := "SELECT business_id::text FROM solobill_claim_bank_sync(60)"
	first, second := column(t, app, claim), column(t, app, claim)
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] {
		t.Errorf("claimed %v and %v", first, second)
	}
	if got := column(t, app, claim); len(got) != 0 {
		t.Errorf("a claimed sync is claimed again: %v", got)
	}
	exec(t, owner, "UPDATE bank_sync_runs SET lease_expires_at = now() - interval '1 second' WHERE business_id = '"+bizA+"'")
	if got := column(t, app, claim); len(got) != 1 || got[0] != bizA {
		t.Errorf("after the lease ended: %v", got)
	}

	exec(t, owner, "UPDATE bank_sync_runs SET state = 'succeeded'")
	if diff := cmp.Diff([]string{bizA, bizB}, column(t, app, idle)); diff != "" {
		t.Errorf("idle (-want +got):\n%s", diff)
	}
	// The person of the consent has left one business, and the money account of the other is archived.
	exec(t, owner, "UPDATE memberships SET removed_at = now() WHERE business_id = '"+bizA+"'")
	exec(t, owner, "UPDATE money_accounts SET archived_at = now() WHERE business_id = '"+bizB+"'")
	if got := column(t, app, idle); len(got) != 0 {
		t.Errorf("idle without a member and without an account: %v", got)
	}
}
