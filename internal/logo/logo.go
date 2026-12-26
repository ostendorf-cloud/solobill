// SPDX-License-Identifier: Elastic-2.0

// Package logo holds the rules of the logo of a business: an image that the documents print.
package logo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"

	// The formats a logo may have.
	_ "image/jpeg"
	_ "image/png"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// The limits of a logo. The pixels bound the memory of the decoder and of Typst.
const (
	MaxSize   = 512 << 10
	MaxSide   = 4096
	MaxPixels = 2048 * 2048
)

// Printer renders a sample document with a logo. An error that is not ErrUnavailable or ErrBusy of
// internal/pdf means that the logo cannot be printed.
type Printer interface {
	CheckLogo(ctx context.Context, logo []byte) error
}

// Service works on the logos of the businesses.
type Service struct {
	Vault   *vault.Vault
	Printer Printer
}

func refused(detail string) error { return problem.Invalid("file", detail) }

// check refuses what is no logo, or one that a document cannot print as PDF/A.
func (s *Service) check(ctx context.Context, content []byte) (string, error) {
	if len(content) > MaxSize {
		return "", problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
	}
	contentType, ok := filestore.DetectType(content)
	if !ok || (contentType != filestore.TypePNG && contentType != filestore.TypeJPEG) {
		return "", problem.New(http.StatusUnsupportedMediaType, problem.FileTypeNotAllowed, "A logo is a PNG or JPEG image")
	}
	// The size is read before the image is, so a small file cannot claim a huge memory.
	size, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return "", refused("the image cannot be read")
	}
	if size.Width > MaxSide || size.Height > MaxSide || size.Width*size.Height > MaxPixels {
		return "", refused(fmt.Sprintf("at most %d pixels a side and %d in total", MaxSide, MaxPixels))
	}
	if _, _, err := image.Decode(bytes.NewReader(content)); err != nil {
		return "", refused("the image cannot be read")
	}
	switch err := s.Printer.CheckLogo(ctx, content); {
	case errors.Is(err, pdf.ErrUnavailable) || errors.Is(err, pdf.ErrBusy):
		return "", problem.New(http.StatusServiceUnavailable, problem.Unavailable, "PDFs cannot be made right now")
	case ctx.Err() != nil:
		return "", fmt.Errorf("check the logo: %w", ctx.Err())
	case err != nil:
		return "", refused("the image cannot be printed on a document")
	}
	return contentType, nil
}

// Set stores the image and makes it the logo of the business.
func (s *Service) Set(ctx context.Context, businessID, user uuid.UUID, name string, content []byte) error {
	if err := s.Vault.Allowed(ctx, businessID, user, business.Owner); err != nil {
		return err
	}
	contentType, err := s.check(ctx, content)
	if err != nil {
		return err
	}
	_, err = s.Vault.Add(ctx, businessID, user, business.Owner,
		vault.Upload{Purpose: vault.PurposeLogo, Name: name, ContentType: contentType, Content: content},
		func(q *sqlcgen.Queries, f vault.File) error {
			if err := q.SetLogo(ctx, sqlcgen.SetLogoParams{ID: businessID, LogoFileID: &f.ID}); err != nil {
				return fmt.Errorf("set the logo: %w", err)
			}
			return record(ctx, q, businessID, user, "business.logo_set", map[string]any{"logo_file_id": f.ID})
		})
	return err
}

func record(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: action, Entity: "business", EntityID: businessID, Changes: changes,
	})
}

// Remove takes the logo off the documents to come. The file stays.
func (s *Service) Remove(ctx context.Context, businessID, user uuid.UUID) error {
	if err := s.Vault.Allowed(ctx, businessID, user, business.Owner); err != nil {
		return err
	}
	check := business.Allow(businessID, user, business.Owner)
	return db.InBusinessTx(ctx, s.Vault.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		b, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		if b.LogoFileID == nil {
			return nil
		}
		if err := q.SetLogo(ctx, sqlcgen.SetLogoParams{ID: businessID}); err != nil {
			return fmt.Errorf("remove the logo: %w", err)
		}
		return record(ctx, q, businessID, user, "business.logo_removed", nil)
	})
}

// Get reads the logo of the business with its bytes.
func (s *Service) Get(ctx context.Context, businessID, user uuid.UUID) (vault.File, []byte, error) {
	var f vault.File
	if err := s.Vault.Allowed(ctx, businessID, user, business.ReadOnly); err != nil {
		return f, nil, err
	}
	err := db.InBusinessTx(ctx, s.Vault.Pool, businessID, func(q *sqlcgen.Queries) error {
		b, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		if b.LogoFileID == nil {
			return problem.NotFoundError()
		}
		r, err := q.GetFile(ctx, sqlcgen.GetFileParams{BusinessID: businessID, ID: *b.LogoFileID})
		if err != nil {
			return fmt.Errorf("read the logo: %w", err)
		}
		f = vault.FromRow(r)
		return nil
	})
	if err != nil {
		return f, nil, err
	}
	content, err := s.Vault.Read(ctx, f)
	return f, content, err
}
