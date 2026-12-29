// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

func TestPaymentTermsMigration(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, 20261228234000) }
	if err := down(); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if got := column(t, conn, "SELECT name FROM payment_terms WHERE business_id='"+bizA+"' ORDER BY position"); len(got) != 5 || got[0] != "14 Tage" {
		t.Fatal(got)
	}
	for _, stmt := range []string{
		"UPDATE documents SET payment_date=current_date WHERE id='" + docDraft + "'",
		"UPDATE documents SET subject='changed' WHERE id='" + docIssued + "'",
		"UPDATE customers SET payment_term_id=(SELECT id FROM payment_terms WHERE business_id='" + bizB + "' AND is_default) WHERE business_id='" + bizA + "'",
	} {
		if _, err := conn.Exec(t.Context(), stmt); err == nil {
			t.Error(stmt)
		}
	}
	exec(t, conn, "UPDATE payment_terms SET name='Custom' WHERE is_default")
	if err := down(); err == nil {
		t.Fatal("lost custom terms")
	}
}
