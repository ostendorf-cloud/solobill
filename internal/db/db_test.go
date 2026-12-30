// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// Two businesses with one row in every table. The first one has an issued invoice and a draft.
const (
	bizA   = "00000000-0000-7000-8000-00000000000a"
	bizB   = "00000000-0000-7000-8000-00000000000b"
	userID = "00000000-0000-7000-8000-000000000001"
)

func seedBusiness(business string) string {
	// The last digit keeps the ids of the two businesses apart.
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
INSERT INTO businesses VALUES (` + b + `, 'Firm ` + n + `', '', '', '', '', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}');
INSERT INTO memberships (id, business_id, user_id, role) VALUES (` + id("10") + `, ` + b + `, '` + userID + `', 'owner');
INSERT INTO invitations (id, business_id, email, role) VALUES (` + id("11") + `, ` + b + `, 'x@example.com', 'member');
INSERT INTO vat_regime_periods (id, business_id, valid_from, regime, note) VALUES (` + id("12") + `, ` + b + `, '2026-01-01', 'kleinunternehmer', '');
INSERT INTO customers (id, business_id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language)
    VALUES (` + id("13") + `, ` + b + `, 'C', '', '', '', '', 'DE', '', '', 'de-DE');
INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, payment_terms, notes, customer_reference, revision)
    VALUES (` + id("14") + `, ` + b + `, 'invoice', 'draft', ` + id("13") + `, 'kleinunternehmer', 'de-DE', '', '', '', 1),
           (` + id("15") + `, ` + b + `, 'invoice', 'draft', ` + id("13") + `, 'kleinunternehmer', 'de-DE', '', '', '', 1);
INSERT INTO document_lines (id, business_id, document_id, position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad)
    VALUES (` + id("16") + `, ` + b + `, ` + id("14") + `, 1, 'd', 1000, 'hour', 100, 0),
           (` + id("17") + `, ` + b + `, ` + id("15") + `, 1, 'd', 1000, 'hour', 100, 0);
INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES (` + id("18") + `, ` + b + `, 'invoice', 2026, 1);
UPDATE documents SET state = 'issued', number = 1, number_year = 2026, display_number = 'RE-20260001',
    frozen_payload = 'p', frozen_payload_sha256 = sha256('p'), issue_date = '2026-01-02', issued_at = now(),
    issued_by = '` + userID + `' WHERE id = ` + id("14") + `;
INSERT INTO document_pdfs (id, business_id, document_id, content, sha256, template_version, typst_version)
    VALUES (` + id("19") + `, ` + b + `, ` + id("14") + `, 'pdf', sha256('pdf'), 'v', '0');
INSERT INTO audit_events (id, business_id, actor_id, action, entity, entity_id, changes)
    VALUES (` + id("20") + `, ` + b + `, '` + userID + `', 'a', 'e', ` + b + `, '{}');
