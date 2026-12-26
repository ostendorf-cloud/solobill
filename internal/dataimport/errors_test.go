// SPDX-License-Identifier: Elastic-2.0

package dataimport_test

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// One error in the last table writes nothing and uploads nothing.
func TestOneErrorWritesNothing(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := batch()
	s.tables[dataimport.Disposals] = []string{"A9;loss;2025-06-30;"}
	before := b.state()
	if _, err := b.add(s.zip(t)); code(err) != problem.ImportRefused {
		t.Errorf("import: %v", err)
	}
	if diff := cmp.Diff(before, b.state()); diff != "" {
		t.Errorf("a refused import wrote (-before +after):\n%s", diff)
	}
}

func TestEveryProblemInOneReport(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	b.exec(`INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, note, created_by)
		VALUES ('40000000-0000-7000-8000-00000000000a', $1, 2025, 1, 'x', sha256('x'), '', $2)`, business, person)
	long := strings.Repeat("r", 101)
	s := source{
		tables: map[string][]string{
			dataimport.Customers: {
				"C1;A;;;;;;;;",
				"C1;B;;;;;;;;",
				long + ";B;;;;;;;;",
				"C3;;;;;;;;;",
				"C4;D;;;;;;;;xx",
			},
			dataimport.Invoices: {
				"X-1;;;C1;2024-01-01;;;;;1.00;0.19;;;;1.20;1;2024;a.pdf",
				"X-2;;;C1;2024-01-01;;;;;100.00;25.00;;;;125.00;2;2024;a.pdf",
				"RE-20210001;;;C1;2021-01-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
				"RE-20240002;;;C9;2024-01-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
				"RE-20240003;;;C3;2024-01-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
				"RE-20240004;;;C1;2024-01-01;;;;;100.00;19.00;;;;119.00;;;missing.pdf",
				"RE-20240005;;;C1;2024-01-01;;;;;100.00;19.00;;;;119.00;;;a.txt",
				"RE-20240006;;;C1;gestern;;;;;100.00;19.00;;;;1.000,00;;;a.pdf",
			},
			dataimport.Payments: {
				"P1;RE-20240002;2024-01-02;1.00;Bank;;",
				"P2;RE-20999999;2024-01-02;1.00;Bank;;",
				"P3;X-2;2024-01-02;125.00;Cash;;",
				"P4;X-2;2024-01-02;-200.00;Bank;;",
				"P5;X-2;2023-12-01;1.00;Bank;;",
				"P6;X-2;2025-03-01;1.00;Bank;;",
				"P7;X-2;2024-03-01;1.00;Bank;;2025",
			},
			dataimport.Expenses: {
				"E1;2024-01-02;Bank;x;goods;19;1.00;;;;a.txt;",
				"E2;2024-01-02;Bank;x;goods;19;1.00;;;;big.pdf;",
				"E3;2024-01-02;Bank;x;nothing;19;1.00;;;;a.pdf;",
				"E4;2024-01-02;Bank;x;goods;5;1.00;;;;a.pdf;",
			},
		},
		files: map[string]string{
			"a.pdf": "%PDF-1.7\n", "a.txt": "text", "big.pdf": "%PDF-" + strings.Repeat("x", 10<<20), "unused.pdf": "%PDF-",
			"notes.csv": "a;b\n",
		},
	}
	report := b.check(s.zip(t))
	want := []string{
		"notes.csv:0::table_unknown",
		"customers:3:reference:reference_duplicate",
		"customers:4:reference:value_invalid",
		"customers:5:name:value_missing",
		"customers:6:language:value_invalid",
		"invoices:2:gross:totals_differ",
		"invoices:4:issue_date:vat_period_missing",
		"invoices:5:customer:reference_unknown",
		"invoices:6:customer:depends_on_error",
		"invoices:7:file:file_missing",
		"invoices:8:file:file_type",
		"invoices:9:issue_date:value_invalid",
		"invoices:9:gross:value_invalid",
		"payments:2:invoice:depends_on_error",
		"payments:3:invoice:reference_unknown",
		"payments:4:account:account_unknown",
		"payments:5::rule_refused",
		"payments:6:date:year_too_early",
		"payments:7:date:year_closed",
		"payments:8:tax_year:value_invalid",
		"expenses:2:file:file_type",
		"expenses:3:file:file_too_large",
		"expenses:4::rule_refused",
		"expenses:5:vat_rate:value_invalid",
		"invoices:3:vat_19:vat_deviates",
		":0:file:file_unused",
	}
	got := problems(report)
	slices.Sort(got)
	slices.Sort(want)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("problems (-want +got):\n%s", diff)
		for _, p := range report.Problems {
			t.Logf("%+v", p)
		}
	}
	if report.ProblemCount != len(want) {
		t.Errorf("%d problems", report.ProblemCount)
	}
}

