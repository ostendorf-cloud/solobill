// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
)

// importZIP makes a ZIP of tables, each given by its rows without the header, and other files.
func importZIP(t *testing.T, tables map[string][]string, files map[string][]byte) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	write := func(name string, content []byte) {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write(content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range dataimport.Tables {
		if rows, ok := tables[table.Name]; ok {
			write(table.Name+".csv", []byte(strings.Join(append([]string{strings.Join(table.Columns, ";")}, rows...), "\n")))
		}
	}
	for name, content := range files {
		write(name, content)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestImportThroughTheAPI(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	b := s.books()
	original := []byte("%PDF-1.7\nthe original of the old program")
	content := importZIP(t, map[string][]string{
		"customers": {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"},
		// The correction takes the number that solobill would give its second correction.
		"invoices": {
			"OLD-1;;;C1;2026-01-05;;;2026-01-20;;;;;;100.00;100.00;1;2026;a.pdf",
			"OLD-1-2;correction;OLD-1;C1;2026-01-06;;;;;;;;;90.00;90.00;;;a.pdf",
		},
		"payments": {"P1;OLD-1;2026-01-07;40.00;Business account;;"},
	}, map[string][]byte{"a.pdf": original})

	w := s.do(http.MethodGet, "/data-import-template", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("the template under a business = %d", w.Code)
	}
	template := s.f.person(ada).do(http.MethodGet, "/v1/data-import-template", nil)
	z, err := zip.NewReader(bytes.NewReader(template.Body.Bytes()), int64(template.Body.Len()))
	if err != nil || template.Code != http.StatusOK || len(z.File) != len(dataimport.Tables) {
		t.Fatalf("template = %d, %v", template.Code, err)
	}
	first, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	header, err := io.ReadAll(first)
	if err != nil || !strings.HasPrefix(string(header), "reference;name;") {
		t.Errorf("header = %q, %v", header, err)
	}

	bad := upload{name: "bad.zip", content: importZIP(t, map[string][]string{"payments": {"P1;OLD-9;2026-01-07;1.00;Business account;;"}}, nil)}
	report := call[gen.DataImportReport](s.person, http.MethodPost, s.base+"/data-imports/check", bad, http.StatusOK)
	if report.ErrorCount != 1 || len(report.Problems) != 1 || report.Problems[0].Code != gen.ImportCodeReferenceUnknown {
		t.Fatalf("report = %+v", report)
	}
	refused(s.person, http.MethodPost, s.base+"/data-imports", bad, http.StatusConflict, gen.ImportRefused)
	report = call[gen.DataImportReport](s.person, http.MethodPost, s.base+"/data-imports/check",
		upload{name: "books.zip", content: content}, http.StatusOK)
	if report.ErrorCount != 0 {
		t.Fatalf("report = %+v", report.Problems)
	}
	done := call[gen.DataImport](s.person, http.MethodPost, s.base+"/data-imports",
		upload{name: "books.zip", content: content}, http.StatusCreated)
	if done.Added != 4 || done.Name != "books.zip" || done.CreatedBy != ada {
		t.Errorf("import = %+v", done)
	}
	refused(s.person, http.MethodPost, s.base+"/data-imports", upload{name: "books.zip", content: content},
		http.StatusConflict, gen.AlreadyImported)
	if list := call[gen.DataImportList](s.person, http.MethodGet, s.base+"/data-imports", nil, http.StatusOK); len(list.Items) != 1 {
		t.Errorf("list = %+v", list)
	}

	invoices := map[string]gen.InvoiceSummary{}
	for _, i := range call[gen.InvoiceList](s.person, http.MethodGet, s.base+"/invoices", nil, http.StatusOK).Items {
		invoices[i.Number] = i
	}
	if len(invoices) != 2 || !invoices["OLD-1"].Imported || !invoices["OLD-1-2"].Imported {
		t.Fatalf("invoices = %+v", invoices)
	}
	corrected := call[gen.Invoice](s.person, http.MethodGet, s.base+"/invoices/"+invoices["OLD-1-2"].Id.String(), nil, http.StatusOK)
	if !corrected.Imported || len(corrected.Lines) != 0 || corrected.Totals.GrossCents != 9000 || corrected.Settlement == nil ||
		corrected.Settlement.OpenCents != 5000 {
		t.Errorf("correction = %+v", corrected)
	}
	if diff := cmp.Diff(original, s.pdf(corrected)); diff != "" {
		t.Errorf("the PDF is not the original:\n%s", diff)
	}
	if w := s.download("/invoices/" + corrected.Id.String() + "/xrechnung"); w.Code == http.StatusOK {
		t.Errorf("an e-invoice of an imported document: %s", w.Body)
	}

	// An imported invoice is corrected as any other, with lines that are entered anew.
	draft := s.follow(corrected, "correct")
	input := s.input(0)
	input["revision"], input["customer_id"] = draft.Revision, corrected.CustomerId.String()
	draft = call[gen.Invoice](s.person, http.MethodPut, s.base+"/invoices/"+draft.Id.String(), input, http.StatusOK)
	issued := s.issue(draft)
	// Its sequence 2 would give the number of the imported correction.
	if issued.Number != "OLD-1-3" || issued.Imported {
		t.Errorf("issued = %s, imported %v", issued.Number, issued.Imported)
	}
	cancellation := s.issue(s.follow(issued, "cancel"))
	if !cancellation.Cancellation || cancellation.Number != "OLD-1-4" {
		t.Errorf("cancellation = %+v", cancellation)
	}

	// The bank file that shows the imported payment matches it and books nothing again.
	b.importCSV(bankLine("2026-01-07", "40.00", "Example GmbH", "OLD-1"))
	paid := b.transaction("OLD-1")
	if got := b.suggested(paid); len(got) == 0 || !strings.HasPrefix(got[0], "booking:") {
		t.Errorf("suggestions = %v", got)
	}
}

// An old program that numbers a cancellation as an invoice leaves a number that solobill must not
// give again.
func TestNextNumberAfterImport(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	day := s.f.today()
	year := day[:4]
	content := importZIP(t, map[string][]string{
		"customers": {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"},
		"invoices": {
			"RE-" + year + "0001;;;C1;" + day + ";;;;;;;;;100.00;100.00;;;a.pdf",
			"RE-" + year + "0002;cancellation;RE-" + year + "0001;C1;" + day + ";;;;;;;;;;;;;a.pdf",
		},
	}, map[string][]byte{"a.pdf": []byte("%PDF-1.7\n")})
	call[gen.DataImport](s.person, http.MethodPost, s.base+"/data-imports", upload{name: "books.zip", content: content}, http.StatusCreated)

	if issued := s.issue(s.draft(0)); issued.Number != "RE-"+year+"0003" {
		t.Errorf("issued = %s", issued.Number)
	}
}

// The body of an upload has a limit.
func TestImportBodyLimit(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	large := upload{name: "books.zip", content: make([]byte, dataimport.MaxArchiveSize+1<<20)}
	for _, path := range []string{"/data-imports", "/data-imports/check"} {
		refused(s.person, http.MethodPost, s.base+path, large, http.StatusRequestEntityTooLarge, gen.TooLarge)
	}
}

func TestFiledFiguresAndClose(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	b := s.books()
	b.earned("2025-03-01", "small_business_income", 0, 10000)
	path := b.year(2025) + "/filed-figures"

	before := b.check(2025)
	got := call[gen.FiledFigures](s.person, http.MethodGet, path, nil, http.StatusOK)
	if got.State != gen.FiledStateNone || before.FiledFigures != gen.ClosingFiledNone {
		t.Fatalf("state = %s, %s", got.State, before.FiledFigures)
	}
	var code string
	for _, r := range got.Rows {
		if r.AmountCents == 10000 && r.Total == nil {
			code = r.Code
		}
	}
	enter := func(cents int64) gen.FiledFigures {
		return call[gen.FiledFigures](s.person, http.MethodPost, path,
			object{"amounts": []object{{"code": code, "amount_cents": cents}}}, http.StatusCreated)
	}
	refused(s.person, http.MethodPost, path, object{"amounts": []object{{"code": "1", "amount_cents": 1}}},
		http.StatusBadRequest, gen.InvalidRequest)

	// The total of the side was not entered, which differs.
	if got = enter(10000); got.State != gen.FiledStateDifferent {
		t.Errorf("state = %s", got.State)
	}
	check := b.check(2025)
	if check.FiledFigures != gen.ClosingFiledDifferent || check.FiguresSha256 == before.FiguresSha256 {
		t.Errorf("check = %+v", check)
	}
	// The figures the person saw are not the ones that are there now.
	enter(9999)
	refused(s.person, http.MethodPost, b.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256, "note": "n"},
		http.StatusConflict, gen.FiguresChanged)
	check = b.check(2025)
	refused(s.person, http.MethodPost, b.year(2025)+"/close", object{"figures_sha256": check.FiguresSha256},
		http.StatusConflict, gen.FiledFiguresDiffer)
	closing := call[gen.TaxYearClosing](s.person, http.MethodPost, b.year(2025)+"/close",
		object{"figures_sha256": check.FiguresSha256, "note": "filed with the old program"}, http.StatusCreated)
	if closing.FiledFigures == nil || len(*closing.FiledFigures) == 0 {
		t.Errorf("closing = %+v", closing.FiledFigures)
	}
	refused(s.person, http.MethodPost, path, object{"amounts": []object{}}, http.StatusConflict, gen.YearClosed)

	// Without filed figures the hash is what it was, and an empty list withdraws them.
	call[gen.TaxYearClosing](s.person, http.MethodPost, b.year(2025)+"/reopen", object{"reason": "r"}, http.StatusOK)
	withdrawn := call[gen.FiledFigures](s.person, http.MethodPost, path, object{"amounts": []object{}}, http.StatusCreated)
	if after := b.check(2025); withdrawn.State != gen.FiledStateNone || after.FiguresSha256 != before.FiguresSha256 {
		t.Errorf("after the withdrawal = %s, %+v", withdrawn.State, after)
	}
}
