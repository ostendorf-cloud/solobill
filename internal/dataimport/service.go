// SPDX-License-Identifier: Elastic-2.0

// Package dataimport brings the books of earlier years into solobill from one ZIP with CSV tables
// and the original files. A check applies every row in a transaction and rolls it back. An import
// runs the same code and keeps it, or writes nothing.
package dataimport

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// Service works on the imports of the businesses.
type Service struct {
	Pool   *pgxpool.Pool
	Vault  *vault.Vault
	Books  *bookkeeping.Service
	Assets *asset.Service
	Years  *euer.Service
	Logger *slog.Logger
	Now    func() time.Time

	// running lets one check or import run at a time in this process.
	running   sync.Mutex
	admission sync.Mutex
	active    map[uuid.UUID]bool
}

// Import is one import that was carried out.
type Import struct {
	ID           uuid.UUID
	Name         string
	Added, Known int32
	CreatedAt    time.Time
	CreatedBy    string
}

// Allowed refuses a person who may not check and import. The server asks before it reads the body.
func (s *Service) Allowed(ctx context.Context, businessID, user uuid.UUID) error {
	check := business.Allow(businessID, user, business.Owner)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error { return check(ctx, q) })
}

// Upload reserves capacity for one request by an authorized owner.
type Upload struct {
	service          *Service
	businessID, user uuid.UUID
}

// Reserve holds one of two slots through cleanup, including any PDF conversion.
func (s *Service) Reserve(ctx context.Context, businessID, user uuid.UUID) (*Upload, error) {
	if err := s.Allowed(ctx, businessID, user); err != nil {
		return nil, err
	}
	s.admission.Lock()
	defer s.admission.Unlock()
	if s.active[user] || len(s.active) >= 2 {
		return nil, busy()
	}
	if s.active == nil {
		s.active = make(map[uuid.UUID]bool)
	}
	s.active[user] = true
	return &Upload{s, businessID, user}, nil
}

// Release returns the slot after all temporary files have been removed.
func (u *Upload) Release() {
	s := u.service
	s.admission.Lock()
	defer s.admission.Unlock()
	delete(s.active, u.user)
}

func busy() error {
	return problem.New(http.StatusServiceUnavailable, problem.Unavailable, "Another import is running")
}

func (s *Service) start(ctx context.Context, upload io.Reader) (*archive, func(), error) {
	a, err := stage(upload)
	if err != nil {
		return nil, nil, err
	}
	if err = ctx.Err(); err != nil {
		a.close()
		return nil, nil, err
	}
	if !s.running.TryLock() {
		a.close()
		return nil, nil, busy()
	}
	if err = a.inspect(); err != nil {
		a.close()
		s.running.Unlock()
		return nil, nil, err
	}
	return a, func() { a.close(); s.running.Unlock() }, nil
}

// errDryRun rolls back the transaction of a run that must not stay.
var errDryRun = errors.New("the run is rolled back")

// runner reads the archive and returns a run of it, with its report.
func (s *Service) runner(businessID, user uuid.UUID, a *archive) (*run, error) {
	report := &Report{}
	b, err := parse(a, report)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	return &run{
		s: s, businessID: businessID, user: user, archive: a, batch: b, report: report, now: now, today: invoice.Today(now),
		receipts: map[[sha256.Size]byte]*storedReceipt{},
	}, nil
}

// execute applies the run in one transaction. keep decides after it whether the transaction
// stays.
func (s *Service) execute(ctx context.Context, r *run, keep func() error) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("make an id: %w", err)
	}
	r.ctx, r.importID = ctx, id
	check := business.Allow(r.businessID, r.user, business.Owner)
	return db.InBusinessTx(ctx, s.Pool, r.businessID, func(q *sqlcgen.Queries) error {
		r.q = q
		if _, err := q.LockBusiness(ctx, r.businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		if err := check(ctx, q); err != nil {
			return err
		}
		if err := r.apply(); err != nil {
			return err
		}
		for _, name := range r.archive.names {
			if e := r.archive.files[name]; !e.used {
				r.report.add(Problem{Severity: SeverityWarning, Column: "file", Code: FileUnused, Detail: name})
			}
		}
		return keep()
	})
}

func (r *run) result() Report {
	out := *r.report
	out.Tables = make([]TableReport, len(Tables))
	for i, t := range Tables {
		out.Tables[i] = *r.tables[t.Name]
	}
	out.Problems = slices.Clone(out.Problems)
	return out
}

// Check reads the archive and applies every row, returns all problems and stores nothing, neither
// in the database nor in the file store.
func (s *Service) Check(ctx context.Context, businessID, user uuid.UUID, upload io.Reader) (Report, error) {
	u, err := s.Reserve(ctx, businessID, user)
	if err != nil {
		return Report{}, err
	}
	defer u.Release()
	return u.Check(ctx, upload)
}

// Check runs a dry run under the existing reservation.
func (u *Upload) Check(ctx context.Context, upload io.Reader) (Report, error) {
	s, businessID, user := u.service, u.businessID, u.user
	a, done, err := s.start(ctx, upload)
	if err != nil {
		return Report{}, err
	}
	defer done()
	r, err := s.runner(businessID, user, a)
	if err != nil {
		return Report{}, err
	}
	if err := s.execute(ctx, r, func() error { return errDryRun }); !errors.Is(err, errDryRun) {
		return Report{}, err
	}
	return r.result(), nil
}

