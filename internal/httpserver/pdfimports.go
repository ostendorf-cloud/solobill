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
	files, lists [][]byte
	source       string
	review       []gen.PdfReview
}

func (a *api) pdfUpload(ctx context.Context, business uuid.UUID, body *multipart.Reader, preview bool) (pdfUpload, error) {
	var u pdfUpload
	if err := a.imports.Allowed(ctx, business, userFrom(ctx).ID); err != nil {
		return u, err
	}
	if !a.pdfReview.TryLock() {
		return u, problem.New(http.StatusServiceUnavailable, problem.Unavailable, "Another PDF review is running")
	}
	defer a.pdfReview.Unlock()
	invalid := problem.Invalid("files", "Expected original PDFs, source and matching review")
	large := problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "PDF import exceeds the limit")
	for {
		p, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return u, large
		}
		if err != nil {
			return u, invalid
		}
		limit := int64(dataimport.MaxReviewPartSize)
		if p.FormName() == "files" {
			limit = receipt.MaxSize
		}
		b, err := io.ReadAll(io.LimitReader(p, limit+1))
		if int64(len(b)) > limit || errors.As(err, &size) {
			return u, large
		}
		if err != nil || len(b) == 0 {
			return u, invalid
		}
		switch p.FormName() {
		case "source":
			if u.source != "" {
				return u, invalid
			}
			u.source = string(b)
		case "review":
			if preview || u.review != nil || json.Unmarshal(b, &u.review) != nil || len(u.review) == 0 {
				return u, invalid
			}
		case "lists":
			if !preview {
				return u, invalid
			}
			if len(u.lists) >= dataimport.MaxReviewLists {
				return u, large
			}
			u.lists = append(u.lists, b)
		case "files":
			if len(u.files) >= dataimport.MaxReviewPDFs {
				return u, large
			}
			if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b, []byte("%%EOF")) {
				return u, invalid
			}
			u.files = append(u.files, b)
		default:
			return u, invalid
		}
	}
	if u.source != "lexoffice" && u.source != "papierkram" || len(u.files) == 0 || !preview && len(u.review) != len(u.files) {
		return u, invalid
	}
	for i, b := range u.files {
		if !preview {
			d := u.review[i]
			if !d.Confirmed || d.Id != pdfHash(b) || d.Kind != "invoice" && d.Kind != "quote" || len(d.Payments) > 100 || d.Kind == "quote" && len(d.Payments) > 0 {
				return u, invalid
			}
		}
		read, err := a.receipts.EInvoices.ReviewPDF(ctx, b)
		if errors.Is(err, einvoice.ErrBusy) {
			return u, problem.New(http.StatusServiceUnavailable, problem.Unavailable, "The PDF reader is busy")
		}
		if err != nil {
			return u, fmt.Errorf("read PDF: %w", err)
		}
		if !read.ValidPDF {
			return u, invalid
		}
		if preview {
			u.review = append(u.review, suggestPDF(read, pdfHash(b)))
		}
	}
	return u, nil
}

func pdfHash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func (a *api) PreviewPdfImport(ctx context.Context, req gen.PreviewPdfImportRequestObject) (gen.PreviewPdfImportResponseObject, error) {
	u, err := a.pdfUpload(ctx, req.BusinessId, req.Body, true)
	if err != nil {
		return nil, err
	}
	if err = u.matchLists(); err != nil {
		return nil, err
	}
	return gen.PreviewPdfImport200JSONResponse{Documents: u.review}, nil
}

func (a *api) CheckPdfImport(ctx context.Context, req gen.CheckPdfImportRequestObject) (gen.CheckPdfImportResponseObject, error) {
	content, err := a.reviewed(ctx, req.BusinessId, req.Body)
	if err != nil {
		return nil, err
	}
	r, err := a.imports.Check(ctx, req.BusinessId, userFrom(ctx).ID, content)
	if err != nil {
		return nil, err
	}
	return gen.CheckPdfImport200JSONResponse(reportOf(r)), nil
}

func (a *api) CommitPdfImport(ctx context.Context, req gen.CommitPdfImportRequestObject) (gen.CommitPdfImportResponseObject, error) {
	content, err := a.reviewed(ctx, req.BusinessId, req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.imports.Import(ctx, req.BusinessId, userFrom(ctx).ID, "documents.zip", content)
	if err != nil {
		return nil, err
	}
	return gen.CommitPdfImport201JSONResponse(dataImportOf(v)), nil
}

// Use the ZIP reader for both paths so validation, replay and the locked write see identical rows.
func (a *api) reviewed(ctx context.Context, business uuid.UUID, body *multipart.Reader) (io.Reader, error) {
	u, err := a.pdfUpload(ctx, business, body, false)
	if err != nil {
		return nil, err
	}
	return u.archive()
}

func (u pdfUpload) archive() (io.Reader, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	tables := map[string][]map[string]string{}
	selected := map[string]bool{}
	customers := map[string]map[string]string{}
	for i, d := range u.review {
		name := strconv.Itoa(i) + ".pdf"
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return nil, fmt.Errorf("add PDF: %w", err)
		}
		if _, err = w.Write(u.files[i]); err != nil {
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
	return dataimport.ReviewedArchive{Reader: bytes.NewReader(buf.Bytes()), SelectedCustomers: selected}, nil
}
