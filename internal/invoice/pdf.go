// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// File is a PDF with its name.
type File struct {
	Name    string
	Content []byte
}

// PDF returns the PDF of a document. The one of an issued document is made at the first call and
// stored, and every later call returns the stored bytes. A draft gets a watermark and is not
// stored.
func (s *Service) PDF(ctx context.Context, businessID, actor, id uuid.UUID, allowed tenant.Check) (File, error) {
	var (
		file    File
		payload docpayload.FrozenPayloadV5
		isDraft bool
	)
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := allowed(ctx, q); err != nil {
			return err
		}
		doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: businessID, ID: id, Types: s.Kind.types()})
		if db.IsNoRows(err) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("read the document: %w", err)
		}
		if doc.State == stateDraft {
			isDraft = true
			business, err := q.GetBusiness(ctx, businessID)
			if err != nil {
				return fmt.Errorf("read the business: %w", err)
			}
			payload, err = storedSnapshot(ctx, q, business, sqlcgen.LockDocumentRow(doc), Today(s.Now()))
			file.Name = "draft.pdf"
			return err
		}
		file.Name = numbering.FileName(*doc.DisplayNumber)
		if file.Content, err = stored(ctx, q, businessID, id); err != nil || file.Content != nil {
			return err
		}
		payload, err = readFrozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
		return err
	})
	if err != nil || file.Content != nil {
		return file, err
	}
	content, err := s.render(ctx, businessID, payload, isDraft)
	if err != nil {
		return File{}, err
	}
	if isDraft {
		file.Content = content
		return file, nil
	}
	err = db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		hash := sha256.Sum256(content)
		added, err := q.InsertPDF(ctx, sqlcgen.InsertPDFParams{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, DocumentID: id, Content: content, Sha256: hash[:],
			TemplateVersion: payload.TemplateVersion, TypstVersion: pdf.TypstVersion,
		})
		if err != nil {
			return fmt.Errorf("store the PDF: %w", err)
		}
		if added > 0 {
			name := entity(payload.Type)
			err := audit.Record(ctx, q, audit.Event{Business: businessID, Actor: actor, Action: name + ".pdf_stored", Entity: name, EntityID: id})
			if err != nil {
				return err
			}
		}
		// Another download may have stored its render first: that one is the PDF.
		file.Content, err = stored(ctx, q, businessID, id)
		return err
	})
	return file, err
}

// render makes the PDF of a payload. Call it outside a transaction: it takes a while and needs no row.
func (s *Service) render(ctx context.Context, businessID uuid.UUID, payload docpayload.FrozenPayloadV5, isDraft bool) ([]byte, error) {
	// Only a render needs the logo, and with it the file store.
	var logo []byte
	if hash := payload.Seller.LogoSHA256; hash != "" {
		var err error
		if logo, err = s.Logos.Logo(ctx, businessID, hash); err != nil {
			return nil, err
		}
	}
	content, err := s.Renderer.RenderDocument(ctx, payload, isDraft, logo)
	if err == nil {
		return content, nil
	}
	if !isDraft {
		return nil, unavailable(err)
	}
	var invalid *pdf.InvalidPayloadError
	if errors.As(err, &invalid) {
		return nil, failed(invalid.Details)
	}
	return nil, unavailable(err)
}

// stored reads the PDF of a document and checks it against its hash, or returns nil without one.
func stored(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) ([]byte, error) {
	row, err := q.GetPDF(ctx, sqlcgen.GetPDFParams{BusinessID: business, DocumentID: id})
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the PDF: %w", err)
	}
	sum := sha256.Sum256(row.Content)
	if !bytes.Equal(sum[:], row.Sha256) {
		return nil, errors.New("the stored PDF does not match its hash")
	}
	return row.Content, nil
}
