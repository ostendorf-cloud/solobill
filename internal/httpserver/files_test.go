// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/logo"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
)

var aPDF = []byte("%PDF-1.7\nnot a real one\x00\xff\n%%EOF\n")

func (s shop) receipt(name string, content []byte) gen.Receipt {
	s.f.t.Helper()
	return call[gen.Receipt](s.person, http.MethodPost, s.base+"/receipts", upload{name: name, content: content}, http.StatusCreated)
}

func (s shop) download(path string) *httptest.ResponseRecorder {
	return s.do(http.MethodGet, s.base+path, nil)
}

// stored is the path of a file in the folder of the store.
func (s shop) stored(id string) string { return filepath.Join(s.f.folder, s.id, id) }

func picture(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 10))
	for i := range 40 {
		img.SetNRGBA(i, 5, color.NRGBA{R: shade, A: 255})
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestAReceiptComesBackByteForByte(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	xml := append([]byte("\xef\xbb\xbf<?xml version=\"1.0\"?>\r\n<Invoice/>"), 0x0d, 0x0a)
	for name, tt := range map[string]struct {
		content           []byte
		contentType, sent string
		disposition       string
	}{
		"a PDF": {aPDF, "application/pdf", "folder/Rechnung März.pdf", "attachment; filename*=utf-8''Rechnung%20M%C3%A4rz.pdf"},
		// The name says PDF, the content decides.
		"XML with a byte order mark": {xml, "application/xml", "invoice.pdf", "attachment; filename=invoice.pdf"},
		"a picture":                  {picture(t, 1), "image/png", "a\u202eb.png", "attachment; filename=ab.png"},
	} {
		t.Run(name, func(t *testing.T) {
			got := s.receipt(tt.sent, tt.content)
			if got.Sha256 != hashOf(tt.content) || got.SizeBytes != int64(len(tt.content)) || string(got.ContentType) != tt.contentType ||
				got.Lock != "none" || got.Booked || !got.RetainUntil.Equal(filestore.RetainUntil(f.clock.Now())) {
				t.Errorf("receipt = %+v", got)
			}
			w := s.download("/receipts/" + got.Id.String() + "/content")
			if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), tt.content) {
				t.Fatalf("content: %d %q", w.Code, w.Body)
			}
			if w.Header().Get("Content-Type") != tt.contentType || w.Header().Get("Content-Disposition") != tt.disposition ||
				w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("headers: %v", w.Header())
			}
			read := call[gen.Receipt](s.person, http.MethodGet, s.base+"/receipts/"+got.Id.String(), nil, http.StatusOK)
			if diff := cmp.Diff(got, read); diff != "" {
				t.Errorf("receipt:\n%s", diff)
			}
		})
	}
	list := call[gen.ReceiptList](s.person, http.MethodGet, s.base+"/receipts?booked=false", nil, http.StatusOK)
	if len(list.Items) != 3 {
		t.Errorf("open receipts = %d", len(list.Items))
	}
}

func TestAChangedFileIsNeverSent(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	for name, change := range map[string]func(path string) error{
		"another byte": func(path string) error {
			if err := os.Chmod(path, 0o600); err != nil {
				return err
			}
			changed := bytes.Clone(aPDF)
			changed[len(changed)-1] = 'x'
			return os.WriteFile(path, changed, 0o600)
		},
		"a removed file": os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			t.Helper()
			id := s.receipt("r.pdf", aPDF).Id.String()
			if err := change(s.stored(id)); err != nil {
				t.Fatal(err)
			}
			w := s.download("/receipts/" + id + "/content")
			if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "%PDF") {
				t.Errorf("content: %d %q", w.Code, w.Body)
			}
			if !strings.Contains(f.logs.String(), "file "+id) {
				t.Errorf("no log line names the file: %s", f.logs.String())
			}
		})
	}
}

