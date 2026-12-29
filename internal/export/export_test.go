// SPDX-License-Identifier: Elastic-2.0

package export_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/xml"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/export"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const (
	bizA = "00000000-0000-7000-8000-00000000000a"
	bizB = "00000000-0000-7000-8000-00000000000b"
	user = "00000000-0000-7000-8000-000000000001"
)

// exceptions are the columns that no CSV holds, each with where its content goes.
var exceptions = map[string]string{
	"documents.frozen_payload":     "written as documents/<id>.json",
	"document_pdfs.content":        "written as documents/<id>.pdf",
	"document_xmls.content":        "written as documents/<id>.xml",
	"year_closings.figures":        "written as closings/<year>-<revision>.json",
	"year_closings.asset_schedule": "written as closings/<year>-<revision>-aveuer.json",
	"bank_imports.content":         "written as bank-imports/<id>.csv, .xml or .json",
	"filed_statements.figures":     "written as filed/<year>-<revision>.json",
}

// internalTables have a business_id and are not exported: they hold how solobill reaches the bank,
// not books.
var internalTables = map[string]string{
	"quote_requests":           "retry metadata for quote creation",
	"mail_settings":            "relay credentials",
	"mail_templates":           "private correspondence defaults",
	"mail_attempts":            "temporary correspondence history",
	"bank_applications":        "the application at Enable Banking with its sealed key",
	"bank_connections":         "the consent with its sealed session",
	"bank_connection_accounts": "which account of a consent is read",
	"bank_sync_runs":           "when the bank was read",
}

// headerOf is the name a column of the database has in its CSV file.
func headerOf(column string) string {
	for suffix, unit := range map[string]string{"_cents": "_eur", "_permyriad": "_percent", "_thousandths": ""} {
		if name, ok := strings.CutSuffix(column, suffix); ok {
			return name + unit
		}
	}
	return column
}

type fixture struct {
	owner   *pgx.Conn
	service *export.Service
	folder  string
}

// newFixture makes two businesses with a member and a stored receipt each.
func newFixture(t *testing.T) fixture {
	t.Helper()
	database := dbtest.NewMigrated(t)
	owner, err := pgx.Connect(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(t.Context()) })
	pool, err := db.Connect(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	folder := t.TempDir()
	monitor := filestore.NewMonitor(filestore.NewFolder(folder), slog.New(slog.DiscardHandler), time.Now)
	v := &vault.Vault{Pool: pool, Monitor: monitor, Logger: slog.New(slog.DiscardHandler), Now: time.Now}
	f := fixture{owner: owner, folder: folder, service: &export.Service{Pool: pool, Vault: v, Now: time.Now}}

	seed := `INSERT INTO users (id, email, name) VALUES ('` + user + `', 'u@example.com', 'U');`
	for _, b := range []string{bizA, bizB} {
		n := b[len(b)-1:]
		seed += `
INSERT INTO businesses VALUES ('` + b + `', '=Firm "` + n + `"', '', '', '', 'Town', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}');
INSERT INTO memberships (id, business_id, user_id, role) VALUES ('10000000-0000-7000-8000-00000000000` + n + `', '` + b + `', '` + user + `', 'owner');`
		content := []byte("receipt of " + n)
		id := "40000000-0000-7000-8000-00000000000" + n
		stored, err := monitor.Store().Put(t.Context(), filestore.Object{Key: b + "/" + id, Body: content})
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(content)
		seed += `
INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name, lock_mode, retain_until, uploaded_by)
    VALUES ('` + id + `', '` + b + `', 'receipt', '` + b + `/` + id + `', '` + stored.Version + `', '\x` +
			hex.EncodeToString(sum[:]) + `', 12, 'application/pdf', 'r.pdf', 'none', '2035-01-01', '` + user + `');`
	}
	if _, err := owner.Exec(t.Context(), seed); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) export(t *testing.T) (map[string][]byte, []string, error) {
	t.Helper()
	a, err := f.service.Begin(t.Context(), uuid.MustParse(bizA), uuid.MustParse(user))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var out bytes.Buffer
	if err := a.Write(t.Context(), &out, func() {}); err != nil {
		if _, broken := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len())); broken == nil {
			t.Error("the broken off archive opens")
		}
		return nil, nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files, names := map[string][]byte{}, []string{}
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name], names = content, append(names, entry.Name)
	}
	return files, names, nil
}

