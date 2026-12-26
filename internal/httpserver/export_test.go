// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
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
	f := newFixture(t)
	owner := f.person(ada).taxed()
	invoice := owner.issue(owner.draft(1900))
	owner.pay(invoice, invoice.Totals.GrossCents)
	owner.spent("2025-03-02", "goods", 1900, 1190)
	owner.earned("2025-03-01", "vat_refund", 0, 500)
	owner.record(older("linear", "2024-07-01", 36, 360000, 2025, 300000))
	closing := owner.closeYear(2025)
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
	if len(journal) != 3 || journal[0]["category"] != "vat_refund" || journal[0]["form_line"] != "18" || journal[0]["gross_eur"] != "5,00" ||
		journal[1]["gross_eur"] != "-11,90" || journal[1]["payment_date"] != "02.03.2025" || journal[1]["tax_year"] != "2025" ||
		files[journal[1]["receipt_file"]] != string(aPDF) || journal[2]["document_number"] != invoice.Number {
		t.Errorf("journal = %v", journal)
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
