// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
)

const (
	pdfPreviewRoute = "POST /v1/businesses/{business_id}/data-imports/pdfs/preview"
	pdfCheckRoute   = "POST /v1/businesses/{business_id}/data-imports/pdfs/check"
	pdfCommitRoute  = "POST /v1/businesses/{business_id}/data-imports/pdfs/commit"
)

type pdfUpload struct {
	slot                   *dataimport.Upload
	locked                 bool
	raw                    []byte
	originals, archiveFile *os.File
	files                  []*io.SectionReader
	lists                  [][]byte
	source                 string
	review                 []gen.PdfReview
}

func (a *api) startPDFUpload(ctx context.Context, business uuid.UUID) (*pdfUpload, error) {
	slot, err := a.imports.Reserve(ctx, business, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	originals, err := os.CreateTemp("", "solobill-pdfs-*")
	if err != nil {
		slot.Release()
		return nil, fmt.Errorf("create PDF upload: %w", err)
	}
	return &pdfUpload{slot: slot, originals: originals}, nil
}

func (a *api) finishPDFUpload(u *pdfUpload) {
	for _, f := range []*os.File{u.originals, u.archiveFile} {
		if f != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}
	if u.locked {
		a.pdfReview.Unlock()
	}
	u.slot.Release()
}

func (u *pdfUpload) receive(ctx context.Context, body *multipart.Reader, preview bool) error {
	var offset int64
	invalid := problem.Invalid("files", "Expected original PDFs, source and matching review")
	large := problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "PDF import exceeds the limit")
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return large
		}
		if err != nil {
			return invalid
		}
		if p.FormName() == "files" {
			if len(u.files) >= dataimport.MaxReviewPDFs {
				return large
			}
			limit := min(receipt.MaxSize, dataimport.MaxArchiveSize-offset)
			n, err := io.Copy(&dataimport.LimitedWriter{Writer: u.originals, Remaining: limit}, io.LimitReader(p, limit+1))
			var refusal *problem.Error
			if errors.As(err, &refusal) || errors.As(err, &size) {
				return large
			}
			if err != nil || n == 0 {
				return invalid
			}
			u.files = append(u.files, io.NewSectionReader(u.originals, offset, n))
			offset += n
			continue
		}
		limit := int64(dataimport.MaxReviewPartSize)
		b, err := io.ReadAll(io.LimitReader(p, limit+1))
		if int64(len(b)) > limit || errors.As(err, &size) {
			return large
		}
		if err != nil || len(b) == 0 {
			return invalid
		}
		switch p.FormName() {
		case "source":
			if u.source != "" {
				return invalid
			}
			u.source = string(b)
		case "review":
			if preview || u.raw != nil {
				return invalid
			}
			u.raw = b
		case "lists":
			if !preview {
				return invalid
			}
			if len(u.lists) >= dataimport.MaxReviewLists {
				return large
			}
			u.lists = append(u.lists, b)
		default:
			return invalid
		}
	}
	if u.source != "lexoffice" && u.source != "papierkram" || len(u.files) == 0 || !preview && u.raw == nil {
		return invalid
	}
	return nil
}

func (a *api) readPDFs(ctx context.Context, u *pdfUpload, body *multipart.Reader, preview bool) error {
	if err := u.receive(ctx, body, preview); err != nil {
		return err
	}
	invalid := problem.Invalid("files", "Expected original PDFs, source and matching review")
	if !a.pdfReview.TryLock() {
		return problem.New(http.StatusServiceUnavailable, problem.Unavailable, "Another PDF review is running")
	}
	u.locked = true
	if !preview && (json.Unmarshal(u.raw, &u.review) != nil || len(u.review) != len(u.files)) {
		return invalid
	}
	u.raw = nil
	var largest int64
	for _, file := range u.files {
		largest = max(largest, file.Size())
	}
	buf := make([]byte, largest)
	for i, file := range u.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		b := buf[:file.Size()]
		if _, err := file.ReadAt(b, 0); err != nil {
			return fmt.Errorf("read uploaded PDF: %w", err)
		}
		if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b, []byte("%%EOF")) {
			return invalid
		}
		if !preview {
			d := u.review[i]
			if !d.Confirmed || d.Id != pdfHash(b) || d.Kind != "invoice" && d.Kind != "quote" || len(d.Payments) > 100 || d.Kind == "quote" && len(d.Payments) > 0 {
				return invalid
			}
		}
		read, err := a.receipts.EInvoices.ReviewPDF(ctx, b)
		if errors.Is(err, einvoice.ErrBusy) {
			return problem.New(http.StatusServiceUnavailable, problem.Unavailable, "The PDF reader is busy")
		}
		if err != nil {
			return fmt.Errorf("read PDF: %w", err)
		}
		if !read.ValidPDF {
			return invalid
		}
		if preview {
			u.review = append(u.review, suggestPDF(read, pdfHash(b)))
		}
	}
	return nil
}

