// SPDX-License-Identifier: Elastic-2.0

// Package documentmail manages temporary correspondence about issued documents.
package documentmail

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/seal"
	"github.com/ostendorf-cloud/solobill/internal/secret"
	"github.com/ostendorf-cloud/solobill/internal/submission"
)

// Service shares the tenant database and deployment key across mail operations.
type Service struct {
	Pool   *pgxpool.Pool
	Cipher *seal.Cipher
	Now    func() time.Time
	Send   func(context.Context, submission.Relay, submission.Message) (string, string)
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s Service) tx(ctx context.Context, b, u uuid.UUID, role business.Role, fn func(*sqlcgen.Queries) error) error {
	return db.InBusinessTx(ctx, s.Pool, b, func(q *sqlcgen.Queries) error {
		if err := business.Allow(b, u, role)(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

func binding(b, id uuid.UUID) string { return "mail:" + b.String() + ":" + id.String() }

func (s Service) relay(v sqlcgen.MailSetting) (submission.Relay, bool) {
	if s.Cipher == nil || v.ID == uuid.Nil {
		return submission.Relay{}, false
	}
	password, err := s.Cipher.Open(v.SealedPassword, v.KeyID, binding(v.BusinessID, v.ID))
	return submission.Relay{Host: v.Host, Username: v.Username, Sender: v.Sender, Name: v.SenderName, Reply: v.ReplyTo, BCC: v.Bcc, Port: v.Port, Implicit: v.Encryption == "tls", Password: password}, err == nil
}

func single(s string, n int) bool {
	return utf8.RuneCountInString(s) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}

func conflict() error {
	return problem.New(409, problem.Conflict, "Check the relay settings and latest sending history")
}

// Settings reads or replaces the relay without returning its password.
func (s Service) Settings(ctx context.Context, b, u uuid.UUID, in *gen.MailSetup) (gen.MailSettings, error) {
	out := gen.MailSettings{Enabled: s.Cipher != nil, Port: 587, Encryption: "starttls"}
	err := s.tx(ctx, b, u, business.Owner, func(q *sqlcgen.Queries) error {
		if in != nil {
			if s.Cipher == nil {
				return conflict()
			}
			if err := q.LockMail(ctx, b.String()); err != nil {
				return err
			}
		}
		v, err := q.GetMailSettings(ctx, b)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if in != nil {
			v, err = s.save(ctx, q, b, v, *in)
			if err != nil {
				return err
			}
			if err := audit.Record(ctx, q, audit.Event{
				Business: b, Actor: u, Action: "mail_settings.updated",
				Entity: "mail_settings", EntityID: v.ID,
				Changes: map[string]any{"password_replaced": in.Password != nil},
			}); err != nil {
				return err
			}
		}
		if v.ID != uuid.Nil {
			_, ok := s.relay(v)
			out = gen.MailSettings{Enabled: s.Cipher != nil, Configured: ok, Host: v.Host, Port: v.Port, Encryption: gen.MailSettingsEncryption(v.Encryption), Username: v.Username, SenderName: v.SenderName, Sender: v.Sender, ReplyTo: v.ReplyTo, Bcc: v.Bcc}
		}
		return nil
	})
	return out, err
}

func (s Service) save(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, v sqlcgen.MailSetting, in gen.MailSetup) (sqlcgen.MailSetting, error) {
	if in.Host == "" || !single(in.Host, 253) || strings.ContainsAny(in.Host, " /@%") || in.Port < 1 || in.Port > 65535 || in.Encryption != "tls" && in.Encryption != "starttls" || in.Username == "" || !single(in.Username, 254) || !single(in.SenderName, 200) || !submission.Mailbox(in.Sender) || in.ReplyTo != "" && !submission.Mailbox(in.ReplyTo) || in.Bcc != "" && !submission.Mailbox(in.Bcc) {
		return v, problem.Invalid("relay", "Check the host, port, login and addresses")
	}
	_, ok := s.relay(v)
	if in.Password == nil {
		if !ok || in.Host != v.Host || in.Port != v.Port || string(in.Encryption) != v.Encryption || in.Username != v.Username {
			return v, problem.Invalid("password", "Enter the relay password again")
		}
	} else {
		if *in.Password == "" || !single(*in.Password, 512) {
			return v, problem.Invalid("password", "Enter a valid password")
		}
		if v.ID == uuid.Nil {
			v.ID = uuid.Must(uuid.NewV7())
		}
		var err error
		v.SealedPassword, v.KeyID, err = s.Cipher.Seal(secret.String(*in.Password), binding(b, v.ID))
		if err != nil {
			return v, conflict()
		}
	}
	return q.SaveMailSettings(ctx, sqlcgen.SaveMailSettingsParams{ID: v.ID, BusinessID: b, Host: in.Host, Port: in.Port, Encryption: string(in.Encryption), Username: in.Username, Sender: in.Sender, SenderName: in.SenderName, ReplyTo: in.ReplyTo, Bcc: in.Bcc, SealedPassword: v.SealedPassword, KeyID: v.KeyID})
}

// Test sends a fixed message to the saved sender.
func (s Service) Test(ctx context.Context, b, u uuid.UUID) (gen.MailResult, error) {
	var r submission.Relay
	err := s.tx(ctx, b, u, business.Owner, func(q *sqlcgen.Queries) error {
		v, err := q.GetMailSettings(ctx, b)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		var ok bool
		r, ok = s.relay(v)
		if !ok {
			return conflict()
		}
		return nil
	})
	if err != nil {
		return gen.MailResult{}, err
	}
	r.BCC = ""
	const text = "Solobill SMTP test"
	state, failure := s.Send(ctx, r, submission.Message{To: r.Sender, Subject: text, Body: text})
	return gen.MailResult{State: gen.MailResultState(state), Failure: gen.MailResultFailure(failure)}, nil
}
