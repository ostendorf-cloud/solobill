// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
)

// firstSchema is the version of the migration before quotes, corrections and discounts.
const firstSchema = 20261225152830

const (
	docIssued = "14000000-0000-7000-8000-00000000000a"
	docDraft  = "15000000-0000-7000-8000-00000000000a"
	customerA = "13000000-0000-7000-8000-00000000000a"
	quoteA    = "21000000-0000-7000-8000-00000000000a"
	fixA      = "22000000-0000-7000-8000-00000000000a"
)

// kept is every row of the tables the migration changes, without the columns it adds.
func kept(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	const added = `- ARRAY['quote_number_format', 'valid_until', 'source_quote_id', 'corrects_id', 'correction_base_id',
		'correction_seq', 'cancellation', 'discount_percent_permyriad', 'discount_amount_cents', 'logo_file_id', 'contact_name', 'buyer_reference', 'tax_case',
		'tax_exemption_reason', 'imported', 'owner', 'subject', 'payment_term_id', 'payment_days', 'payment_date', 'cash_account_id', 'payment_text_override', 'payment_date_override', 'discount_reason', 'imported_quote_status', 'introduction']`
	var out []string
	for _, table := range []string{"businesses", "documents", "document_lines", "document_numbers"} {
		out = append(out, column(t, conn, "SELECT (to_jsonb(r) "+added+")::text FROM "+table+" r ORDER BY id")...)
	}
	return out
}

func TestQuotesMigrationKeepsTheRows(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	logger := slog.New(slog.DiscardHandler)
	if err := db.MigrateDown(t.Context(), database.Owner, firstSchema); err != nil {
		t.Fatal(err)
	}
	conn := connect(t, database.Owner)
	exec(t, conn, seedUsers+seedBusiness(bizA)+seedBusiness(bizB))
	exec(t, conn, "UPDATE businesses SET invoice_number_format = 'AR-{year}{seq}' WHERE id = '"+bizB+"'")
	before := kept(t, conn)

	up := func() error { return db.Migrate(t.Context(), database.Owner, logger) }
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, firstSchema) }
	for _, run := range []func() error{up, down, up} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(before, kept(t, conn)); diff != "" {
			t.Errorf("rows (-before +after):\n%s", diff)
		}
	}
	got := column(t, conn, "SELECT quote_number_format FROM businesses ORDER BY id")
	if diff := cmp.Diff([]string{"AN-{year}{seq:4}", "Q-{year}{seq:4}"}, got); diff != "" {
		t.Errorf("quote formats (-want +got):\n%s", diff)
	}
}

// insert builds a draft of a type with further columns.
func insert(id, documentType, columns, values string) string {
	if columns != "" {
		columns, values = ", "+columns, ", "+values
	}
	return `INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, payment_terms, notes,
		customer_reference, revision` + columns + `) VALUES ('` + id + `', '` + bizA + `', '` + documentType + `', 'draft', '` +
		customerA + `', 'kleinunternehmer', 'de-DE', '', '', '', 1` + values + `)`
}

func correctionColumns() (string, string) {
	return "corrects_id, correction_base_id", "'" + docIssued + "', '" + docIssued + "'"
}

func issueSQL(id, number, seq string) string {
	return `UPDATE documents SET state = 'issued', number = 1, number_year = 2026, display_number = '` + number + `',
		frozen_payload = 'p', frozen_payload_sha256 = sha256('p'), issue_date = '2026-01-03', issued_at = now(),
		issued_by = '` + userID + `', correction_seq = ` + seq + ` WHERE id = '` + id + `'`
}

