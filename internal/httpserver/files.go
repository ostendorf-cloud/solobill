// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/logo"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// The operations on the file store, on receipts, expenses and the logo.

// The routes that move a receipt. A large file takes a while on a slow line, so their deadlines
// are longer. The body of an upload, here and in bank.go, is larger than maxBodyBytes.
const (
	logoUpload      = "PUT /v1/businesses/{business_id}/logo"
	maxLogoBytes    = logo.MaxSize + 64<<10
	receiptUpload   = "POST /v1/businesses/{business_id}/receipts"
	receiptDownload = "GET /v1/businesses/{business_id}/receipts/{receipt_id}/content"
	// maxUploadBytes is the largest receipt with the frame of the multipart body around it.
	maxUploadBytes  = receipt.MaxSize + 64<<10
	transferTimeout = 5 * time.Minute
)

// extendDeadlines gives a transfer of a receipt, a file of the bank or an import its time. It runs after
// the check of the session, so nobody else can hold a connection that long.
func extendDeadlines(w http.ResponseWriter, r *http.Request, pattern string) {
	control := http.NewResponseController(w)
	deadline := time.Now().Add(transferTimeout)
	var err error
	switch pattern {
	case logoUpload, receiptUpload, bankUpload:
		err = errors.Join(control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline))
	case importCheck, importRoute, pdfPreviewRoute, pdfCheckRoute, pdfCommitRoute:
		deadline = time.Now().Add(importTimeout)
		err = errors.Join(control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline))
	case receiptDownload, exportRoute:
		err = control.SetWriteDeadline(deadline)
	}
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		loggerFrom(r.Context()).WarnContext(r.Context(), "the deadlines of a transfer could not be extended", "error", err)
	}
}

// filePart reads the one part "file" of an upload, at most limit+1 bytes of it, so that the
// service can tell a file that is too large.
func filePart(body *multipart.Reader, limit int64) (string, []byte, error) {
	invalid := problem.Invalid("file", "one part with the name file")
	part, err := body.NextPart()
	if err != nil {
		return "", nil, readError(err, invalid)
	}
	if part.FormName() != "file" {
		return "", nil, invalid
	}
	content, err := io.ReadAll(io.LimitReader(part, limit+1))
	if err != nil {
		return "", nil, readError(err, invalid)
	}
	if int64(len(content)) > limit {
		return "", nil, receipt.TooLarge()
	}
	if _, err := body.NextPart(); !errors.Is(err, io.EOF) {
		return "", nil, readError(err, invalid)
	}
	return part.FileName(), content, nil
}

// readError is the answer for a body that could not be read.
func readError(err error, invalid error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return receipt.TooLarge()
	}
	return invalid
}

// attachment is the disposition of a download.
func attachment(f vault.File, fallback string) string {
	name := f.Name
	if name == "" {
		extension := map[string]string{filestore.TypePDF: ".pdf", filestore.TypeJPEG: ".jpg", filestore.TypePNG: ".png", filestore.TypeXML: ".xml"}
		name = fallback + extension[f.ContentType]
	}
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}

// GetFileStore implements gen.StrictServerInterface.
func (a *api) GetFileStore(ctx context.Context, _ gen.GetFileStoreRequestObject) (gen.GetFileStoreResponseObject, error) {
	return gen.GetFileStore200JSONResponse{
		State:       gen.FileStoreState(a.Files.State(ctx)),
		Lock:        gen.FileStoreLock(a.Files.Lock()),
		RetainUntil: filestore.RetainUntil(a.Now()).UTC(),
	}, nil
}

func receiptOf(r receipt.Receipt) gen.Receipt {
	return gen.Receipt{
		Id: r.ID, Name: r.Name, ContentType: gen.ReceiptContentType(r.ContentType), SizeBytes: r.Size,
		Sha256: hex.EncodeToString(r.SHA256), Lock: gen.ReceiptLock(r.Lock), RetainUntil: r.RetainUntil.UTC(),
		Booked: r.Booked, CreatedAt: r.CreatedAt.UTC(),
	}
}

// UploadReceipt implements gen.StrictServerInterface.
func (a *api) UploadReceipt(ctx context.Context, req gen.UploadReceiptRequestObject) (gen.UploadReceiptResponseObject, error) {
	// Nothing of the body is read for a person who may not upload, or without a store.
	if err := a.vault.Allowed(ctx, req.BusinessId, userFrom(ctx).ID, business.Member); err != nil {
		return nil, err
	}
	name, content, err := filePart(req.Body, receipt.MaxSize)
	if err != nil {
		return nil, err
	}
	r, err := a.receipts.Upload(ctx, req.BusinessId, userFrom(ctx).ID, name, content)
	if err != nil {
		return nil, err
	}
	return gen.UploadReceipt201JSONResponse(receiptOf(r)), nil
}

