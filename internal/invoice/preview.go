// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// previewWait is how long a preview waits for the one before it. With the limits of the renderer it
// stays below the write timeout of the server.
const previewWait = 5 * time.Second

// Preview is the PDF of input that is not saved, with the amounts it prints.
type Preview struct {
	Content      []byte
	LineNetCents []int64
	Totals       docpayload.Totals
}

// Preview renders input as the draft that a save would make of it, and stores nothing. draftID
// names the saved draft the input replaces: from its row come the type, the original of a
// correction and everything else that no input decides.
func (s *Service) Preview(ctx context.Context, businessID uuid.UUID, draftID *uuid.UUID, d Draft, allowed tenant.Check) (Preview, error) {
	var payload docpayload.FrozenPayloadV5
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		before, err := s.editable(ctx, q, businessID, draftID)
		if err != nil {
			return err
		}
		regime, err := s.fill(ctx, q, businessID, before, &d)
		if err != nil {
			return err
		}
		business, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		payload, err = snapshot(ctx, q, business, entered(before, d, regime), d.Lines, Today(s.Now()))
		return err
	})
	if err != nil {
		return Preview{}, err
	}
	release, err := s.previewSlot(ctx)
	if err != nil {
		return Preview{}, err
	}
	defer release()
	content, err := s.render(ctx, businessID, payload, true)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{Content: content, LineNetCents: make([]int64, len(payload.Lines)), Totals: payload.Totals}
	for i, l := range payload.Lines {
		out.LineNetCents[i] = l.NetAfterLineDiscountCents
	}
	return out, nil
}

// editable reads the draft with the id, without a lock, or a blank row when there is no id.
func (s *Service) editable(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, id *uuid.UUID) (sqlcgen.LockDocumentRow, error) {
	if id == nil {
		return s.blank(), nil
	}
	doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: business, ID: *id, Types: s.Kind.types()})
	switch {
	case db.IsNoRows(err):
		return sqlcgen.LockDocumentRow{}, problem.NotFoundError()
	case err != nil:
		return sqlcgen.LockDocumentRow{}, fmt.Errorf("read the draft: %w", err)
	case doc.State != stateDraft:
		return sqlcgen.LockDocumentRow{}, problem.New(http.StatusConflict, problem.NotDraft, "An issued document cannot be changed")
	}
	return sqlcgen.LockDocumentRow(doc), nil
}

// entered is the row that a save of the draft would leave behind. draftOf reads it back.
func entered(row sqlcgen.LockDocumentRow, d Draft, regime string) sqlcgen.LockDocumentRow {
	row.CustomerID, row.VatRegime, row.Language = d.CustomerID, regime, d.Language
	row.ServiceDateFrom, row.ServiceDateTo = d.ServiceDateFrom, d.ServiceDateTo
	row.DueDate, row.ValidUntil = d.DueDate, d.ValidUntil
	row.Subject, row.Introduction, row.Notes = d.Subject, d.Introduction, d.Notes
	row.PaymentTermID, row.PaymentDays, row.PaymentDate = d.PaymentTermID, d.PaymentDays, d.PaymentDate
	row.CashAccountID, row.PaymentTerms = d.CashAccountID, d.PaymentTerms
	row.PaymentTextOverride, row.PaymentDateOverride = d.PaymentTextOverride, d.PaymentDateOverride
	row.CustomerReference, row.BuyerReference = d.CustomerReference, d.BuyerReference
	row.DiscountPercentPermyriad, row.DiscountAmountCents = d.Discount.PercentPermyriad, d.Discount.AmountCents
	row.DiscountReason = d.DiscountReason
	row.TaxCase, row.TaxExemptionReason = d.TaxCase, d.TaxExemptionReason
	return row
}

// previewSlot waits for its turn to render. Without a slot every preview renders at once.
func (s *Service) previewSlot(ctx context.Context) (func(), error) {
	if s.PreviewSlot == nil {
		return func() {}, nil
	}
	wait := time.NewTimer(previewWait)
	defer wait.Stop()
	select {
	case s.PreviewSlot <- struct{}{}:
		return func() { <-s.PreviewSlot }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for a preview: %w", ctx.Err())
	case <-wait.C:
		busy := problem.New(http.StatusServiceUnavailable, problem.Unavailable, "PDFs cannot be made right now")
		busy.RetryAfter = time.Second
		return nil, busy
	}
}