func TestEveryFileRouteNeedsAReadyStore(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	id := s.receipt("r.pdf", aPDF).Id.String()
	for _, state := range []filestore.State{filestore.NotConfigured, filestore.Unreachable, filestore.NoVersioning, filestore.NoObjectLock} {
		f.storeState(state)
		got := call[gen.FileStore](s.person, http.MethodGet, "/v1/file-store", nil, http.StatusOK)
		if string(got.State) != string(state) || got.Lock != "none" {
			t.Errorf("file store = %+v", got)
		}
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, "/receipts", nil},
			{http.MethodPost, "/receipts", upload{name: "r.pdf", content: aPDF}},
			{http.MethodGet, "/receipts/" + id, nil},
			{http.MethodGet, "/receipts/" + id + "/content", nil},
			{http.MethodGet, "/logo", nil},
			{http.MethodPut, "/logo", upload{name: "l.png", content: picture(t, 2)}},
			{http.MethodDelete, "/logo", nil},
		} {
			refused(s.person, r.method, s.base+r.path, r.body, http.StatusServiceUnavailable, gen.FileStoreUnavailable)
		}
	}
	// The rest works.
	call[gen.BookingList](s.person, http.MethodGet, s.base+"/expenses", nil, http.StatusOK)
	s.issue(s.draft(0))
	f.storeState("")
	call[gen.Receipt](s.person, http.MethodGet, s.base+"/receipts/"+id, nil, http.StatusOK)
}

func TestWhatAnUploadRefuses(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	large := func(size int) []byte { return append([]byte("%PDF-"), make([]byte, size-5)...) }
	// Above the limit of the other routes and at the limit of a receipt.
	if got := s.receipt("large.pdf", large(receipt.MaxSize)); got.SizeBytes != receipt.MaxSize {
		t.Errorf("size = %d", got.SizeBytes)
	}
	path := s.base + "/receipts"
	for name, tt := range map[string]struct {
		body   upload
		status int
		code   gen.ProblemCode
	}{
		"one byte too many": {upload{name: "r.pdf", content: large(receipt.MaxSize + 1)}, 413, gen.TooLarge},
		"far too many":      {upload{name: "r.pdf", content: large(receipt.MaxSize + 1<<20)}, 413, gen.TooLarge},
		"a web page":        {upload{name: "r.pdf", content: []byte("<html>")}, 415, gen.FileTypeNotAllowed},
		"nothing":           {upload{name: "r.pdf"}, 400, gen.InvalidRequest},
		"another part":      {upload{field: "document", name: "r.pdf", content: aPDF}, 400, gen.InvalidRequest},
	} {
		t.Run(name, func(*testing.T) {
			refused(s.person, http.MethodPost, path, tt.body, tt.status, tt.code)
		})
	}
	refused(s.person, http.MethodPost, s.base+"/customers", object{"name": strings.Repeat("x", 1<<20)}, 413, gen.TooLarge)
	refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "l.png", content: large(logo.MaxSize + 1)}, 413, gen.TooLarge)
	refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "l.pdf", content: aPDF}, 415, gen.FileTypeNotAllowed)
	refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "l.png", content: []byte("\x89PNG\r\n\x1a\nbroken")}, 400, gen.LogoUnreadable)
	var wide bytes.Buffer
	if err := png.Encode(&wide, image.NewGray(image.Rect(0, 0, logo.MaxSide+1, 1))); err != nil {
		t.Fatal(err)
	}
	refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "l.png", content: wide.Bytes()}, 400, gen.LogoTooManyPixels)
}

// The upload of a receipt may take longer than the deadlines of the server, also through the
// telemetry wrapper.
func TestASlowUploadOfAReceipt(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	server := httptest.NewUnstartedServer(f.handler)
	server.Config.ReadTimeout, server.Config.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	server.Start()
	t.Cleanup(server.Close)
	body, contentType := upload{name: "r.pdf", content: aPDF}.encode(t)
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write(data[:10])
		<-time.After(500 * time.Millisecond)
		_, _ = writer.Write(data[10:])
		_ = writer.Close()
	}()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+s.base+"/receipts", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "app.example.com"
	req.Header.Set("Origin", appURL)
	req.Header.Set("Content-Type", contentType)
	s.sign(req)
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var got gen.Receipt
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || res.StatusCode != http.StatusCreated {
		t.Errorf("upload = %d, %v", res.StatusCode, err)
	}
}

