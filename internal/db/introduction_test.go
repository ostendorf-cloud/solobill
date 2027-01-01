// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

// beforeIntroduction is the version of the last migration without an introduction.
const beforeIntroduction = 20261230021918

func TestIntroductionMigration(t *testing.T) {
	t.Parallel()
	database := seeded(t)
	conn := connect(t, database.Owner)
	const every = "SELECT (to_jsonb(d) - 'introduction')::text FROM documents d ORDER BY id"
	before := column(t, conn, every)
	down := func() error { return db.MigrateDown(t.Context(), database.Owner, beforeIntroduction) }
	up := func() error { return db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)) }
	for _, run := range []func() error{down, up, down, up} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(before, column(t, conn, every)); diff != "" || len(before) == 0 {
			t.Fatalf("rows (-before +after):\n%s", diff)
		}
	}
	// The seed writes as the release before does: without the column.
	if got := column(t, conn, "SELECT DISTINCT introduction FROM documents"); !cmp.Equal(got, []string{""}) {
		t.Errorf("introductions = %q", got)
	}

	exec(t, conn, "SELECT set_config('app.business_id', '"+bizA+"', false)")
	set := func(id, text string) error {
		_, err := conn.Exec(t.Context(), "UPDATE documents SET introduction = $2 WHERE id = $1", id, text)
		return err
	}
	if err := set(docDraft, strings.Repeat("ä", 1000)); err != nil {
		t.Errorf("1000 characters: %v", err)
	}
	if err := down(); err == nil || !strings.Contains(err.Error(), "documents with an introduction exist") {
		t.Errorf("the way down lost an introduction: %v", err)
	}
	if err := set(docDraft, strings.Repeat("a", 1001)); err == nil {
		t.Error("1001 characters were stored")
	}
	if err := set(docIssued, "x"); err == nil {
		t.Error("an issued document was changed")
	}

	// A payload that only this release reads stops the way down too.
	if err := set(docDraft, ""); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, `UPDATE documents SET state = 'issued', number = 9, number_year = 2026, display_number = 'RE-9',
		frozen_payload = '{"version":5}', frozen_payload_sha256 = sha256('{"version":5}'), issue_date = '2026-01-03',
		issued_at = now(), issued_by = '`+userID+`' WHERE id = '`+docDraft+`'`)
	if err := down(); err == nil || !strings.Contains(err.Error(), "documents with an introduction exist") {
		t.Errorf("the way down kept a version 5 payload: %v", err)
	}
}
