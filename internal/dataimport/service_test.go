// SPDX-License-Identifier: Elastic-2.0

package dataimport_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

var (
	business = uuid.MustParse("00000000-0000-7000-8000-00000000000a")
	person   = uuid.MustParse("00000000-0000-7000-8000-000000000001")
)

type books struct {
	t       *testing.T
	service *dataimport.Service
	owner   *pgx.Conn
	folder  string
	logs    *bytes.Buffer
}

// newBooks is a business that charges VAT since 2022, with its owner and a bank account.
func newBooks(t *testing.T) books {
	t.Helper()
	database := dbtest.NewMigrated(t)
	owner, err := pgx.Connect(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(t.Context()) })
	_, err = owner.Exec(t.Context(), `INSERT INTO users (id, email, name) VALUES ('`+person.String()+`', 'u@example.com', 'U');
INSERT INTO businesses VALUES ('`+business.String()+`', 'Firm', '', '', '', 'Town', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}');
INSERT INTO memberships (id, business_id, user_id, role) VALUES ('10000000-0000-7000-8000-00000000000a', '`+business.String()+`', '`+person.String()+`', 'owner');
INSERT INTO vat_regime_periods (id, business_id, valid_from, regime, note) VALUES ('12000000-0000-7000-8000-00000000000a', '`+business.String()+`', '2022-01-01', 'standard', '');
INSERT INTO money_accounts (id, business_id, type, name) VALUES ('30000000-0000-7000-8000-00000000000a', '`+business.String()+`', 'bank', 'Bank');`)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	b := books{t: t, owner: owner, folder: t.TempDir(), logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewJSONHandler(b.logs, nil))
	now := func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
	b.service = &dataimport.Service{
		Pool:  pool,
		Vault: &vault.Vault{Pool: pool, Monitor: filestore.NewMonitor(filestore.NewFolder(b.folder), logger, now), Logger: logger, Now: now},
		Books: &bookkeeping.Service{Pool: pool, Now: now}, Assets: &asset.Service{Pool: pool, Now: now},
		Years: &euer.Service{Pool: pool, Now: now}, Logger: logger, Now: now,
	}
	return b
}

// state counts what an import writes: rows and files.
func (b books) state() map[string]int {
	b.t.Helper()
	out := map[string]int{}
	for _, table := range []string{
		"customers", "historical_payments", "documents", "document_pdfs", "bookings", "assets", "asset_disposals", "files", "data_imports",
		"data_import_rows", "document_numbers", "audit_events", "tax_year_assignments",
	} {
		var n int
		if err := b.owner.QueryRow(b.t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			b.t.Fatal(err)
		}
		out[table] = n
	}
	err := filepath.WalkDir(b.folder, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out["objects"]++
		}
		return err
	})
	if err != nil {
		b.t.Fatal(err)
	}
	return out
}

func (b books) exec(sql string, args ...any) {
	b.t.Helper()
	if _, err := b.owner.Exec(b.t.Context(), sql, args...); err != nil {
		b.t.Fatal(err)
	}
}

func (b books) check(content []byte) dataimport.Report {
	b.t.Helper()
	got, err := b.service.Check(b.t.Context(), business, person, bytes.NewReader(content))
	if err != nil {
		b.t.Fatal(err)
	}
	return got
}

func (b books) add(content []byte) (dataimport.Import, error) {
	return b.service.Import(b.t.Context(), business, person, "books.zip", bytes.NewReader(content))
}

func code(err error) string {
	var p *problem.Error
	if errors.As(err, &p) {
		return p.Code
	}
	return ""
}

// problems are the problems of a report as "table:row:column:code".
func problems(r dataimport.Report) []string {
	out := []string{}
	for _, p := range r.Problems {
		out = append(out, strings.Join([]string{p.Table, itoa(p.Row), p.Column, p.Code}, ":"))
	}
	return out
}

// source is what a ZIP is made of: the rows of each table without its header, and other files.
type source struct {
	withReplacement bool
	withQuoteLink   bool
	legacyIncome    bool
	tables          map[string][]string
	files           map[string]string
	folder          string
}