// The download of a receipt may take longer than the write deadline of the server too.
func TestASlowDownloadOfAReceipt(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	// Larger than the buffers of the connection, so the server is still writing after its deadline.
	content := append([]byte("%PDF-1.7\n"), make([]byte, receipt.MaxSize-9)...)
	id := s.receipt("r.pdf", content).Id.String()
	server := httptest.NewUnstartedServer(f.handler)
	server.Config.WriteTimeout = time.Second
	server.Start()
	t.Cleanup(server.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+s.base+"/receipts/"+id+"/content", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "app.example.com"
	s.sign(req)
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	<-time.After(1500 * time.Millisecond)
	got, err := io.ReadAll(res.Body)
	if err != nil || !bytes.Equal(got, content) {
		t.Errorf("download = %d bytes of %d, %v", len(got), len(content), err)
	}
}

func (b books) expense(receiptID string, lines ...object) object {
	return object{
		"description": "Paper", "payment_date": b.f.today(), "money_account_id": b.account, "receipt_id": receiptID, "lines": lines,
	}
}

func expenseLine(category string, rate int, gross int64) object {
	return object{"category": category, "vat_rate_permyriad": rate, "gross_cents": gross}
}

func withTax(line object, tax int64) object {
	line["vat_cents"] = tax
	return line
}

func TestExpenses(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	id := b.receipt("r.pdf", aPDF).Id.String()
	path := b.base + "/expenses"

	got := call[gen.Booking](b.person, http.MethodPost, path,
		b.expense(id, expenseLine("goods", 1900, 11900), expenseLine("goods", 700, 1070)), http.StatusCreated)
	summary := "Paper"
	want := []gen.BookingLine{
		{Description: &summary, Position: 1, Category: "goods", VatRatePermyriad: 1900, NetCents: -10000, VatCents: -1900, GrossCents: -11900},
		{Position: 2, Category: "goods", VatRatePermyriad: 700, NetCents: -1000, VatCents: -70, GrossCents: -1070},
	}
	if diff := cmp.Diff(want, got.Lines); diff != "" {
		t.Errorf("lines (-want +got):\n%s", diff)
	}
	if got.Kind != "expense" || got.GrossCents != -12970 || got.ReceiptId.String() != id {
		t.Errorf("booking = %+v", got)
	}
	open := func() int {
		return len(call[gen.ReceiptList](b.person, http.MethodGet, b.base+"/receipts?booked=false", nil, http.StatusOK).Items)
	}
	if open() != 0 {
		t.Error("a booked receipt is listed as open")
	}
	reversed := b.reverse(got)
	if reversed.GrossCents != 12970 || reversed.ReceiptId.String() != id || reversed.Lines[0].VatCents != 1900 {
		t.Errorf("reversal = %+v", reversed)
	}
	if open() != 1 {
		t.Error("the receipt of a reversed expense is not offered again")
	}
	call[gen.Booking](b.person, http.MethodPost, path, b.expense(id, expenseLine("goods", 1900, 100)), http.StatusCreated)
	// One receipt serves several expenses, such as the fees of one statement.
	call[gen.Booking](b.person, http.MethodPost, path, b.expense(id, expenseLine("fees_and_insurance", 0, 500)), http.StatusCreated)
	if open() != 0 || len(call[gen.BookingList](b.person, http.MethodGet, path, nil, http.StatusOK).Items) != 4 {
		t.Error("the list of expenses is wrong")
	}

	// The computed tax of 119.00 at 19 % is 19.00, and the receipt may say 5 cents more or less.
	for tax, status := range map[int64]int{1895: 201, 1905: 201, 1894: 400, 1906: 400} {
		w := b.do(http.MethodPost, path, b.expense(id, withTax(expenseLine("goods", 1900, 11900), tax)))
		if w.Code != status {
			t.Errorf("tax %d = %d %s", tax, w.Code, w.Body)
		}
	}
	over := call[gen.Booking](b.person, http.MethodPost, path, b.expense(id, withTax(expenseLine("goods", 1900, 11900), 1903)), http.StatusCreated)
	if over.Lines[0].VatCents != -1903 || over.Lines[0].NetCents != -9997 {
		t.Errorf("entered tax = %+v", over.Lines[0])
	}
}

func TestWhatAnExpenseRefuses(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada)
	b := owner.taxed()
	small := owner.shop().books()
	mine, theirs := b.receipt("r.pdf", aPDF).Id.String(), small.receipt("r.pdf", aPDF).Id.String()
	call[gen.Business](b.person, http.MethodPut, b.base+"/logo", upload{name: "l.png", content: picture(t, 3)}, http.StatusOK)
	var logoID string
	entries, err := os.ReadDir(filepath.Join(f.folder, b.id))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != mine {
			logoID = e.Name()
		}
	}
	line := expenseLine("goods", 0, 100)
	without := b.expense(mine, line)
	delete(without, "receipt_id")
	for name, tt := range map[string]struct {
		books books
		body  object
	}{
		"no receipt":                  {b, without},
		"the logo as the receipt":     {b, b.expense(logoID, line)},
		"a receipt of another":        {b, b.expense(theirs, line)},
		"no lines":                    {b, b.expense(mine)},
		"a category twice":            {b, b.expense(mine, line, line)},
		"a category of income":        {b, b.expense(mine, expenseLine("vat_refund", 0, 100))},
		"a derived category":          {b, b.expense(mine, expenseLine("input_vat", 0, 100))},
		"an amount of nothing":        {b, b.expense(mine, expenseLine("goods", 0, 0))},
		"an unknown rate":             {b, b.expense(mine, expenseLine("goods", 1600, 100))},
		"tax on a gift":               {b, b.expense(mine, expenseLine("gifts_non_deductible", 1900, 100))},
		"tax of a tax payment":        {b, b.expense(mine, expenseLine("vat_payment", 1900, 100))},
		"tax without a rate":          {b, b.expense(mine, withTax(expenseLine("goods", 0, 100), 1))},
		"more tax than money":         {b, b.expense(mine, withTax(expenseLine("goods", 1900, 2), 3))},
		"tax of a small business":     {small, small.expense(theirs, expenseLine("goods", 1900, 100))},
		"entered tax of the smallest": {small, small.expense(theirs, withTax(expenseLine("goods", 0, 100), 5))},
	} {
		t.Run(name, func(*testing.T) {
			refused(tt.books.person, http.MethodPost, tt.books.base+"/expenses", tt.body, http.StatusBadRequest, gen.InvalidRequest)
		})
	}
	call[gen.Booking](small.person, http.MethodPost, small.base+"/expenses", small.expense(theirs, line), http.StatusCreated)
	booked := call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses", b.expense(mine, expenseLine("meals_non_deductible", 1900, 119)), http.StatusCreated)
	path := b.base + "/bookings/" + booked.Id.String()
	for _, invalid := range []string{logoID, theirs, "00000000-0000-7000-8000-000000000001"} {
		refused(b.person, http.MethodPut, path+"/receipt", object{"receipt_id": invalid}, http.StatusBadRequest, gen.InvalidRequest)
	}
	if saved := call[gen.Booking](b.person, http.MethodGet, path, nil, http.StatusOK); saved.ReceiptId == nil || saved.ReceiptId.String() != mine {
		t.Fatal("failed replacement lost the receipt")
	}
}

