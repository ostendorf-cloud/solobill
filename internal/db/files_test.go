// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// beforeFiles is the version of the last migration before the stored files.
const beforeFiles = 20261226012436

const (
	fileA   = "40000000-0000-7000-8000-00000000000a"
	fileB   = "40000000-0000-7000-8000-00000000000b"
	newFile = "43000000-0000-7000-8000-000000000001"
)

func file(key, version, sum, size, contentType, lock string) string {
	return `INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type,
		original_name, lock_mode, retain_until, uploaded_by) VALUES ('` + newFile + `', '` + bizA + `', 'receipt', ` + key +
		`, '` + version + `', ` + sum + `, ` + size + `, '` + contentType + `', 'x', '` + lock + `', now(), '` + userID + `')`
}

func expense(gross, description, receipt, reverses string) string {
	return `INSERT INTO bookings (id, business_id, kind, money_account_id, payment_date, gross_cents, line_count,
		description, receipt_id, reverses_id, created_by) VALUES ('` + nextID + `', '` + bizA + `', 'expense', '` + accountA +
		`', '2026-01-03', ` + gross + `, 1, '` + description + `', ` + receipt + `, ` + reverses + `, '` + userID + `')`
}

func TestFileChecks(t *testing.T) {
	t.Parallel()
	conn := connect(t, seededFiles(t).App)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	key := "'" + bizA + "/" + newFile + "'"
	goodLine := line(lineID, nextID, "1", "goods", "0", "-100", "0", "-100")
	for name, tt := range map[string]struct {
		want       string
		statements []string
	}{
		"a key of another file":    {"files_key", []string{file("'"+bizA+"/"+fileA+"'", "v", "sha256('x')", "1", "application/pdf", "none")}},
		"a lock without a version": {"files_locked_version", []string{file(key, "", "sha256('x')", "1", "application/pdf", "governance")}},
		"a short hash":             {"files_sha256_check", []string{file(key, "v", "'x'", "1", "application/pdf", "none")}},
		"an empty file":            {"files_size_bytes_check", []string{file(key, "v", "sha256('x')", "0", "application/pdf", "none")}},
		"another type":             {"files_content_type_check", []string{file(key, "v", "sha256('x')", "1", "text/html", "none")}},
		"an expense without one":   {"bookings_receipt", []string{expense("-100", "x", "NULL", "NULL"), goodLine}},
		"a receipt of another":     {"bookings_receipt_file", []string{expense("-100", "x", "'"+fileB+"'", "NULL"), goodLine}},
		"an expense without text":  {"bookings_expense", []string{expense("-100", "", "'"+fileA+"'", "NULL"), goodLine}},
		"a positive expense":       {"bookings_expense", []string{expense("100", "x", "'"+fileA+"'", "NULL"), line(lineID, nextID, "1", "goods", "0", "100", "0", "100")}},
		"a negative reversal":      {"bookings_expense", []string{expense("-100", "x", "'"+fileA+"'", "'41000000-0000-7000-8000-00000000000a'"), goodLine}},
		"a logo of another":        {"businesses_logo", []string{"UPDATE businesses SET logo_file_id = '" + fileB + "' WHERE id = '" + bizA + "'"}},
	} {
		tx, err := conn.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range tt.statements {
			if _, err = tx.Exec(t.Context(), statement); err != nil {
				break
			}
		}
		var refusal *pgconn.PgError
		if !errors.As(err, &refusal) || refusal.ConstraintName != tt.want {
			t.Errorf("%s: %v, want %s", name, err, tt.want)
		}
		_ = tx.Rollback(t.Context())
	}
	exec(t, conn, "BEGIN; "+file(key, "", "sha256('x')", "1", "application/xml", "none")+"; "+
		expense("-100", "x", "'"+newFile+"'", "NULL")+"; "+goodLine+"; COMMIT")
	// The function of verify-files shows the businesses and no row of them.
	exec(t, conn, "SELECT set_config('app.business_id', '', false)")
	if got := column(t, conn, "SELECT business_id::text FROM solobill_businesses_with_files() ORDER BY 1"); len(got) != 2 {
		t.Errorf("businesses with files = %v", got)
	}
}

func TestFilesMigrationKeepsTheRowsAndStopsTheWayDown(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	logger := slog.New(slog.DiscardHandler)
	conn := connect(t, database.Owner)
	rows := func() string {
		out := older(t, conn)
		out = append(out, column(t, conn, "SELECT (to_jsonb(r) - 'receipt_id')::text FROM bookings r ORDER BY id")...)
		out = append(out, column(t, conn, "SELECT to_jsonb(r)::text FROM booking_lines r ORDER BY id")...)
		return strings.Join(out, "\n")
	}
	before := rows()
	up := func() error { return db.Migrate(t.Context(), database.Owner, logger) }
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforeFiles) }
	for _, run := range []func() error{down, up, down, up} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if after := rows(); after != before {
			t.Errorf("rows changed:\n%s\n%s", before, after)
		}
	}
	exec(t, conn, seedFiles(bizA))
	if err := down(); err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("down with files = %v", err)
	}
}

func TestBookingReceiptMigration(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, 20261229160100) }
	if err := down(); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, yearBooking(1, "2025-01-01", ""))
	const snapshot = "SELECT to_jsonb(b)::text FROM bookings b ORDER BY id"
	before := column(t, conn, snapshot)
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if strings.Join(before, "\n") != strings.Join(column(t, conn, snapshot), "\n") {
		t.Fatal("the migration changed bookings")
	}
	exec(t, conn, `INSERT INTO booking_receipt_changes (id,business_id,booking_id,revision,receipt_id,created_by)
 SELECT uuidv7(),business_id,id,1,receipt_id,created_by FROM bookings WHERE kind='expense'`)
	if err := down(); err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("rollback with history = %v", err)
	}
}