func header(t *testing.T, content []byte) []string {
	t.Helper()
	r := csv.NewReader(bytes.NewReader(content))
	r.Comma = ';'
	row, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// A table with business_id that is added later fails this test until the export holds it.
func TestEveryColumnOfEveryTableIsExported(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	files, _, err := f.export(t)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.owner.Query(t.Context(), `SELECT c.table_name::text, c.column_name::text FROM information_schema.columns c
		WHERE c.table_schema = 'public' AND EXISTS (SELECT FROM information_schema.tables t WHERE t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE') AND (c.table_name IN ('businesses', 'users') OR EXISTS (
			SELECT FROM information_schema.columns k WHERE k.table_schema = 'public' AND k.table_name = c.table_name AND k.column_name = 'business_id'))`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil || len(columns) < 100 {
		t.Fatalf("%d columns, %v", len(columns), err)
	}
	headers := map[string][]string{}
	for _, c := range columns {
		content, ok := files[c.Table+".csv"]
		if _, internal := internalTables[c.Table]; internal {
			if ok {
				t.Errorf("the table %s is exported", c.Table)
			}
			continue
		}
		if !ok {
			t.Errorf("the table %s is not exported", c.Table)
			continue
		}
		if headers[c.Table] == nil {
			headers[c.Table] = header(t, content)
		}
		if _, excepted := exceptions[c.Table+"."+c.Column]; excepted {
			continue
		}
		if !slices.Contains(headers[c.Table], headerOf(c.Column)) {
			t.Errorf("%s.%s is not exported", c.Table, c.Column)
		}
	}
}

func TestTheArchive(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.owner.Exec(t.Context(), `INSERT INTO customers (id,business_id,name,name_line2,street,postal_code,city,country_code,email,vat_id,language)
 VALUES (uuidv7(),'`+bizA+`','C','','','','','DE','','','de-DE');
 INSERT INTO documents (id,business_id,type,state,customer_id,vat_regime,language,payment_terms,notes,customer_reference,revision,discount_amount_cents,discount_reason)
 SELECT uuidv7(),business_id,'offer','draft',id,'kleinunternehmer','de-DE','','','',1,10,'Volume' FROM customers;
 INSERT INTO document_lines (id,business_id,document_id,position,description,quantity_thousandths,unit,unit_price_cents,vat_rate_permyriad,discount_amount_cents,discount_reason)
 SELECT uuidv7(),business_id,id,1,'service',1000,'hour',100,0,5,'Service' FROM documents`); err != nil {
		t.Fatal(err)
	}
	files, names, err := f.export(t)
	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{"documents.csv": "Volume", "document_lines.csv": "Service"} {
		reader := csv.NewReader(bytes.NewReader(files[file]))
		reader.Comma = ';'
		rows, err := reader.ReadAll()
		if err != nil || len(rows) != 2 {
			t.Fatalf("%s rows = %v, %v", file, rows, err)
		}
		if i := slices.Index(rows[0], "discount_reason"); i < 0 || rows[1][i] != want {
			t.Errorf("%s missing reason %q: %v", file, want, rows)
		}
	}

	// index.xml names every CSV and its columns in order.
	type column struct {
		Name string `xml:"Name"`
	}
	var set struct {
		Tables []struct {
			URL    string `xml:"URL"`
			Layout struct {
				Columns []column `xml:",any"`
			} `xml:"VariableLength"`
		} `xml:"Media>Table"`
	}
	if err := xml.Unmarshal(files["index.xml"], &set); err != nil {
		t.Fatal(err)
	}
	described := []string{}
	for _, table := range set.Tables {
		described = append(described, table.URL)
		got := []string{}
		for _, c := range table.Layout.Columns {
			// The delimiters have no name.
			if c.Name != "" {
				got = append(got, c.Name)
			}
		}
		if diff := cmp.Diff(header(t, files[table.URL]), got); diff != "" {
			t.Errorf("%s (-csv +index.xml):\n%s", table.URL, diff)
		}
	}
	csvs := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !strings.HasSuffix(n, ".csv") })
	slices.Sort(csvs)
	slices.Sort(described)
	if diff := cmp.Diff(csvs, described); diff != "" {
		t.Errorf("tables of index.xml (-archive +index):\n%s", diff)
	}
	if len(files["gdpdu-01-09-2004.dtd"]) == 0 || len(files["LIESMICH.txt"]) == 0 {
		t.Error("the DTD or the text is missing")
	}

	if text := string(files["LIESMICH.txt"]); !strings.Contains(text, "Solobill") || strings.Contains(text, "solobill") {
		t.Error("LIESMICH.txt must spell the product name Solobill")
	}

	// The sums match.
	sums := strings.Split(strings.TrimSuffix(string(files["SHA256SUMS"]), "\n"), "\n")
	if len(sums) != len(names)-1 {
		t.Errorf("%d sums for %d files", len(sums), len(names)-1)
	}
	for _, line := range sums {
		want, path, _ := strings.Cut(line, "  ")
		sum := sha256.Sum256(files[path])
		if hex.EncodeToString(sum[:]) != want {
			t.Errorf("%s does not match its sum", path)
		}
	}

	// Text is quoted and not altered, and nothing of another business is in.
	if !bytes.Contains(files["businesses.csv"], []byte(`;"=Firm ""a""";`)) {
		t.Errorf("businesses.csv = %s", files["businesses.csv"])
	}
	if _, ok := files["files/40000000-0000-7000-8000-00000000000a.pdf"]; !ok {
		t.Errorf("the receipt is missing: %v", names)
	}
	for path, content := range files {
		if bytes.Contains(content, []byte(bizB)) || bytes.Contains(content, []byte("receipt of b")) || strings.Contains(path, "00000000000b") {
			t.Errorf("%s holds another business", path)
		}
	}
}