func TestFilesOfAnotherBusinessDoNotExist(t *testing.T) {
	f := newFixture(t)
	mine := f.person(ada).shop()
	theirs := f.person(bob).shop()
	id := theirs.receipt("r.pdf", aPDF).Id.String()
	call[gen.Business](theirs.person, http.MethodPut, theirs.base+"/logo", upload{name: "l.png", content: picture(t, 4)}, http.StatusOK)
	for _, path := range []string{mine.base + "/receipts/" + id, mine.base + "/receipts/" + id + "/content", mine.base + "/logo", theirs.base + "/logo"} {
		refused(mine.person, http.MethodGet, path, nil, http.StatusNotFound, gen.NotFound)
	}
}

func TestLogo(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	first, second := picture(t, 5), picture(t, 250)
	set := func(content []byte) {
		t.Helper()
		b := call[gen.Business](s.person, http.MethodPut, s.base+"/logo", upload{name: "logo.png", content: content}, http.StatusOK)
		if b.LogoSha256 != hashOf(content) {
			t.Errorf("logo = %q", b.LogoSha256)
		}
	}
	refused(s.person, http.MethodGet, s.base+"/logo", nil, http.StatusNotFound, gen.NotFound)
	plain := s.issue(s.draft(0))
	set(first)
	if w := s.download("/logo"); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), first) || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("logo: %d", w.Code)
	}
	// Issued while the store is down: the payload names the logo by its hash.
	draft := s.draft(0)
	f.storeState(filestore.Unreachable)
	issued := s.issue(draft)
	refused(s.person, http.MethodGet, s.base+"/invoices/"+issued.Id.String()+"/pdf", nil, http.StatusServiceUnavailable, gen.FileStoreUnavailable)
	refused(s.person, http.MethodGet, s.base+"/invoices/"+s.draft(0).Id.String()+"/pdf", nil, http.StatusServiceUnavailable, gen.FileStoreUnavailable)
	// A document without a logo does not need the store.
	s.pdf(plain)
	f.storeState("")

	// The first PDF prints the logo of the issue, not the one of today.
	set(second)
	old := s.pdf(issued)
	if !bytes.Contains(old, []byte("/Subtype/Image")) {
		t.Error("the PDF has no logo")
	}
	f.storeState(filestore.Unreachable)
	if !bytes.Equal(old, s.pdf(issued)) {
		t.Error("a later download differs")
	}
	f.storeState("")

	call[struct{}](s.person, http.MethodDelete, s.base+"/logo", nil, http.StatusNoContent)
	if b := call[gen.Business](s.person, http.MethodGet, s.base, nil, http.StatusOK); b.LogoSha256 != "" {
		t.Errorf("logo after removal = %q", b.LogoSha256)
	}
	if bytes.Contains(s.pdf(s.issue(s.draft(0))), []byte("/Subtype/Image")) {
		t.Error("a document after the removal has a logo")
	}
}