func TestDocumentChecks(t *testing.T) {
	t.Parallel()
	conn := connect(t, seeded(t).Owner)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	columns, values := correctionColumns()
	const next = "23000000-0000-7000-8000-000000000001"

	for name, statement := range map[string]string{
		"an unknown type":                  insert(next, "credit", "", ""),
		"a quote with a due date":          insert(next, "offer", "due_date", "'2026-01-01'"),
		"an invoice with a validity":       insert(next, "invoice", "valid_until", "'2026-01-01'"),
		"a quote made from a quote":        insert(next, "offer", "source_quote_id", "'"+docIssued+"'"),
		"a correction of nothing":          insert(next, "correction", "", ""),
		"a correction without a base":      insert(next, "correction", "corrects_id", "'"+docIssued+"'"),
		"a numbered draft of a correction": insert(next, "correction", columns+", correction_seq", values+", 1"),
		"a canceling invoice":              insert(next, "invoice", "cancellation", "true"),
		"two discounts":                    insert(next, "invoice", "discount_percent_permyriad, discount_amount_cents", "1, 1"),
		"a discount of nothing":            insert(next, "invoice", "discount_amount_cents", "0"),
		"more than all":                    insert(next, "invoice", "discount_percent_permyriad", "10001"),
		"a source that is not there":       insert(next, "invoice", "source_quote_id", "'"+quoteA+"'"),
		"two discounts of a line": "UPDATE document_lines SET discount_percent_permyriad = 1, discount_amount_cents = 1 " +
			"WHERE document_id = '" + docDraft + "'",
		"a counter of corrections": "INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES ('" + next +
			"', '" + bizA + "', 'correction', 2026, 1)",
		"an empty quote format": "UPDATE businesses SET quote_number_format = ''",
	} {
		if _, err := conn.Exec(t.Context(), statement); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestQuotesAndCorrectionsNeverChangeAndStopTheWayDown(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	columns, values := correctionColumns()
	exec(t, conn, insert(quoteA, "offer", "valid_until", "'2026-02-01'"))
	exec(t, conn, issueSQL(quoteA, "AN-20260001", "NULL"))
	exec(t, conn, insert(fixA, "correction", columns, values))
	exec(t, conn, issueSQL(fixA, "RE-20260001-1", "1"))

	for _, id := range []string{quoteA, fixA} {
		for _, statement := range []string{"UPDATE documents SET notes = 'x' WHERE id = '", "DELETE FROM documents WHERE id = '"} {
			if _, err := conn.Exec(t.Context(), statement+id+"'"); err == nil {
				t.Errorf("no error: %s%s", statement, id)
			}
		}
	}
	// A second correction with the same sequence does not get in.
	const other = "23000000-0000-7000-8000-000000000001"
	exec(t, conn, insert(other, "correction", columns, values))
	if _, err := conn.Exec(t.Context(), issueSQL(other, "RE-20260001-9", "1")); err == nil {
		t.Error("two corrections with one sequence")
	}

	err := db.MigrateDown(t.Context(), database.Owner, firstSchema)
	if err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("down with a quote = %v", err)
	}
	if got := column(t, conn, "SELECT count(*)::text FROM documents WHERE type <> 'invoice'"); got[0] != "3" {
		t.Errorf("documents kept = %v", got)
	}
}

func TestQuoteRequestRollback(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, insert(quoteA, "offer", "discount_amount_cents,discount_reason", "10,'Loyalty'"))
	exec(t, conn, insert(fixA, "offer", "discount_amount_cents,discount_reason", "20,'Volume'"))
	exec(t, conn, `INSERT INTO document_lines (id,business_id,document_id,position,description,quantity_thousandths,unit,unit_price_cents,vat_rate_permyriad,discount_amount_cents,discount_reason)
SELECT id,business_id,id,1,'service',1000,'hour',100,0,5,'Service' FROM documents WHERE id='`+quoteA+`';
INSERT INTO quote_requests (id,business_id,request_key,request_digest,document_id)
SELECT uuidv7(),business_id,id,sha256('input'),id FROM documents WHERE type='offer';`)
	app := connect(t, database.App)
	exec(t, app, "SELECT set_config('app.business_id', '"+bizA+"',false)")
	for _, stmt := range []string{
		"DELETE FROM quote_requests", "UPDATE quote_requests SET document_id=NULL",
		"UPDATE documents SET discount_reason=' ' WHERE id='" + quoteA + "'",
		"INSERT INTO quote_requests (id,business_id,request_key,request_digest,document_id) VALUES (uuidv7(),'" + bizA + "',uuidv7(),sha256('input'),'" + docDraft + "')",
	} {
		if _, err := app.Exec(t.Context(), stmt); err == nil {
			t.Errorf("accepted %s", stmt)
		}
	}
	if err := db.MigrateDown(t.Context(), database.Owner, 20261229160100); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Exec(t.Context(), "SELECT id FROM solobill_handover.requests"); err == nil {
		t.Error("private requests visible")
	}
	exec(t, conn, "DELETE FROM documents WHERE id='"+fixA+"'; UPDATE documents SET discount_amount_cents=11 WHERE id='"+quoteA+"'")
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if got := column(t, conn, "SELECT coalesce(document_id::text,'gone') FROM quote_requests ORDER BY request_key"); !cmp.Equal(got, []string{quoteA, "gone"}) {
		t.Errorf("requests = %v", got)
	}
	if got := column(t, conn, "SELECT coalesce(d.discount_reason,'cleared') || ':' || l.discount_reason FROM documents d JOIN document_lines l ON l.document_id=d.id WHERE d.id='"+quoteA+"'"); !cmp.Equal(got, []string{"cleared:Service"}) {
		t.Errorf("reasons = %v", got)
	}
	exec(t, conn, "UPDATE documents SET discount_reason='New' WHERE id='"+quoteA+"'; UPDATE documents SET discount_amount_cents=NULL WHERE id='"+quoteA+"'")
	exec(t, conn, "DELETE FROM document_lines WHERE document_id='"+quoteA+"';DELETE FROM documents WHERE id='"+quoteA+"'")
	if got := column(t, conn, "SELECT id::text FROM quote_requests WHERE document_id IS NULL"); len(got) != 2 {
		t.Error("deletion lost a reservation")
	}
}

