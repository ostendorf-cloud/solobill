// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Many rows may name one file, so a refused one must not be read again for each of them. This test
// is inside the package: from outside only the time of a run would show it.
func TestRefusedFileIsExaminedOnce(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, content := range map[string]string{"expenses.csv": "", "a.pdf": strings.Repeat(" ", 1<<20)} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := stage(&out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	if err = a.inspect(); err != nil {
		t.Fatal(err)
	}
	e := a.find("a.pdf")
	r := &run{report: &Report{}, receipts: map[[sha256.Size]byte]*storedReceipt{}}
	for line := 2; line <= 4; line++ {
		if _, ok, err := r.receipt(&record{table: Expenses, line: line}, e); ok || err != nil {
			t.Fatalf("an expense: %v %v", ok, err)
		}
		if _, ok, err := r.pdfOf(&record{table: Invoices, line: line}, e); ok || err != nil {
			t.Fatalf("an invoice: %v %v", ok, err)
		}
		// Another read of the content would fail from here on.
		e.file = nil
	}
	if got := r.report.Errors(); got != 6 {
		t.Errorf("%d errors, want one for each row", got)
	}
}

func TestArchiveDirectoryCountsAgainstLimit(t *testing.T) {
	t.Parallel()
	var dst bytes.Buffer
	writer := &LimitedWriter{Writer: &dst, Remaining: 64}
	z := zip.NewWriter(writer)
	if _, err := z.CreateHeader(&zip.FileHeader{Name: "a.pdf", Method: zip.Store}); err != nil {
		t.Fatal(err)
	}
	if err := z.Flush(); err != nil {
		t.Fatal(err)
	}
	if dst.Len() == 0 {
		t.Fatal("missing local header")
	}
	var p *problem.Error
	if err := z.Close(); !errors.As(err, &p) || p.Code != problem.TooLarge || dst.Len() > 64 {
		t.Fatalf("directory overflow wrote %d bytes: %v", dst.Len(), err)
	}
}
