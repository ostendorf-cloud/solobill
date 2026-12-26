// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/export"
)

// exportRoute streams an archive with every file of a business, so its deadline is longer and is
// extended before each file.
const exportRoute = "GET /v1/businesses/{business_id}/export"

// exportResponse writes the archive to the client while it is made.
type exportResponse struct {
	ctx     context.Context
	archive *export.Archive
}

// VisitExportBusinessResponse implements gen.ExportBusinessResponseObject. A failure after the
// first byte cannot be answered any more: the connection ends, so the download fails.
func (e exportResponse) VisitExportBusinessResponse(w http.ResponseWriter) error {
	defer e.archive.Close()
	control := http.NewResponseController(w)
	extend := func() {
		err := control.SetWriteDeadline(time.Now().Add(transferTimeout))
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			loggerFrom(e.ctx).WarnContext(e.ctx, "the deadline of an export could not be extended", "error", err)
		}
	}
	extend()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.archive.Name}))
	w.WriteHeader(http.StatusOK)
	if err := e.archive.Write(e.ctx, w, extend); err != nil {
		level := loggerFrom(e.ctx).ErrorContext
		if e.ctx.Err() != nil {
			level = loggerFrom(e.ctx).InfoContext
		}
		level(e.ctx, "the export broke off", "error", err)
		panic(http.ErrAbortHandler)
	}
	return nil
}

// ExportBusiness implements gen.StrictServerInterface.
func (a *api) ExportBusiness(ctx context.Context, req gen.ExportBusinessRequestObject) (gen.ExportBusinessResponseObject, error) {
	archive, err := a.exports.Begin(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return exportResponse{ctx: ctx, archive: archive}, nil
}