func TestDeleteBusinessDuringQuoteRollback(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, insert(quoteA, "offer", "discount_amount_cents,discount_reason", "10,'Loyalty'"))
	exec(t, conn, `INSERT INTO quote_requests (id,business_id,request_key,request_digest,document_id)
 SELECT uuidv7(),business_id,id,sha256('input'),id FROM documents WHERE type='offer'`)
	if err := db.MigrateDown(t.Context(), database.Owner, 20261229160100); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, `INSERT INTO account_deletion_confirmations (id,user_id,business_ids) VALUES (uuidv7(),'`+userID+`',ARRAY['`+bizA+`'::uuid]);
 INSERT INTO accounts_go.account_deletions (account_id,requested_at) VALUES ('`+userID+`',now());
 SELECT solobill_delete_business('`+bizA+`','`+userID+`')`)
	if got := column(t, conn, "SELECT id::text FROM solobill_handover.requests UNION ALL SELECT id::text FROM solobill_handover.documents"); len(got) != 0 {
		t.Error("private handover rows outlived their business")
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}

func TestIssuedQuoteRollback(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	exec(t, conn, insert(quoteA, "offer", "valid_until,discount_amount_cents,discount_reason", "'2026-02-01',10,'Volume'"))
	exec(t, conn, insert(fixA, "offer", "", ""))
	exec(t, conn, `INSERT INTO document_lines (id,business_id,document_id,position,description,quantity_thousandths,unit,unit_price_cents,vat_rate_permyriad,discount_amount_cents,discount_reason)
 SELECT id,business_id,id,1,'service',1000,'hour',100,0,5,'Service' FROM documents WHERE id='`+quoteA+`';
 INSERT INTO quote_requests (id,business_id,request_key,request_digest,document_id)
 SELECT uuidv7(),business_id,id,sha256('input'),id FROM documents WHERE type='offer';
 DELETE FROM documents WHERE id='`+fixA+`'`)
	exec(t, conn, issueSQL(quoteA, "AN-20260001", "NULL"))
	exec(t, conn, `INSERT INTO document_pdfs (id,business_id,document_id,content,sha256,template_version,typst_version)
 VALUES (uuidv7(),'`+bizA+`','`+quoteA+`','quote pdf',sha256('quote pdf'),'v6','0')`)
	if err := db.MigrateDown(t.Context(), database.Owner, 20261229160100); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if got := column(t, conn, `SELECT d.discount_reason || ':' || l.discount_reason FROM documents d
 JOIN document_lines l ON l.document_id=d.id JOIN document_pdfs p ON p.document_id=d.id
 WHERE d.id='`+quoteA+`' AND d.frozen_payload='p' AND d.frozen_payload_sha256=sha256('p')
 AND p.content='quote pdf' AND p.sha256=sha256('quote pdf')`); !cmp.Equal(got, []string{"Volume:Service"}) {
		t.Fatalf("restored quote = %v", got)
	}
	for _, table := range []string{"documents", "document_lines"} {
		if _, err := conn.Exec(t.Context(), "UPDATE "+table+" SET discount_reason='Changed' WHERE id='"+quoteA+"'"); err == nil {
			t.Errorf("changed issued %s", table)
		}
	}
	if got := column(t, conn, "SELECT coalesce(document_id::text,'gone') FROM quote_requests ORDER BY request_key"); !cmp.Equal(got, []string{quoteA, "gone"}) {
		t.Fatalf("requests = %v", got)
	}
	exec(t, conn, `INSERT INTO account_deletion_confirmations (id,user_id,business_ids) VALUES (uuidv7(),'`+userID+`',ARRAY['`+bizA+`'::uuid]);
 INSERT INTO accounts_go.account_deletions (account_id,requested_at) VALUES ('`+userID+`',now());
 SELECT solobill_delete_business('`+bizA+`','`+userID+`')`)
	if got := column(t, conn, "SELECT id::text FROM quote_requests"); len(got) != 0 {
		t.Errorf("remaining requests = %v", got)
	}
}
