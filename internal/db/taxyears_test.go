// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// The rows of seededBooks: the account, and the payment of 3 January 2026 of the first business.
const (
	account = "30000000-0000-7000-8000-00000000000a"
	payment = "31000000-0000-7000-8000-00000000000a"
)

// yearBooking is one of other income with its line, or the reversal of one.
func yearBooking(n int, day, reverses string) string {
	id := "'7" + strconv.Itoa(n) + "000000-0000-7000-8000-00000000000a'"
	line := "'8" + strconv.Itoa(n) + "000000-0000-7000-8000-00000000000a'"
	of, gross := "NULL", "100"
	if reverses != "" {
		of, gross = "'"+reverses+"'", "-100"
	}
	return `BEGIN; INSERT INTO bookings (id, business_id, kind, money_account_id, payment_date, gross_cents, line_count, description, reverses_id, created_by)
		VALUES (` + id + `, '` + bizA + `', 'other_income', '` + account + `', '` + day + `', ` + gross + `, 1, 'd', ` + of + `, '` + userID + `');
		INSERT INTO booking_lines (id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents, vat_cents, gross_cents)
		VALUES (` + line + `, '` + bizA + `', ` + id + `, 1, 'vat_refund', 0, ` + gross + `, 0, ` + gross + `); COMMIT;`
}

func closeYear(n, year int) string {
	return `INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, note, created_by)
		VALUES ('9` + strconv.Itoa(n) + `000000-0000-7000-8000-00000000000a', '` + bizA + `', ` + strconv.Itoa(year) + `, ` + strconv.Itoa(n) +
		`, 'f', sha256('f'), '', '` + userID + `')`
}

func yearAsset(n int, acquired string, openingYear int) string {
	opening, value := "NULL", "NULL"
	if openingYear != 0 {
		opening, value = strconv.Itoa(openingYear), "10"
	}
	return `INSERT INTO assets (id, business_id, name, asset_group, method, acquired_on, useful_life_months, gross_cents, vat_cents, cost_cents, opening_year, opening_value_cents, created_by)
		VALUES ('6` + strconv.Itoa(n) + `000000-0000-7000-8000-00000000000a', '` + bizA + `', 'A', 'office_equipment', 'linear', '` + acquired +
		`', 36, 100, 0, 100, ` + opening + `, ` + value + `, '` + userID + `')`
}

// refusedYear runs sql and wants the refusal of the closed year.
func refusedYear(t *testing.T, conn *pgx.Conn, sql, year string) {
	t.Helper()
	_, err := conn.Exec(t.Context(), sql)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "SB001" || pg.Detail != year {
		t.Errorf("%v, want the year %s closed\n%s", err, year, sql)
	}
	// A failed batch can leave its transaction open.
	exec(t, conn, "ROLLBACK")
}

func appOf(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	conn := connect(t, url)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	return conn
}

func TestAClosedYearIsLocked(t *testing.T) {
	t.Parallel()
	database := seededFiles(t)
	conn := appOf(t, database.App)

	exec(t, conn, yearBooking(1, "2025-03-01", ""))
	exec(t, conn, yearBooking(2, "2025-12-29", ""))
	// The booking of 2025 counts in 2026 after an assignment.
	assignment := func(n, revision, year int, booking string) string {
		return `INSERT INTO tax_year_assignments (id, business_id, booking_id, revision, tax_year, created_by)
			VALUES ('5` + strconv.Itoa(n) + `000000-0000-7000-8000-00000000000a', '` + bizA + `', '` + booking + `', ` +
			strconv.Itoa(revision) + `, ` + strconv.Itoa(year) + `, '` + userID + `')`
	}
	const early, late = "71000000-0000-7000-8000-00000000000a", "72000000-0000-7000-8000-00000000000a"
	exec(t, conn, assignment(1, 1, 2026, late))
	exec(t, conn, closeYear(1, 2025))

	change := func(booking string) string {
		return `INSERT INTO booking_receipt_changes (id, business_id, booking_id, revision, receipt_id, created_by)
VALUES (uuidv7(), '` + bizA + `', '` + booking + `', 1, '` + fileA + `', '` + userID + `')`
	}
	refusedYear(t, conn, change(early), "2025")
	exec(t, conn, change(late))
	refusedYear(t, conn, yearBooking(3, "2025-06-01", ""), "2025")
	refusedYear(t, conn, yearBooking(3, "2025-06-01", early), "2025")
	refusedYear(t, conn, assignment(2, 1, 2026, early), "2025")
	refusedYear(t, conn, assignment(2, 2, 2025, late), "2025")
	refusedYear(t, conn, closeYear(2, 2025), "2025")
	refusedYear(t, conn, `INSERT INTO manual_amounts (id, business_id, tax_year, key, revision, amount_cents, note, created_by)
		VALUES ('61000000-0000-7000-8000-00000000000a', '`+bizA+`', 2025, 'commute_costs', 1, 1, 'n', '`+userID+`')`, "2025")
	// The reversal of the assigned booking counts in 2026, which is open.
	exec(t, conn, yearBooking(3, "2025-12-29", late))

	// An asset changes every year from its first one on.
	refusedYear(t, conn, yearAsset(1, "2024-05-01", 2024), "2025")
	refusedYear(t, conn, yearAsset(1, "2020-05-01", 2025), "2025")
	exec(t, conn, yearAsset(1, "2020-05-01", 2026))
	exec(t, conn, yearAsset(2, "2026-05-01", 2027))
	disposal := func(day string) string {
		return `INSERT INTO asset_disposals (id, business_id, asset_id, kind, disposed_on, created_by)
			VALUES ('65000000-0000-7000-8000-00000000000a', '` + bizA + `', '61000000-0000-7000-8000-00000000000a', 'loss', '` + day + `', '` + userID + `')`
	}
	refusedYear(t, conn, disposal("2025-03-01"), "2025")
	exec(t, conn, disposal("2026-03-01"))
	reversal := `INSERT INTO asset_reversals (id, business_id, asset_id, created_by)
		VALUES ('66000000-0000-7000-8000-00000000000a', '` + bizA + `', '62000000-0000-7000-8000-00000000000a', '` + userID + `')`
	exec(t, conn, closeYear(3, 2027))
	refusedYear(t, conn, reversal, "2027")

	// An opened year takes bookings again.
	reopen := `INSERT INTO year_reopenings (id, business_id, closing_id, reason, created_by)
		VALUES ('67000000-0000-7000-8000-00000000000a', '` + bizA + `', '91000000-0000-7000-8000-00000000000a', 'r', '` + userID + `')`
	exec(t, conn, reopen)
	exec(t, conn, change(early))
	exec(t, conn, yearBooking(4, "2025-06-01", ""))
	exec(t, conn, assignment(2, 1, 2026, early))

	// Write-offs move no money and stay possible.
	exec(t, conn, closeYear(4, 2026))
	exec(t, conn, `INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, created_by)
		VALUES ('68000000-0000-7000-8000-00000000000a', '`+bizA+`', '14000000-0000-7000-8000-00000000000a', 1, 'r', '`+userID+`')`)
	// The payment of 2026 cannot be reversed any more.
	refusedYear(t, conn, yearBooking(5, "2026-01-03", payment), "2026")
}