func TestScaledLogo(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 5354, 1697))); err != nil {
		t.Fatal(err)
	}
	content := append(buf.Bytes(), make([]byte, logo.MaxSize-buf.Len())...)
	call[gen.Business](s.person, http.MethodPut, s.base+"/logo", upload{name: "large.png", content: content}, http.StatusOK)
	w := s.download("/logo")
	got, err := png.Decode(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := got.At(0, 0).RGBA(); a != 0 || got.Bounds() != image.Rect(0, 0, 2400, 761) {
		t.Errorf("logo %v, alpha %d", got.Bounds(), a)
	}
}

type refusingPrinter struct {
	invoice.Renderer
	err error
}

func (p refusingPrinter) CheckLogo(context.Context, []byte) error { return p.err }

func TestLogoRefusals(t *testing.T) {
	for name, test := range map[string]struct {
		err    error
		status int
		code   gen.ProblemCode
	}{
		"not printable": {errors.New("cannot print"), 400, gen.LogoNotPrintable},
		"busy":          {pdf.ErrBusy, 503, gen.Unavailable},
		"unavailable":   {pdf.ErrUnavailable, 503, gen.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, func(o *httpserver.Options) { o.Renderer = refusingPrinter{o.Renderer, test.err} })
			s := f.person(ada).shop()
			refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "logo.png", content: picture(t, 5)}, test.status, test.code)
		})
	}
}