func TestTheFileOfTheBankIsExportedAsImported(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const content = "<Document>as the bank wrote it</Document>"
	sum := sha256.Sum256([]byte(content))
	_, err := f.owner.Exec(t.Context(), `INSERT INTO money_accounts (id, business_id, type, name) VALUES ('30000000-0000-7000-8000-00000000000a', '`+bizA+`', 'bank', 'Bank');
INSERT INTO bank_imports (id, business_id, money_account_id, source, original_name, content, content_sha256, account_identifier, added_count, known_count, skipped_count, created_by)
    VALUES ('70000000-0000-7000-8000-00000000000a', '`+bizA+`', '30000000-0000-7000-8000-00000000000a', 'camt053', 'k.xml', '`+content+`', '\x`+hex.EncodeToString(sum[:])+`', '', 0, 0, 0, '`+user+`')`)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := f.export(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files["bank-imports/70000000-0000-7000-8000-00000000000a.xml"]); got != content {
		t.Errorf("the file of the bank = %q", got)
	}
}

func TestTheFetchedEntriesOfTheBankAreExportedAsStored(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const content = `{"entries":[{"entry_reference":"r1"}]}`
	sum := sha256.Sum256([]byte(content))
	_, err := f.owner.Exec(t.Context(), `INSERT INTO money_accounts (id, business_id, type, name) VALUES ('30000000-0000-7000-8000-00000000000a', '`+bizA+`', 'bank', 'Bank');
INSERT INTO bank_imports (id, business_id, money_account_id, source, original_name, content, content_sha256, account_identifier, added_count, known_count, skipped_count, created_by)
    VALUES ('70000000-0000-7000-8000-00000000000a', '`+bizA+`', '30000000-0000-7000-8000-00000000000a', 'enable_banking', 'Bank', '`+content+`', '\x`+hex.EncodeToString(sum[:])+`', '', 0, 0, 0, '`+user+`');
INSERT INTO bank_applications (id, business_id, application_id, private_key, key_id, created_by)
    VALUES ('80000000-0000-7000-8000-00000000000a', '`+bizA+`', 'app', 'sealed', 'k', '`+user+`')`)
	if err != nil {
		t.Fatal(err)
	}
	files, names, err := f.export(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files["bank-imports/70000000-0000-7000-8000-00000000000a.json"]); got != content {
		t.Errorf("the fetched entries = %q", got)
	}
	for _, name := range names {
		if table, ok := strings.CutSuffix(name, ".csv"); ok && internalTables[table] != "" {
			t.Errorf("%s is in the archive", name)
		}
	}
}

func TestAChangedFileBreaksTheArchive(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	path := filepath.Join(f.folder, bizA, "40000000-0000-7000-8000-00000000000a")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed! of a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.export(t); err == nil {
		t.Error("exported a changed file")
	}
}

func TestOneExportAtATime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	begin := func() (*export.Archive, error) {
		return f.service.Begin(t.Context(), uuid.MustParse(bizA), uuid.MustParse(user))
	}
	first, err := begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := begin(); err == nil || !strings.HasPrefix(err.Error(), "conflict") {
		t.Errorf("a second export: %v", err)
	}
	first.Close()
	second, err := begin()
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}
