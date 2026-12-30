// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The operations on the import of earlier years.

// The uploads of a ZIP: their bodies are the largest of all and take the longest.
const (
	importCheck        = "POST /v1/businesses/{business_id}/data-imports/check"
	importRoute        = "POST /v1/businesses/{business_id}/data-imports"
	maxImportBodyBytes = dataimport.MaxArchiveSize + 64<<10
	importTimeout      = 15 * time.Minute
)

// uploadPart returns the one part "file" of an upload, which is read as it arrives.
func uploadPart(body *multipart.Reader) (string, io.Reader, error) {
	invalid := problem.Invalid("file", "one part with the name file")
	part, err := body.NextPart()
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return "", nil, problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
		}
		return "", nil, invalid
	}
	if part.FormName() != "file" {
		return "", nil, invalid
	}
	return part.FileName(), part, nil
}

// GetDataImportTemplate implements gen.StrictServerInterface.
func (a *api) GetDataImportTemplate(context.Context, gen.GetDataImportTemplateRequestObject) (gen.GetDataImportTemplateResponseObject, error) {
	content, err := dataimport.Template()
	if err != nil {
		return nil, err
	}
	return templateDownload{content}, nil
}

// templateDownload names the file, which the generated response does not.
type templateDownload struct{ content []byte }

func (d templateDownload) VisitGetDataImportTemplateResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Disposition", `attachment; filename="solobill-import.zip"`)
	return gen.GetDataImportTemplate200ApplicationzipResponse{
		Body: bytes.NewReader(d.content), ContentLength: int64(len(d.content)),
	}.VisitGetDataImportTemplateResponse(w)
}

// CheckDataImport implements gen.StrictServerInterface.
func (a *api) CheckDataImport(ctx context.Context, req gen.CheckDataImportRequestObject) (gen.CheckDataImportResponseObject, error) {
	// Nothing of the body is read for a person who may not import.
	if err := a.imports.Allowed(ctx, req.BusinessId, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	_, content, err := uploadPart(req.Body)
	if err != nil {
		return nil, err
	}
	report, err := a.imports.Check(ctx, req.BusinessId, userFrom(ctx).ID, content)
	if err != nil {
		return nil, err
	}
	return gen.CheckDataImport200JSONResponse(reportOf(report)), nil
}

// ImportData implements gen.StrictServerInterface.
func (a *api) ImportData(ctx context.Context, req gen.ImportDataRequestObject) (gen.ImportDataResponseObject, error) {
	if err := a.imports.Allowed(ctx, req.BusinessId, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	name, content, err := uploadPart(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.imports.Import(ctx, req.BusinessId, userFrom(ctx).ID, name, content)
	if err != nil {
		return nil, err
	}
	return gen.ImportData201JSONResponse(dataImportOf(v)), nil
}

// ListDataImports implements gen.StrictServerInterface.
func (a *api) ListDataImports(ctx context.Context, req gen.ListDataImportsRequestObject) (gen.ListDataImportsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.imports.List(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v dataimport.Import) uuid.UUID { return v.ID })
	items := make([]gen.DataImport, len(found))
	for i, v := range found {
		items[i] = dataImportOf(v)
	}
	return gen.ListDataImports200JSONResponse{Items: items, NextCursor: next}, nil
}

func dataImportOf(v dataimport.Import) gen.DataImport {
	return gen.DataImport{Id: v.ID, Name: v.Name, Added: v.Added, Known: v.Known, CreatedAt: v.CreatedAt.UTC(), CreatedBy: v.CreatedBy}
}

func reportOf(r dataimport.Report) gen.DataImportReport {
	matches := []gen.IncomeMatch{}
	for _, m := range r.Matches {
		matches = append(matches, gen.IncomeMatch{Payment: m.Payment, BookingId: uuid.MustParse(m.BookingID), Description: m.Description, Eligible: m.Eligible})
	}
	out := gen.DataImportReport{
		IncomeMatches: &matches,
		Tables:        make([]gen.DataImportTable, len(r.Tables)), Problems: make([]gen.DataImportProblem, len(r.Problems)),
		ProblemCount: int32(r.ProblemCount), ErrorCount: int32(r.Errors()), //nolint:gosec // A few ten thousand problems.
	}
	for i, t := range r.Tables {
		out.Tables[i] = gen.DataImportTable{
			Table: gen.DataImportTableTable(t.Table), SumCents: t.SumCents,
			Rows: int32(t.Rows), New: int32(t.New), Known: int32(t.Known), //nolint:gosec // At most 10,000 rows.
		}
	}
	for i, p := range r.Problems {
		out.Problems[i] = gen.DataImportProblem{
			Severity: gen.DataImportProblemSeverity(p.Severity), Table: p.Table, Row: int32(p.Row), //nolint:gosec // A line.
			Column: p.Column, Code: gen.DataImportProblemCode(p.Code), Detail: p.Detail,
		}
	}
	return out
}