func TestLogoPixelLimit(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4001, 4000))); err != nil {
		t.Fatal(err)
	}
	refused(s.person, http.MethodPut, s.base+"/logo", upload{name: "logo.png", content: buf.Bytes()}, 400, gen.LogoTooManyPixels)
}

func TestReceiptChanges(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	first := b.receipt("first.pdf", aPDF).Id
	second := b.receipt("second.pdf", aPDF).Id
	income := call[gen.Booking](b.person, http.MethodPost, b.base+"/other-income", object{
		"description": "Refund", "category": "vat_refund", "gross_cents": 100, "vat_rate_permyriad": 0, "payment_date": f.today(), "money_account_id": b.account, "receipt_id": first,
	}, http.StatusCreated)
	expense := call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses", b.expense(first.String(), expenseLine("goods", 1900, 11900)), http.StatusCreated)
	for _, entry := range []gen.Booking{income, expense} {
		path := b.base + "/bookings/" + entry.Id.String()
		for range 2 {
			got := call[gen.Booking](b.person, http.MethodPut, path+"/receipt", object{"receipt_id": second}, http.StatusOK)
			if got.ReceiptId == nil || *got.ReceiptId != second || got.GrossCents != entry.GrossCents {
				t.Fatalf("replacement = %+v", got)
			}
		}
		if w := b.do(http.MethodPut, path+"/receipt", object{}); w.Code != http.StatusBadRequest {
			t.Fatalf("missing link = %d", w.Code)
		}
		want := http.StatusOK
		if entry.Kind == "expense" {
			want = http.StatusBadRequest
		}
		if w := b.do(http.MethodPut, path+"/receipt", object{"receipt_id": nil}); w.Code != want {
			t.Fatalf("removal = %d %s", w.Code, w.Body)
		}
		saved := call[gen.Booking](b.person, http.MethodGet, path, nil, http.StatusOK)
		if entry.Kind == "expense" && (saved.ReceiptId == nil || *saved.ReceiptId != second) || entry.Kind == "other_income" && saved.ReceiptId != nil {
			t.Fatalf("saved = %+v", saved)
		}
		reversed := call[gen.Booking](b.person, http.MethodPost, path+"/reverse", nil, http.StatusCreated)
		if !cmp.Equal(saved.ReceiptId, reversed.ReceiptId) {
			t.Error("wrong receipt on reversal")
		}
		if w := b.do(http.MethodPut, path+"/receipt", object{"receipt_id": first}); w.Code != http.StatusConflict {
			t.Fatalf("reversed = %d", w.Code)
		}
	}
}

func TestConcurrentReceiptReplacementAndReversal(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	initial := b.spent("2025-03-02", "goods", 1900, 1190)
	replacement := b.receipt("replacement.pdf", aPDF)
	path := b.base + "/bookings/" + initial.Id.String()
	var group sync.WaitGroup
	var changed, reversed *httptest.ResponseRecorder
	group.Go(func() { changed = b.do(http.MethodPut, path+"/receipt", object{"receipt_id": replacement.Id}) })
	group.Go(func() { reversed = b.do(http.MethodPost, path+"/reverse", nil) })
	group.Wait()
	if reversed.Code != http.StatusCreated {
		t.Fatalf("reversal = %d", reversed.Code)
	}
	var reversal gen.Booking
	if err := json.Unmarshal(reversed.Body.Bytes(), &reversal); err != nil {
		t.Fatal(err)
	}
	want := initial.ReceiptId
	switch changed.Code {
	case http.StatusOK:
		want = &replacement.Id
		event := string(f.changes(b.id, "booking.receipt_changed"))
		if !strings.Contains(event, initial.ReceiptId.String()) || !strings.Contains(event, replacement.Id.String()) {
			t.Errorf("audit event = %s", event)
		}
	case http.StatusConflict:
	default:
		t.Fatalf("replacement = %d", changed.Code)
	}
	saved := call[gen.Booking](b.person, http.MethodGet, path, nil, http.StatusOK)
	if !saved.Reversed || !cmp.Equal(want, saved.ReceiptId) || !cmp.Equal(want, reversal.ReceiptId) {
		t.Error("original and reversal do not have the receipt at reversal")
	}
}