func pdfHash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func (a *api) PreviewPdfImport(ctx context.Context, req gen.PreviewPdfImportRequestObject) (gen.PreviewPdfImportResponseObject, error) {
	u, err := a.startPDFUpload(ctx, req.BusinessId)
	if err != nil {
		return nil, err
	}
	defer a.finishPDFUpload(u)
	err = a.readPDFs(ctx, u, req.Body, true)
	if err != nil {
		return nil, err
	}
	if err = u.matchLists(); err != nil {
		return nil, err
	}
	return gen.PreviewPdfImport200JSONResponse{Documents: u.review}, nil
}

func (a *api) CheckPdfImport(ctx context.Context, req gen.CheckPdfImportRequestObject) (gen.CheckPdfImportResponseObject, error) {
	u, err := a.startPDFUpload(ctx, req.BusinessId)
	if err != nil {
		return nil, err
	}
	defer a.finishPDFUpload(u)
	content, err := a.reviewed(ctx, u, req.Body)
	if err != nil {
		return nil, err
	}
	r, err := u.slot.Check(ctx, content)
	if err != nil {
		return nil, err
	}
	return gen.CheckPdfImport200JSONResponse(reportOf(r)), nil
}

func (a *api) CommitPdfImport(ctx context.Context, req gen.CommitPdfImportRequestObject) (gen.CommitPdfImportResponseObject, error) {
	u, err := a.startPDFUpload(ctx, req.BusinessId)
	if err != nil {
		return nil, err
	}
	defer a.finishPDFUpload(u)
	content, err := a.reviewed(ctx, u, req.Body)
	if err != nil {
		return nil, err
	}
	v, err := u.slot.Import(ctx, "documents.zip", content)
	if err != nil {
		return nil, err
	}
	return gen.CommitPdfImport201JSONResponse(dataImportOf(v)), nil
}

// Use the ZIP reader for both paths so validation, replay and the locked write see identical rows.
func (a *api) reviewed(ctx context.Context, u *pdfUpload, body *multipart.Reader) (io.Reader, error) {
	err := a.readPDFs(ctx, u, body, false)
	if err != nil {
		return nil, err
	}
	return u.archive(ctx)
}

func (u *pdfUpload) archive(ctx context.Context) (io.Reader, error) {
	f, err := os.CreateTemp("", "solobill-reviewed-*.zip")
	if err != nil {
		return nil, fmt.Errorf("create reviewed archive: %w", err)
	}
	u.archiveFile = f
	z := zip.NewWriter(&dataimport.LimitedWriter{Writer: f, Remaining: dataimport.MaxArchiveSize})
	tables := map[string][]map[string]string{}
	selected := map[string]bool{}
	customers := map[string]map[string]string{}
	for i, d := range u.review {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := strconv.Itoa(i) + ".pdf"
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return nil, fmt.Errorf("add PDF: %w", err)
		}
		if _, err = io.Copy(w, u.files[i]); err != nil {
			return nil, fmt.Errorf("write PDF: %w", err)
		}
		if d.Fields == nil {
			return nil, problem.Invalid("fields", "Missing document fields")
		}
		d.Fields["file"] = name
		table := dataimport.Invoices
		if d.Kind == "quote" {
			table = dataimport.Quotes
		} else {
			d.Fields["type"] = "invoice"
		}
		tables[table] = append(tables[table], d.Fields)
		if len(d.Customer) > 0 {
			ref := d.Fields["customer"]
			d.Customer["reference"] = ref
			if prior, ok := customers[ref]; ok && !maps.Equal(prior, d.Customer) {
				return nil, problem.Invalid("customer", "Conflicting customer details")
			}
			if customers[ref] == nil {
				tables[dataimport.Customers] = append(tables[dataimport.Customers], d.Customer)
			}
			customers[ref] = d.Customer
		} else if ref := strings.TrimSpace(d.Fields["customer"]); uuid.Validate(ref) == nil {
			selected[ref] = true
		}
		for _, p := range d.Payments {
			if p == nil {
				return nil, problem.Invalid("payments", "Missing payment")
			}
			p["invoice"] = d.Fields["number"]
			tables[dataimport.Payments] = append(tables[dataimport.Payments], p)
		}
	}
	for _, table := range dataimport.Tables {
		rows := tables[table.Name]
		if len(rows) == 0 {
			continue
		}
		part, err := z.Create(table.Name + ".csv")
		if err != nil {
			return nil, fmt.Errorf("add table: %w", err)
		}
		w := csv.NewWriter(part)
		w.Comma = ';'
		if err = w.Write(table.Columns); err != nil {
			return nil, fmt.Errorf("write header: %w", err)
		}
		for _, row := range rows {
			for k, v := range row {
				if v != "" && !slices.Contains(table.Columns, k) {
					return nil, problem.Invalid(k, "Unknown column")
				}
			}
			values := make([]string, len(table.Columns))
			for j, k := range table.Columns {
				values[j] = row[k]
			}
			if err = w.Write(values); err != nil {
				return nil, fmt.Errorf("write row: %w", err)
			}
		}
		w.Flush()
		if err = w.Error(); err != nil {
			return nil, fmt.Errorf("finish table: %w", err)
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("finish import: %w", err)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind reviewed archive: %w", err)
	}
	return dataimport.ReviewedArchive{Reader: f, SelectedCustomers: selected}, nil
}
