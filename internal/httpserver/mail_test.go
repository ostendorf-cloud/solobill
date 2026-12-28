// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/documentmail"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/seal"
	"github.com/ostendorf-cloud/solobill/internal/submission"
)

func TestDocumentMail(t *testing.T) {
	cipher, err := seal.New(bytes.Repeat([]byte{7}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	var pdf []byte
	f := newFixture(t, func(o *httpserver.Options) {
		o.Mail = &documentmail.Service{Pool: o.Pool, Now: o.Now, Cipher: cipher, Send: func(_ context.Context, r submission.Relay, m submission.Message) (string, string) {
			if r.Password.Reveal() != "test-value" || !bytes.Equal(m.PDF, pdf) || m.Subject != "Edited" {
				t.Error("wrong credentials or message")
			}
			count.Add(1)
			return "accepted", ""
		}}
	})
	s := f.person(ada).shop()
	settings := s.base + "/mail-settings"
	in := object{"host": "smtp.example.org", "port": 587, "encryption": "starttls", "username": "u", "sender": "sender@example.org", "password": "test-value", "sender_name": "Shop", "bcc": "copy@example.org", "reply_to": ""}
	saved := call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	if !saved.Configured {
		t.Fatal("not configured")
	}
	delete(in, "password")
	call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	in["host"] = "other.example.org"
	call[gen.Problem](s.person, "PUT", settings, in, 400)
	if bytes.Contains(s.do("GET", settings, nil).Body.Bytes(), []byte("test-value")) {
		t.Fatal("password returned")
	}
	draft := s.draft(0)
	path := s.base + "/invoices/" + draft.Id.String() + "/mail-"
	call[gen.Problem](s.person, "GET", path+"preview", nil, 404)
	issued := s.issue(draft)
	pdf = s.pdf(issued)
	preview := call[gen.MailPreview](s.person, "GET", path+"preview", nil, 200)
	if !preview.Configured || preview.Bcc != saved.Bcc {
		t.Fatal("wrong preview")
	}
	path += "attempts"
	send := object{"id": uuid.Must(uuid.NewV7()), "recipient": "to@example.org", "subject": "Edited", "body": "Hi", "expected_latest_id": nil, "confirm_copy": false}
	first := call[gen.MailAttempt](s.person, "POST", path, send, 200)
	again := call[gen.MailAttempt](s.person, "POST", path, send, 200)
	if first.Id != again.Id || count.Load() != 1 || first.State != "accepted" {
		t.Fatal("handoff or replay failed")
	}
	send["id"] = uuid.Must(uuid.NewV7())
	call[gen.Problem](s.person, "POST", path, send, 409)
	send["expected_latest_id"] = first.Id
	call[gen.Problem](s.person, "POST", path, send, 409)
	send["confirm_copy"] = true
	call[gen.MailAttempt](s.person, "POST", path, send, 200)
	history := call[gen.MailHistory](s.person, "GET", path+"?limit=1", nil, 200)
	if len(history.Items) != 1 || history.NextCursor == "" || count.Load() != 2 {
		t.Fatal("missing history")
	}
	f.clock.Advance(91 * 24 * time.Hour)
	if len(call[gen.MailHistory](s.person, "GET", path, nil, 200).Items) != 0 || !bytes.Equal(pdf, s.pdf(issued)) {
		t.Fatal("wrong expiry")
	}
}

func TestMailTemplates(t *testing.T) {
	for _, tc := range []struct{ path, subject, amount, invalid string }{
		{"invoice/de-DE", "Rechnung", "123,45", "{valid_until}"},
		{"invoice/en-US", "Invoice", "123.45", "{valid_until}"},
		{"quote/de-DE", "Angebot", "123,45", "{due_date}"},
		{"quote/en-US", "Quote", "123.45", "{due_date}"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			s := newFixture(t).person(ada).shop()
			path := s.base + "/mail-templates/" + tc.path
			initial := call[gen.MailTemplate](s.person, "GET", path, nil, 200)
			if initial.Subject != tc.subject+" {number}" {
				t.Errorf("default subject = %q", initial.Subject)
			}
			edit := gen.MailTemplate{Subject: "{number}", Body: "{customer} {amount}"}
			preview := call[gen.MailTemplate](s.person, "POST", path+"/preview", edit, 200)
			if preview.Subject != "2026-001" || preview.Body != "Example GmbH "+tc.amount+" EUR" {
				t.Errorf("preview = %+v", preview)
			}
			if call[gen.MailTemplate](s.person, "GET", path, nil, 200) != initial {
				t.Error("preview changed the template")
			}
			call[gen.MailTemplate](s.person, "PUT", path, edit, 200)
			for _, bad := range []string{tc.invalid, "{unknown}", "{num{customer}ber}"} {
				refused(s.person, "PUT", path, gen.MailTemplate{Subject: bad, Body: "Hi"}, 400, gen.InvalidRequest)
			}
			if call[gen.MailTemplate](s.person, "GET", path, nil, 200) != edit {
				t.Error("invalid edit changed the template")
			}
		})
	}
}
