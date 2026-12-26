// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const (
	firmA = "00000000-0000-7000-8000-00000000000a"
	firmB = "00000000-0000-7000-8000-00000000000b"
	owner = "00000000-0000-7000-8000-000000000001"

	good    = "40000000-0000-7000-8000-000000000001"
	changed = "40000000-0000-7000-8000-000000000002"
	missing = "40000000-0000-7000-8000-000000000003"
)

// store adds the row of a file and, unless content is empty, the file itself.
func store(t *testing.T, conn *pgx.Conn, folder, business, id, recorded, content string) {
	t.Helper()
	sum := sha256.Sum256([]byte(recorded))
	_, err := conn.Exec(t.Context(), `INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256,
		size_bytes, content_type, original_name, lock_mode, retain_until, uploaded_by)
		VALUES ($1, $2, 'receipt', $3, '', $4, $5, 'application/pdf', 'a-private-name.pdf', 'none', now(), $6)`,
		id, business, business+"/"+id, sum[:], len(recorded), owner)
	if err != nil {
		t.Fatal(err)
	}
	if content == "" {
		return
	}
	if err := os.MkdirAll(filepath.Join(folder, business), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, business, id), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyFiles(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	conn, err := pgx.Connect(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(t.Context()) })
	if _, err := conn.Exec(t.Context(), "INSERT INTO users (id, email, name) VALUES ('"+owner+"', 'u@example.com', 'U')"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{firmA, firmB} {
		_, err := conn.Exec(t.Context(), `INSERT INTO businesses VALUES ('`+id+`', 'Firm', '', '', '', '', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}')`)
		if err != nil {
			t.Fatal(err)
		}
	}
	folder := t.TempDir()
	env := map[string]string{"SOLOBILL_DATABASE_URL": database.App, "SOLOBILL_FILE_FOLDER": folder}
	verify := func() (int, string) {
		var out, errOut bytes.Buffer
		code := run([]string{"verify-files"}, func(k string) (string, bool) { v, ok := env[k]; return v, ok }, &out, &errOut)
		return code, out.String()
	}

	store(t, conn, folder, firmA, good, "a receipt", "a receipt")
	if code, out := verify(); code != 0 || !strings.Contains(out, `"files":1,"bad":0,"restored":0`) {
		t.Fatalf("with a good file: %d %s", code, out)
	}

	store(t, conn, folder, firmA, changed, "a receipt", "a receipT")
	store(t, conn, folder, firmB, missing, "another", "")
	code, out := verify()
	if code != 1 {
		t.Errorf("exit code %d", code)
	}
	for _, want := range []string{
		`"business_id":"` + firmA + `","file_id":"` + changed + `","problem":"changed"`,
		`"business_id":"` + firmB + `","file_id":"` + missing + `","problem":"missing"`,
		`"files":3,"bad":2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "private-name") || strings.Contains(out, good) {
		t.Errorf("the log says too much: %s", out)
	}

	var out2, errOut bytes.Buffer
	getenv := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	if code := run([]string{"lock-files"}, getenv, &out2, &errOut); code != 1 || !strings.Contains(out2.String(), "the file store locks nothing") {
		t.Errorf("lock-files with a folder: %d %s", code, out2.String())
	}

	delete(env, "SOLOBILL_FILE_FOLDER")
	if code, out := verify(); code != 1 || !strings.Contains(out, "no file store is configured") {
		t.Errorf("without a store: %d %s", code, out)
	}
}