// A booking that arrives while a year is being closed waits for the close and is then refused.
func TestABookingWaitsForARunningClose(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	closing, booker := appOf(t, database.App), appOf(t, database.App)
	exec(t, closing, "BEGIN; SELECT id FROM businesses WHERE id = '"+bizA+"' FOR NO KEY UPDATE; "+closeYear(1, 2025))

	done := make(chan error, 1)
	go func() {
		_, err := booker.Exec(t.Context(), yearBooking(1, "2025-06-01", ""))
		done <- err
	}()
	// The booking is in once it waits for the lock of the close.
	watcher := connect(t, database.Admin)
	deadline := time.After(10 * time.Second)
	for waiting := 0; waiting == 0; {
		select {
		case err := <-done:
			t.Fatalf("the booking did not wait: %v", err)
		case <-deadline:
			t.Fatal("the booking never waited for a lock")
		default:
		}
		err := watcher.QueryRow(t.Context(), "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	exec(t, closing, "COMMIT")
	var pg *pgconn.PgError
	if err := <-done; !errors.As(err, &pg) || pg.Code != "SB001" {
		t.Errorf("the booking after the close: %v", err)
	}
}

// closeWithSchedule is a close that stores an asset schedule and the hash of it, both as SQL.
func closeWithSchedule(schedule, sum string) string {
	return `INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, asset_schedule, asset_schedule_sha256, note, created_by)
		VALUES ('91000000-0000-7000-8000-00000000000a', '` + bizA + `', 2025, 1, 'f', sha256('f'), ` + schedule + `, ` + sum + `, '', '` + userID + `')`
}

// A close has an asset schedule with its hash or neither, and the stored one never changes.
func TestTheAssetScheduleOfAClose(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	conn := appOf(t, database.App)
	for name, sql := range map[string]string{
		"no hash":      closeWithSchedule("'s'", "NULL"),
		"no schedule":  closeWithSchedule("NULL", "sha256('s')"),
		"a wrong hash": closeWithSchedule("'s'", "sha256('t')"),
	} {
		_, err := conn.Exec(t.Context(), sql)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.ConstraintName != "year_closings_asset_schedule" {
			t.Errorf("%s: %v", name, err)
		}
	}
	exec(t, conn, closeWithSchedule("'s'", "sha256('s')"))
	for name, url := range map[string]string{"app": database.App, "owner": database.Owner} {
		_, err := appOf(t, url).Exec(t.Context(), "UPDATE year_closings SET asset_schedule = 't', asset_schedule_sha256 = sha256('t')")
		if err == nil {
			t.Errorf("%s changed a stored schedule", name)
		}
	}
}

// The way down refuses to lose a stored asset schedule, and goes without one.
func TestAssetScheduleDownRefusesToLoseOne(t *testing.T) {
	t.Parallel()
	const before = 20261226111500
	logger := slog.New(slog.DiscardHandler)

	full := seededBooks(t)
	exec(t, appOf(t, full.App), closeWithSchedule("'s'", "sha256('s')"))
	if err := db.MigrateDown(t.Context(), full.Owner, before); err == nil {
		t.Error("the way down lost an asset schedule")
	}

	without := seededBooks(t)
	exec(t, appOf(t, without.App), closeYear(1, 2025))
	if err := db.MigrateDown(t.Context(), without.Owner, before); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), without.Owner, logger); err != nil {
		t.Fatal(err)
	}
}

// The way down refuses to lose a close, and the schema goes up again.
func TestTaxYearsDownRefusesToLoseRows(t *testing.T) {
	t.Parallel()
	const before = 20261226060000
	logger := slog.New(slog.DiscardHandler)

	full := seededTaxYears(t)
	if err := db.MigrateDown(t.Context(), full.Owner, before); err == nil {
		t.Error("the way down lost closed years")
	}

	empty := seededBooks(t)
	if err := db.MigrateDown(t.Context(), empty.Owner, before); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), empty.Owner, logger); err != nil {
		t.Fatal(err)
	}
	exec(t, appOf(t, empty.App), yearBooking(1, "2025-06-01", ""))
}