func TestReceiptLinks(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	first := b.receipt("first.pdf", aPDF).Id
	second := b.receipt("second.pdf", aPDF).Id
	income := b.earned(f.today(), "vat_refund", 0, 100)
	expense := call[gen.Booking](b.person, http.MethodPost, b.base+"/expenses", b.expense(first.String(), expenseLine("goods", 1900, 11900)), http.StatusCreated)
	path := func(entry gen.Booking) string { return b.base + "/bookings/" + entry.Id.String() + "/receipt" }
	set := func(entry gen.Booking, id any) {
		t.Helper()
		call[gen.Booking](b.person, http.MethodPut, path(entry), object{"receipt_id": id}, http.StatusOK)
	}
	check := func(want int) {
		t.Helper()
		got := call[gen.ReceiptList](b.person, http.MethodGet, b.base+"/receipts?booked=true", nil, http.StatusOK)
		if len(got.Items) != want {
			t.Fatalf("booked = %v, want %d", got.Items, want)
		}
	}
	set(income, first)
	check(1)
	set(expense, second)
	check(2)
	set(income, nil)
	check(1)
	reversal := call[gen.Booking](b.person, http.MethodPost, b.base+"/bookings/"+expense.Id.String()+"/reverse", nil, http.StatusCreated)
	payment := b.pay(b.issued(b.twoRates(1900)), 10000)
	for _, entry := range []gen.Booking{payment, reversal} {
		refused(b.person, http.MethodPut, path(entry), object{"receipt_id": first}, http.StatusConflict, gen.Conflict)
	}
}

func TestReceiptPreservesPurchaseAndMatch(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	day := "2026-03-01"
	booking := b.bought(day, 1900, 100000)
	asset := b.record(fromPurchase("linear", day, 36, booking, 50000))
	b.importCSV(bankLine(day, "-1000.00", "Provider", "purchase"))
	transaction := b.transaction("purchase")
	b.match(booking, transaction)
	before := b.purchases()
	replacement := b.receipt("new.pdf", aPDF)
	call[gen.Booking](b.person, http.MethodPut, b.base+"/bookings/"+booking.Id.String()+"/receipt", object{"receipt_id": replacement.Id}, http.StatusOK)
	got := call[gen.AssetDetail](b.person, http.MethodGet, b.base+"/assets/"+asset.Asset.Id.String(), nil, http.StatusOK)
	if !cmp.Equal(asset, got) || !cmp.Equal(before, b.purchases()) {
		t.Fatal("the purchase changed")
	}
	detail := b.detail(transaction)
	if len(detail.Bookings) != 1 || detail.Bookings[0].Id != booking.Id || !cmp.Equal(detail.Bookings[0].ReceiptId, &replacement.Id) {
		t.Fatalf("match = %+v", detail.Bookings)
	}
	b.rest(transaction, "0 settled none")
}