func TestHeadersAndRefusedFiles(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	w, err := z.Create("customers.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("\xef\xbb\xbfreference;name;phone\n"))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	got := problems(b.check(out.Bytes()))
	want := []string{"customers:1:phone:column_unknown"}
	for _, column := range []string{"name_line2", "street", "postal_code", "city", "country_code", "email", "vat_id", "language"} {
		want = append(want, "customers:1:"+column+":column_missing")
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("header (-want +got):\n%s", diff)
	}

	archive := func(names ...string) []byte {
		var out bytes.Buffer
		z := zip.NewWriter(&out)
		for _, name := range names {
			if _, err := z.Create(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	many := make([]string, dataimport.MaxEntries+1)
	for i := range many {
		many[i] = itoa(i) + ".csv"
	}
	for name, content := range map[string][]byte{
		"no ZIP":       []byte("nothing"),
		"no table":     archive("a.pdf"),
		"two folders":  archive("a/customers.csv", "b/invoices.csv"),
		"too deep":     archive("a/b/customers.csv"),
		"many entries": archive(many...),
		"same name":    archive("customers.csv", "customers.csv"),
	} {
		if _, err := b.service.Check(t.Context(), business, person, bytes.NewReader(content)); code(err) != problem.ImportUnreadable {
			t.Errorf("%s: %v", name, err)
		}
	}
	large := bytes.NewReader(make([]byte, dataimport.MaxArchiveSize+1))
	if _, err := b.service.Check(t.Context(), business, person, large); code(err) != problem.TooLarge {
		t.Errorf("too large: %v", err)
	}
	// Somebody who is no member.
	if _, err := b.service.Check(t.Context(), business, uuid.Max, bytes.NewReader(out.Bytes())); code(err) == "" {
		t.Errorf("a stranger: %v", err)
	}
}

// A name of a ZIP never becomes a path, and macOS writes names in NFD.
func TestNamesInTheArchive(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := batch()
	s.folder = "books/"
	s.tables[dataimport.Expenses][1] = "E2;2024-02-01;Bank;Laptop;asset_purchase;19;1190.00;;;;" + norm.NFC.String("Bürö.pdf") + ";"
	s.files[norm.NFD.String("Bürö.pdf")] = s.files["laptop.pdf"]
	delete(s.files, "laptop.pdf")
	s.files["../escape.pdf"] = "%PDF-"
	got := problems(b.check(s.zip(t)))
	if diff := cmp.Diff([]string{":0:file:file_unused"}, got); diff != "" {
		t.Errorf("problems (-want +got):\n%s", diff)
	}
}

func TestNumbersAndCounters(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	b.exec(`INSERT INTO document_numbers (id, business_id, type, year, last_number)
		VALUES ('18000000-0000-7000-8000-00000000000a', $1, 'invoice', 2024, 50)`, business)
	b.exec(`INSERT INTO customers (id, business_id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language)
		VALUES ('13000000-0000-7000-8000-00000000000a', $1, 'Example GmbH', '', 'Musterweg 1', '12345', 'Musterstadt', 'DE', '', '', 'de-DE')`, business)
	// A document that solobill issued itself.
	b.exec(`INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, payment_terms, notes, customer_reference, revision)
		VALUES ('14000000-0000-7000-8000-00000000000a', $1, 'invoice', 'draft', '13000000-0000-7000-8000-00000000000a', 'standard', 'de-DE', '', '', '', 1)`, business)
	b.exec(`UPDATE documents SET state = 'issued', number = 1, number_year = 2026, display_number = 'RE-20260001', frozen_payload = 'p',
		frozen_payload_sha256 = sha256('p'), issue_date = '2026-01-02', issued_at = now(), issued_by = $1`, person)

	s := source{
		tables: map[string][]string{
			dataimport.Customers: {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"},
			dataimport.Invoices: {
				"RE-20240007;;;C1;2024-03-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
				"RE-20250009;;;C1;2025-03-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
				"RE-20250003;;;C1;2025-02-01;;;;;100.00;19.00;;;;119.00;;;a.pdf",
			},
		},
		files: map[string]string{"a.pdf": "%PDF-1.7\n"},
	}
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatal(err)
	}
	// The customer who is there is used.
	if n := b.state()["customers"]; n != 1 {
		t.Errorf("%d customers", n)
	}
	counters := map[int]int{}
	for _, year := range []int{2024, 2025} {
		var n int
		if err := b.owner.QueryRow(t.Context(), "SELECT last_number FROM document_numbers WHERE year = $1", year).Scan(&n); err != nil {
			t.Fatal(err)
		}
		counters[year] = n
	}
	if diff := cmp.Diff(map[int]int{2024: 50, 2025: 9}, counters); diff != "" {
		t.Errorf("counters (-want +got):\n%s", diff)
	}

	s.tables[dataimport.Invoices] = []string{"RE-20260001;;;C1;2026-01-02;;;;;100.00;19.00;;;;119.00;;;a.pdf"}
	if diff := cmp.Diff([]string{"invoices:2:number:number_taken"}, problems(b.check(s.zip(t)))); diff != "" {
		t.Errorf("a number of solobill (-want +got):\n%s", diff)
	}
}

// The store cannot take an upload back, so a transaction that fails after it logs the keys.
func TestFailureAfterTheUpload(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	b.exec(`CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'refused'; END $$;
		CREATE TRIGGER refuse BEFORE INSERT ON data_imports FOR EACH ROW EXECUTE FUNCTION refuse()`)
	if _, err := b.add(batch().zip(t)); err == nil {
		t.Fatal("imported")
	}
	got := b.state()
	if got["bookings"] != 0 || got["files"] != 0 || got["data_import_rows"] != 0 {
		t.Errorf("rows stayed: %v", got)
	}
	if !strings.Contains(b.logs.String(), `"object_key"`) {
		t.Errorf("no key in the log: %s", b.logs)
	}
}

// Assets of before 2024 come with the value at the start of a year, and the statements of 2024 to
// 2026 take their depreciation from there. The printed tax of an invoice is what a payment books.
func TestOldAssetsAndPrintedTax(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	s := source{
		tables: map[string][]string{
			dataimport.Customers: {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"},
			dataimport.Invoices:  {"RE-20240001;;;C1;2024-03-01;;;;;100.00;19.01;;;;119.01;;;a.pdf"},
			dataimport.Payments:  {"P1;RE-20240001;2024-03-02;119.01;Bank;;"},
			dataimport.Assets: {
				"linear;Desk;office_equipment;linear;2022-01-01;60;3600.00;;;2024;2160.00",
				"degressive;Machine;other_movable;degressive;2022-01-01;96;8000.00;;;2024;4500.00",
				"pool;Chairs;office_equipment;pool;2022-03-01;;500.00;;;2024;300.00",
				"one_year;Software;intangible;one_year;2023-02-01;;900.00;;;2024;0.00",
				"low;Lamp;office_equipment;low_value;2023-02-01;;300.00;;;2024;0.00",
			},
		},
		files: map[string]string{"a.pdf": "%PDF-1.7\n"},
	}
	report := b.check(s.zip(t))
	if _, err := b.add(s.zip(t)); err != nil {
		t.Fatalf("%v: %+v", err, report.Problems)
	}
	got := map[int]map[string]int64{}
	for _, year := range []int{2024, 2025, 2026} {
		statement, err := b.service.Years.Statement(t.Context(), business, person, year)
		if err != nil {
			t.Fatal(err)
		}
		got[year] = map[string]int64{}
		for _, row := range statement.Figures.Rows {
			if row.AmountCents != 0 {
				got[year][row.Key] = row.AmountCents
			}
		}
	}
	// The desk: a fifth of 3600.00 a year. The machine: 25 % of the value, degressive until the
	// linear rest is larger. The chairs: a fifth of the pool a year.
	want := map[int]map[string]int64{
		2024: {"taxable_income": 10000, "vat_received": 1901, "depreciation_movable": 72000 + 112500, "pool_release": 10000},
		2025: {"depreciation_movable": 72000 + 84375, "pool_release": 10000},
		2026: {"depreciation_movable": 72000 + 63281, "pool_release": 10000},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("statements (-want +got):\n%s", diff)
	}
}
