// SPDX-License-Identifier: Elastic-2.0

// Package receipt holds the rules of the receipts of bookings: a file that is uploaded once and
// kept as it came.
package receipt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// MaxSize is the size of the largest receipt.
const MaxSize = filestore.MaxSize

// Receipt is a file that may be the receipt of expenses or other income.
type Receipt struct {
	vault.File
	// Booked is set while an active booking uses the receipt.
	Booked bool
}

// Service works on receipts.
type Service struct {
	Vault *vault.Vault
	// EInvoices reads what a receipt holds.
	EInvoices *einvoice.Reader
}

// EInvoice reads the e-invoice that a receipt holds. It is read again at each call: the file is
// the record, and nothing read from it is stored. The proposal follows the VAT regime of the
// business at the end of the service period, as the booking does, and at today without one.
func (s *Service) EInvoice(ctx context.Context, businessID, user, id uuid.UUID, today time.Time) (einvoice.Received, error) {
	_, content, err := s.Content(ctx, businessID, user, id)
	if err != nil {
		return einvoice.Received{}, err
	}
	received, err := s.EInvoices.Read(ctx, content)
	if errors.Is(err, einvoice.ErrBusy) {
		return einvoice.Received{}, problem.New(http.StatusServiceUnavailable, problem.Unavailable, "Files cannot be read right now")
	}
	if err != nil {
		return einvoice.Received{}, err
	}
	if received.Invoice == nil {
		return received, nil
	}
	day := today
	if end := received.Invoice.ServiceTo; end != nil {
		day = *end
	}
	var regime string
	err = db.InBusinessTx(ctx, s.Vault.Pool, businessID, func(q *sqlcgen.Queries) error {
		var err error
		regime, err = q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: businessID, Day: day})
		if db.IsNoRows(err) {
			return nil
		}
		return err
	})
	if err != nil {
		return einvoice.Received{}, fmt.Errorf("read the VAT regime: %w", err)
	}
	if regime == docpayload.RegimeKleinunternehmer {
		return received.ForSmallBusiness(), nil
	}
	return received, nil
}

// TooLarge is the answer for a receipt above MaxSize.
func TooLarge() error {
	return problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
}

// Upload stores a receipt as it came.
func (s *Service) Upload(ctx context.Context, businessID, user uuid.UUID, name string, content []byte) (Receipt, error) {
	if err := s.Vault.Allowed(ctx, businessID, user, business.Member); err != nil {
		return Receipt{}, err
	}
	if len(content) == 0 {
		return Receipt{}, problem.Invalid("file", "empty")
	}
	if len(content) > MaxSize {
		return Receipt{}, TooLarge()
	}
	contentType, ok := filestore.DetectType(content)
	if !ok {
		return Receipt{}, problem.New(http.StatusUnsupportedMediaType, problem.FileTypeNotAllowed, "A receipt is a PDF, JPEG, PNG or XML file")
	}
	f, err := s.Vault.Add(ctx, businessID, user, business.Member,
		vault.Upload{Purpose: vault.PurposeReceipt, Name: name, ContentType: contentType, Content: content},
		func(q *sqlcgen.Queries, f vault.File) error {
			return audit.Record(ctx, q, audit.Event{
				Business: businessID, Actor: user, Action: "receipt.uploaded", Entity: "receipt", EntityID: f.ID,
				Changes: map[string]any{"size_bytes": f.Size, "content_type": f.ContentType, "lock": f.Lock},
			})
		})
	return Receipt{File: f}, err
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	if err := s.Vault.Allowed(ctx, businessID, user, business.ReadOnly); err != nil {
		return err
	}
	return db.InBusinessTx(ctx, s.Vault.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := business.Allow(businessID, user, business.ReadOnly)(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// List returns up to limit receipts older than before, the newest first. booked narrows the list to
// the booked ones or the others, and nil lists all.
func (s *Service) List(ctx context.Context, businessID, user, before uuid.UUID, booked *bool, limit int32) ([]Receipt, error) {
	var out []Receipt
	err := s.tx(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		rows, err := q.ListReceipts(ctx, sqlcgen.ListReceiptsParams{BusinessID: businessID, Before: before, Booked: booked, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the receipts: %w", err)
		}
		out = make([]Receipt, len(rows))
		for i, r := range rows {
			out[i] = Receipt{Booked: r.Booked, File: vault.FromRow(sqlcgen.GetFileRow{
				ID: r.ID, Purpose: r.Purpose, ObjectKey: r.ObjectKey, ObjectVersion: r.ObjectVersion, Sha256: r.Sha256,
				SizeBytes: r.SizeBytes, ContentType: r.ContentType, OriginalName: r.OriginalName, LockMode: r.LockMode,
				RetainUntil: r.RetainUntil, CreatedAt: r.CreatedAt,
			})}
		}
		return nil
	})
	return out, err
}

// Get reads a receipt.
func (s *Service) Get(ctx context.Context, businessID, user, id uuid.UUID) (Receipt, error) {
	var out Receipt
	err := s.tx(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		r, err := q.GetFile(ctx, sqlcgen.GetFileParams{BusinessID: businessID, ID: id})
		if db.IsNoRows(err) || (err == nil && r.Purpose != vault.PurposeReceipt) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("read the receipt: %w", err)
		}
		out.File = vault.FromRow(r)
		out.Booked, err = q.ReceiptBooked(ctx, sqlcgen.ReceiptBookedParams{BusinessID: businessID, ReceiptID: id})
		if err != nil {
			return fmt.Errorf("read whether the receipt is booked: %w", err)
		}
		return nil
	})
	return out, err
}

// Content reads a receipt with its bytes, which are checked against the row before the first one
// leaves.
func (s *Service) Content(ctx context.Context, businessID, user, id uuid.UUID) (Receipt, []byte, error) {
	r, err := s.Get(ctx, businessID, user, id)
	if err != nil {
		return Receipt{}, nil, err
	}
	content, err := s.Vault.Read(ctx, r.File)
	return r, content, err
}
