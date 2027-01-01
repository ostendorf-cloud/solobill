// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	tenant "github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// XRechnung returns the XRechnung of an issued document. It is written at the first export and
// stored, and every later call returns the stored bytes.
func (s *Service) XRechnung(ctx context.Context, businessID, actor, id uuid.UUID, allowed tenant.Check) (File, error) {
	var file File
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
		if doc.State != StateIssued {
			return notIssued()
		}
		payload, err := readFrozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
		if err != nil {
			return err
		}
		if !payload.EInvoice.Has(docpayload.ProfileXRechnung) {
			return problem.New(http.StatusConflict, problem.NotAnEInvoice, "The document was not issued as XRechnung")
		}
		file.Name = strings.TrimSuffix(numbering.FileName(*doc.DisplayNumber), ".pdf") + ".xml"
		if file.Content, err = storedXML(ctx, q, businessID, id); err != nil || file.Content != nil {
			return err
		}
		content, err := einvoice.WriteDocument(payload, docpayload.ProfileXRechnung)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(content)
		added, err := q.InsertDocumentXML(ctx, sqlcgen.InsertDocumentXMLParams{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, DocumentID: id,
			Specification: einvoice.Specification(docpayload.ProfileXRechnung), Content: content, Sha256: hash[:],
		})
		if err != nil {
			return fmt.Errorf("store the XRechnung: %w", err)
		}
		if added > 0 {
			name := entity(payload.Type)
			err := audit.Record(ctx, q, audit.Event{Business: businessID, Actor: actor, Action: name + ".xrechnung_stored", Entity: name, EntityID: id})
			if err != nil {
				return err
			}
		}
		// Another export may have stored its XML first: that one is the XRechnung.
		file.Content, err = storedXML(ctx, q, businessID, id)
		return err
	})
	return file, err
}

// storedXML reads the XRechnung of a document and checks it against its hash, or returns nil
// without one.
func storedXML(ctx context.Context, q *sqlcgen.Queries, business, id uuid.UUID) ([]byte, error) {
	row, err := q.GetDocumentXML(ctx, sqlcgen.GetDocumentXMLParams{BusinessID: business, DocumentID: id})
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the XRechnung: %w", err)
	}
	sum := sha256.Sum256(row.Content)
	if !bytes.Equal(sum[:], row.Sha256) {
		return nil, errors.New("the stored XRechnung does not match its hash")
	}
	return row.Content, nil
}
