// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/documentmail"
)

func TestMailMigrationAndExpiry(t *testing.T) {
	t.Parallel()
	const prior = 20261226222000
	database := seededConnections(t)
	owner := connect(t, database.Owner)
	ctx := t.Context()
	const documents = "SELECT (to_jsonb(d) - ARRAY['subject','payment_term_id','payment_days','payment_date','cash_account_id','payment_text_override','payment_date_override', 'discount_reason', 'imported_quote_status', 'introduction'])::text FROM documents d ORDER BY id"
	before := column(t, owner, documents)
	if err := db.MigrateDown(ctx, database.Owner, prior); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	exec(t, owner, `
INSERT INTO mail_attempts (id,business_id,document_id,actor_id,recipient,bcc,subject,body,confirm_copy,state,deadline,created_at)
SELECT id,business_id,id,issued_by,'u@example.org','','Test','Text',false,'sending',now(),
       CASE WHEN business_id='`+bizA+`' THEN now()-interval '91 days' ELSE now() END
FROM documents WHERE state='issued';`)
	if err := db.MigrateDown(ctx, database.Owner, prior); err == nil || !strings.Contains(err.Error(), "mail data exists") {
		t.Fatalf("rollback with mail = %v", err)
	}
	if _, err := owner.Exec(ctx, "UPDATE mail_attempts SET business_id=$1 WHERE business_id=$2", bizB, bizA); err == nil || !strings.Contains(err.Error(), "23503") {
		t.Fatalf("foreign document = %v", err)
	}
	pool, err := pgxpool.New(ctx, database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	service := documentmail.Service{Pool: pool, Now: time.Now}
	if err := service.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{bizB}, column(t, owner, "SELECT DISTINCT business_id::text FROM mail_attempts")); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(before, column(t, owner, documents)); diff != "" {
		t.Error(diff)
	}
}
