// SPDX-License-Identifier: Elastic-2.0

package documentmail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/submission"
)

const retention = 90 * 24 * time.Hour

// Document identifies the issued record and the service that provides its PDF.
type Document struct {
	Business, Actor, ID uuid.UUID
	Kind                string
	PDF                 *invoice.Service
}

func (d Document) read(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.MailDocumentRow, error) {
	types := []string{docpayload.TypeInvoice, docpayload.TypeCorrection}
	if d.Kind == "quote" {
		types = []string{docpayload.TypeOffer}
	}
	v, err := q.MailDocument(ctx, sqlcgen.MailDocumentParams{BusinessID: d.Business, ID: d.ID, Types: types})
	if db.IsNoRows(err) {
		return v, problem.NotFoundError()
	}
	return v, err
}

// Preview combines frozen values with the current customer address.
func (s Service) Preview(ctx context.Context, d Document) (gen.MailPreview, error) {
	var out gen.MailPreview
	err := s.tx(ctx, d.Business, d.Actor, business.Member, func(q *sqlcgen.Queries) error {
		doc, err := d.read(ctx, q)
		if err != nil {
			return err
		}
		p, err := invoice.Frozen(doc.FrozenPayload, doc.FrozenPayloadSha256)
		if err != nil {
			return err
		}
		t, err := load(ctx, q, d.Business, d.Kind, p.Language)
		if err != nil {
			return err
		}
		rendered, err := render(t, d.Kind, p)
		if err != nil {
			return err
		}
		settings, err := q.GetMailSettings(ctx, d.Business)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		_, ok := s.relay(settings)
		out = gen.MailPreview{Recipient: doc.Email, Subject: rendered.Subject, Body: rendered.Body, Attachment: numbering.FileName(p.Number), Bcc: settings.Bcc, Configured: ok}
		return nil
	})
	return out, err
}

func attempt(v sqlcgen.MailAttempt, now time.Time) gen.MailAttempt {
	out := gen.MailAttempt{Id: v.ID, ActorId: v.ActorID, Subject: v.Subject, Body: v.Body, Recipient: v.Recipient, Bcc: v.Bcc, CreatedAt: v.CreatedAt.UTC(), ExpiresAt: v.CreatedAt.UTC().Add(retention), State: gen.MailAttemptState(v.State)}
	if v.CompletedAt != nil {
		t := v.CompletedAt.UTC()
		out.CompletedAt = &t
	}
	if v.Failure != nil {
		out.Failure = gen.MailAttemptFailure(*v.Failure)
	}
	if v.State == "sending" && !v.Deadline.After(now) {
		out.State = "unknown"
	}
	return out
}

func (d Document) rows(ctx context.Context, q *sqlcgen.Queries, now time.Time, n int32, cursor uuid.UUID) ([]sqlcgen.MailAttempt, error) {
	params := sqlcgen.MailHistoryParams{BusinessID: d.Business, DocumentID: d.ID, Cutoff: now.Add(-retention), BeforeTime: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), MaxRows: n}
	if cursor != uuid.Nil {
		v, err := q.GetMailAttempt(ctx, sqlcgen.GetMailAttemptParams{BusinessID: d.Business, ID: cursor})
		if err != nil || v.DocumentID != d.ID {
			return nil, problem.Invalid("cursor", "Invalid history cursor")
		}
		params.BeforeTime, params.BeforeID = v.CreatedAt, v.ID
	}
	return q.MailHistory(ctx, params)
}

// History lists unexpired attempts from newest to oldest.
func (s Service) History(ctx context.Context, d Document, p page.Request) (gen.MailHistory, error) {
	out := gen.MailHistory{Items: []gen.MailAttempt{}}
	err := s.tx(ctx, d.Business, d.Actor, business.Member, func(q *sqlcgen.Queries) error {
		if _, err := d.read(ctx, q); err != nil {
			return err
		}
		now := s.now()
		rows, err := d.rows(ctx, q, now, p.Rows(), p.Cursor)
		if err != nil {
			return err
		}
		for _, v := range rows {
			out.Items = append(out.Items, attempt(v, now))
		}
		out.Items, out.NextCursor = page.Cut(p, out.Items, func(v gen.MailAttempt) uuid.UUID { return v.Id })
		return nil
	})
	return out, err
}

func same(a, b *uuid.UUID) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func validateLatest(rows []sqlcgen.MailAttempt, in gen.MailSubmission, now time.Time) error {
	if len(rows) == 0 {
		if in.ExpectedLatestId != nil {
			return conflict()
		}
		return nil
	}
	last := attempt(rows[0], now)
	if !same(&last.Id, in.ExpectedLatestId) || last.State == "sending" || last.State != "failed" && !in.ConfirmCopy {
		return conflict()
	}
	return nil
}