`
}

// seedXML stores the XRechnung of the issued invoice of seedBusiness.
func seedXML(business string) string {
	n := business[len(business)-1:]
	return "INSERT INTO document_xmls (id, business_id, document_id, specification, content, sha256) VALUES " +
		"('50000000-0000-7000-8000-00000000000" + n + "', '" + business + "', '14000000-0000-7000-8000-00000000000" + n +
		"', 's', 'xml', sha256('xml'));\n"
}

const seedUsers = `
INSERT INTO users (id, email, name) VALUES ('` + userID + `', 'u@example.com', 'U');
INSERT INTO user_identities (id, user_id, issuer, subject) VALUES ('00000000-0000-7000-8000-000000000002', '` + userID + `', 'i', 's');
INSERT INTO web_sessions (id, token_hash, user_id, expires_at) VALUES ('00000000-0000-7000-8000-000000000003', 't', '` + userID + `', now());
INSERT INTO login_attempts (id, state_hash, nonce_hash, cookie_hash, locale, expires_at) VALUES ('00000000-0000-7000-8000-000000000004', 's', 'n', 'c', 'de-DE', now());
`

var tenantTables = []string{
	"asset_disposals", "asset_reversals", "assets", "audit_events", "bank_applications", "bank_connection_accounts",
	"bank_connections", "bank_imports", "bank_matches", "bank_sync_runs", "bank_transaction_marks", "bank_transactions", "booking_lines", "booking_receipt_changes", "bookings", "businesses", "customers", "data_import_rows", "data_imports", "document_lines", "document_numbers",
	"document_pdfs", "document_xmls", "documents", "filed_statements", "files", "historical_payments", "invitations", "mail_attempts", "mail_settings", "mail_templates", "manual_amounts", "memberships", "money_accounts", "payment_terms", "quote_requests", "tax_year_assignments",
	"vat_regime_periods", "write_offs", "year_closings", "year_reopenings",
}

func connect(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.WithoutCancel(t.Context())) })
	return conn
}

func exec(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	if _, err := conn.Exec(t.Context(), sql); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func seeded(t *testing.T) dbtest.Database {
	t.Helper()
	database := dbtest.NewMigrated(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedUsers+seedBusiness(bizA)+seedBusiness(bizB))
	return database
}

// seedBookkeeping adds one row to each table of the bookkeeping. It is apart from seedBusiness,
// which the older migration tests run on schemas without these tables.
func seedBookkeeping(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO money_accounts (id, business_id, type, name) VALUES (` + id("30") + `, ` + b + `, 'bank', 'Bank');
INSERT INTO bookings (id, business_id, kind, document_id, money_account_id, payment_date, gross_cents, line_count, description, created_by)
    VALUES (` + id("31") + `, ` + b + `, 'payment', ` + id("14") + `, ` + id("30") + `, '2026-01-03', 100, 1, '', '` + userID + `');
INSERT INTO booking_lines (id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents, vat_cents, gross_cents)
    VALUES (` + id("32") + `, ` + b + `, ` + id("31") + `, 1, 'small_business_income', 0, 100, 0, 100);
INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, created_by)
    VALUES (` + id("33") + `, ` + b + `, ` + id("14") + `, 1, 'r', '` + userID + `');
COMMIT;
`
}

// seededBooks is seeded with the rows of the bookkeeping.
func seededBooks(t *testing.T) dbtest.Database {
	t.Helper()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedBookkeeping(bizA))
	exec(t, conn, seedBookkeeping(bizB))
	return database
}

// seedFiles adds a receipt, its expense and nothing else. It is apart from seedBookkeeping, so the
// test of the way down of the payments migration still meets that migration.
func seedFiles(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name, lock_mode, retain_until, uploaded_by)
    VALUES (` + id("40") + `, ` + b + `, 'receipt', ` + b + ` || '/' || ` + id("40") + `, 'v1', sha256('r'), 1, 'application/pdf', 'r.pdf', 'governance', '2035-01-01', '` + userID + `');
INSERT INTO bookings (id, business_id, kind, money_account_id, payment_date, gross_cents, line_count, description, receipt_id, created_by)
    VALUES (` + id("41") + `, ` + b + `, 'expense', ` + id("30") + `, '2026-01-03', -100, 1, 'paper', ` + id("40") + `, '` + userID + `');
INSERT INTO booking_lines (id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents, vat_cents, gross_cents)
    VALUES (` + id("42") + `, ` + b + `, ` + id("41") + `, 1, 'goods', 0, -100, 0, -100);
COMMIT;
`
}

// seededFiles is seededBooks with a file and an expense.
func seededFiles(t *testing.T) dbtest.Database {
	t.Helper()
	database := seededBooks(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedFiles(bizA))
	exec(t, conn, seedFiles(bizB))
	return database
}

// seedAssets adds an entry of the register, its reversal and a disposal. It is apart from the
// other seeds, so the tests of the earlier ways down meet their own migrations.
func seedAssets(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO assets (id, business_id, name, asset_group, method, acquired_on, gross_cents, vat_cents, cost_cents, opening_year, opening_value_cents, created_by)
    VALUES (` + id("50") + `, ` + b + `, 'Desk', 'office_equipment', 'low_value', '2025-05-01', 100, 0, 100, 2026, 0, '` + userID + `');
INSERT INTO asset_reversals (id, business_id, asset_id, created_by) VALUES (` + id("51") + `, ` + b + `, ` + id("50") + `, '` + userID + `');
INSERT INTO asset_disposals (id, business_id, asset_id, kind, disposed_on, created_by)
    VALUES (` + id("52") + `, ` + b + `, ` + id("50") + `, 'loss', '2026-02-01', '` + userID + `');
COMMIT;
`
}