func (s source) zip(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	write := func(name, content string) {
		w, err := z.Create(s.folder + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range dataimport.Tables {
		rows, ok := s.tables[table.Name]
		if !ok {
			continue
		}
		if table.Name == dataimport.Payments && !s.withReplacement {
			table.Columns = table.Columns[:len(table.Columns)-1]
		}
		if table.Name == dataimport.Invoices && !s.withQuoteLink {
			table.Columns = table.Columns[:len(table.Columns)-1]
		}
		if s.legacyIncome && table.Name == dataimport.OtherIncome {
			table.Columns = table.Columns[:len(table.Columns)-1]
		}
		write(table.Name+".csv", strings.Join(append([]string{strings.Join(table.Columns, ";")}, rows...), "\n")+"\n")
	}
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		write(name, s.files[name])
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// batch is a made-up stock of the years 2024 to 2026 with every table.
func batch() source {
	pdf := func(text string) string { return "%PDF-1.7\n" + text }
	return source{
		tables: map[string][]string{
			dataimport.Customers: {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;billing@example.com;;"},
			dataimport.Invoices: {
				"RE-20240001;;;C1;01.03.2024;2024-02-01;2024-02-29;2024-03-15;;1000,00;190,00;;;;1190,00;;;a.pdf",
				"RE-20240001-1;correction;RE-20240001;C1;2024-03-10;;;;;900.00;171.00;;;;1071.00;;;b.pdf",
				"RE-20250007;;;C1;2025-02-01;;;;;100.00;19.01;;;;119.01;;;c.pdf",
				"ST-1;cancellation;RE-20250007;C1;2025-02-02;;;;;;;;;;;;;d.pdf",
				"OLD-9;;;C1;2023-12-01;;;;;100.00;19.00;;;;119.00;9;2023;a.pdf",
			},
			dataimport.Payments: {
				"P1;RE-20240001;2024-03-20;1071.00;Bank;;",
				"P2;OLD-9;2024-01-05;119.00;Bank;;",
			},
			dataimport.OtherIncome: {"I1;2024-05-01;Bank;Workshop;taxable_income;19;119.00;;;;r.pdf"},
			dataimport.Expenses: {
				"E1;2024-06-01;Bank;Paper;goods;19;119.00;;;;r.pdf;",
				"E2;2024-02-01;Bank;Laptop;asset_purchase;19;1190.00;;;;laptop.pdf;",
				"E3;2025-06-01;Bank;Paper;goods;19;59.50;;;;r.pdf;",
				"E3;2025-06-01;Bank;Paper;fees_and_insurance;0;10.00;;;;r.pdf;",
			},
			dataimport.Assets: {
				"A1;Laptop;office_equipment;linear;2024-02-01;36;1190.00;;E2;;",
				"A2;Desk;office_equipment;linear;2022-01-01;60;3600.00;;;2024;2160.00",
			},
			dataimport.Disposals: {"A2;loss;2025-06-30;"},
		},
		files: map[string]string{
			"a.pdf": pdf("a"), "b.pdf": pdf("b"), "c.pdf": pdf("c"), "d.pdf": pdf("d"), "r.pdf": pdf("receipt"),
			"laptop.pdf": pdf("laptop"),
		},
	}
}

func TestImportingThreeYears(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	content := batch().zip(t)
	before := b.state()

	report := b.check(content)
	if diff := cmp.Diff([]string{}, problems(report)); diff != "" {
		t.Fatalf("problems (-want +got):\n%s", diff)
	}
	want := []dataimport.TableReport{
		{Table: "customers", Rows: 1, New: 1},
		{Table: "quotes"},
		{Table: "invoices", Rows: 5, New: 5, SumCents: 119000 + 107100 + 11901 + 11900},
		{Table: "payments", Rows: 2, New: 2, SumCents: 119000},
		{Table: "other_income", Rows: 1, New: 1, SumCents: 11900},
		{Table: "expenses", Rows: 4, New: 4, SumCents: 11900 + 119000 + 5950 + 1000},
		{Table: "assets", Rows: 2, New: 2, SumCents: 479000},
		{Table: "disposals", Rows: 1, New: 1},
	}
	if diff := cmp.Diff(want, report.Tables); diff != "" {
		t.Errorf("tables (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Errorf("a check wrote (-before +after):\n%s", diff)
	}

	got, err := b.add(content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != 15 || got.Known != 0 || got.CreatedBy != "U" || got.Name != "books.zip" {
		t.Errorf("import = %+v", got)
	}
	after := b.state()
	// r.pdf serves two expenses and one income entry and is stored once.
	for table, n := range map[string]int{
		"customers": 1, "documents": 5, "document_pdfs": 5, "bookings": 6, "assets": 2, "asset_disposals": 1, "files": 2,
		"data_imports": 1, "data_import_rows": 15, "objects": 2,
	} {
		if after[table] != n {
			t.Errorf("%s: %d rows, want %d", table, after[table], n)
		}
	}

	years := b.service.Years
	for year, want := range map[int]map[string]int64{
		2024: {
			"taxable_income": 90000 + 10000 + 10000, "vat_received": 17100 + 1900 + 1900,
			"goods": 10000, "input_vat": 1900 + 19000,
			// The laptop: 11 of 36 months of 1000.00. The desk: a fifth of 3600.00.
			"depreciation_movable": 30556 + 72000,
		},
		2025: {"goods": 5000, "fees_and_insurance": 1000, "input_vat": 950},
	} {
		statement, err := years.Statement(t.Context(), business, person, year)
		if err != nil {
			t.Fatal(err)
		}
		amounts := map[string]int64{}
		for _, row := range statement.Figures.Rows {
			if _, ok := want[row.Key]; ok {
				amounts[row.Key] = row.AmountCents
			}
		}
		if diff := cmp.Diff(want, amounts); diff != "" {
			t.Errorf("statement %d (-want +got):\n%s", year, diff)
		}
	}

	// A second run of the same file adds nothing, also with amounts and dates written otherwise.
	if _, err := b.add(content); code(err) != problem.AlreadyImported {
		t.Errorf("the same file again: %v", err)
	}
	other := batch()
	other.folder = "books/"
	other.tables[dataimport.Payments][0] = "P1;RE-20240001;20.03.2024;1071,0;Bank;;"
	report = b.check(other.zip(t))
	if report.Errors() != 0 || report.Tables[3].Known != 2 || report.Tables[3].New != 0 || report.Tables[5].Known != 4 {
		t.Errorf("a second run: %v, %+v", problems(report), report.Tables)
	}

	// A changed amount or file is another content.
	other.tables[dataimport.Payments][0] = "P1;RE-20240001;2024-03-20;1070.00;Bank;;"
	other.files["d.pdf"] = "%PDF-1.7\nother"
	want2 := []string{"invoices:5:" + ":content_changed", "payments:2::content_changed"}
	if diff := cmp.Diff(want2, problems(b.check(other.zip(t)))); diff != "" {
		t.Errorf("changed rows (-want +got):\n%s", diff)
	}

	// A later file refers to what is imported, and one new row is enough.
	later := source{tables: map[string][]string{
		dataimport.Payments: {"P3;OLD-9;2024-02-01;-19.00;Bank;;"},
	}}
	got, err = b.add(later.zip(t))
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != 1 {
		t.Errorf("the later file: %+v", got)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestIncomeReceiptCompatibility(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := batch()
	s.legacyIncome = true
	s.tables[dataimport.OtherIncome][0] = "I1;2024-05-01;Bank;Workshop;taxable_income;19;119.00;;;"
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	s.legacyIncome = false
	s.tables[dataimport.OtherIncome][0] += ";"
	if report := b.check(s.zip(t)); report.Errors() != 0 || report.Tables[4].Known != 1 {
		t.Fatalf("blank receipt: %+v", report)
	}
	s.tables[dataimport.OtherIncome][0] += "r.pdf"
	if diff := cmp.Diff([]string{"other_income:2::content_changed"}, problems(b.check(s.zip(t)))); diff != "" {
		t.Error(diff)
	}
}

func TestIncomeReceiptReplayAfterDetach(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := source{tables: map[string][]string{dataimport.OtherIncome: {"I1;2024-05-01;Bank;Workshop;taxable_income;19;119.00;;;;workshop.pdf"}}}
	if diff := cmp.Diff([]string{"other_income:2:file:file_missing"}, problems(b.check(s.zip(t)))); diff != "" {
		t.Error(diff)
	}
	s.files = map[string]string{"workshop.pdf": "%PDF-1.7\nWorkshop"}
	content := s.zip(t)
	if _, err := b.add(content); err != nil {
		t.Fatal(err)
	}
	var id, original uuid.UUID
	if err := b.owner.QueryRow(t.Context(), "SELECT id, receipt_id FROM bookings WHERE kind = 'other_income'").Scan(&id, &original); err != nil {
		t.Fatal(err)
	}
	if _, err := b.service.Books.SetReceipt(t.Context(), business, person, id, nil); err != nil {
		t.Fatal(err)
	}
	before := b.state()
	if _, err := b.add(content); code(err) != problem.AlreadyImported {
		t.Errorf("replay: %v", err)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Errorf("replay wrote: %s", diff)
	}
	saved, err := b.service.Books.Booking(t.Context(), business, person, id)
	if err != nil || saved.ReceiptID != nil {
		t.Fatalf("replay restored the link: %v, %v", saved.ReceiptID, err)
	}
	s.files["workshop.pdf"] = "%PDF-1.7\nOther"
	if diff := cmp.Diff([]string{"other_income:2::content_changed"}, problems(b.check(s.zip(t)))); diff != "" {
		t.Error(diff)
	}
}

func TestQuoteImport(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := source{withQuoteLink: true, tables: map[string][]string{
		dataimport.Customers: batch().tables[dataimport.Customers],
		dataimport.Invoices:  {"RE-20240001;;;C1;2024-03-01;;;;;100;19;;;;119;;;a.pdf;Q-1"},
		dataimport.Quotes:    {"Q-1;C1;2024-02-01;2024-03-01;accepted;;100;19;;;;119;27;2024;q.pdf"},
	}, files: map[string]string{"a.pdf": "%PDF-1.7\ninvoice", "q.pdf": "%PDF-1.7\nquote"}}
	before := b.state()
	for _, state := range []string{"declined", "open", "accepted"} {
		s.tables[dataimport.Quotes][0] = "Q-1;C1;2024-02-01;2024-03-01;" + state + ";;100;19;;;;119;27;2024;q.pdf"
		report := b.check(s.zip(t))
		if (report.Errors() == 0) != (state == "accepted") {
			t.Fatalf("%s: %+v", state, report)
		}
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Fatal(diff)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	var number int
	var pdf []byte
	if err := b.owner.QueryRow(t.Context(), `SELECT n.last_number,p.content FROM documents i JOIN documents q ON q.id=i.source_quote_id
 JOIN document_numbers n ON n.business_id=q.business_id AND n.type=q.type AND n.year=q.number_year
 JOIN document_pdfs p ON p.document_id=q.id WHERE q.imported_quote_status='accepted'`).Scan(&number, &pdf); err != nil || number != 27 || string(pdf) != s.files["q.pdf"] {
		t.Fatalf("quote %d %q: %v", number, pdf, err)
	}
	if report := b.check(s.zip(t)); report.Errors() != 0 || report.Tables[1].Known != 1 {
		t.Fatal(report)
	}
	s.files["q.pdf"] += "changed"
	if report := b.check(s.zip(t)); report.Errors() == 0 {
		t.Fatal("accepted a changed PDF")
	}
}

func TestHistoricalSettlement(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := source{tables: map[string][]string{
		dataimport.Customers: batch().tables[dataimport.Customers],
		dataimport.Invoices:  {"RE-20230001;;;C1;2023-03-01;;;;;100;19;;;;119;;;a.pdf"},
		dataimport.Payments:  {"H;RE-20230001;2023-12-01;40;;;", "B;RE-20230001;2024-01-03;79;Bank;;"},
	}, files: map[string]string{"a.pdf": "%PDF-1.7\ninvoice"}}
	if report := b.check(s.zip(t)); report.Errors() != 0 {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	var historical, booked, vat int
	if err := b.owner.QueryRow(t.Context(), `SELECT (SELECT sum(amount_cents) FROM historical_payments),sum(gross_cents),sum(vat_cents) FROM booking_lines`).Scan(&historical, &booked, &vat); err != nil || historical != 4000 || booked != 7900 || vat != 1261 {
		t.Fatalf("history %d, booked %d, VAT %d: %v", historical, booked, vat, err)
	}
	if report := b.check(s.zip(t)); report.Errors() != 0 || report.Tables[3].Known != 2 {
		t.Fatal(report)
	}
	s.tables[dataimport.Payments] = []string{"more;RE-20230001;2023-12-02;1;;;"}
	if report := b.check(s.zip(t)); report.Errors() != 1 {
		t.Fatal(report)
	}
}

func TestReplaceIncome(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	income := source{tables: map[string][]string{dataimport.OtherIncome: batch().tables[dataimport.OtherIncome]}, files: map[string]string{"r.pdf": "%PDF-1.7\nWorkshop"}}
	if _, err := b.add(income.zip(t)); err != nil {
		t.Fatal(err)
	}
	s := source{withReplacement: true, tables: map[string][]string{
		dataimport.Customers: batch().tables[dataimport.Customers],
		dataimport.Invoices:  {"RE-20240001;;;C1;2024-03-01;;;;;100;19;;;;119;;;a.pdf"},
		dataimport.Payments:  {"P;RE-20240001;2024-05-01;119;Bank;;;"},
	}, files: map[string]string{"a.pdf": "%PDF-1.7\ninvoice"}}
	before := b.state()
	report := b.check(s.zip(t))
	if len(report.Matches) != 1 || !report.Matches[0].Eligible || report.Errors() != 1 {
		t.Fatal(report)
	}
	s.tables[dataimport.Payments][0] += report.Matches[0].BookingID
	if report = b.check(s.zip(t)); report.Errors() != 0 {
		t.Fatal(report)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Fatal(diff)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.add(s.zip(t)); code(err) != problem.AlreadyImported {
		t.Fatal(err)
	}
	s.tables[dataimport.Payments][0] = "new" + s.tables[dataimport.Payments][0]
	if report = b.check(s.zip(t)); report.Errors() != 1 {
		t.Fatal(report)
	}
	var cash, receipts int
	if err := b.owner.QueryRow(t.Context(), "SELECT sum(gross_cents),count(receipt_id) FROM bookings").Scan(&cash, &receipts); err != nil || cash != 11900 || receipts < 1 {
		t.Fatalf("cash %d receipts %d: %v", cash, receipts, err)
	}
}

func TestMatchingIncomeInTheSameZIP(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := source{withReplacement: true, tables: map[string][]string{
		dataimport.Customers:   batch().tables[dataimport.Customers],
		dataimport.Invoices:    {"RE-20240001;;;C1;2024-03-01;;;;;100;19;;;;119;;;a.pdf"},
		dataimport.Payments:    {"P;RE-20240001;2024-05-01;119;Bank;;;"},
		dataimport.OtherIncome: {"I1;2024-05-01;Bank;Workshop;taxable_income;19;119.00;;;;"},
	}, files: map[string]string{"a.pdf": "%PDF-1.7\ninvoice"}}
	before := b.state()
	if report := b.check(s.zip(t)); report.Errors() != 1 || report.Problems[0].Column != "replace_income" {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); code(err) != problem.ImportRefused {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Fatal(diff)
	}
	s.tables[dataimport.Payments][0] += "distinct"
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	if b.state()["bookings"] != 2 {
		t.Fatal("missing separate receipt")
	}
}

func TestReplacementAfterClose(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	income := source{tables: map[string][]string{dataimport.OtherIncome: {"I1;2024-12-29;Bank;Workshop;taxable_income;19;119.00;;;2025;"}}}
	if _, err := b.add(income.zip(t)); err != nil {
		t.Fatal(err)
	}
	s := source{withReplacement: true, tables: map[string][]string{
		dataimport.Customers: batch().tables[dataimport.Customers],
		dataimport.Invoices:  {"RE-20240001;;;C1;2024-03-01;;;;;100;19;;;;119;;;a.pdf"},
		dataimport.Payments:  {"P;RE-20240001;2024-12-29;119;Bank;;;"},
	}, files: map[string]string{"a.pdf": "%PDF-1.7\ninvoice"}}
	report := b.check(s.zip(t))
	if len(report.Matches) != 1 || !report.Matches[0].Eligible {
		t.Fatal(report)
	}
	s.tables[dataimport.Payments][0] += report.Matches[0].BookingID
	b.exec(`INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, note, created_by)
 VALUES (uuidv7(), $1, 2025, 1, 'x', sha256('x'), '', $2)`, business, person)
	before := b.state()
	if report = b.check(s.zip(t)); report.Errors() != 1 || len(report.Matches) != 1 || report.Matches[0].Eligible {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); code(err) != problem.ImportRefused {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Fatal(diff)
	}
}

func TestDemotionDuringImport(t *testing.T) {
	t.Parallel()
	for _, commit := range []bool{false, true} {
		b := newBooks(t)
		before := b.state()
		content := batch().zip(t)
		b.exec("BEGIN; SELECT id FROM businesses FOR NO KEY UPDATE; UPDATE memberships SET role='member'")
		result := make(chan error, 1)
		go func() {
			if commit {
				_, err := b.add(content)
				result <- err
				return
			}
			_, err := b.service.Check(t.Context(), business, person, bytes.NewReader(content))
			result <- err
		}()
		deadline := time.Now().Add(10 * time.Second)
		for {
			var waiting bool
			if err := b.owner.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM pg_stat_activity WHERE pg_backend_pid() = ANY(pg_blocking_pids(pid)))").Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("import never waited for business")
			}
			time.Sleep(10 * time.Millisecond)
		}
		b.exec("COMMIT")
		if err := <-result; code(err) != problem.Forbidden {
			t.Fatal(err)
		}
		if diff := cmp.Diff(before, b.state()); diff != "" {
			t.Fatal(diff)
		}
	}
}

func historicalSource() source {
	return source{tables: map[string][]string{
		dataimport.Customers: batch().tables[dataimport.Customers],
		dataimport.Invoices:  {"RE-20230001;;;C1;2023-03-01;;;;;100;19;;;;119;;;a.pdf"},
	}, files: batch().files}
}

func TestHistoricalCeiling(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	s.tables[dataimport.Invoices] = append(s.tables[dataimport.Invoices],
		"RE-20230001-1;correction;RE-20230001;C1;2023-04-01;;;;;50;9.50;;;;59.50;;;b.pdf",
		"ST-1;cancellation;RE-20230001;C1;2023-05-01;;;;;;;;;;;;;d.pdf")
	for _, row := range []string{"2023-02-28;1", "2023-04-01;60", "2023-05-01;1", "2023-06-01;1"} {
		s.tables[dataimport.Payments] = []string{"H;RE-20230001;" + row + ";;;"}
		if _, err := b.add(s.zip(t)); code(err) != problem.ImportRefused || b.state()["documents"] != 0 {
			t.Fatal(row, err)
		}
	}
	s.tables[dataimport.Payments] = []string{"H;RE-20230001;2023-03-31;119;;;", "R;RE-20230001;2024-01-03;-119;Bank;;"}
	if report := b.check(s.zip(t)); report.Errors() != 0 {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2023-03-31", "2023-03-30"} {
		s.tables[dataimport.Payments] = []string{"late;RE-20230001;" + day + ";1;;;"}
		before := b.state()
		if report := b.check(s.zip(t)); report.Errors() != 1 {
			t.Errorf("%s check: %v", day, report)
		}
		if diff := cmp.Diff(before, b.state()); diff != "" {
			t.Fatal(diff)
		}
		if _, err := b.add(s.zip(t)); code(err) != problem.ImportRefused {
			t.Errorf("%s import: %v", day, err)
		}
		if diff := cmp.Diff(before, b.state()); diff != "" {
			t.Fatal(diff)
		}
	}
}

func TestHistoricalCeilingAfterIncrease(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	s.tables[dataimport.Invoices] = append(s.tables[dataimport.Invoices],
		"RE-20230001-1;correction;RE-20230001;C1;2023-04-01;;;;;200;38;;;;238;;;b.pdf")
	s.tables[dataimport.Payments] = []string{"later;RE-20230001;2023-04-02;119;;;"}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	s.tables[dataimport.Payments] = []string{"early;RE-20230001;2023-03-30;119;;;"}
	if report := b.check(s.zip(t)); report.Errors() != 0 {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	if got := b.state()["historical_payments"]; got != 2 {
		t.Fatal(got)
	}
}

func TestHistoricalLimit(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	b.exec("INSERT INTO historical_payments(id,business_id,document_id,payment_date,amount_cents) SELECT gen_random_uuid(),business_id,id,'2023-12-01',1 FROM documents CROSS JOIN generate_series(1,9999)")
	for i, row := range []string{"last;RE-20230001;2023-12-01;0.01;;;", "extra;RE-20230001;2023-12-02;0.01;;;", "normal;RE-20230001;2024-01-11;19;Bank;;"} {
		s.tables[dataimport.Payments] = []string{row}
		_, err := b.add(s.zip(t))
		if i == 1 && code(err) != problem.ImportRefused || i != 1 && err != nil {
			t.Fatal(row, err)
		}
	}
	if b.state()["historical_payments"] != 10000 || b.state()["bookings"] != 1 {
		t.Fatal(b.state())
	}
}

func TestBatchCustomerCollision(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	id := uuid.NewString()
	s.tables[dataimport.Customers][0] = strings.Replace(s.tables[dataimport.Customers][0], "C1", id, 1)
	s.tables[dataimport.Invoices][0] = strings.Replace(s.tables[dataimport.Invoices][0], "C1", id, 1)
	content := s.zip(t)
	_, err := b.service.Import(t.Context(), business, person, "documents.zip", dataimport.ReviewedArchive{Reader: bytes.NewReader(content), SelectedCustomers: map[string]bool{id: true}})
	if code(err) != problem.ImportRefused || b.state()["customers"] != 0 {
		t.Fatal(err)
	}
	if _, err = b.add(content); err != nil {
		t.Fatal(err)
	}
}

func TestStagedQuote(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	delete(s.tables, dataimport.Invoices)
	s.tables[dataimport.Quotes] = []string{"Q-1;C1;2023-02-01;2023-03-01;accepted;;100;19;;;;119;27;2023;a.pdf"}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	s.withQuoteLink = true
	s.tables = map[string][]string{dataimport.Invoices: {"RE-20230001;;;C1;2023-03-01;;;;;100;19;;;;119;;;b.pdf;Q-1"}}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	var linked bool
	if err := b.owner.QueryRow(t.Context(), "SELECT source_quote_id IS NOT NULL FROM documents WHERE type='invoice'").Scan(&linked); err != nil || !linked {
		t.Fatal(err)
	}
}

func TestPaymentYearBoundary(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	for _, row := range []string{"2023-12-21;1;Bank;;2024", "2024-01-10;1;Bank;;2023", "2023-12-22;1;;;2024"} {
		s.tables[dataimport.Payments] = []string{"P;RE-20230001;" + row}
		if report := b.check(s.zip(t)); report.Errors() == 0 {
			t.Fatal(row)
		}
	}
	s.tables[dataimport.Payments] = []string{"P;RE-20230001;2023-12-22;1;Bank;;2024"}
	if report := b.check(s.zip(t)); report.Errors() != 0 {
		t.Fatal(report)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	if b.state()["tax_year_assignments"] != 1 || b.state()["historical_payments"] != 0 {
		t.Fatal(b.state())
	}
}

func TestConcurrentReplacement(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	income := source{tables: map[string][]string{dataimport.OtherIncome: batch().tables[dataimport.OtherIncome]}, files: batch().files}
	if _, err := b.add(income.zip(t)); err != nil {
		t.Fatal(err)
	}
	s := historicalSource()
	s.withReplacement = true
	s.tables[dataimport.Payments] = []string{"P;RE-20230001;2024-05-01;119;Bank;;;"}
	match := b.check(s.zip(t)).Matches[0]
	s.tables[dataimport.Payments][0] += match.BookingID
	content := s.zip(t)
	result := make(chan error, 1)
	go func() {
		_, err := b.service.Books.ReverseBooking(t.Context(), business, person, uuid.MustParse(match.BookingID))
		result <- err
	}()
	_, importErr := b.add(content)
	reverseErr := <-result
	if importErr == nil {
		if code(reverseErr) != problem.AlreadyReversed || b.state()["bookings"] != 3 {
			t.Fatal(reverseErr, b.state())
		}
	} else if code(importErr) != problem.ImportRefused || reverseErr != nil || b.state()["bookings"] != 2 || b.state()["documents"] != 0 {
		t.Fatal(importErr, reverseErr, b.state())
	}
}

const historicalOverflow = "Historical payment exceeds the invoice balance"

func checkPaymentRefusals(t *testing.T, report dataimport.Report, firstRow int, reasons ...string) {
	t.Helper()
	var want, got []dataimport.Problem
	for i, reason := range reasons {
		want = append(want, dataimport.Problem{
			Table: dataimport.Payments, Row: firstRow + i, Severity: dataimport.SeverityError,
			Code: dataimport.RuleRefused, Detail: reason,
		})
	}
	for _, p := range report.Problems {
		if p.Severity == dataimport.SeverityError {
			got = append(got, p)
		}
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("payment refusals (-want +got):\n%s", diff)
	}
}

func TestBatchMatchesSinglePayments(t *testing.T) {
	t.Parallel()
	grouped, single := newBooks(t), newBooks(t)
	s := historicalSource()
	s.tables[dataimport.Invoices] = append(s.tables[dataimport.Invoices],
		"RE-20230002;;;C1;2023-03-01;;;;;100;19;;;;119;;;b.pdf",
		"RE-20230001-1;correction;RE-20230001;C1;2023-12-23;;;;;50;9.50;;;;59.50;;;d.pdf")
	rows := []string{
		"A;RE-20230001;2023-12-21;1;;;",
		"B;RE-20230001;2023-12-22;0.04;Bank;;2024",
		"C;RE-20230002;2023-12-22;118;;;",
		"D;RE-20230001;2023-12-22;0.05;;;",
		"E;RE-20230001-1;2023-12-23;58.41;;;",
		"F;RE-20230002;2024-01-15;1;Bank;;",
		"G;RE-20230001;2024-01-15;0.03;Bank;;",
		"H;RE-20230001;2024-01-15;-59.53;Bank;;",
	}
	for _, row := range rows {
		s.tables[dataimport.Payments] = []string{row}
		if _, err := single.add(s.zip(t)); err != nil {
			t.Fatal(row, err, problems(single.check(s.zip(t))))
		}
	}
	rows[6], rows[7] = rows[7], rows[6]
	s.tables[dataimport.Payments] = rows
	if r := grouped.check(s.zip(t)); r.Errors() != 0 {
		t.Fatal(problems(r))
	}
	if _, err := grouped.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	lines := func(b books) [][]any {
		t.Helper()
		q, err := b.owner.Query(t.Context(), "SELECT category,vat_rate_permyriad,gross_cents,vat_cents FROM booking_lines ORDER BY gross_cents,vat_cents")
		if err != nil {
			t.Fatal(err)
		}
		result, err := pgx.CollectRows(q, func(r pgx.CollectableRow) ([]any, error) { return r.Values() })
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if diff := cmp.Diff(lines(single), lines(grouped)); diff != "" {
		t.Fatal(diff)
	}
	before := grouped.state()
	invalid := []string{"I;RE-20230002;2023-12-24;0.01;;;", "J;RE-20230001;2024-01-16;-0.01;Bank;;"}
	reasons := []string{historicalOverflow, "Less than nothing would be paid"}
	for i, row := range invalid {
		s.tables[dataimport.Payments] = []string{row}
		checkPaymentRefusals(t, single.check(s.zip(t)), 2, reasons[i])
		if _, err := single.add(s.zip(t)); code(err) != problem.ImportRefused {
			t.Fatal(row, err)
		}
	}
	s.tables[dataimport.Payments] = append(rows, invalid...)
	checkPaymentRefusals(t, grouped.check(s.zip(t)), 10, reasons...)
	if _, err := grouped.add(s.zip(t)); code(err) != problem.ImportRefused {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, grouped.state()); diff != "" {
		t.Fatal(diff)
	}
}

func TestHeadroomAfterReversal(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := historicalSource()
	s.tables[dataimport.Payments] = []string{"booked;RE-20230001;2024-01-15;100;Bank;;"}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := b.owner.QueryRow(t.Context(), "SELECT id FROM bookings").Scan(&id); err != nil {
		t.Fatal(err)
	}
	s.tables[dataimport.Payments] = []string{"early;RE-20230001;2023-12-01;19;;;", "later;RE-20230001;2023-12-02;100;;;"}
	checkPaymentRefusals(t, b.check(s.zip(t)), 3, historicalOverflow)
	if _, err := b.service.Books.ReverseBooking(t.Context(), business, person, id); err != nil {
		t.Fatal(err)
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	if got := b.state()["historical_payments"]; got != 2 {
		t.Fatal(got)
	}
}
