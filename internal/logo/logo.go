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
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"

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
	MaxSize   = 5 << 20
	MaxSide   = 8192
	MaxPixels = 16_000_000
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

func refused(code, detail string) error {
	e := problem.Invalid("file", detail)
	e.Code = code
	return e
}

// Serialize decoding through print validation, including across businesses.
var processing = make(chan struct{}, 1)

// Scale one axis at a time. Every strip spans the entire axis being
// filtered, so neighboring strips need no overlap. CatmullRom uses
// 32 bytes per destination column per source row. With 32 rows or
// columns each scaler needs at most 8 MiB of scratch space.
func scaleLogo(dst *image.NRGBA, src image.Image) {
	const strip = 32
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	mid := image.NewNRGBA(image.Rect(0, 0, dw, h))
	horizontal := draw.CatmullRom.NewScaler(dw, strip, w, strip)
	for y := 0; y < h; y += strip {
		end := min(y+strip, h)
		horizontal.Scale(mid, image.Rect(0, y, dw, end), src, image.Rect(0, y, w, end), draw.Src, nil)
	}
	vertical := draw.CatmullRom.NewScaler(strip, dh, strip, h)
	for x := 0; x < dw; x += strip {
		end := min(x+strip, dw)
		vertical.Scale(dst, image.Rect(x, 0, end, dh), mid, image.Rect(x, 0, end, h), draw.Src, nil)
	}
}

func resize(src image.Image, format string) ([]byte, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	side := max(w, h)
	scale := func(n int) int { return max(1, (n*2400+side/2)/side) }
	dst := image.NewNRGBA(image.Rect(0, 0, scale(w), scale(h)))
	scaleLogo(dst, src)
	var buf bytes.Buffer
	var err error
	if format == filestore.TypePNG {
		err = png.Encode(&buf, dst)
	} else {
		err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 95})
	}
	if err != nil {
		return nil, fmt.Errorf("encode scaled logo: %w", err)
	}
	return buf.Bytes(), nil
}

// check refuses what is no logo, or one that a document cannot print as PDF/A.
func (s *Service) check(ctx context.Context, content []byte) (string, []byte, error) {
	if len(content) > MaxSize {
		return "", nil, problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
	}
	contentType, ok := filestore.DetectType(content)
	if !ok || (contentType != filestore.TypePNG && contentType != filestore.TypeJPEG) {
		return "", nil, problem.New(http.StatusUnsupportedMediaType, problem.FileTypeNotAllowed, "A logo is a PNG or JPEG image")
	}
	// The size is read before the image is, so a small file cannot claim a huge memory.
	size, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return "", nil, refused(problem.LogoUnreadable, "the image cannot be read")
	}
	if size.Width > MaxSide || size.Height > MaxSide || size.Width < 1 || size.Height < 1 || size.Width > MaxPixels/size.Height {
		return "", nil, refused(problem.LogoTooManyPixels, fmt.Sprintf("at most %d pixels a side and %d in total", MaxSide, MaxPixels))
	}
	select {
	case processing <- struct{}{}:
		defer func() { <-processing }()
	case <-ctx.Done():
		return "", nil, fmt.Errorf("wait to process logo: %w", ctx.Err())
	}
	src, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return "", nil, refused(problem.LogoUnreadable, "the image cannot be read")
	}
	if max(size.Width, size.Height) > 2400 {
		content, err = resize(src, contentType)
		if err != nil {
			return "", nil, err
		}
	}
	if s.Printer == nil {
		return "", nil, problem.New(http.StatusServiceUnavailable, problem.Unavailable, "PDFs cannot be made right now")
	}
	switch err := s.Printer.CheckLogo(ctx, content); {
	case errors.Is(err, pdf.ErrUnavailable) || errors.Is(err, pdf.ErrBusy):
		return "", nil, problem.New(http.StatusServiceUnavailable, problem.Unavailable, "PDFs cannot be made right now")
	case ctx.Err() != nil:
		return "", nil, fmt.Errorf("check the logo: %w", ctx.Err())
	case err != nil:
		return "", nil, refused(problem.LogoNotPrintable, "the image cannot be printed on a document")
	}
	return contentType, content, nil
}

// Set stores the image and makes it the logo of the business.
func (s *Service) Set(ctx context.Context, businessID, user uuid.UUID, name string, content []byte) error {
	if err := s.Vault.Allowed(ctx, businessID, user, business.Owner); err != nil {
		return err
	}
	contentType, content, err := s.check(ctx, content)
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
		if err := business.Allow(businessID, user, business.ReadOnly)(ctx, q); err != nil {
			return err
		}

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
