// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// An imported transaction is never deleted, so the way down refuses instead of losing one.
func TestBankImportsStopTheWayDown(t *testing.T) {
	t.Parallel()
	const before = 20261226111500
	err := db.MigrateDown(t.Context(), seededAssets(t).Owner, before)
	if err == nil || !strings.Contains(err.Error(), "imported bank transactions exist") {
		t.Errorf("the way down with an import: %v", err)
	}

	empty := seededTaxYears(t)
	if err := db.MigrateDown(t.Context(), empty.Owner, before); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), empty.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	exec(t, connect(t, empty.Owner), seedBank(bizA))
}
