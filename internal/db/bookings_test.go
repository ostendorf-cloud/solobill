// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// beforePayments is the version of the last migration before the bookkeeping.
const beforePayments = 20261225231620

const (
	accountA  = "30000000-0000-7000-8000-00000000000a"
	bookingA  = "31000000-0000-7000-8000-00000000000a"
	writeOffA = "33000000-0000-7000-8000-00000000000a"
	nextID    = "34000000-0000-7000-8000-000000000001"
	lineID    = "35000000-0000-7000-8000-000000000001"
	otherID   = "35000000-0000-7000-8000-000000000002"
)

func booking(kind, document, gross, lines, description, reverses string) string {
	return `INSERT INTO bookings (id, business_id, kind, document_id, money_account_id, payment_date, gross_cents,
		line_count, description, reverses_id, created_by) VALUES ('` + nextID + `', '` + bizA + `', '` + kind + `', ` + document +
		`, '` + accountA + `', '2026-01-03', ` + gross + `, ` + lines + `, '` + description + `', ` + reverses + `, '` + userID + `')`
}

func line(id, bookingID, position, category, rate, net, vat, gross string) string {
	return `INSERT INTO booking_lines (id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents,
		vat_cents, gross_cents) VALUES ('` + id + `', '` + bizA + `', '` + bookingID + `', ` + position + `, '` + category +
		`', ` + rate + `, ` + net + `, ` + vat + `, ` + gross + `)`
}

func TestBookingChecks(t *testing.T) {
	t.Parallel()
	conn := connect(t, seededBooks(t).App)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	document := "'" + docIssued + "'"
	good := booking("payment", document, "100", "1", "", "NULL")
	goodLine := line(lineID, nextID, "1", "taxable_income", "1900", "84", "16", "100")

	// The trigger that checks a whole booking has no constraint name, only its message.
	const whole = "do not add up to it"
	for name, tt := range map[string]struct {
		want       string
		statements []string
	}{
		"a booking without lines":  {whole, []string{good}},
		"lines with a wrong sum":   {whole, []string{good, line(lineID, nextID, "1", "taxable_income", "0", "99", "0", "99")}},
		"a wrong number of lines":  {whole, []string{booking("payment", document, "100", "2", "", "NULL"), goodLine}},
		"a line added later":       {whole, []string{line(lineID, bookingA, "2", "taxable_income", "0", "1", "0", "1")}},
		"two lines that cancel":    {whole, []string{line(lineID, bookingA, "2", "taxable_income", "0", "1", "0", "1"), line(otherID, bookingA, "3", "taxable_income", "0", "-1", "0", "-1")}},
		"a payment of nothing":     {"bookings_gross_cents_check", []string{booking("payment", document, "0", "1", "", "NULL"), goodLine}},
		"a payment of no invoice":  {"bookings_document", []string{booking("payment", "NULL", "100", "1", "", "NULL"), goodLine}},
		"income of an invoice":     {"bookings_document", []string{booking("other_income", document, "100", "1", "x", "NULL"), goodLine}},
		"income without a text":    {"bookings_other_income", []string{booking("other_income", "NULL", "100", "1", "", "NULL"), goodLine}},
		"negative income":          {"bookings_other_income", []string{booking("other_income", "NULL", "-100", "1", "x", "NULL"), line(lineID, nextID, "1", "vat_refund", "0", "-100", "0", "-100")}},
		"an unknown kind":          {"bookings_kind_check", []string{booking("transfer", "NULL", "100", "1", "x", "NULL"), goodLine}},
		"a reversal of itself":     {"bookings_check", []string{booking("payment", document, "100", "1", "", "'"+nextID+"'"), goodLine}},
		"half a service period":    {"bookings_service_dates", []string{strings.Replace(strings.Replace(good, "gross_cents,", "gross_cents, service_date_from,", 1), "100, 1", "100, '2026-01-01', 1", 1), goodLine}},
		"a derived category":       {"booking_lines_category_check", []string{good, line(lineID, nextID, "1", "input_vat", "0", "100", "0", "100")}},
		"tax without a rate":       {"booking_lines_no_vat", []string{good, line(lineID, nextID, "1", "taxable_income", "0", "84", "16", "100")}},
		"parts that do not add up": {"booking_lines_check", []string{good, line(lineID, nextID, "1", "taxable_income", "1900", "84", "15", "100")}},
		"a write-off of nothing": {"write_offs_amount_cents_check", []string{`INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, created_by)
			VALUES ('` + nextID + `', '` + bizA + `', ` + document + `, 0, 'r', '` + userID + `')`}},
		"a write-off without reason": {"write_offs_reason", []string{`INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, created_by)
			VALUES ('` + nextID + `', '` + bizA + `', ` + document + `, 1, '', '` + userID + `')`}},
		"a negative write-off": {"write_offs_reversal", []string{`INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, created_by)
			VALUES ('` + nextID + `', '` + bizA + `', ` + document + `, -1, 'r', '` + userID + `')`}},
		"an account of no type": {"money_accounts_type_check", []string{`INSERT INTO money_accounts (id, business_id, type, name)
			VALUES ('` + nextID + `', '` + bizA + `', 'card', 'x')`}},
		"an account without a name": {"money_accounts_name_check", []string{`INSERT INTO money_accounts (id, business_id, type, name)
			VALUES ('` + nextID + `', '` + bizA + `', 'cash', '')`}},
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
		// The checks of a whole booking run at the end of the transaction.
		if err == nil {
			err = tx.Commit(t.Context())
		}
		var refusal *pgconn.PgError
		if !errors.As(err, &refusal) || (refusal.ConstraintName != tt.want && !strings.Contains(refusal.Message, tt.want)) {
			t.Errorf("%s: %v, want %s", name, err, tt.want)
		}
		_ = tx.Rollback(t.Context())
	}
	exec(t, conn, "BEGIN; "+good+"; "+goodLine+"; COMMIT")
}

