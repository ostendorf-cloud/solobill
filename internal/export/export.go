// SPDX-License-Identifier: Elastic-2.0

// Package export writes all data and files of a business as a ZIP for a tax audit (Z3): one CSV
// per table and two flat ones, an index.xml after the description standard for data handover, the
// stored files, the issued documents, the closes of the years and the SHA-256 sums of everything.
package export

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	_ "embed" // The text that explains the archive.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

//go:embed LIESMICH.txt
var readme []byte

// Service writes exports.
type Service struct {
	Pool  *pgxpool.Pool
	Vault *vault.Vault
	Now   func() time.Time
	// running holds the businesses with an export of this process.
	running sync.Map
}

// blob is a file of the archive that is read after the tables, one at a time. What it names never
// changes, so no transaction stays open while a slow client downloads.
type blob struct {
	path string
	// sum is the hash the database holds of the content.
	sum  []byte
	read func(ctx context.Context) ([]byte, error)
}

// Archive is one export, ready to be written.
type Archive struct {
	// Name is the file name of the download.
	Name string
	// files hold what is in memory: the CSV files, index.xml and the rest.
	files []memory
	blobs []blob
	at    time.Time
	done  func()
}

type memory struct {
	path    string
	content []byte
}

// Close lets the next export of the business start.
func (a *Archive) Close() { a.done() }

// Begin checks the role and the file store, records the export and reads all tables in one
// snapshot. The caller writes the archive and closes it.
func (s *Service) Begin(ctx context.Context, businessID, user uuid.UUID) (*Archive, error) {
	check := business.Allow(businessID, user, business.ReadOnly)
	if err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error { return check(ctx, q) }); err != nil {
		return nil, err
	}
	if _, running := s.running.LoadOrStore(businessID, true); running {
		return nil, problem.New(http.StatusConflict, problem.Conflict, "An export of this business is running")
	}
	release := func() { s.running.Delete(businessID) }
	a, err := s.begin(ctx, businessID, user)
	if err != nil {
		release()
		return nil, err
	}
	a.done = release
	return a, nil
}

func (s *Service) begin(ctx context.Context, businessID, user uuid.UUID) (*Archive, error) {
	// Before the first byte: an archive without its files would be incomplete.
	if err := s.Vault.Ready(ctx); err != nil {
		return nil, err
	}
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		return audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: "export.started", Entity: "business", EntityID: businessID})
	})
	if err != nil {
		return nil, err
	}
	now := s.Now()
	a := &Archive{Name: "solobill-export-" + invoice.Today(now).Format(time.DateOnly) + ".zip", at: now}
	err = db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		return s.collect(ctx, q, businessID, a)
	}, db.Snapshot())
	if err != nil {
		return nil, fmt.Errorf("read the tables: %w", err)
	}
	return a, nil
}

// Write streams the ZIP. next runs before each file, so the caller can extend its deadline. A file
// that is missing or changed ends the export with an error before the ZIP has its directory, so the
// archive is visibly broken and never silently incomplete.
func (a *Archive) Write(ctx context.Context, w io.Writer, next func()) error {
	z := zip.NewWriter(w)
	var sums strings.Builder
	add := func(path string, content []byte) error {
		f, err := z.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Deflate, Modified: a.at})
		if err == nil {
			_, err = f.Write(content)
		}
		if err == nil {
			err = z.Flush()
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		sum := sha256.Sum256(content)
		sums.WriteString(hex.EncodeToString(sum[:]) + "  " + path + "\n")
		return nil
	}
	for _, m := range a.files {
		next()
		if err := add(m.path, m.content); err != nil {
			return err
		}
	}
	for _, b := range a.blobs {
		next()
		content, err := b.read(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", b.path, err)
		}
		sum := sha256.Sum256(content)
		if hex.EncodeToString(sum[:]) != hex.EncodeToString(b.sum) {
			return fmt.Errorf("read %s: %w", b.path, vault.ErrChanged)
		}
		if err := add(b.path, content); err != nil {
			return err
		}
	}
	next()
	f, err := z.CreateHeader(&zip.FileHeader{Name: "SHA256SUMS", Method: zip.Deflate, Modified: a.at})
	if err == nil {
		_, err = io.WriteString(f, sums.String())
	}
	if err = errors.Join(err, z.Close()); err != nil {
		return fmt.Errorf("finish the archive: %w", err)
	}
	return nil
}

// extensions are the file name endings of the stored files.
var extensions = map[string]string{filestore.TypePDF: ".pdf", filestore.TypeJPEG: ".jpg", filestore.TypePNG: ".png", filestore.TypeXML: ".xml"}

// filePath is where a stored file lies in the archive. The name a person gave it is in files.csv.
func filePath(id uuid.UUID, contentType string) string {
	return "files/" + id.String() + extensions[contentType]
}