func TestCompetingReceiptChangesAndClose(t *testing.T) {
	f := newClosingFixture(t)
	b := f.person(ada).taxed()
	initial := b.spent("2025-03-02", "goods", 1900, 1190)
	path := b.base + "/bookings/" + initial.Id.String()
	change := func(file gen.Receipt) *httptest.ResponseRecorder {
		return b.do(http.MethodPut, path+"/receipt", object{"receipt_id": file.Id})
	}
	first, second := b.receipt("a.pdf", aPDF), b.receipt("b.pdf", aPDF)
	var group sync.WaitGroup
	var a, c *httptest.ResponseRecorder
	group.Go(func() { a = change(first) })
	group.Go(func() { c = change(second) })
	group.Wait()
	if a.Code != http.StatusOK || c.Code != http.StatusOK {
		t.Fatalf("changes = %d, %d", a.Code, c.Code)
	}
	saved := call[gen.Booking](b.person, http.MethodGet, path, nil, http.StatusOK)
	if !cmp.Equal(saved.ReceiptId, &first.Id) && !cmp.Equal(saved.ReceiptId, &second.Id) {
		t.Fatal("neither change persisted")
	}
	figures := b.check(2025).FiguresSha256
	third := b.receipt("c.pdf", aPDF)
	group.Go(func() { a = change(third) })
	group.Go(func() {
		c = b.do(http.MethodPost, b.year(2025)+"/close", object{"figures_sha256": figures, "note": "filed"})
	})
	group.Wait()
	if c.Code != http.StatusCreated {
		t.Fatalf("close = %s", c.Body)
	}
	if a.Code == http.StatusOK {
		saved.ReceiptId = &third.Id
	} else if a.Code != http.StatusConflict || !strings.Contains(a.Body.String(), "year_closed") {
		t.Fatalf("change = %s", a.Body)
	}
	refused(b.person, http.MethodPut, path+"/receipt", object{"receipt_id": initial.ReceiptId}, http.StatusConflict, gen.YearClosed)
	got := call[gen.Booking](b.person, http.MethodGet, path, nil, http.StatusOK)
	if !cmp.Equal(saved.ReceiptId, got.ReceiptId) {
		t.Fatal("receipt changed after close")
	}
}

func TestExpenseDescriptions(t *testing.T) {
	f := newFixture(t)
	b := f.person(ada).taxed()
	id := b.receipt("r.pdf", aPDF).Id.String()
	path := b.base + "/expenses"
	first, second := expenseLine("goods", 1900, 11900), expenseLine("goods", 700, 1070)
	input := b.expense(id, first, second)
	first["description"] = " Ink "
	for _, bad := range []string{"  ", strings.Repeat("a", 501)} {
		input["payee"] = bad
		refused(b.person, http.MethodPost, path, input, http.StatusBadRequest, gen.InvalidRequest)
		input["payee"] = " Shop "
		second["description"] = bad
		w := b.do(http.MethodPost, path, input)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "lines[1].description") {
			t.Fatalf("description: %d %s", w.Code, w.Body)
		}
		delete(second, "description")
	}
	second["description"] = "Books"
	got := call[gen.Booking](b.person, http.MethodPost, path, input, http.StatusCreated)
	list := call[gen.BookingList](b.person, http.MethodGet, path, nil, http.StatusOK)
	if len(list.Items) != 1 {
		t.Fatal("unexpected expenses")
	}
	for _, v := range []gen.Booking{got, list.Items[0], b.reverse(got)} {
		if v.Description != "Paper" || v.Payee == nil || *v.Payee != "Shop" || len(v.Lines) != 2 || v.Lines[0].Description == nil || *v.Lines[0].Description != "Ink" || v.Lines[1].Description == nil || *v.Lines[1].Description != "Books" {
			t.Fatalf("expense text: %+v", v)
		}
	}
	files := unzip(t, b.do(http.MethodGet, b.base+"/export", nil).Body.Bytes())
	for name, suffix := range map[string]string{"bookings": ";payee", "booking_lines": ";description", "journal": ";payee;line_description"} {
		header, _, _ := strings.Cut(files[name+".csv"], "\n")
		if !strings.HasSuffix(strings.ReplaceAll(strings.TrimSpace(header), `"`, ""), suffix) {
			t.Errorf("header: %s", header)
		}
	}
	rows := records(t, files["journal.csv"])
	if len(rows) != 4 || rows[0]["payee"] != "Shop" || rows[1]["line_description"] != "Books" || !strings.Contains(files["index.xml"], "line_description") {
		t.Errorf("journal: %v", rows)
	}
}
