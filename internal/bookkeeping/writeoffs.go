// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// WriteOff closes the open amount of an invoice without a movement of money. A reversal has a
// negative amount and no reason.
type WriteOff struct {
	ID, DocumentID uuid.UUID
	AmountCents    int64
	Reason         string
	ReversesID     *uuid.UUID
	Reversed       bool
	CreatedAt      time.Time
}

func writeOff(r sqlcgen.GetWriteOffRow) WriteOff {
	return WriteOff{
		ID: r.ID, DocumentID: r.DocumentID, AmountCents: r.AmountCents, Reason: r.Reason, ReversesID: r.ReversesID,
		Reversed: r.Reversed, CreatedAt: r.CreatedAt,
	}
}

func getWriteOff(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (WriteOff, error) {
	r, err := q.GetWriteOff(ctx, sqlcgen.GetWriteOffParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return WriteOff{}, problem.NotFoundError()
	}
	if err != nil {
		return WriteOff{}, fmt.Errorf("read the write-off: %w", err)
	}
	return writeOff(r), nil
}

// insertWriteOff writes a write-off and the event of it, and reads it back.
func insertWriteOff(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, action string, w WriteOff) (WriteOff, error) {
	id, err := newID()
	if err != nil {
		return WriteOff{}, err
	}
	n, err := q.InsertWriteOff(ctx, sqlcgen.InsertWriteOffParams{
		ID: id, BusinessID: businessID, DocumentID: w.DocumentID, AmountCents: w.AmountCents, Reason: w.Reason,
		ReversesID: w.ReversesID, CreatedBy: user,
	})
	if err != nil {
		return WriteOff{}, fmt.Errorf("store the write-off: %w", err)
	}
	if n == 0 {
		return WriteOff{}, alreadyReversed()
	}
	changes := map[string]any{"document_id": w.DocumentID, "amount_cents": w.AmountCents}
	if w.ReversesID != nil {
		changes["reverses_id"] = *w.ReversesID
	}
	err = audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: action, Entity: "write_off", EntityID: id, Changes: changes})
	if err != nil {
		return WriteOff{}, err
	}
	return getWriteOff(ctx, q, businessID, id)
}

// WriteOffInvoice closes the whole open amount of an invoice. seen is the open amount the person
// saw: when it is no longer the open amount, nothing is written.
func (s *Service) WriteOffInvoice(ctx context.Context, businessID, user, documentID uuid.UUID, seen int64, reason string) (WriteOff, error) {
	reason = strings.TrimSpace(reason)
	if err := checkAmount("amount_cents", seen); err != nil {
		return WriteOff{}, err
	}
	if reason == "" {
		return WriteOff{}, problem.Invalid("reason", "required")
	}
	if err := problem.Text("reason", reason, maxText); err != nil {
		return WriteOff{}, err
	}
	var out WriteOff
	err := s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		original, err := originalOf(ctx, q, businessID, documentID)
		if err != nil {
			return err
		}
		if err := lock(ctx, q, businessID, original); err != nil {
			return err
		}
		chain, err := documents(ctx, q, businessID, original)
		if err != nil {
			return err
		}
		sums, err := invoice.SumsOf(ctx, q, businessID, []uuid.UUID{original})
		if err != nil {
			return err
		}
		newest := chain[0]
		now := invoice.Settle(newest.payload.Totals.GrandTotalCents, newest.Cancellation, newest.DueDate, sums[original], s.today())
		if now.OpenCents <= 0 {
			return conflict(problem.Conflict, "The invoice has nothing open")
		}
		if now.OpenCents != seen {
			return conflict(problem.OpenAmountChanged, "The open amount has changed")
		}
		out, err = insertWriteOff(ctx, q, businessID, user, "write_off.recorded",
			WriteOff{DocumentID: original, AmountCents: seen, Reason: reason})
		return err
	})
	return out, err
}

// ReverseWriteOff undoes a write-off, once.
func (s *Service) ReverseWriteOff(ctx context.Context, businessID, user, id uuid.UUID) (WriteOff, error) {
	var out WriteOff
	err := s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		w, err := getWriteOff(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if w.ReversesID != nil {
			return conflict(problem.Conflict, "A reversal cannot be reversed")
		}
		if err := lock(ctx, q, businessID, w.DocumentID); err != nil {
			return err
		}
		out, err = insertWriteOff(ctx, q, businessID, user, "write_off.reversed",
			WriteOff{DocumentID: w.DocumentID, AmountCents: -w.AmountCents, ReversesID: &w.ID})
		return err
	})
	return out, err
}

// WriteOffs returns up to limit write-offs and reversals of an invoice older than before, the
// newest first.
func (s *Service) WriteOffs(ctx context.Context, businessID, user, documentID, before uuid.UUID, limit int32) ([]WriteOff, error) {
	var out []WriteOff
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		original, err := originalOf(ctx, q, businessID, documentID)
		if err != nil {
			return err
		}
		rows, err := q.ListWriteOffs(ctx, sqlcgen.ListWriteOffsParams{BusinessID: businessID, OriginalID: original, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the write-offs: %w", err)
		}
		out = make([]WriteOff, len(rows))
		for i, r := range rows {
			out[i] = writeOff(sqlcgen.GetWriteOffRow(r))
		}
		return nil
	})
	return out, err
}
