// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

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
		out = append(out, column(t, conn, "SELECT (to_jsonb(r) - 'receipt_id' - 'payee')::text FROM bookings r ORDER BY id")...)
		out = append(out, column(t, conn, "SELECT (to_jsonb(r) - 'description')::text FROM booking_lines r ORDER BY id")...)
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

const (
	beforeBookingReceipts = 20261230001954
	beforeValidation      = 20261230003000
)

func TestBookingReceiptMigration(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforeBookingReceipts) }
	up := func() error { return db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)) }
	snapshot := func() (string, string) {
		var rows []string
		for _, query := range []string{
			"SELECT (to_jsonb(b)-'payee')::text FROM bookings b ORDER BY id",
			"SELECT (to_jsonb(l)-'description')::text FROM booking_lines l ORDER BY id",
			"SELECT to_jsonb(f)::text FROM files f ORDER BY id",
		} {
			rows = append(rows, column(t, conn, query)...)
		}
		data := strings.Join(rows, "\n")
		rows = nil
		for _, query := range []string{
			"SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname='bookings_receipt'",
			"SELECT pg_get_functiondef('solobill_delete_business(uuid,uuid)'::regprocedure)",
			"SELECT relname FROM pg_class WHERE relname LIKE '%booking_receipt%' ORDER BY relname",
			"SELECT pg_get_triggerdef(oid) FROM pg_trigger WHERE tgrelid='bookings'::regclass AND NOT tgisinternal ORDER BY tgname",
		} {
			rows = append(rows, column(t, conn, query)...)
		}
		return data, strings.Join(rows, "\n")
	}
	if err := down(); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, yearBooking(1, "2025-01-01", ""))
	before, old := snapshot()
	if err := up(); err != nil {
		t.Fatal(err)
	}
	after, current := snapshot()
	if after != before {
		t.Fatal("up changed seeded rows")
	}
	if err := down(); err != nil {
		t.Fatal(err)
	}
	if data, schema := snapshot(); data != before || schema != old {
		t.Fatal("down did not restore the previous schema and rows")
	}
	if err := up(); err != nil {
		t.Fatal(err)
	}
	if data, schema := snapshot(); data != before || schema != current {
		t.Fatal("second up differs")
	}
	// The previous writer omits receipt_id for income and supplies it for expenses.
	app := appOf(t, database.App)
	exec(t, app, yearBooking(2, "2025-03-01", ""))
	exec(t, app, "BEGIN; "+expense("-100", "paper", "'"+fileA+"'", "NULL")+"; "+line(lineID, nextID, "1", "goods", "0", "-100", "0", "-100")+"; COMMIT")
	linked := strings.Replace(yearBooking(3, "2025-04-01", ""), "reverses_id, created_by", "receipt_id, reverses_id, created_by", 1)
	exec(t, app, strings.Replace(linked, "'d', NULL", "'d', '"+fileA+"', NULL", 1))
	if err := down(); err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("rollback with initial income receipt = %v", err)
	}
}

func TestReceiptMigrationLocks(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	if err := db.MigrateDown(t.Context(), database.Owner, beforeValidation); err != nil {
		t.Fatal(err)
	}
	owner := connect(t, database.Owner)
	writer := appOf(t, database.App)
	done := make(chan error, 1)
	wait := func(mode string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case err := <-done:
				t.Fatalf("migration did not wait: %v", err)
			case <-deadline:
				t.Fatalf("migration never waited for %s", mode)
			default:
			}
			var waiting bool
			if err := owner.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM pg_locks WHERE relation='bookings'::regclass AND database=(SELECT oid FROM pg_database WHERE datname=current_database()) AND mode=$1 AND NOT granted)", mode).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				return
			}
		}
	}
	exec(t, owner, "BEGIN; LOCK bookings IN SHARE UPDATE EXCLUSIVE MODE")
	go func() { done <- db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)) }()
	wait("ShareUpdateExclusiveLock")
	exec(t, writer, "SET lock_timeout='2s'; SELECT id FROM bookings")
	exec(t, writer, yearBooking(1, "2025-01-01", ""))
	exec(t, owner, "COMMIT")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateDown(t.Context(), database.Owner, beforeValidation); err != nil {
		t.Fatal(err)
	}
	exec(t, writer, `BEGIN; INSERT INTO booking_receipt_changes (id,business_id,booking_id,revision,receipt_id,created_by)
 SELECT uuidv7(),business_id,id,1,receipt_id,created_by FROM bookings WHERE kind='expense'`)
	go func() { done <- db.MigrateDown(t.Context(), database.Owner, beforeBookingReceipts) }()
	wait("AccessExclusiveLock")
	exec(t, writer, "COMMIT")
	if err := <-done; err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("rollback with history = %v", err)
	}
	if len(column(t, writer, "SELECT id::text FROM booking_receipt_changes")) != 1 {
		t.Fatal("lost the revision")
	}
}

func TestExpenseTextMigration(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := connect(t, database.Owner)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, 20261230021918) }
	snapshot := func() string {
		var rows []string
		for _, query := range []string{
			"SELECT to_jsonb(b)::text FROM bookings b ORDER BY id",
			"SELECT to_jsonb(l)::text FROM booking_lines l ORDER BY id",
			"SELECT conname||pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid IN ('bookings'::regclass,'booking_lines'::regclass) ORDER BY conname",
		} {
			rows = append(rows, column(t, conn, query)...)
		}
		return strings.Join(rows, "\n")
	}
	var before, after string
	for i := range 2 {
		if err := down(); err != nil {
			t.Fatal(err)
		}
		if i > 0 && before != snapshot() {
			t.Fatal("down changed schema or data")
		}
		before = snapshot()
		if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
		if i > 0 && after != snapshot() {
			t.Fatal("up changed schema or data")
		}
		after = snapshot()
	}
	app := appOf(t, database.App)
	head := expense("-100", "x", "'"+fileA+"'", "NULL")
	detail := line(lineID, nextID, "1", "goods", "0", "-100", "0", "-100")
	withText := func(sql, key, value string) string {
		return strings.TrimSuffix(strings.Replace(sql, ") VALUES", ", "+key+") VALUES", 1), ")") + ", '" + value + "')"
	}
	for _, v := range []string{"  ", strings.Repeat("x", 501)} {
		if _, err := app.Exec(t.Context(), withText(head, "payee", v)); err == nil || !strings.Contains(err.Error(), "bookings_payee") {
			t.Fatalf("invalid payee: %v", err)
		}
		if _, err := app.Exec(t.Context(), head+";"+withText(detail, "description", v)); err == nil || !strings.Contains(err.Error(), "booking_lines_description") {
			t.Fatalf("invalid description: %v", err)
		}
	}
	exec(t, app, withText(head, "payee", "Shop")+";"+withText(detail, "description", "Ink"))
	if err := down(); err == nil || !strings.Contains(err.Error(), "no_payee") {
		t.Fatalf("unsafe downgrade: %v", err)
	}
	if _, err := app.Exec(t.Context(), "UPDATE booking_lines SET description='Other' WHERE id='"+lineID+"'"); err == nil {
		t.Fatal("changed a posted line")
	}
}