// older is every row of the tables that were there before the bookkeeping.
func older(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	var out []string
	for _, table := range []string{"businesses", "customers", "documents", "document_lines", "document_numbers", "users"} {
		// The logo is a column of a later migration, so it is not there on the older schema.
		out = append(out, column(t, conn, "SELECT (to_jsonb(r) - ARRAY['logo_file_id', 'contact_name', 'buyer_reference', 'tax_case', 'tax_exemption_reason', 'imported', 'owner', 'subject', 'payment_term_id', 'payment_days', 'payment_date', 'cash_account_id', 'payment_text_override', 'payment_date_override', 'discount_reason', 'imported_quote_status', 'introduction'])::text FROM "+table+" r ORDER BY id")...)
	}
	return out
}

func TestPaymentsMigrationKeepsTheRows(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	logger := slog.New(slog.DiscardHandler)
	conn := connect(t, database.Owner)
	before := older(t, conn)
	up := func() error { return db.Migrate(t.Context(), database.Owner, logger) }
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforePayments) }
	for _, run := range []func() error{down, up, down, up} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(before, older(t, conn)); diff != "" {
			t.Errorf("rows (-before +after):\n%s", diff)
		}
	}
}

func TestBookingsStopTheWayDown(t *testing.T) {
	t.Parallel()
	database := seededBooks(t)
	err := db.MigrateDown(t.Context(), database.Owner, beforePayments)
	if err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("down with bookings = %v", err)
	}
	conn := connect(t, database.Owner)
	if got := column(t, conn, "SELECT count(*)::text FROM bookings"); got[0] != "2" {
		t.Errorf("bookings kept = %v", got)
	}
	if got := column(t, conn, "SELECT count(*)::text FROM write_offs WHERE id = '"+writeOffA+"'"); got[0] != "1" {
		t.Errorf("write-offs kept = %v", got)
	}
}