func refused() error {
	return problem.New(http.StatusConflict, problem.ImportRefused, "The import has errors")
}

func nothingNew() error {
	return problem.New(http.StatusConflict, problem.AlreadyImported, "Everything of this file is imported already")
}

// verdict is why a run cannot be kept, nil when it can.
func (r *run) verdict() error {
	switch {
	case r.report.Errors() > 0:
		return refused()
	case r.added == 0:
		return nothingNew()
	default:
		return nil
	}
}

// Import checks the archive again. With one error it writes nothing. Else it uploads the receipts
// of the new expenses and then writes everything in one transaction.
func (s *Service) Import(ctx context.Context, businessID, user uuid.UUID, name string, upload io.Reader) (Import, error) {
	u, err := s.Reserve(ctx, businessID, user)
	if err != nil {
		return Import{}, err
	}
	defer u.Release()
	return u.Import(ctx, name, upload)
}

// Import checks and commits under the existing reservation.
func (u *Upload) Import(ctx context.Context, name string, upload io.Reader) (Import, error) {
	s, businessID, user := u.service, u.businessID, u.user
	a, done, err := s.start(ctx, upload)
	if err != nil {
		return Import{}, err
	}
	defer done()
	// A connection that breaks must not leave the question open whether the import is there.
	ctx = context.WithoutCancel(ctx)

	dry, err := s.runner(businessID, user, a)
	if err != nil {
		return Import{}, err
	}
	err = s.execute(ctx, dry, func() error { return cmpErr(dry.verdict(), errDryRun) })
	if !errors.Is(err, errDryRun) {
		return Import{}, err
	}

	keys, err := s.upload(ctx, dry.receipts)
	if err != nil {
		return Import{}, err
	}
	out := Import{Name: vault.CleanName(name)}
	err = s.commit(ctx, businessID, user, a, dry.receipts, &out)
	if err != nil {
		// The store cannot take an upload back.
		for _, key := range keys {
			s.Logger.WarnContext(ctx, "an object without a row stays in the file store", "object_key", key)
		}
		return Import{}, err
	}
	return out, nil
}

func cmpErr(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

// upload stores the objects of the receipts and returns their keys.
func (s *Service) upload(ctx context.Context, receipts map[[sha256.Size]byte]*storedReceipt) ([]string, error) {
	if len(receipts) == 0 {
		return nil, nil
	}
	if err := s.Vault.Ready(ctx); err != nil {
		return nil, err
	}
	keys := []string{}
	for _, f := range receipts {
		content, err := f.entry.read(f.entry.size)
		if err == nil {
			f.file, err = s.Vault.Store(ctx, f.file, content)
		}
		if err != nil {
			for _, key := range keys {
				s.Logger.WarnContext(ctx, "an object without a row stays in the file store", "object_key", key)
			}
			return nil, err
		}
		f.inserted = false
		keys = append(keys, f.file.Key)
	}
	return keys, nil
}

// commit writes everything in one transaction.
func (s *Service) commit(ctx context.Context, businessID, user uuid.UUID, a *archive,
	receipts map[[sha256.Size]byte]*storedReceipt, out *Import,
) error {
	r, err := s.runner(businessID, user, a)
	if err != nil {
		return err
	}
	r.commit, r.receipts = true, receipts
	return s.execute(ctx, r, func() error {
		if err := r.verdict(); err != nil {
			return err
		}
		out.ID, out.Added, out.Known = r.importID, int32(r.added), int32(r.again) //nolint:gosec // A few thousand rows.
		created, err := r.q.InsertDataImport(ctx, sqlcgen.InsertDataImportParams{
			ID: out.ID, BusinessID: businessID, OriginalName: out.Name, ContentSha256: a.sum,
			AddedCount: out.Added, KnownCount: out.Known, CreatedBy: user,
		})
		if err != nil {
			return fmt.Errorf("store the import: %w", err)
		}
		out.CreatedAt = created
		member, err := r.q.GetMember(ctx, sqlcgen.GetMemberParams{BusinessID: businessID, UserID: user})
		if err != nil {
			return fmt.Errorf("read the member: %w", err)
		}
		out.CreatedBy = cmp.Or(member.Name, member.Email)
		return audit.Record(ctx, r.q, audit.Event{
			Business: businessID, Actor: user, Action: "data_import.completed", Entity: "data_import", EntityID: out.ID,
			Changes: map[string]any{"added": out.Added, "known": out.Known},
		})
	})
}

// List returns up to limit imports older than before, the newest first.
func (s *Service) List(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Import, error) {
	var out []Import
	check := business.Allow(businessID, user, business.ReadOnly)
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		rows, err := q.ListDataImports(ctx, sqlcgen.ListDataImportsParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the imports: %w", err)
		}
		out = make([]Import, len(rows))
		for i, row := range rows {
			out[i] = Import{
				ID: row.ID, Name: row.OriginalName, Added: row.AddedCount, Known: row.KnownCount,
				CreatedAt: row.CreatedAt, CreatedBy: row.CreatedByName,
			}
		}
		return nil
	})
	return out, err
}