// seedBank adds an imported file with a transaction, a match and a mark. It is apart from the
// other seeds, so the tests of the earlier ways down meet their own migrations.
func seedBank(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO bank_imports (id, business_id, money_account_id, source, original_name, content, content_sha256,
    account_identifier, added_count, known_count, skipped_count, created_by)
    VALUES (` + id("70") + `, ` + b + `, ` + id("30") + `, 'camt053', 'k.xml', 'x', sha256('x'), '', 1, 0, 0, '` + userID + `');
INSERT INTO bank_transactions (id, business_id, import_id, money_account_id, source, source_key, booking_date, amount_cents,
    counterparty_name, counterparty_identifier, purpose, bank_reference, bank_code)
    VALUES (` + id("71") + `, ` + b + `, ` + id("70") + `, ` + id("30") + `, 'camt053', sha256('k'), '2026-01-03', 100, '', '', '', '', '');
INSERT INTO bank_matches (id, business_id, booking_id, revision, transaction_id, created_by)
    VALUES (` + id("72") + `, ` + b + `, ` + id("31") + `, 1, ` + id("71") + `, '` + userID + `');
INSERT INTO bank_transaction_marks (id, business_id, transaction_id, revision, mark, created_by)
    VALUES (` + id("73") + `, ` + b + `, ` + id("71") + `, 1, 'private', '` + userID + `');
COMMIT;
`
}

// seededAssets is seededTaxYears with the rows of the bank.
func seededAssets(t *testing.T) dbtest.Database {
	t.Helper()
	database := seededTaxYears(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedBank(bizA)+seedBank(bizB))
	return database
}

// seededTaxYears is seededFiles with the register, the XRechnung and the rows of the tax years.
func seededTaxYears(t *testing.T) dbtest.Database {
	t.Helper()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	exec(t, conn, seedAssets(bizA))
	exec(t, conn, seedAssets(bizB))
	exec(t, conn, seedXML(bizA)+seedXML(bizB))
	exec(t, conn, seedTaxYears(bizA)+seedTaxYears(bizB))
	return database
}

// seedTaxYears adds an assignment, an amount entered by hand and a close of 2023, a year before
// every booking and asset of the other seeds, that is opened again.
func seedTaxYears(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO tax_year_assignments (id, business_id, booking_id, revision, tax_year, created_by)
    VALUES (` + id("60") + `, ` + b + `, ` + id("31") + `, 1, 2026, '` + userID + `');
INSERT INTO manual_amounts (id, business_id, tax_year, key, revision, amount_cents, note, created_by)
    VALUES (` + id("61") + `, ` + b + `, 2026, 'private_car_use', 1, 100, 'n', '` + userID + `');
INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, note, created_by)
    VALUES (` + id("62") + `, ` + b + `, 2023, 1, 'f', sha256('f'), '', '` + userID + `');
INSERT INTO year_reopenings (id, business_id, closing_id, reason, created_by)
    VALUES (` + id("63") + `, ` + b + `, ` + id("62") + `, 'r', '` + userID + `');
COMMIT;
`
}

