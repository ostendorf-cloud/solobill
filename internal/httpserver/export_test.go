// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
)

func unzip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(content)
	}
	return out
}

// records reads a CSV file of the export as one map per row.
func records(t *testing.T, content string) []map[string]string {
	t.Helper()
	r := csv.NewReader(strings.NewReader(content))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	out := []map[string]string{}
	for _, row := range rows[1:] {
		m := map[string]string{}
		for i, name := range rows[0] {
			m[name] = row[i]
		}
		out = append(out, m)
	}
	return out
}

func TestTheExport(t *testing.T) {
	f := newClosingFixture(t)
	owner := f.person(ada).taxed()
	invoice := owner.issue(owner.draft(1900))
	owner.pay(invoice, invoice.Totals.GrossCents)
	expense := owner.spent("2025-03-02", "goods", 1900, 1190)
	income := owner.earned("2025-03-01", "vat_refund", 0, 500)
	owner.record(older("linear", "2024-07-01", 36, 360000, 2025, 300000))
	link := func(b gen.Booking, receipt any) {
		call[gen.Booking](owner.person, http.MethodPut, owner.base+"/bookings/"+b.Id.String()+"/receipt", object{"receipt_id": receipt}, http.StatusOK)
	}
	replacement := owner.receipt("replacement.pdf", append([]byte("%PDF-1.7\nreplacement\n"), aPDF...))
	link(income, expense.ReceiptId)
	link(expense, replacement.Id)
	link(expense, replacement.Id)
	link(income, nil)
	closing := owner.closeYear(2025)
	refused(owner.person, http.MethodPut, owner.base+"/bookings/"+income.Id.String()+"/receipt", object{"receipt_id": replacement.Id}, http.StatusConflict, gen.YearClosed)
	// The PDF is made and stored at its first download, and the export holds what is stored.
	sent := owner.pdf(invoice)
	reader := owner.join("reader@example.com", "read_only")

	w := reader.do(http.MethodGet, owner.base+"/export", nil)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/zip" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment; filename=solobill-export-") {
		t.Fatalf("export: %d %v", w.Code, w.Header())
	}
	files := unzip(t, w.Body.Bytes())
	for _, path := range []string{
		"documents/" + invoice.Id.String() + ".pdf", "documents/" + invoice.Id.String() + ".json", "closings/2025-1.json",
		"closings/2025-1-aveuer.json",
	} {
		if files[path] == "" {
			t.Errorf("%s is missing", path)
		}
	}
	if files["documents/"+invoice.Id.String()+".pdf"] != string(sent) {
		t.Error("the PDF is not the stored one")
	}

	journal := records(t, files["journal.csv"])
	if len(journal) != 3 || journal[1]["line_description"] != expense.Description || journal[0]["line_description"] != "" || journal[0]["category"] != "vat_refund" || journal[0]["form_line"] != "18" || journal[0]["gross_eur"] != "5,00" ||
		journal[1]["gross_eur"] != "-11,90" || journal[1]["payment_date"] != "02.03.2025" || journal[1]["tax_year"] != "2025" ||
		journal[0]["receipt_file"] != "" || !strings.Contains(files[journal[1]["receipt_file"]], "replacement") || journal[2]["document_number"] != invoice.Number {
		t.Errorf("journal = %v", journal)
	}
	history := records(t, files["booking_receipt_changes.csv"])
	if len(history) != 3 || history[2]["receipt_id"] != "" || history[0]["receipt_id"] != expense.ReceiptId.String() || !strings.Contains(files["bookings.csv"], expense.ReceiptId.String()) || !strings.Contains(files["index.xml"], "booking_receipt_changes.csv") {
		t.Errorf("history = %v", history)
	}
	statement := map[string]string{}
	for _, r := range records(t, files["euer.csv"]) {
		if r["tax_year"] == "2025" {
			statement[r["key"]] = r["amount_eur"] + " " + r["closed"]
		}
	}
	if statement["goods"] != "10,00 true" || statement["vat_refund"] != "5,00 true" || len(statement) != len(closing.Figures.Rows) {
		t.Errorf("euer.csv = %v", statement)
	}
	schedule := map[string]string{}
	rows := 0
	for _, r := range records(t, files["aveuer.csv"]) {
		if r["tax_year"] == "2025" {
			rows++
			schedule[r["line"]] = r["section"] + " " + r["item"] + " " + r["code"] + " " + r["amount_eur"] + " " + r["closed"] + " " + r["stored"]
		}
	}
	if rows != 44 || schedule["56"] != "other_movable opening 421 3000,00 true true" || !strings.Contains(files["index.xml"], "aveuer.csv") {
		t.Errorf("aveuer.csv = %d rows, %v", rows, schedule)
	}
	stored := sha256.Sum256([]byte(files["closings/2025-1-aveuer.json"]))
	if closing.AssetScheduleSha256 == nil || hex.EncodeToString(stored[:]) != *closing.AssetScheduleSha256 {
		t.Error("closings/2025-1-aveuer.json is not the stored schedule")
	}
	f.changes(owner.id, "export.started")

	// Without the file store there is no first byte.
	f.storeState(filestore.Unreachable)
	refused(reader, http.MethodGet, owner.base+"/export", nil, http.StatusServiceUnavailable, gen.FileStoreUnavailable)
	f.storeState("")

	// A missing file ends the connection.
	receipts := call[gen.ReceiptList](owner.person, http.MethodGet, owner.base+"/receipts", nil, http.StatusOK)
	if err := os.Remove(owner.stored(receipts.Items[0].Id.String())); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if err, ok := recover().(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
				t.Errorf("recovered %v", err)
			}
		}()
		owner.do(http.MethodGet, owner.base+"/export", nil)
	}()
	if !strings.Contains(f.logs.String(), "the export broke off") {
		t.Error("the broken export is not logged")
	}
}

func TestExportBeforePDFDownload(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).taxed()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 3000, 1000))); err != nil {
		t.Fatal(err)
	}
	call[gen.Business](s.person, http.MethodPut, s.base+"/logo", upload{name: "large.png", content: buf.Bytes()}, http.StatusOK)
	invoice := s.issue(s.draft(1900))
	w := s.do(http.MethodGet, s.base+"/export", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d", w.Code)
	}
	files := unzip(t, w.Body.Bytes())
	path := "documents/" + invoice.Id.String()
	if _, ok := files[path+".pdf"]; ok || files[path+".json"] == "" {
		t.Error("expected frozen data alone before the first PDF download")
	}
	stored := s.download("/logo").Body.Bytes()
	cfg, err := png.DecodeConfig(bytes.NewReader(stored))
	if err != nil || cfg.Width != 2400 || cfg.Height != 800 {
		t.Fatalf("stored logo: %v, %v", cfg, err)
	}
	for name, content := range files {
		if strings.HasPrefix(name, "files/") && content == string(stored) {
			return
		}
	}
	t.Error("missing stored logo in export")
}
