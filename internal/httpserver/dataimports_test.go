// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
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
			if table.Name == dataimport.Invoices || table.Name == dataimport.Payments && strings.Count(rows[0], ";") == 6 {
				table.Columns = table.Columns[:len(table.Columns)-1]
			}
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
	// The correction counts, without a subject, a due date or lines, and the payment of the original
	// lowers it.
	if i := invoices["OLD-1-2"]; i.Subject != "" || i.DueDate != nil || i.SuggestedTransactionId != nil {
		t.Errorf("listed = %+v", i)
	}
	if o := b.overview(""); o.Open != (gen.OverviewBalance{Count: 1, OpenCents: 5000}) || o.Overdue.Count != 0 {
		t.Errorf("open = %+v, overdue = %+v", o.Open, o.Overdue)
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
	f := newClosingFixture(t)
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

type reviewedPDF struct {
	source string
	list   string
	pdf    []byte
	review []gen.PdfReview
}

func (u reviewedPDF) encode(t *testing.T) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if u.source == "" {
		u.source = "papierkram"
	}
	if err := w.WriteField("source", u.source); err != nil {
		t.Fatal(err)
	}
	if u.list != "" {
		if err := w.WriteField("lists", u.list); err != nil {
			t.Fatal(err)
		}
	}
	if u.review != nil {
		b, err := json.Marshal(u.review)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.WriteField("review", string(b)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := w.CreateFormFile("files", "old.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Write(u.pdf); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

func TestReviewPDF(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	b := s.books()
	income := call[gen.Booking](s.person, "POST", s.base+"/other-income", object{
		"description": "Workshop", "category": "small_business_income", "vat_rate_permyriad": 0, "gross_cents": 6000,
		"payment_date": "2024-01-03", "money_account_id": b.account,
	}, 201)
	u := reviewedPDF{pdf: s.pdf(s.issue(s.draft(0)))}
	path := s.base + "/data-imports/pdfs/"
	post := http.MethodPost
	preview := call[gen.PdfPreview](s.person, post, path+"preview", u, http.StatusOK)
	if len(preview.Documents) != 1 || len(preview.Documents[0].Id) != 64 {
		t.Fatal(preview)
	}
	u.review = preview.Documents
	d := &u.review[0]
	d.Kind = "invoice"
	d.Fields = gen.PdfFields{"number": "OLD-1", "customer": s.customer, "issue_date": "2023-12-01", "net_0": "100", "gross": "100", "sequence": "22", "sequence_year": "2023"}
	d.Customer = nil
	d.Payments = []map[string]string{
		{"reference": "H", "date": "2023-12-05", "amount": "40"},
		{"reference": "B", "date": "2024-01-03", "amount": "60", "account": "Business account"},
	}
	if w := s.do(post, path+"commit", u); w.Code != http.StatusBadRequest {
		t.Fatalf("unconfirmed: %d", w.Code)
	}
	d.Confirmed = true
	match := call[gen.DataImportReport](s.person, post, path+"check", u, http.StatusOK)
	if match.ErrorCount != 1 || match.IncomeMatches == nil || len(*match.IncomeMatches) != 1 || (*match.IncomeMatches)[0].BookingId != income.Id {
		t.Fatal(match)
	}
	d.Payments[1]["replace_income"] = income.Id.String()
	if r := call[gen.DataImportReport](s.person, post, path+"check", u, http.StatusOK); r.ErrorCount != 0 {
		t.Fatal(r)
	}
	changed := u
	changed.pdf = append(bytes.Clone(u.pdf), ' ')
	if w := s.do(post, path+"commit", changed); w.Code != http.StatusBadRequest {
		t.Fatalf("changed PDF: %d", w.Code)
	}
	if done := call[gen.DataImport](s.person, post, path+"commit", u, http.StatusCreated); done.Added != 3 {
		t.Fatal(done)
	}
	refused(s.person, post, path+"commit", u, http.StatusConflict, gen.AlreadyImported)
	list := call[gen.InvoiceList](s.person, "GET", s.base+"/invoices", nil, 200)
	var imported gen.Invoice
	for _, row := range list.Items {
		if row.Number == "OLD-1" {
			imported = call[gen.Invoice](s.person, "GET", s.base+"/invoices/"+row.Id.String(), nil, 200)
		}
	}
	if imported.Settlement == nil || imported.Settlement.OpenCents != 0 || imported.Settlement.PaidCents != 10000 ||
		imported.HistoricalPayments == nil || len(*imported.HistoricalPayments) != 1 || (*imported.HistoricalPayments)[0].AmountCents != 4000 {
		t.Fatal(imported)
	}
	if statement, _ := b.statement(2024); statement.Figures.IncomeCents != 6000 {
		t.Fatal(statement.Figures)
	}
	refused(s.person, post, b.path(imported)+"/write-offs", object{"amount_cents": 1, "reason": "fee"}, http.StatusConflict, gen.Conflict)
	b.importCSV(bankLine("2024-01-03", "60.00", "Example", "OLD-1"))
	for _, suggestion := range b.suggested(b.transaction("OLD-1")) {
		if strings.HasPrefix(suggestion, "OLD-1:") {
			t.Fatal(suggestion)
		}
	}
	if !bytes.Equal(s.pdf(imported), u.pdf) {
		t.Fatal("download changed the original")
	}
	w := s.do("GET", s.base+"/export", nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	files := unzip(t, w.Body.Bytes())
	if files["documents/"+imported.Id.String()+".pdf"] != string(u.pdf) {
		t.Fatal("export changed the original")
	}
	zip := importZIP(t, map[string][]string{"invoices": {"OLD-1;;;" + s.customer + ";2023-12-01;;;;;;;;;100;100;22;2023;renamed.pdf"}, "payments": {"H;OLD-1;2023-12-05;40;;;;", "B;OLD-1;2024-01-03;60;Business account;;;" + income.Id.String()}}, map[string][]byte{"renamed.pdf": u.pdf})
	refused(s.person, post, s.base+"/data-imports", upload{name: "old.zip", content: zip}, http.StatusConflict, gen.AlreadyImported)
}

func TestImportedQuoteConversion(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	content := importZIP(t, map[string][]string{"quotes": {"Q-7;" + s.customer + ";" + f.today() + ";" + f.today() + ";accepted;;;;;;100;100;7;2026;q.pdf"}}, map[string][]byte{"q.pdf": []byte("%PDF-1.7\nquote")})
	call[gen.DataImport](s.person, "POST", s.base+"/data-imports", upload{name: "q.zip", content: content}, 201)
	list := call[gen.QuoteList](s.person, "GET", s.base+"/quotes", nil, 200)
	if len(list.Items) != 1 || list.Items[0].ImportedQuoteStatus == nil || *list.Items[0].ImportedQuoteStatus != "accepted" || list.Items[0].GrossCents != 10000 {
		t.Fatal(list)
	}
	path := s.base + "/quotes/" + list.Items[0].Id.String()
	d := call[gen.Invoice](s.person, "POST", path+"/convert", nil, 201)
	if d.SourceQuote == nil || len(d.Lines) != 0 {
		t.Fatal(d)
	}
	input := s.input(0)
	input["revision"] = d.Revision
	saved := call[gen.Invoice](s.person, "PUT", s.base+"/invoices/"+d.Id.String(), input, 200)
	if issued := s.issue(saved); issued.SourceQuote == nil || issued.SourceQuote.Number != "Q-7" {
		t.Fatal(issued)
	}
}

func TestReviewExample(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	b := s.books()
	path := s.base + "/data-imports/pdfs/"
	u := reviewedPDF{pdf: s.pdf(s.issue(s.draft(0)))}
	spec, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	examples := regexp.MustCompile(`example: '(\[\{"id":".*\}\])'`).FindAllSubmatch(spec, -1)
	if len(examples) != 2 || !bytes.Equal(examples[0][1], examples[1][1]) {
		t.Fatal(len(examples))
	}
	preview := call[gen.PdfPreview](s.person, "POST", path+"preview", u, 200)
	if err = json.Unmarshal(examples[0][1], &u.review); err != nil {
		t.Fatal(err)
	}
	u.review[0].Id = preview.Documents[0].Id
	refused(s.person, "POST", path+"preview", u, 400, gen.InvalidRequest)
	u.list = "Belegnummer;Brutto"
	refused(s.person, "POST", path+"check", u, 400, gen.InvalidRequest)
	u.list = ""
	if report := call[gen.DataImportReport](s.person, "POST", path+"check", u, 200); report.ErrorCount != 0 {
		t.Fatal(report.Problems)
	}
	call[gen.DataImport](s.person, "POST", path+"commit", u, 201)
	for _, i := range call[gen.InvoiceList](s.person, "GET", s.base+"/invoices", nil, 200).Items {
		if i.Number != "OLD-1" {
			continue
		}
		if i.Settlement == nil || i.Settlement.OpenCents != 6000 {
			t.Fatal(i)
		}
		b.importCSV(bankLine("2024-01-03", "60.00", "Example GmbH", "OLD-1"))
		got := b.suggested(b.transaction("OLD-1"))
		if len(got) == 0 || !strings.HasPrefix(got[0], "OLD-1:") || !strings.HasSuffix(got[0], " 6000") {
			t.Fatal(got)
		}
		call[gen.WriteOff](s.person, "POST", s.base+"/invoices/"+i.Id.String()+"/write-offs", object{"amount_cents": 6000, "reason": "uncollectible"}, 201)
		return
	}
	t.Fatal("missing imported invoice")
}

type uploadBoundary func()

func (check uploadBoundary) Read([]byte) (int, error) {
	check()
	return 0, io.EOF
}

func TestPDFBatchLifetime(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	path := s.base + "/data-imports/pdfs/"
	u := reviewedPDF{pdf: s.pdf(s.issue(s.draft(0)))}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	clean := func() {
		t.Helper()
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatalf("temporary files: %v, %v", files, err)
		}
	}
	u.review = call[gen.PdfPreview](s.person, "POST", path+"preview", u, 200).Documents
	clean()
	d := &u.review[0]
	d.Kind = "invoice"
	d.Confirmed = true
	d.Customer = nil
	d.Fields = gen.PdfFields{"number": "OLD-1", "customer": s.customer, "issue_date": "2023-12-01", "net_0": "100", "gross": "100", "sequence": "22", "sequence_year": "2023"}
	d.Fields["unknown"] = "bad"
	refused(s.person, "POST", path+"check", u, 400, gen.InvalidRequest)
	clean()
	delete(d.Fields, "unknown")

	body, contentType := u.encode(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, "POST", appURL+path+"check", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", appURL)
	s.sign(req)
	f.queries.set(func(ctx context.Context, sql string) context.Context {
		if strings.Contains(sql, "LockBusiness") {
			f.queries.set(nil)
			cancel()
		}
		return ctx
	})
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 499 {
		t.Fatalf("canceled check: %d %s", rec.Code, rec.Body)
	}
	clean()

	// Insert whitespace before startxref so all nine parts can share one backing array.
	at := bytes.LastIndex(u.pdf, []byte("startxref"))
	if at < 0 {
		t.Fatal("missing startxref")
	}
	large := bytes.Repeat([]byte(" "), receipt.MaxSize-4096)
	copy(large, u.pdf[:at])
	copy(large[len(large)-len(u.pdf)+at:], u.pdf[at:])
	d.Id = fmt.Sprintf("%x", sha256.Sum256(large))
	reviews := make([]gen.PdfReview, 9)
	for i := range reviews {
		reviews[i] = *d
	}
	data, err := json.Marshal(reviews)
	if err != nil {
		t.Fatal(err)
	}
	var headers bytes.Buffer
	writer := multipart.NewWriter(&headers)
	if err = writer.WriteField("source", "lexoffice"); err != nil {
		t.Fatal(err)
	}
	if err = writer.WriteField("review", string(data)); err != nil {
		t.Fatal(err)
	}
	var parts []io.Reader
	for range reviews {
		if _, err = writer.CreateFormFile("files", "old.pdf"); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, strings.NewReader(headers.String()), bytes.NewReader(large))
		headers.Reset()
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	checkHeap := func(stage string) {
		t.Helper()
		var during runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&during)
		if during.HeapAlloc > before.HeapAlloc+dataimport.MaxArchiveSize/2 {
			t.Errorf("%s: live heap grew by %d bytes", stage, during.HeapAlloc-before.HeapAlloc)
		}
	}
	received := false
	parts = append(parts, uploadBoundary(func() {
		checkHeap("receiving PDFs")
		received = true
	}), &headers)
	req = httptest.NewRequestWithContext(t.Context(), "POST", appURL+path+"check", io.MultiReader(parts...))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Origin", appURL)
	s.sign(req)
	reached := false
	f.queries.set(func(ctx context.Context, sql string) context.Context {
		if received {
			checkHeap("opening archive")
			received = false
		}
		if strings.Contains(sql, "LockBusiness") {
			f.queries.set(nil)
			reached = true
			refused(s.person, "POST", path+"preview", reviewedPDF{pdf: u.pdf}, 503, gen.Unavailable)
		}
		return ctx
	})
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 200 || !reached {
		t.Fatalf("batch check: %d %s", rec.Code, rec.Body)
	}
	clean()
}

func TestRejectedPDFs(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	path := s.base + "/data-imports/pdfs/preview"
	for _, tc := range []struct {
		pdf    []byte
		status int
	}{{[]byte("%PDF-1.7\ninvalid\n%%EOF"), 400}, {make([]byte, receipt.MaxSize+1), 413}} {
		if w := s.do("POST", path, reviewedPDF{pdf: tc.pdf}); w.Code != tc.status {
			t.Fatal(w.Code)
		}
	}
}

func TestReviewCustomerSelection(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	other := f.person(bob).shop()
	path := s.base + "/data-imports"
	u := reviewedPDF{pdf: s.pdf(s.issue(s.draft(0)))}
	u.review = call[gen.PdfPreview](s.person, "POST", path+"/pdfs/preview", u, 200).Documents
	d := &u.review[0]
	d.Kind = "invoice"
	d.Confirmed = true
	d.Customer = nil
	d.Fields = gen.PdfFields{"number": "OLD-1", "customer": other.customer, "issue_date": "2023-12-01", "net_0": "100", "gross": "100", "sequence": "22", "sequence_year": "2023"}
	refused(s.person, "POST", path+"/pdfs/commit", u, 409, gen.ImportRefused)
	d.Fields["customer"] = s.customer
	tables := map[string][]string{"customers": {s.customer + ";Other GmbH;;Street 1;12345;Town;;;;"}}
	call[gen.DataImport](s.person, "POST", path, upload{name: "customers.zip", content: importZIP(t, tables, nil)}, 201)
	refused(s.person, "POST", path+"/pdfs/commit", u, 409, gen.ImportRefused)
	tables = map[string][]string{"invoices": {"OLD-1;;;" + s.customer + ";2023-12-01;;;;;;;;;100;100;22;2023;a.pdf"}}
	call[gen.DataImport](s.person, "POST", path, upload{name: "legacy.zip", content: importZIP(t, tables, map[string][]byte{"a.pdf": u.pdf})}, 201)
	for _, i := range call[gen.InvoiceList](s.person, "GET", s.base+"/invoices", nil, 200).Items {
		if i.Number == "OLD-1" && i.CustomerName == "Other GmbH" {
			return
		}
	}
	t.Fatal("lost ZIP customer reference")
}

func TestReconciledIncomeMatch(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	b := s.books()
	first := b.earned("2024-01-03", "small_business_income", 0, 6000)
	second := b.earned("2024-01-03", "small_business_income", 0, 6000)
	b.importCSV(bankLine("2024-01-03", "60.00", "Example", "Workshop"))
	b.match(first, b.transaction("Workshop"))
	tables := map[string][]string{"invoices": {"OLD-1;;;" + s.customer + ";2023-12-01;;;;;;;;;100;100;22;2023;a.pdf"}, "payments": {"P;OLD-1;2024-01-03;60;Business account;;;" + first.Id.String()}}
	u := upload{name: "income.zip", content: importZIP(t, tables, map[string][]byte{"a.pdf": []byte("%PDF-1.7\ninvoice")})}
	report := call[gen.DataImportReport](s.person, "POST", s.base+"/data-imports/check", u, 200)
	if report.ErrorCount != 1 || report.IncomeMatches == nil || len(*report.IncomeMatches) != 2 {
		t.Fatal(report)
	}
	for _, m := range *report.IncomeMatches {
		if m.Eligible != (m.BookingId == second.Id) {
			t.Fatal(m)
		}
	}
	refused(s.person, "POST", s.base+"/data-imports", u, 409, gen.ImportRefused)
}

// pagePDF makes a page with either text operators or an inline image.
func pagePDF(stream string) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	offsets := []int{}
	for i, obj := range []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>", "<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 400]/Resources<</Font<</F1 5 0 R>>>>/Contents 4 0 R>>", fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(stream), stream), "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"} {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := out.Len()
	out.WriteString("xref\n0 6\n0000000000 65535 f\r\n")
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n\r\n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<</Size 6/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", start)
	return out.Bytes()
}

func TestReviewExtraction(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	preview := func(u reviewedPDF) gen.PdfReview {
		t.Helper()
		return call[gen.PdfPreview](s.person, "POST", s.base+"/data-imports/pdfs/preview", u, 200).Documents[0]
	}
	hybrid, err := pdf.New(pdf.Options{TempDir: t.TempDir()}).RenderPayload(t.Context(), sample.Base(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	xml := preview(reviewedPDF{pdf: hybrid, list: "Rechnungsnummer;Brutto\nRE-20260001;1.00"})
	if xml.Sources["number"] != "xml" || xml.Fields["gross"] != "331.92" || !slices.Contains(xml.Warnings, "conflict:gross") {
		t.Fatal(xml)
	}
	scan := preview(reviewedPDF{pdf: pagePDF("q BI /W 1 /H 1 /BPC 8 /CS /G ID x EI Q")})
	if !slices.Contains(scan.Warnings, "manual") {
		t.Fatal(scan)
	}
	for source, header := range map[string]string{"lexoffice": "Belegtyp;Belegnummer;Brutto\nRechnung;", "papierkram": "Rechnungsnummer;Brutto\n"} {
		d := preview(reviewedPDF{source: source, pdf: pagePDF("BT /F1 12 Tf (Rechnung RE-9) Tj ET"), list: header + "RE-9;119.00"})
		if d.Sources["number"] != "pdf" || d.Fields["number"] != "RE-9" || d.Sources["gross"] != "csv" || d.Fields["gross"] != "119.00" {
			t.Fatal(d)
		}
	}
	if got := call[gen.InvoiceList](s.person, "GET", s.base+"/invoices", nil, 200); len(got.Items) != 0 {
		t.Fatal(got)
	}
}

func TestConcurrentUploads(t *testing.T) {
	f := newFixture(t)
	a, b := f.person(ada).shop(), f.person(bob).shop()
	other := a.shop()
	third := f.person("third@example.com").shop()
	zipBody := upload{name: "data.zip", content: importZIP(t, map[string][]string{"customers": {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"}}, nil)}
	preview := reviewedPDF{pdf: a.pdf(a.issue(a.draft(0)))}
	review := func(s shop) reviewedPDF {
		t.Helper()
		u := preview
		u.review = call[gen.PdfPreview](s.person, "POST", s.base+"/data-imports/pdfs/preview", u, 200).Documents
		d := &u.review[0]
		d.Kind = "invoice"
		d.Confirmed = true
		d.Customer = nil
		d.Fields = gen.PdfFields{"number": "OLD-1", "customer": s.customer, "issue_date": "2023-12-01", "net_0": "100", "gross": "100", "sequence": "22", "sequence_year": "2023"}
		return u
	}
	left, right := review(a), review(b)
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	type form interface {
		encode(*testing.T) (io.Reader, string)
	}
	for _, tc := range []struct {
		path        string
		left, right form
		status      int
	}{
		{"/check", zipBody, zipBody, 200}, {"", zipBody, zipBody, 201}, {"/pdfs/preview", preview, preview, 200}, {"/pdfs/check", left, right, 200}, {"/pdfs/commit", left, right, 201},
	} {
		t.Run("import"+tc.path, func(t *testing.T) {
			path := "/data-imports" + tc.path
			requestFor := func(s shop, body io.Reader, contentType string) *http.Request {
				t.Helper()
				req := httptest.NewRequestWithContext(t.Context(), "POST", appURL+s.base+path, body)
				req.Header.Set("Content-Type", contentType)
				req.Header.Set("Origin", appURL)
				s.sign(req)
				return req
			}
			body, ct := tc.left.encode(t)
			data, err := io.ReadAll(body)
			if err != nil {
				t.Fatal(err)
			}
			at := bytes.LastIndex(data, []byte("filename="))
			if at < 0 {
				t.Fatal("missing file")
			}
			at += bytes.Index(data[at:], []byte("\r\n\r\n")) + 12
			noRead := uploadBoundary(func() { t.Error("read before authorization or admission") })
			unauthorized := requestFor(a, noRead, ct)
			unauthorized.Header.Del("Cookie")
			b.sign(unauthorized)
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, unauthorized)
			var denial gen.Problem
			if rec.Code != 404 || json.Unmarshal(rec.Body.Bytes(), &denial) != nil || denial.Code != gen.NotFound {
				t.Fatalf("foreign upload %d %s", rec.Code, rec.Body)
			}
			reached, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
			gate := uploadBoundary(func() { close(reached); <-release })
			req := requestFor(a, io.MultiReader(bytes.NewReader(data[:at]), gate, bytes.NewReader(data[at:])), ct)
			first := httptest.NewRecorder()
			go func() { defer close(finished); f.handler.ServeHTTP(first, req) }()
			defer func() {
				close(release)
				<-finished
				if first.Code != tc.status {
					t.Errorf("first upload %d %s", first.Code, first.Body)
				}
				if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
					t.Errorf("temporary files %v %v", files, err)
				}
			}()
			select {
			case <-reached:
			case <-finished:
				t.Fatal("first upload ended before gate")
			}
			duplicate := httptest.NewRecorder()
			f.handler.ServeHTTP(duplicate, requestFor(other, noRead, ct))
			if duplicate.Code != 503 || json.Unmarshal(duplicate.Body.Bytes(), &denial) != nil || denial.Code != gen.Unavailable {
				t.Fatalf("duplicate %d %s", duplicate.Code, duplicate.Body)
			}
			if strings.Contains(path, "pdfs") {
				refused(other.person, "POST", other.base+"/data-imports/check", zipBody, 503, gen.Unavailable)
			} else {
				refused(other.person, "POST", other.base+"/data-imports/pdfs/preview", preview, 503, gen.Unavailable)
			}
			secondBody, secondType := tc.right.encode(t)
			probe := uploadBoundary(func() {
				refused(third.person, "POST", third.base+"/data-imports/check", zipBody, 503, gen.Unavailable)
			})
			second := httptest.NewRecorder()
			f.handler.ServeHTTP(second, requestFor(b, io.MultiReader(probe, secondBody), secondType))
			if second.Code != tc.status {
				t.Fatalf("second upload %d %s", second.Code, second.Body)
			}
		})
	}
}

func TestProcessingContention(t *testing.T) {
	f := newFixture(t)
	a, b := f.person(ada).shop(), f.person(bob).shop()
	preview := reviewedPDF{pdf: a.pdf(a.issue(a.draft(0)))}
	u := preview
	u.review = call[gen.PdfPreview](a.person, "POST", a.base+"/data-imports/pdfs/preview", u, 200).Documents
	d := &u.review[0]
	d.Kind = "invoice"
	d.Confirmed = true
	d.Customer = nil
	d.Fields = gen.PdfFields{"number": "OLD-1", "customer": a.customer, "issue_date": "2023-12-01", "net_0": "100", "gross": "100", "sequence": "22", "sequence_year": "2023"}
	z := upload{name: "test.zip", content: importZIP(t, map[string][]string{"customers": {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"}}, nil)}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	reached := false
	f.queries.set(func(ctx context.Context, sql string) context.Context {
		if strings.Contains(sql, "LockBusiness") {
			f.queries.set(nil)
			reached = true
			refused(b.person, "POST", b.base+"/data-imports/check", z, 503, gen.Unavailable)
			refused(b.person, "POST", b.base+"/data-imports/pdfs/preview", preview, 503, gen.Unavailable)
		}
		return ctx
	})
	call[gen.DataImportReport](a.person, "POST", a.base+"/data-imports/pdfs/check", u, 200)
	if !reached {
		t.Fatal("missing business lock")
	}
	call[gen.PdfPreview](b.person, "POST", b.base+"/data-imports/pdfs/preview", preview, 200)
	call[gen.DataImportReport](b.person, "POST", b.base+"/data-imports/check", z, 200)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("temporary files %v %v", files, err)
	}
}