func column(t *testing.T, conn *pgx.Conn, sql string) []string {
	t.Helper()
	rows, err := conn.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func TestSchemaRules(t *testing.T) {
	t.Parallel()
	conn := connect(t, dbtest.NewMigrated(t).Owner)
	const tables = `SELECT c.relname FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
		AND c.relname <> 'goose_db_version' `

	t.Run("row level security on every tenant table", func(t *testing.T) {
		protected := column(t, conn, tables+`AND c.relrowsecurity AND c.relforcerowsecurity
			AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid) ORDER BY 1`)
		if diff := cmp.Diff(tenantTables, protected); diff != "" {
			t.Errorf("tables with a forced policy (-want +got):\n%s", diff)
		}
		withBusiness := column(t, conn, tables+`AND EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid = c.oid
			AND a.attname = 'business_id') AND NOT (c.relrowsecurity AND c.relforcerowsecurity) ORDER BY 1`)
		if len(withBusiness) != 0 {
			t.Errorf("tables with business_id and no policy: %v", withBusiness)
		}
	})
	t.Run("times", func(t *testing.T) {
		missing := column(t, conn, tables+`AND (SELECT count(*) FROM information_schema.columns k WHERE k.table_name = c.relname
			AND k.column_name IN ('created_at', 'updated_at') AND k.data_type = 'timestamp with time zone'
			AND k.is_nullable = 'NO' AND k.column_default = 'now()') <> 2`)
		if len(missing) != 0 {
			t.Errorf("tables without created_at and updated_at: %v", missing)
		}
	})
	t.Run("an index for every foreign key", func(t *testing.T) {
		missing := column(t, conn, `SELECT con.conrelid::regclass || ' ' || con.conname FROM pg_constraint con
			WHERE con.contype = 'f' AND NOT EXISTS (SELECT FROM pg_index i WHERE i.indrelid = con.conrelid
				AND i.indpred IS NULL
				AND (i.indkey::int2[])[0:cardinality(con.conkey) - 1] @> con.conkey
				AND con.conkey @> (i.indkey::int2[])[0:cardinality(con.conkey) - 1])
			AND con.conkey <> ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid = con.conrelid AND attname = 'business_id')]`)
		if len(missing) != 0 {
			t.Errorf("foreign keys without an index: %v", missing)
		}
		// A key of business_id alone needs an index that starts with it.
		missing = column(t, conn, tables+`AND EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'business_id')
			AND NOT EXISTS (SELECT FROM pg_index i JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = i.indkey[0]
				WHERE i.indrelid = c.oid AND a.attname = 'business_id' AND i.indpred IS NULL)`)
		if len(missing) != 0 {
			t.Errorf("tables without an index on business_id: %v", missing)
		}
	})
}

func seededBusinesses(t *testing.T) dbtest.Database {
	t.Helper()
	database := seededConnections(t)
	exec(t, connect(t, database.Owner), `INSERT INTO booking_receipt_changes (id, business_id, booking_id, revision, receipt_id, created_by)
SELECT uuidv7(), business_id, id, 1, receipt_id, created_by FROM bookings WHERE kind = 'expense'`)
	exec(t, connect(t, database.Owner), seedImports(bizA)+seedImports(bizB))
	exec(t, connect(t, database.Owner), `INSERT INTO historical_payments (id,business_id,document_id,payment_date,amount_cents)
SELECT uuidv7(),business_id,id,'2023-12-30',100 FROM documents WHERE state='issued' AND type='invoice'`)
	for _, biz := range []string{bizA, bizB} {
		exec(t, connect(t, database.Owner), `
INSERT INTO documents (id,business_id,type,state,customer_id,vat_regime,language,payment_terms,notes,customer_reference,revision)
SELECT business_id,business_id,'offer','draft',id,'kleinunternehmer','de-DE','','','',1 FROM customers WHERE business_id='`+biz+`' ORDER BY id LIMIT 1;
INSERT INTO quote_requests (id,business_id,request_key,request_digest,document_id)
SELECT uuidv7(),business_id,business_id,sha256('input'),id FROM documents WHERE id='`+biz+`';
INSERT INTO mail_settings (id,business_id,host,port,encryption,username,sender_name,sender,reply_to,bcc,sealed_password,key_id)
SELECT id,id,'example.org',587,'starttls','u','Test','u@example.org','','','sealed','key' FROM businesses WHERE id='`+biz+`';
INSERT INTO mail_templates (id,business_id,kind,locale,subject,body)
VALUES ('`+biz+`','`+biz+`','invoice','de-DE','Test','Text');
INSERT INTO mail_attempts (id,business_id,document_id,actor_id,recipient,bcc,subject,body,confirm_copy,state,deadline)
SELECT id,business_id,id,issued_by,'u@example.org','','Test','Text',false,'sending',now() FROM documents WHERE business_id='`+biz+`' AND state='issued';`)
	}
	return database
}

func TestRowLevelSecurity(t *testing.T) {
	t.Parallel()
	database := seededBusinesses(t)
	conn := connect(t, database.App)

	for _, table := range tenantTables {
		key := "business_id"
		if table == "businesses" {
			key = "id"
		}
		if got := column(t, conn, "SELECT "+key+"::text FROM "+table); len(got) != 0 {
			t.Errorf("%s shows rows without a business: %v", table, got)
		}
		tx, err := conn.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), "SELECT set_config('app.business_id', $1, true)", bizA); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(t.Context(), "SELECT DISTINCT "+key+"::text FROM "+table)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff([]string{bizA}, got); diff != "" {
			t.Errorf("%s of one business (-want +got):\n%s", table, diff)
		}
		if err := tx.Rollback(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	// Writing into another business fails or touches nothing.
	exec(t, conn, "BEGIN; SELECT set_config('app.business_id', '"+bizA+"', true)")
	tag, err := conn.Exec(t.Context(), "UPDATE customers SET name = 'taken' WHERE business_id = '"+bizB+"'")
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("update of another business: %d rows, %v", tag.RowsAffected(), err)
	}
	_, err = conn.Exec(t.Context(), `INSERT INTO customers (id, business_id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language)
		VALUES ('99000000-0000-7000-8000-000000000001', '`+bizB+`', 'C', '', '', '', '', 'DE', '', '', 'de-DE')`)
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("insert into another business: %v", err)
	}
}