// ListReceipts implements gen.StrictServerInterface.
func (a *api) ListReceipts(ctx context.Context, req gen.ListReceiptsRequestObject) (gen.ListReceiptsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.receipts.List(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), req.Params.Booked, p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v receipt.Receipt) uuid.UUID { return v.ID })
	items := make([]gen.Receipt, len(found))
	for i, v := range found {
		items[i] = receiptOf(v)
	}
	return gen.ListReceipts200JSONResponse{Items: items, NextCursor: next}, nil
}

// GetReceipt implements gen.StrictServerInterface.
func (a *api) GetReceipt(ctx context.Context, req gen.GetReceiptRequestObject) (gen.GetReceiptResponseObject, error) {
	r, err := a.receipts.Get(ctx, req.BusinessId, userFrom(ctx).ID, req.ReceiptId)
	if err != nil {
		return nil, err
	}
	return gen.GetReceipt200JSONResponse(receiptOf(r)), nil
}

// GetReceiptContent implements gen.StrictServerInterface.
func (a *api) GetReceiptContent(ctx context.Context, req gen.GetReceiptContentRequestObject) (gen.GetReceiptContentResponseObject, error) {
	r, content, err := a.receipts.Content(ctx, req.BusinessId, userFrom(ctx).ID, req.ReceiptId)
	if err != nil {
		return nil, err
	}
	disposition := attachment(r.File, "receipt")
	return gen.GetReceiptContent200AsteriskResponse{
		Body: bytes.NewReader(content), ContentType: r.ContentType, ContentLength: int64(len(content)),
		Headers: gen.GetReceiptContent200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

// ListExpenses implements gen.StrictServerInterface.
func (a *api) ListExpenses(ctx context.Context, req gen.ListExpensesRequestObject) (gen.ListExpensesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.books.Expenses(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	return gen.ListExpenses200JSONResponse(bookingList(p, found)), nil
}

// RecordExpense implements gen.StrictServerInterface.
func (a *api) RecordExpense(ctx context.Context, req gen.RecordExpenseRequestObject) (gen.RecordExpenseResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	lines := make([]bookkeeping.ExpenseLine, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = bookkeeping.ExpenseLine{
			Description: l.Description, Category: string(l.Category), VATRatePermyriad: l.VatRatePermyriad, GrossCents: l.GrossCents, VATCents: l.VatCents,
		}
	}
	v, err := a.books.RecordExpense(ctx, req.BusinessId, userFrom(ctx).ID, bookkeeping.Expense{
		Payee: b.Payee, Description: b.Description, PaymentDate: b.PaymentDate.Time, MoneyAccountID: b.MoneyAccountId,
		ReceiptID: b.ReceiptId, ServiceFrom: day(b.ServiceDateFrom), ServiceTo: day(b.ServiceDateTo), Lines: lines,
		BankTransactionID: b.BankTransactionId,
	})
	if err != nil {
		return nil, err
	}
	return gen.RecordExpense201JSONResponse(bookingOf(v)), nil
}

// GetLogo implements gen.StrictServerInterface.
func (a *api) GetLogo(ctx context.Context, req gen.GetLogoRequestObject) (gen.GetLogoResponseObject, error) {
	f, content, err := a.logos.Get(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	disposition := attachment(f, "logo")
	return gen.GetLogo200AsteriskResponse{
		Body: bytes.NewReader(content), ContentType: f.ContentType, ContentLength: int64(len(content)),
		Headers: gen.GetLogo200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

// SetLogo implements gen.StrictServerInterface.
func (a *api) SetLogo(ctx context.Context, req gen.SetLogoRequestObject) (gen.SetLogoResponseObject, error) {
	if err := a.vault.Allowed(ctx, req.BusinessId, userFrom(ctx).ID, business.Owner); err != nil {
		return nil, err
	}
	name, content, err := filePart(req.Body, logo.MaxSize)
	if err != nil {
		return nil, err
	}
	if err := a.logos.Set(ctx, req.BusinessId, userFrom(ctx).ID, name, content); err != nil {
		return nil, err
	}
	v, err := a.businesses.Get(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return gen.SetLogo200JSONResponse(businessOf(v)), nil
}

// DeleteLogo implements gen.StrictServerInterface.
func (a *api) DeleteLogo(ctx context.Context, req gen.DeleteLogoRequestObject) (gen.DeleteLogoResponseObject, error) {
	if err := a.logos.Remove(ctx, req.BusinessId, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	return gen.DeleteLogo204Response{}, nil
}
