// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"net/mail"
	"net/netip"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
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
	started, release := make(chan struct{}), make(chan struct{})
	var svc *documentmail.Service
	replica := &fixture{t: t}
	f := newFixture(t, func(o *httpserver.Options) {
		o.Mail = &documentmail.Service{Pool: o.Pool, Now: o.Now, Cipher: cipher, Send: func(_ context.Context, r submission.Relay, m submission.Message) (string, string) {
			if r.Password.Reveal() != "test-value" || !bytes.Equal(m.PDF, pdf) || m.Subject != "Edited" {
				t.Error("wrong credentials or message")
			}
			switch count.Add(1) {
			case 3:
				close(started)
				select {
				case <-release:
				case <-t.Context().Done():
				}
				return "failed", "refused"
			case 4:
				return "unknown", "connection"
			}
			return "accepted", ""
		}}
		svc = o.Mail
		replica.handler = httpserver.New(*o)
	})
	s := f.person(ada).shop()
	settings := s.base + "/mail-settings"
	in := object{"host": "smtp.example.org", "port": 587, "encryption": "starttls", "username": "u", "sender": "sender@example.org", "password": "test-value", "sender_name": "Shop", "bcc": "copy@example.org", "reply_to": ""}
	saved := call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	if !saved.Configured {
		t.Fatal("not configured")
	}
	var changes map[string]any
	if err := json.Unmarshal(f.changes(s.id, "mail_settings.updated"), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes["password_replaced"] != true {
		t.Fatal("expected only the password replacement flag in the audit event")
	}
	delete(in, "password")
	for _, key := range []string{"bcc", "reply_to", "sender_name"} {
		bad := maps.Clone(in)
		delete(bad, key)
		call[gen.Problem](s.person, "PUT", settings, bad, 400)
		bad[key] = nil
		call[gen.Problem](s.person, "PUT", settings, bad, 400)
	}
	if call[gen.MailSettings](s.person, "GET", settings, nil, 200) != saved {
		t.Fatal("settings changed")
	}
	call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	in["host"] = "other.example.org"
	call[gen.Problem](s.person, "PUT", settings, in, 400)
	if bytes.Contains(s.do("GET", settings, nil).Body.Bytes(), []byte("test-value")) {
		t.Fatal("password returned")
	}
	original := svc.Cipher
	svc.Cipher, err = seal.New(bytes.Repeat([]byte{8}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	in["host"] = "smtp.example.org"
	if call[gen.MailSettings](s.person, "GET", settings, nil, 200).Configured {
		t.Fatal("wrong key accepted")
	}
	call[gen.Problem](s.person, "PUT", settings, in, 400)
	in["password"] = "test-value"
	call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	svc.Cipher = nil
	if call[gen.MailSettings](s.person, "GET", settings, nil, 200).Enabled {
		t.Fatal("enabled without key")
	}
	svc.Cipher = original
	call[gen.MailSettings](s.person, "PUT", settings, in, 200)
	draft := s.draft(0)
	path := s.base + "/invoices/" + draft.Id.String() + "/mail-"
	call[gen.Problem](s.person, "GET", path+"preview", nil, 404)
	issued := s.issue(draft)
	pdf = s.pdf(issued)
	invoicePDF := pdf
	preview := call[gen.MailPreview](s.person, "GET", path+"preview", nil, 200)
	if !preview.Configured || preview.Bcc != saved.Bcc {
		t.Fatal("wrong preview")
	}
	path += "attempts"
	send := object{"id": uuid.Must(uuid.NewV7()), "recipient": "to@example.org", "subject": "Edited", "body": "Hi", "expected_latest_id": nil, "confirm_copy": false}
	for _, key := range []string{"expected_latest_id", "confirm_copy"} {
		bad := maps.Clone(send)
		delete(bad, key)
		call[gen.Problem](s.person, "POST", path, bad, 400)
	}
	if len(call[gen.MailHistory](s.person, "GET", path, nil, 200).Items) != 0 {
		t.Fatal("invalid send claimed")
	}
	f.clock.Advance(4 * time.Minute)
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
	page := call[gen.MailHistory](s.person, "GET", path+"?limit=1&cursor="+history.NextCursor, nil, 200)
	if len(page.Items) != 1 || page.Items[0].Id != first.Id || page.NextCursor != "" {
		t.Fatal("wrong second page")
	}
	reader := s.join("reader@example.com", "read_only")
	call[gen.Problem](reader, "GET", path, nil, 403)
	member := s.join("member@example.com", "member")
	call[gen.Problem](member, "GET", settings, nil, 403)
	q := s.issueQuote(s.quote())
	quote := s.base + "/quotes/" + q.Id.String()
	w := s.do("GET", quote+"/pdf", nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	pdf = w.Body.Bytes()
	attempts := quote + "/mail-attempts"
	send["expected_latest_id"], send["confirm_copy"] = nil, false
	call[gen.Problem](member, "POST", attempts, send, 409)
	send["id"] = uuid.Must(uuid.NewV7())
	f.clock.Advance(-8 * time.Minute)
	result := make(chan int, 1)
	go func() { result <- member.do("POST", attempts, send).Code }()
	select {
	case <-started:
	case status := <-result:
		t.Fatalf("send returned early with %d", status)
	case <-time.After(5 * time.Second):
		t.Fatal("send stalled")
	}
	active := call[gen.MailAttempt](person{f: replica, cookies: member.cookies}, "POST", attempts, send, 200)
	if active.State != "sending" {
		t.Error(active.State)
	}
	retry := object{"id": uuid.Must(uuid.NewV7()), "recipient": "to@example.org", "subject": "Edited", "body": "Hi", "expected_latest_id": active.Id, "confirm_copy": false}
	call[gen.Problem](member, "POST", attempts, retry, 409)
	f.clock.Advance(2 * time.Minute)
	if stale := call[gen.MailAttempt](member, "POST", attempts, send, 200); stale.State != "unknown" {
		t.Error("stale claim did not expire")
	}
	call[gen.Problem](member, "POST", attempts, retry, 409)
	close(release)
	if status := <-result; status != 200 {
		t.Fatal(status)
	}
	if failed := call[gen.MailAttempt](member, "POST", attempts, send, 200); failed.State != "failed" || failed.Failure != "refused" {
		t.Fatal("expected refusal")
	}
	unknown := call[gen.MailAttempt](member, "POST", attempts, retry, 200)
	if unknown.State != "unknown" || count.Load() != 4 {
		t.Fatal("expected uncertain handoff")
	}
	retry["id"], retry["expected_latest_id"] = uuid.Must(uuid.NewV7()), unknown.Id
	call[gen.Problem](member, "POST", attempts, retry, 409)
	archive := reader.do("GET", s.base+"/export", nil)
	if archive.Code != 200 {
		t.Fatal(archive.Code)
	}
	for name, content := range unzip(t, archive.Body.Bytes()) {
		if strings.Contains(name, "mail_") || strings.Contains(content, "smtp.example.org") || strings.Contains(content, "to@example.org") || strings.Contains(content, "test-value") {
			t.Errorf("mail data in %s", name)
		}
	}
	for _, text := range []string{"test-value", "to@example.org", "Edited", "copy@example.org"} {
		if strings.Contains(f.logs.String(), text) {
			t.Error("mail data in logs")
		}
	}
	// The quote key was four minutes ahead. Delete it one minute after row expiry.
	f.clock.Advance(90*24*time.Hour - time.Minute)
	b := uuid.MustParse(s.id)
	err = db.InBusinessTx(t.Context(), svc.Pool, b, func(q *sqlcgen.Queries) error {
		return q.DeleteExpiredMail(t.Context(), sqlcgen.DeleteExpiredMailParams{BusinessID: b, Cutoff: f.clock.Now().Add(-90 * 24 * time.Hour)})
	})
	if err != nil {
		t.Fatal(err)
	}
	refused(member, "POST", attempts, send, 400, gen.InvalidRequest)
	// The invoice key was four minutes behind and has expired while its row is still live.
	f.clock.Advance(4 * time.Minute)
	slow := maps.Clone(send)
	slow["id"] = first.Id
	call[gen.MailAttempt](s.person, "POST", path, slow, 200)
	if count.Load() != 4 {
		t.Fatal("unexpected repeat")
	}
	f.clock.Advance(24 * time.Hour)
	refused(member, "POST", attempts, send, 400, gen.InvalidRequest)
	if len(call[gen.MailHistory](s.person, "GET", path, nil, 200).Items) != 0 || !bytes.Equal(invoicePDF, s.pdf(issued)) {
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

func TestMailOriginalPDF(t *testing.T) {
	for _, kind := range []string{"import", "ZUGFeRD", "legacy", "quote"} {
		t.Run(kind, func(t *testing.T) {
			cipher, err := seal.New(bytes.Repeat([]byte{7}, seal.KeySize))
			if err != nil {
				t.Fatal(err)
			}
			transport, messages := mailRelay(t)
			var svc *documentmail.Service
			f := newFixture(t, func(o *httpserver.Options) {
				svc = &documentmail.Service{Pool: o.Pool, Now: o.Now, Cipher: cipher, Send: transport.Send}
				o.Mail = svc
			})
			person := f.person(ada)
			var s shop
			resource := "/invoices/"
			var id uuid.UUID
			var original []byte
			switch kind {
			case "legacy":
				s = person.shop()
				id = legacyInvoice(t, s, svc)
			case "quote":
				s = person.shop()
				id = s.issueQuote(s.quote()).Id
				resource = "/quotes/"
			case "import":
				s = person.eShop().shop
				original = []byte("%PDF-1.7\noriginal")
				data := importZIP(t, map[string][]string{
					"customers": {"C1;Example GmbH;;Musterweg 1;12345;Musterstadt;;;;"},
					"invoices":  {"OLD-1;;;C1;2026-01-05;;;2026-01-20;;;;;;100.00;100.00;1;2026;a.pdf"},
				}, map[string][]byte{"a.pdf": original})
				call[gen.DataImport](s.person, "POST", s.base+"/data-imports", upload{name: "books.zip", content: data}, 201)
				id = call[gen.InvoiceList](s.person, "GET", s.base+"/invoices", nil, 200).Items[0].Id
			case "ZUGFeRD":
				s = person.eShop().shop
				issued := s.issue(s.eDraft(nil))
				id = issued.Id
				original = s.pdf(issued)
				if !xmlAttached(t, original) {
					t.Fatal("missing embedded XML")
				}
			}
			call[gen.MailSettings](s.person, "PUT", s.base+"/mail-settings", object{"host": "example.com", "port": 465, "encryption": "tls", "username": "u", "password": "test-value", "sender": "sender@example.org", "sender_name": "Shop", "bcc": "", "reply_to": ""}, 200)
			test := call[gen.MailResult](s.person, "POST", s.base+"/mail-settings/test", nil, 200)
			if test.State != "accepted" {
				t.Fatal(test.State)
			}
			readMail(t, <-messages, true)
			path := s.base + resource + id.String()
			preview := call[gen.MailPreview](s.person, "GET", path+"/mail-preview", nil, 200)
			if kind == "import" && preview.Recipient != "" {
				t.Fatal("unexpected recipient")
			}
			result := call[gen.MailAttempt](s.person, "POST", path+"/mail-attempts", object{"id": uuid.Must(uuid.NewV7()), "recipient": "to@example.org", "subject": preview.Subject, "body": preview.Body, "expected_latest_id": nil, "confirm_copy": false}, 200)
			download := s.do("GET", path+"/pdf", nil)
			if result.State != "accepted" {
				t.Fatal(result.State, result.Failure)
			}
			attachment := readMail(t, <-messages, false)
			if download.Code != 200 || original != nil && !bytes.Equal(original, attachment) || !bytes.Equal(attachment, download.Body.Bytes()) {
				t.Fatal("attachment differs from original or download")
			}
			// The fixture rejects the next message with a private diagnostic.
			response := s.do("POST", s.base+"/mail-settings/test", nil)
			if response.Code != 200 || !strings.Contains(response.Body.String(), "refused") {
				t.Fatal("expected relay refusal")
			}
			readMail(t, <-messages, true)
			for _, text := range []string{"private relay detail", "test-value", "sender@example.org", "to@example.org", preview.Subject} {
				if strings.Contains(f.logs.String(), text) || strings.Contains(response.Body.String(), text) {
					t.Error("private data in diagnostics")
				}
			}
			if len(call[gen.MailHistory](s.person, "GET", path+"/mail-attempts", nil, 200).Items) != 1 {
				t.Error("unexpected history after relay test")
			}
		})
	}
}

// Issue a separate draft using the historical payload shape.
func legacyInvoice(t *testing.T, s shop, svc *documentmail.Service) uuid.UUID {
	t.Helper()
	source := s.issue(s.draft(0))
	draft := s.draft(0)
	b := uuid.MustParse(s.id)
	ctx := t.Context()
	err := db.InBusinessTx(ctx, svc.Pool, b, func(q *sqlcgen.Queries) error {
		doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{BusinessID: b, ID: source.Id, Types: []string{"invoice"}})
		if err != nil {
			return err
		}
		members, err := q.ListMembers(ctx, sqlcgen.ListMembersParams{BusinessID: b, MaxRows: 1})
		if err != nil {
			return err
		}
		payload, err := docpayload.Unmarshal(doc.FrozenPayload)
		if err != nil {
			return err
		}
		v := payload.FrozenPayloadV1
		v.Version = docpayload.Version1
		v.Number = "RE-LEGACY"
		v.NumberValue++
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(raw)
		now := svc.Now()
		return q.IssueDocument(ctx, sqlcgen.IssueDocumentParams{BusinessID: b, ID: draft.Id, Number: &v.NumberValue, NumberYear: doc.NumberYear, DisplayNumber: &v.Number, FrozenPayload: raw, FrozenPayloadSha256: hash[:], IssueDate: doc.IssueDate, IssuedAt: &now, IssuedBy: &members[0].UserID})
	})
	if err != nil {
		t.Fatal(err)
	}
	return draft.Id
}

func mailRelay(t *testing.T) (submission.Transport, <-chan []byte) {
	t.Helper()
	fixture := httptest.NewTLSServer(nil)
	t.Cleanup(fixture.Close)
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	messages := make(chan []byte, 3)
	var submissions atomic.Int32
	tr := submission.Transport{Roots: roots, Lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer func() { _ = server.Close() }()
			c := tls.Server(server, fixture.TLS.Clone())
			r := textproto.NewReader(bufio.NewReader(c))
			_, _ = fmt.Fprint(c, "220 ready\r\n")
			for _, reply := range []string{"250-local\r\n250 AUTH PLAIN", "235 ok", "250 ok", "250 ok", "354 go"} {
				if _, err := r.ReadLine(); err != nil {
					return
				}
				_, _ = fmt.Fprint(c, reply+"\r\n")
			}
			data, err := r.ReadDotBytes()
			if err != nil {
				return
			}
			messages <- data
			if submissions.Add(1) == 3 {
				_, _ = fmt.Fprint(c, "550 private relay detail\r\n")
				return
			}
			_, _ = fmt.Fprint(c, "250 accepted\r\n")
		}()
		return client, nil
	}}
	return tr, messages
}

func readMail(t *testing.T, data []byte, test bool) []byte {
	t.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	text, err := parts.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, text))
	if err != nil {
		t.Fatal(err)
	}
	if test {
		if msg.Header.Get("To") != "sender@example.org" || msg.Header.Get("Subject") != "Solobill SMTP test" || string(body) != "Solobill SMTP test" {
			t.Fatal("unexpected test message")
		}
		if _, err = parts.NextPart(); !errors.Is(err, io.EOF) {
			t.Fatal("test mail has attachment")
		}
		return nil
	}
	part, err := parts.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
	if err != nil || part.Header.Get("Content-Type") != "application/pdf" {
		t.Fatal("invalid attachment")
	}
	return pdf
}
