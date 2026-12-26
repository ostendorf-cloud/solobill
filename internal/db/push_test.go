// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// The last migration before web push.
const beforePush = 20261226200037

func TestPushMigrationUpDownUp(t *testing.T) {
	t.Parallel()
	database := seededConnections(t)
	conn := connect(t, database.Owner)
	const device = `INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
    VALUES ('90000000-0000-7000-8000-000000000001', '` + userID + `', 'https://push.example.com/1', 'p', 'a', 'de-DE')`
	exec(t, conn, device)
	connections := "SELECT id::text || ' ' || state FROM bank_connections ORDER BY id"
	want := column(t, conn, connections)

	if err := db.MigrateDown(t.Context(), database.Owner, beforePush); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, column(t, conn, connections)); diff != "" {
		t.Errorf("connections after down (-want +got):\n%s", diff)
	}
	for _, gone := range []string{"SELECT 1 FROM push_subscriptions", "SELECT sync_failing_notified_at FROM bank_connections"} {
		if _, err := conn.Exec(t.Context(), gone); err == nil {
			t.Errorf("still there after down: %s", gone)
		}
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, column(t, conn, connections)); diff != "" {
		t.Errorf("connections after up (-want +got):\n%s", diff)
	}
	exec(t, conn, device)
}

func TestTheBusinessesToNotify(t *testing.T) {
	t.Parallel()
	database := seededConnections(t)
	owner, app := connect(t, database.Owner), connect(t, database.App)

	got := column(t, owner, "SELECT pg_get_function_result('solobill_businesses_to_notify(uuid,integer)'::regprocedure)")
	if diff := cmp.Diff([]string{"TABLE(business_id uuid)"}, got); diff != "" {
		t.Errorf("the function returns:\n%s", diff)
	}
	all := "SELECT business_id::text FROM solobill_businesses_to_notify('00000000-0000-0000-0000-000000000000', 100)"
	list := func(want ...string) {
		t.Helper()
		got := column(t, app, all)
		if len(want) == 0 && len(got) == 0 {
			return
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("businesses (-want +got):\n%s", diff)
		}
	}
	// Nobody has a device yet.
	list()
	exec(t, owner, `INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
    VALUES ('90000000-0000-7000-8000-000000000001', '`+userID+`', 'https://push.example.com/1', 'p', 'a', 'de-DE')`)
	list(bizA, bizB)
	if diff := cmp.Diff([]string{bizA}, column(t, app, "SELECT business_id::text FROM solobill_businesses_to_notify('00000000-0000-0000-0000-000000000000', 1)")); diff != "" {
		t.Errorf("first page:\n%s", diff)
	}
	if diff := cmp.Diff([]string{bizB}, column(t, app, "SELECT business_id::text FROM solobill_businesses_to_notify('"+bizA+"', 1)")); diff != "" {
		t.Errorf("second page:\n%s", diff)
	}

	for _, change := range []struct{ name, do, undo string }{
		{"a member is no owner", "UPDATE memberships SET role = 'member'", "UPDATE memberships SET role = 'owner'"},
		{"a removed owner", "UPDATE memberships SET removed_at = now()", "UPDATE memberships SET removed_at = NULL"},
		{"a removed connection", "UPDATE bank_connections SET deleted_at = now()", "UPDATE bank_connections SET deleted_at = NULL"},
		{"a pending connection", "UPDATE bank_connections SET state = 'pending'", "UPDATE bank_connections SET state = 'active'"},
	} {
		exec(t, owner, change.do+" WHERE business_id = '"+bizA+"'")
		if diff := cmp.Diff([]string{bizB}, column(t, app, all)); diff != "" {
			t.Errorf("%s (-want +got):\n%s", change.name, diff)
		}
		exec(t, owner, change.undo+" WHERE business_id = '"+bizA+"'")
	}
}
