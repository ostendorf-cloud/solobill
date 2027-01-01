// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

const beforeEInvoices = 20261226050000

func TestEInvoiceChecks(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	exec(t, conn, seedXML(bizA))
	for name, statement := range map[string]string{
		"an unknown tax case":                "UPDATE documents SET tax_case = 'export' WHERE id = '" + docDraft + "'",
		"a reason without its case":          "UPDATE documents SET tax_exemption_reason = 'x' WHERE id = '" + docDraft + "'",
		"a case of the standard regime only": "UPDATE documents SET tax_case = 'reverse_charge' WHERE id = '" + docDraft + "'",
		"a wrong checksum": "INSERT INTO document_xmls (id, business_id, document_id, specification, content, sha256) VALUES " +
			"('99000000-0000-7000-8000-000000000002', '" + bizA + "', '" + docDraft + "', 's', 'xml', sha256('other'))",
		"a second XML of one document": "INSERT INTO document_xmls (id, business_id, document_id, specification, content, sha256) VALUES " +
			"('99000000-0000-7000-8000-000000000003', '" + bizA + "', '" + docIssued + "', 's', 'xml', sha256('xml'))",
		"a tax case of an issued document": "UPDATE documents SET tax_case = 'eu_service' WHERE id = '" + docIssued + "'",
	} {
		if _, err := conn.Exec(t.Context(), statement); err == nil {
			t.Errorf("%s got in", name)
		}
	}
	exec(t, conn, "UPDATE documents SET tax_case = 'eu_service' WHERE id = '"+docDraft+"'")
}

func TestEInvoicesMigrationKeepsTheRowsAndStopsTheWayDown(t *testing.T) {
	t.Parallel()
	for name, statement := range map[string]string{
		"a stored XML":     seedXML(bizA),
		"another tax case": "UPDATE documents SET tax_case = 'eu_service' WHERE id = '" + docDraft + "'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			database := seeded(t)
			conn := connect(t, database.Owner)
			logger := slog.New(slog.DiscardHandler)
			up := func() error { return db.Migrate(t.Context(), database.Owner, logger) }
			down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforeEInvoices) }
			rows := func() []string {
				var out []string
				for _, table := range []string{"businesses", "customers", "documents"} {
					out = append(out, column(t, conn, "SELECT (to_jsonb(r) - ARRAY['contact_name', 'buyer_reference', 'tax_case', "+
						"'tax_exemption_reason', 'imported', 'owner', 'subject', 'payment_term_id', 'payment_days', 'payment_date', 'cash_account_id', 'payment_text_override', 'payment_date_override', 'discount_reason', 'imported_quote_status', 'introduction'])::text FROM "+table+" r ORDER BY id")...)
				}
				return out
			}
			before := rows()
			for _, run := range []func() error{down, up} {
				if err := run(); err != nil {
					t.Fatal(err)
				}
				if diff := cmp.Diff(before, rows()); diff != "" {
					t.Errorf("rows (-before +after):\n%s", diff)
				}
			}
			exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
			exec(t, conn, statement)
			if err := down(); err == nil || !strings.Contains(err.Error(), "cannot go back") {
				t.Errorf("down = %v", err)
			}
		})
	}
}