func TestWhatNeverChanges(t *testing.T) {
	t.Parallel()
	database := seededAssets(t)
	exec(t, connect(t, database.Owner), `INSERT INTO booking_receipt_changes (id, business_id, booking_id, revision, receipt_id, created_by)
SELECT uuidv7(), business_id, id, 1, receipt_id, created_by FROM bookings WHERE kind = 'expense'`)
	const issued, pdf, period, event = "14000000-0000-7000-8000-00000000000a", "19000000-0000-7000-8000-00000000000a",
		"12000000-0000-7000-8000-00000000000a", "20000000-0000-7000-8000-00000000000a"
	statements := []string{
		"UPDATE documents SET notes = 'x' WHERE id = '" + issued + "'",
		"UPDATE documents SET state = 'draft' WHERE id = '" + issued + "'",
		"DELETE FROM documents WHERE id = '" + issued + "'",
		"UPDATE document_lines SET description = 'x' WHERE document_id = '" + issued + "'",
		"DELETE FROM document_lines WHERE document_id = '" + issued + "'",
		"UPDATE document_lines SET document_id = '" + issued + "', position = 9 WHERE id = '17000000-0000-7000-8000-00000000000a'",
		"INSERT INTO document_lines (id, business_id, document_id, position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad) " +
			"VALUES ('98000000-0000-7000-8000-000000000001', '" + bizA + "', '" + issued + "', 2, 'd', 1, 'hour', 1, 0)",
		"UPDATE document_pdfs SET template_version = 'x' WHERE id = '" + pdf + "'",
		"DELETE FROM document_pdfs WHERE id = '" + pdf + "'",
		"UPDATE document_xmls SET specification = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM document_xmls WHERE business_id = '" + bizA + "'",
		"TRUNCATE document_xmls",
		"UPDATE vat_regime_periods SET note = 'x' WHERE id = '" + period + "'",
		"DELETE FROM vat_regime_periods WHERE id = '" + period + "'",
		"UPDATE audit_events SET action = 'x' WHERE id = '" + event + "'",
		"DELETE FROM audit_events WHERE id = '" + event + "'",
		"UPDATE document_numbers SET last_number = 0 WHERE business_id = '" + bizA + "'",
		"DELETE FROM document_numbers WHERE business_id = '" + bizA + "'",
		"TRUNCATE documents CASCADE",
		"TRUNCATE document_lines",
		"TRUNCATE document_pdfs",
		"TRUNCATE vat_regime_periods",
		"TRUNCATE audit_events",
		"TRUNCATE document_numbers",
		"UPDATE bookings SET description = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM bookings WHERE business_id = '" + bizA + "'",
		"UPDATE booking_lines SET net_cents = 1 WHERE business_id = '" + bizA + "'",
		"DELETE FROM booking_lines WHERE business_id = '" + bizA + "'",
		"UPDATE write_offs SET reason = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM write_offs WHERE business_id = '" + bizA + "'",
		"TRUNCATE bookings CASCADE",
		"TRUNCATE booking_lines",
		"TRUNCATE booking_receipt_changes",
		"UPDATE booking_receipt_changes SET revision = 2",
		"DELETE FROM booking_receipt_changes",
		"TRUNCATE write_offs",
		"UPDATE files SET original_name = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM files WHERE business_id = '" + bizA + "'",
		"TRUNCATE files CASCADE",
		"UPDATE assets SET name = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM assets WHERE business_id = '" + bizA + "'",
		"TRUNCATE assets CASCADE",
		"UPDATE asset_reversals SET updated_at = now() WHERE business_id = '" + bizA + "'",
		"DELETE FROM asset_reversals WHERE business_id = '" + bizA + "'",
		"TRUNCATE asset_reversals CASCADE",
		"UPDATE asset_disposals SET kind = 'sale' WHERE business_id = '" + bizA + "'",
		"DELETE FROM asset_disposals WHERE business_id = '" + bizA + "'",
		"TRUNCATE asset_disposals CASCADE",
		"UPDATE tax_year_assignments SET tax_year = 2025 WHERE business_id = '" + bizA + "'",
		"DELETE FROM tax_year_assignments WHERE business_id = '" + bizA + "'",
		"TRUNCATE tax_year_assignments",
		"UPDATE manual_amounts SET amount_cents = 1 WHERE business_id = '" + bizA + "'",
		"DELETE FROM manual_amounts WHERE business_id = '" + bizA + "'",
		"TRUNCATE manual_amounts",
		"UPDATE year_closings SET note = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM year_closings WHERE business_id = '" + bizA + "'",
		"TRUNCATE year_closings CASCADE",
		"UPDATE year_reopenings SET reason = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM year_reopenings WHERE business_id = '" + bizA + "'",
		"TRUNCATE year_reopenings",
		"UPDATE bank_imports SET original_name = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM bank_imports WHERE business_id = '" + bizA + "'",
		"TRUNCATE bank_imports CASCADE",
		"UPDATE bank_transactions SET purpose = 'x' WHERE business_id = '" + bizA + "'",
		"DELETE FROM bank_transactions WHERE business_id = '" + bizA + "'",
		"TRUNCATE bank_transactions CASCADE",
		"UPDATE bank_matches SET transaction_id = NULL WHERE business_id = '" + bizA + "'",
		"DELETE FROM bank_matches WHERE business_id = '" + bizA + "'",
		"TRUNCATE bank_matches",
		"UPDATE bank_transaction_marks SET mark = 'none' WHERE business_id = '" + bizA + "'",
		"DELETE FROM bank_transaction_marks WHERE business_id = '" + bizA + "'",
		"TRUNCATE bank_transaction_marks",
	}
	for name, url := range map[string]string{"app": database.App, "owner": database.Owner, "app with deletion setting": database.App} {
		t.Run(name, func(t *testing.T) {
			conn := connect(t, url)
			exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
			if name == "app with deletion setting" {
				exec(t, conn, "SELECT set_config('app.deleted_business', '"+bizA+"', false)")
			}
			for _, stmt := range statements {
				if _, err := conn.Exec(t.Context(), stmt); err == nil {
					t.Errorf("no error: %s", stmt)
				}
			}
		})
	}
}