// Submit commits a claim before opening a connection to the relay.
func (s Service) Submit(ctx context.Context, d Document, in gen.MailSubmission) (gen.MailAttempt, error) {
	var row sqlcgen.MailAttempt
	var relay submission.Relay
	claimed := false
	err := s.tx(ctx, d.Business, d.Actor, business.Member, func(q *sqlcgen.Queries) error {
		if _, err := d.read(ctx, q); err != nil {
			return err
		}
		if err := q.LockMail(ctx, d.ID.String()); err != nil {
			return err
		}
		now := s.now()
		var err error
		row, err = q.GetMailAttempt(ctx, sqlcgen.GetMailAttemptParams{BusinessID: d.Business, ID: in.Id})
		if err == nil {
			if row.ActorID != d.Actor || row.DocumentID != d.ID || row.Subject != in.Subject || row.Body != in.Body || row.Recipient != in.Recipient || row.ConfirmCopy != in.ConfirmCopy || !same(row.ExpectedLatestID, in.ExpectedLatestId) || !row.CreatedAt.After(now.Add(-retention)) {
				return conflict()
			}
			return nil
		}
		if !db.IsNoRows(err) {
			return err
		}
		// Reserve the full permitted clock lead so a deleted claim can never be recreated.
		const skew = 5 * time.Minute
		sec, nsec := in.Id.Time().UnixTime()
		issued := time.Unix(sec, nsec)
		if in.Id.Version() != 7 || in.Id.Variant() != uuid.RFC4122 || !issued.After(now.Add(-retention+skew)) || issued.After(now.Add(skew)) || !valid(in.Subject, in.Body) || !submission.Mailbox(in.Recipient) {
			return problem.Invalid("message", "Check the attempt ID, recipient and message")
		}
		rows, err := d.rows(ctx, q, now, 1, uuid.Nil)
		if err != nil {
			return err
		}
		if err = validateLatest(rows, in, now); err != nil {
			return err
		}
		settings, err := q.GetMailSettings(ctx, d.Business)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		var ok bool
		relay, ok = s.relay(settings)
		if !ok {
			return conflict()
		}
		if len(rows) > 0 && !now.Truncate(time.Microsecond).After(rows[0].CreatedAt) {
			now = rows[0].CreatedAt.Add(time.Microsecond)
		}
		row, err = q.SaveMailAttempt(ctx, sqlcgen.SaveMailAttemptParams{BusinessID: d.Business, ID: in.Id, ActorID: d.Actor, DocumentID: d.ID, ExpectedLatestID: in.ExpectedLatestId, ConfirmCopy: in.ConfirmCopy, Subject: in.Subject, Body: in.Body, Recipient: in.Recipient, Bcc: relay.BCC, State: "sending", CreatedAt: now, Deadline: now.Add(time.Minute)})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return conflict()
		}
		claimed = err == nil
		return err
	})
	if err != nil || !claimed {
		return attempt(row, s.now()), err
	}
	// A disconnected browser can replay the ID. Finish this bounded handoff independently.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 50*time.Second)
	defer cancel()
	file, err := d.PDF.PDF(work, d.Business, d.Actor, d.ID, business.Allow(d.Business, d.Actor, business.Member))
	state, failure := "failed", "attachment"
	if err == nil && s.now().Before(row.Deadline) {
		state, failure = s.Send(work, relay, submission.Message{To: row.Recipient, Subject: row.Subject, Body: row.Body, Filename: file.Name, PDF: file.Content})
	}
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	now := s.now()
	params := sqlcgen.FinishMailParams{BusinessID: d.Business, ID: row.ID, State: state, Finished: &now}
	if failure != "" {
		params.Failure = &failure
	}
	err = db.InBusinessTx(finish, s.Pool, d.Business, func(q *sqlcgen.Queries) error {
		if _, e := q.LockBusiness(finish, d.Business); db.IsNoRows(e) {
			return nil
		} else if e != nil {
			return fmt.Errorf("lock the business: %w", e)
		}
		var e error
		row, e = q.FinishMail(finish, params)
		return e
	})
	return attempt(row, now), err
}

// Cleanup removes a bounded batch per business, including inactive ones.
func (s Service) Cleanup(ctx context.Context) error {
	var after uuid.UUID
	for {
		ids, err := sqlcgen.New(s.Pool).MailCleanupBusinesses(ctx, after)
		if err != nil {
			return err
		}
		for _, b := range ids {
			err = db.InBusinessTx(ctx, s.Pool, b, func(q *sqlcgen.Queries) error {
				return q.DeleteExpiredMail(ctx, sqlcgen.DeleteExpiredMailParams{BusinessID: b, Cutoff: s.now().Add(-retention)})
			})
			if err != nil {
				return err
			}
			after = b
		}
		if len(ids) < 100 {
			return nil
		}
	}
}
