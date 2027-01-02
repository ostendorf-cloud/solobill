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

// beforeAssets is the version of the last migration before the register of assets.
const beforeAssets = 20261226030000

// asset is an insert of an entry, with what a case changes.
type asset struct {
	name, group, method, life, gross, vat, cost, booking, position, year, value string
}

func opening() asset {
	return asset{
		name: "x", group: "vehicle", method: "linear", life: "36", gross: "100", vat: "0", cost: "100",
		booking: "NULL", position: "NULL", year: "2026", value: "50",
	}
}

func (a asset) insert() string {
	return `INSERT INTO assets (id, business_id, name, asset_group, method, acquired_on, useful_life_months, gross_cents,
		vat_cents, cost_cents, booking_id, booking_position, opening_year, opening_value_cents, created_by) VALUES ('` +
		nextID + `', '` + bizA + `', '` + a.name + `', '` + a.group + `', '` + a.method + `', '2025-05-01', ` + a.life +
		`, ` + a.gross + `, ` + a.vat + `, ` + a.cost + `, ` + a.booking + `, ` + a.position + `, ` + a.year + `, ` +
		a.value + `, '` + userID + `')`
}

func disposal(kind, value, reverses string) string {
	return `INSERT INTO asset_disposals (id, business_id, asset_id, kind, disposed_on, value_cents, reverses_id, created_by)
		VALUES ('` + nextID + `', '` + bizA + `', '50000000-0000-7000-8000-00000000000a', '` + kind + `', '2026-02-01', ` +
		value + `, ` + reverses + `, '` + userID + `')`
}

func TestAssetChecks(t *testing.T) {
	t.Parallel()
	conn := connect(t, seededAssets(t).App)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	with := func(change func(*asset)) string {
		a := opening()
		change(&a)
		return a.insert()
	}
	for name, tt := range map[string]struct{ want, statement string }{
		"no name":            {"assets_name_check", with(func(a *asset) { a.name = "" })},
		"another group":      {"assets_asset_group_check", with(func(a *asset) { a.group = "land" })},
		"another method":     {"assets_method_check", with(func(a *asset) { a.method, a.life = "sum", "NULL" })},
		"a long life":        {"assets_useful_life_months_check", with(func(a *asset) { a.life = "601" })},
		"no life":            {"assets_life", with(func(a *asset) { a.life = "NULL" })},
		"an intangible pool": {"assets_movable", with(func(a *asset) { a.group, a.method, a.life = "intangible", "pool", "NULL" })},
		"all of it VAT":      {"assets_check", with(func(a *asset) { a.vat = "100" })},
		"another base":       {"assets_cost", with(func(a *asset) { a.cost, a.value = "99", "1" })},
		"no source":          {"assets_source", with(func(a *asset) { a.year, a.value = "NULL", "NULL" })},
		"two sources":        {"assets_source", with(func(a *asset) { a.booking, a.position = "'41000000-0000-7000-8000-00000000000a'", "1" })},
		"half a source":      {"assets_source", with(func(a *asset) { a.value = "NULL" })},
		"a line of another": {"assets_business_id_booking_id_booking_position_fkey", with(func(a *asset) {
			a.booking, a.position, a.year, a.value = "'41000000-0000-7000-8000-00000000000b'", "1", "NULL", "NULL"
		})},
		"more left":         {"assets_opening", with(func(a *asset) { a.value = "101" })},
		"the first year":    {"assets_opening", with(func(a *asset) { a.year = "2025" })},
		"another kind":      {"asset_disposals_kind_check", disposal("gift", "NULL", "NULL")},
		"a value of a sale": {"asset_disposals_value", disposal("sale", "1", "NULL")},
		"no value":          {"asset_disposals_value", disposal("withdrawal", "NULL", "NULL")},
		"reverses itself":   {"asset_disposals_check", disposal("loss", "NULL", "'"+nextID+"'")},
		"a computed category": {
			"booking_lines_category_check",
			line(lineID, "41000000-0000-7000-8000-00000000000a", "2", "pool_release", "0", "-1", "0", "-1"),
		},
	} {
		_, err := conn.Exec(t.Context(), tt.statement)
		var refusal *pgconn.PgError
		if !errors.As(err, &refusal) || refusal.ConstraintName != tt.want {
			t.Errorf("%s: %v, want %s", name, err, tt.want)
		}
	}
	exec(t, conn, opening().insert())
}

func purchase() string {
	return "BEGIN; " + expense("-100", "x", "'"+fileA+"'", "NULL") + "; " +
		line(lineID, nextID, "1", "asset_purchase", "0", "-100", "0", "-100") + "; COMMIT"
}

func TestAssetsMigrationKeepsTheRowsAndStopsTheWayDown(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]string{"an asset": seedAssets(bizA), "a purchase": purchase()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			database := seededFiles(t)
			logger := slog.New(slog.DiscardHandler)
			conn := connect(t, database.Owner)
			rows := func() string {
				out := older(t, conn)
				out = append(out, column(t, conn, "SELECT (to_jsonb(r) - 'payee')::text FROM bookings r ORDER BY id")...)
				out = append(out, column(t, conn, "SELECT (to_jsonb(r) - 'description')::text FROM booking_lines r ORDER BY id")...)
				return strings.Join(out, "\n")
			}
			before := rows()
			up := func() error { return db.Migrate(t.Context(), database.Owner, logger) }
			down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforeAssets) }
			for _, run := range []func() error{down, up, down, up} {
				if err := run(); err != nil {
					t.Fatal(err)
				}
				if after := rows(); after != before {
					t.Errorf("rows changed:\n%s\n%s", before, after)
				}
			}
			exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
			exec(t, conn, tt)
			if err := down(); err == nil || !strings.Contains(err.Error(), "cannot go back") {
				t.Errorf("down = %v", err)
			}
		})
	}
}