func TestMigrationsUpDownUp(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	logger := slog.New(slog.DiscardHandler)
	if err := db.MigrateDown(t.Context(), database.Owner, 0); err != nil {
		t.Fatal(err)
	}
	conn := connect(t, database.Owner)
	if left := column(t, conn, "SELECT tablename::text FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'"); len(left) != 0 {
		t.Errorf("tables left after down: %v", left)
	}
	if err := db.Migrate(t.Context(), database.Owner, logger); err != nil {
		t.Fatal(err)
	}
	// The schema takes rows again.
	exec(t, conn, seedUsers+seedBusiness(bizA))
}

func TestCheckAppRole(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	for name, tt := range map[string]struct {
		url  string
		want bool
	}{"app": {database.App, true}, "owner": {database.Owner, false}, "superuser": {database.Admin, false}} {
		pool, err := pgxpool.New(t.Context(), tt.url)
		if err != nil {
			t.Fatal(err)
		}
		err = db.CheckAppRole(t.Context(), pool)
		pool.Close()
		if (err == nil) != tt.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An owner without BYPASSRLS would leave everyone without a business, so the migration refuses it.
func TestMigrateNeedsBypassRLS(t *testing.T) {
	t.Parallel()
	database := dbtest.NewEmpty(t)
	admin := connect(t, database.Admin)
	exec(t, admin, "GRANT ALL ON SCHEMA public TO solobill_app")
	err := db.Migrate(t.Context(), database.App, slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "BYPASSRLS") {
		t.Errorf("Migrate = %v, want a refusal that names BYPASSRLS", err)
	}
}

func TestDeleteOnlyConfirmedBusiness(t *testing.T) {
	t.Parallel()
	database := seededBusinesses(t)
	owner := connect(t, database.Owner)
	app := connect(t, database.App)
	exec(t, app, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	exec(t, owner, "INSERT INTO account_deletion_confirmations (id,user_id,business_ids) VALUES (uuidv7(),'"+userID+"',ARRAY['"+bizA+"'::uuid])")
	const remove = "SELECT solobill_delete_business($1,$2)"
	if _, err := app.Exec(t.Context(), remove, bizA, userID); err == nil {
		t.Fatal("deleted before acceptance")
	}
	exec(t, owner, "INSERT INTO accounts_go.account_deletions (account_id,requested_at) VALUES ('"+userID+"',now())")
	if _, err := app.Exec(t.Context(), remove, bizB, userID); err == nil {
		t.Fatal("deleted without confirmation")
	}
	exec(t, owner, "INSERT INTO users (id,email,name) VALUES ('00000000-0000-7000-8000-000000000002','reader@example.org','Reader')")
	exec(t, owner, "INSERT INTO memberships (id,business_id,user_id,role) VALUES (uuidv7(),'"+bizA+"','00000000-0000-7000-8000-000000000002','read_only')")
	var deleted bool
	if err := app.QueryRow(t.Context(), remove, bizA, userID).Scan(&deleted); err != nil || deleted {
		t.Fatalf("with a reader = %v, %v", deleted, err)
	}
	exec(t, owner, "UPDATE memberships SET removed_at = now() WHERE business_id = '"+bizA+"' AND role = 'read_only'")
	tables := column(t, owner, "SELECT table_name::text FROM information_schema.columns WHERE table_schema='public' AND column_name='business_id'")
	snapshot := func() map[string][]string {
		t.Helper()
		rows := make(map[string][]string)
		for _, table := range tables {
			rows[table] = column(t, owner, "SELECT to_jsonb(b)::text FROM "+pgx.Identifier{table}.Sanitize()+" b WHERE business_id = '"+bizB+"' ORDER BY 1")
			if len(rows[table]) == 0 {
				t.Errorf("missing test rows for %s", table)
			}
		}
		return rows
	}
	before := snapshot()
	exec(t, app, "BEGIN")
	if err := app.QueryRow(t.Context(), remove, bizA, userID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("with no other member = %v, %v", deleted, err)
	}
	exec(t, app, "SELECT set_config('app.business_id', '"+bizB+"', true)")
	exec(t, app, "SAVEPOINT second_business")
	if _, err := app.Exec(t.Context(), "DELETE FROM document_pdfs WHERE business_id = '"+bizB+"'"); err == nil {
		t.Fatal("the deletion allowed deleting another business's PDF")
	}
	exec(t, app, "ROLLBACK TO second_business")
	exec(t, app, "COMMIT")
	if !cmp.Equal(before, snapshot()) {
		t.Error("the second business changed")
	}
	for _, table := range tables {
		if left := column(t, owner, "SELECT business_id::text FROM "+pgx.Identifier{table}.Sanitize()+" WHERE business_id = '"+bizA+"'"); len(left) != 0 {
			t.Errorf("%s still has rows", table)
		}
	}
	if got := column(t, owner, "SELECT id::text FROM businesses"); len(got) != 1 || got[0] != bizB {
		t.Errorf("businesses left = %v", got)
	}
}
