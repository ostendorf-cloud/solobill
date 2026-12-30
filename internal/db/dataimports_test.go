// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

const beforeDataImport = 20261226215847

// seedImports adds one row to each table of the import of earlier years.
func seedImports(business string) string {
	n := business[len(business)-1:]
	id := func(kind string) string { return "'" + kind + "000000-0000-7000-8000-00000000000" + n + "'" }
	b := "'" + business + "'"
	return `
BEGIN;
INSERT INTO data_imports (id, business_id, original_name, content_sha256, added_count, known_count, created_by)
    VALUES (` + id("a0") + `, ` + b + `, 'a.zip', sha256('a'), 1, 0, '` + userID + `');
INSERT INTO data_import_rows (id, business_id, data_import_id, kind, reference, content, entity_id)
    VALUES (` + id("a1") + `, ` + b + `, ` + id("a0") + `, 'customer', 'c', '{}', ` + id("a0") + `);
INSERT INTO filed_statements (id, business_id, tax_year, revision, figures, figures_sha256, created_by)
    VALUES (` + id("a2") + `, ` + b + `, 2030, 1, 'f', sha256('f'), '` + userID + `');
COMMIT;
`
}

func insertFiled(year string) string {
	return `INSERT INTO filed_statements (id, business_id, tax_year, revision, figures, figures_sha256, created_by)
		VALUES ('a3000000-0000-7000-8000-00000000000a', '` + bizA + `', ` + year + `, 1, 'f', sha256('f'), '` + userID + `')`
}

func TestImportsAndFiledFiguresNeverChange(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	app := appOf(t, database.App)
	exec(t, app, seedImports(bizA))

	owner := connect(t, database.Owner)
	for _, table := range []string{"data_imports", "data_import_rows", "filed_statements"} {
		for _, sql := range []string{
			"UPDATE " + table + " SET updated_at = now()", "DELETE FROM " + table, "TRUNCATE " + table + " CASCADE",
		} {
			var pg *pgconn.PgError
			if _, err := owner.Exec(t.Context(), sql); !errors.As(err, &pg) || pg.Code != "23001" {
				t.Errorf("%s: %v, want it refused", sql, err)
			}
		}
	}
}

func TestFiledFiguresOfAClosedYearAreRefused(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	conn := appOf(t, database.App)
	exec(t, conn, closeYear(1, 2025))
	refusedYear(t, conn, insertFiled("2025"), "2025")
	exec(t, conn, insertFiled("2024"))
}

func TestOnlyAnIssuedInvoiceIsImported(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	owner := connect(t, database.Owner)
	for _, state := range []string{"'draft', 'invoice'", "'draft', 'offer'"} {
		_, err := owner.Exec(t.Context(), `INSERT INTO documents (id, business_id, state, type, customer_id, vat_regime, language,
			payment_terms, notes, customer_reference, revision, imported)
			SELECT 'a4000000-0000-7000-8000-00000000000a', business_id, `+state+`, id, 'standard', 'de-DE', '', '', '', 1, true
			FROM customers WHERE business_id = '`+bizA+`' LIMIT 1`)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.ConstraintName != "documents_imported" {
			t.Errorf("%s: %v, want documents_imported", state, err)
		}
	}
}

// The way down refuses to lose an import or filed figures, and the schema goes up again.
func TestDataImportDownRefusesToLoseRows(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	for _, rows := range []string{seedImports(bizA), insertFiled("2025")} {
		full := seededTaxYears(t)
		exec(t, appOf(t, full.App), rows)
		if err := db.MigrateDown(t.Context(), full.Owner, beforeDataImport); err == nil {
			t.Error("the way down lost rows")
		}
	}

	empty := seededTaxYears(t)
	if err := db.MigrateDown(t.Context(), empty.Owner, beforeDataImport); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), empty.Owner, logger); err != nil {
		t.Fatal(err)
	}
	exec(t, appOf(t, empty.App), seedImports(bizA))
}

func TestHistoricalPaymentMigration(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, 20261230003434) }
	snapshot := func() []string {
		return column(t, conn, `SELECT to_jsonb(d)::text FROM documents d
UNION ALL SELECT pg_get_functiondef('solobill_delete_business(uuid,uuid)'::regprocedure)
UNION ALL SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid IN
('documents'::regclass,'historical_payments'::regclass,'data_import_rows'::regclass) ORDER BY 1`)
	}
	before := snapshot()
	if err := down(); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, snapshot()); diff != "" {
		t.Fatal(diff)
	}
	exec(t, conn, `INSERT INTO historical_payments (id,business_id,document_id,payment_date,amount_cents)
SELECT uuidv7(),business_id,id,'2023-12-30',100 FROM documents WHERE state='issued' AND type='invoice'`)
	for _, statement := range []string{"DELETE FROM historical_payments", "UPDATE historical_payments SET amount_cents=200", "TRUNCATE historical_payments"} {
		var pg *pgconn.PgError
		if _, err := conn.Exec(t.Context(), statement); !errors.As(err, &pg) || pg.Code != "23001" {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := down(); err == nil || !strings.Contains(err.Error(), "historical payments exist") {
		t.Fatalf("lossy downgrade: %v", err)
	}
}
