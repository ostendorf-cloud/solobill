// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package siteapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/mail"
	"github.com/ostendorf-cloud/govue/optin"
	"github.com/ostendorf-cloud/govue/pow"

	"github.com/ostendorf-cloud/solobill/internal/siteapiconfig"
)

// Distinctive values, so a search of a log or a metrics page finds them.
const (
	ada  = "ada.quillfeather@example.org"
	bert = "bert.marrowmere@example.org"

	confirmPage = "https://solobill.de/waitlist/confirm"
	unsubPage   = "https://solobill.de/waitlist/unsubscribe"
	oneClick    = "https://solobill.de/api/v1/waitlist/unsubscribe"
)

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.t
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// recorder is a mail.Sender that keeps every message and opens no socket.
type recorder struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (r *recorder) Send(_ context.Context, m mail.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)

	return nil
}

func (r *recorder) to(address string) []mail.Message {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []mail.Message
	for _, m := range r.sent {
		if len(m.To) == 1 && m.To[0] == address {
			out = append(out, m)
		}
	}

	return out
}

func (r *recorder) all() []mail.Message {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]mail.Message(nil), r.sent...)
}

// spyStore is the in memory store of govue plus a record of every row that
// was written, so a test can look at what reaches the database.
type spyStore struct {
	*optin.MemoryStore

	mu      sync.Mutex
	written []optin.Entry
}

func (s *spyStore) Update(ctx context.Context, key optin.Key, fn func(*optin.Entry) error) error {
	return s.MemoryStore.Update(ctx, key, func(e *optin.Entry) error {
		if err := fn(e); err != nil {
			return err
		}
		s.mu.Lock()
		s.written = append(s.written, *e)
		s.mu.Unlock()

		return nil
	})
}

func (s *spyStore) rows() []optin.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]optin.Entry(nil), s.written...)
}

func (s *spyStore) confirmedCount(t *testing.T) int {
	t.Helper()

	n := 0
	err := s.EachConfirmed(t.Context(), func(optin.Entry) error {
		n++

		return nil
	})
	if err != nil {
		t.Fatalf("EachConfirmed: %v", err)
	}

	return n
}

// syncBuffer is a log destination that a test can read while a mail
// goroutine still writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.String()
}

type harness struct {
	t      *testing.T
	svc    *Service
	clock  *testClock
	sender *recorder
	store  *spyStore
	logs   *syncBuffer
	nextIP atomic.Int64
}

func testConfig(launch time.Time) siteapiconfig.Config {
	return siteapiconfig.Config{
		From: siteapiconfig.DefaultFrom,
		// Built at run time so no literal looks like a credential.
		Secret:         []byte(strings.Repeat("s7", 16)),
		PoWKey:         []byte(strings.Repeat("p4", 16)),
		ConsentVersion: "2026-11-28",
		ConfirmURL:     confirmPage,
		UnsubscribeURL: unsubPage,
		OneClickURL:    oneClick,
		LaunchMailAt:   launch,
	}
}

func newHarness(t *testing.T, launch time.Time) *harness {
	t.Helper()

	h := &harness{
		t:      t,
		clock:  &testClock{t: time.Date(2026, time.November, 28, 9, 0, 0, 0, time.UTC)},
		sender: &recorder{},
		store:  &spyStore{MemoryStore: optin.NewMemoryStore(0)},
		logs:   &syncBuffer{},
	}

	svc, err := New(Deps{
		Config: testConfig(launch),
		Store:  h.store,
		Sender: h.sender,
		Logger: logging.New(h.logs, slog.LevelDebug),
		Now:    h.clock.now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h.svc = svc

	return h
}

type reqOpt func(*http.Request)

func header(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

func remote(addr string) reqOpt { return func(r *http.Request) { r.RemoteAddr = addr } }

// do sends one request through the public handler. Each call comes from
// a client address of its own unless an option sets one, so the per client
// limits only matter to the tests about them.
func (h *harness) do(method, target string, body []byte, opts ...reqOpt) *httptest.ResponseRecorder {
	h.t.Helper()

	r := httptest.NewRequestWithContext(h.t.Context(), method, target, bytes.NewReader(body))
	r.Host = "solobill.de"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	n := h.nextIP.Add(1)
	r.RemoteAddr = fmt.Sprintf("203.0.%d.%d:4000", n/250, n%250+1)
	for _, o := range opts {
		o(r)
	}

	w := httptest.NewRecorder()
	h.svc.Public.ServeHTTP(w, r)

	return w
}

func (h *harness) admin(method, target string) *httptest.ResponseRecorder {
	h.t.Helper()

	r := httptest.NewRequestWithContext(h.t.Context(), method, target, nil)
	w := httptest.NewRecorder()
	h.svc.Admin.ServeHTTP(w, r)

	return w
}

// solve fetches a challenge through the route and solves it, the way the
// form's script does.
func (h *harness) solve() pow.Solution {
	h.t.Helper()

	w := h.do(http.MethodGet, PathChallenge, nil)
	if w.Code != http.StatusOK {
		h.t.Fatalf("challenge: got %d %s", w.Code, w.Body)
	}
	var c pow.Challenge
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		h.t.Fatalf("challenge body: %v", err)
	}
	h.clock.advance(4 * time.Second)
	for n := int64(0); n <= c.MaxNumber; n++ {
		if pow.Hash(c.Salt, n) == c.Challenge {
			return pow.Solution{Algorithm: c.Algorithm, Challenge: c.Challenge, Number: n, Salt: c.Salt, Signature: c.Signature}
		}
	}
	h.t.Fatal("challenge has no solution")

	return pow.Solution{}
}

func jsonBody(t *testing.T, v any) []byte {
	t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// join posts the form for address with consent and a solved challenge, then
// waits until the mail in flight reached the sender.
func (h *harness) join(address, language string, opts ...reqOpt) *httptest.ResponseRecorder {
	h.t.Helper()

	body := map[string]any{"email": address, "consent": true, "language": language, "pow": h.solve()}
	w := h.do(http.MethodPost, PathRequest, jsonBody(h.t, body), opts...)
	h.settle()

	return w
}

func (h *harness) settle() {
	h.t.Helper()

	ctx, cancel := context.WithTimeout(h.t.Context(), 5*time.Second)
	defer cancel()
	if err := h.svc.Wait(ctx); err != nil {
		h.t.Fatalf("Wait: %v", err)
	}
}

func (h *harness) postToken(path, token string, opts ...reqOpt) *httptest.ResponseRecorder {
	h.t.Helper()

	return h.do(http.MethodPost, path, jsonBody(h.t, map[string]string{"token": token}), opts...)
}

// tokenAfter returns the token of the link that starts with page.
func tokenAfter(t *testing.T, body, page string) string {
	t.Helper()

	_, rest, ok := strings.Cut(body, page+"?token=")
	if !ok {
		t.Fatalf("body has no link to %s", page)
	}
	if end := strings.IndexAny(rest, " \r\n"); end >= 0 {
		rest = rest[:end]
	}

	return rest
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()

	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}

	return b.Error.Code
}

// TestWaitlist_sendsOnlyTheConfirmationMailToAnUnconfirmedAddress drives two
// addresses through every state and then checks every mail that left. Each
// one must be the confirmation mail, to one recipient, with the two links
// and nothing else in it. A confirmed address gets no mail from a request.
func TestWaitlist_sendsOnlyTheConfirmationMailToAnUnconfirmedAddress(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	gap := optin.DefaultResendInterval + time.Minute

	// A new address gets one mail. A second request at once gets none.
	h.join(ada, "en")
	h.join(ada, "en")
	if got := len(h.sender.to(ada)); got != 1 {
		t.Fatalf("after two requests in a row: %d mails, want 1", got)
	}

	// A later request is a new request and gets a new mail.
	h.clock.advance(gap)
	h.join(ada, "en")
	if got := len(h.sender.to(ada)); got != 2 {
		t.Fatalf("after a request past the resend gap: %d mails, want 2", got)
	}

	// A confirmed address gets nothing from a request.
	h.join(bert, "de")
	confirmToken := tokenAfter(t, h.sender.to(bert)[0].Body, confirmPage)
	if w := h.postToken(PathConfirm, confirmToken); w.Code != http.StatusOK {
		t.Fatalf("confirm: got %d %s", w.Code, w.Body)
	}
	h.clock.advance(gap)
	h.join(bert, "de")
	if got := len(h.sender.to(bert)); got != 1 {
		t.Fatalf("after a request for a confirmed address: %d mails, want 1", got)
	}

	// An address that unsubscribed starts again as unconfirmed.
	unsub := tokenAfter(t, h.sender.to(ada)[1].Body, unsubPage)
	if w := h.postToken(PathUnsubscribe, unsub); w.Code != http.StatusOK {
		t.Fatalf("unsubscribe: got %d %s", w.Code, w.Body)
	}
	h.clock.advance(gap)
	h.join(ada, "en")
	if got := len(h.sender.to(ada)); got != 3 {
		t.Fatalf("after unsubscribe and a new request: %d mails, want 3", got)
	}

	mail := NewConfirmationMail(time.Now)
	subjects := map[string]bool{
		mail(optin.ConfirmationData{Language: "en"}).Subject: true,
		mail(optin.ConfirmationData{Language: "de"}).Subject: true,
	}
	for i, m := range h.sender.all() {
		if len(m.To) != 1 {
			t.Errorf("mail %d has %d recipients, want 1", i, len(m.To))
		}
		if !subjects[m.Subject] {
			t.Errorf("mail %d has the subject %q, which is no confirmation subject", i, m.Subject)
		}
		if got := strings.Count(m.Body, "https://"); got != 2 {
			t.Errorf("mail %d has %d links, want the confirm and the unsubscribe link only", i, got)
		}
		for _, page := range []string{confirmPage, unsubPage} {
			if !strings.Contains(m.Body, page+"?token=") {
				t.Errorf("mail %d lacks the link to %s", i, page)
			}
		}
		if m.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
			t.Errorf("mail %d lacks the one click unsubscribe header", i)
		}
		if m.From != siteapiconfig.DefaultFrom {
			t.Errorf("mail %d is from %q, want the fixed sender", i, m.From)
		}
	}
	if got := len(h.sender.all()); got != 4 {
		t.Errorf("%d mails in total, want 4", got)
	}
}

func TestWaitlist_answersTheSameForNewAndKnownAddresses(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	gap := optin.DefaultResendInterval + time.Minute

	type answer struct {
		status int
		body   string
	}
	var answers []answer
	record := func(w *httptest.ResponseRecorder) {
		answers = append(answers, answer{w.Code, strings.TrimSpace(w.Body.String())})
	}

	record(h.join(ada, "en"))
	record(h.join(ada, "en"))
	h.clock.advance(gap)
	token := tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage)
	h.postToken(PathConfirm, token)
	record(h.join(ada, "en"))
	unsub := tokenAfter(t, h.sender.to(ada)[0].Body, unsubPage)
	h.postToken(PathUnsubscribe, unsub)
	h.clock.advance(gap)
	record(h.join(ada, "en"))

	for i, a := range answers {
		if a != answers[0] {
			t.Errorf("answer %d is %d %s, want the answer of a new address %d %s", i, a.status, a.body, answers[0].status, answers[0].body)
		}
	}
	if answers[0].status != http.StatusOK {
		t.Errorf("status = %d, want 200", answers[0].status)
	}
}

func TestWaitlist_confirmsOnceWithoutALogin(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	h.join(ada, "de")
	token := tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage)

	// A GET, which a mail scanner sends, changes nothing.
	if w := h.do(http.MethodGet, PathConfirm+"?token="+url.QueryEscape(token), nil); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: got %d, want 405", w.Code)
	}
	if got := h.store.confirmedCount(t); got != 0 {
		t.Fatalf("a GET confirmed %d entries", got)
	}

	if w := h.postToken(PathConfirm, token); w.Code != http.StatusOK {
		t.Fatalf("confirm: got %d %s", w.Code, w.Body)
	}
	if got := h.store.confirmedCount(t); got != 1 {
		t.Fatalf("%d confirmed entries, want 1", got)
	}

	// The token is single use.
	w := h.postToken(PathConfirm, token)
	if code := errCode(t, w); code != optin.CodeTokenInvalid {
		t.Errorf("second use: got %d with code %q, want %q", w.Code, code, optin.CodeTokenInvalid)
	}
}

func TestWaitlist_refusesAnExpiredConfirmationLink(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	h.join(ada, "de")
	token := tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage)

	h.clock.advance(optin.DefaultPendingTTL + time.Second)

	w := h.postToken(PathConfirm, token)
	if code := errCode(t, w); code != optin.CodeTokenInvalid {
		t.Errorf("got %d with code %q, want %q", w.Code, code, optin.CodeTokenInvalid)
	}
	if got := h.store.confirmedCount(t); got != 0 {
		t.Errorf("an expired link confirmed %d entries", got)
	}
}

func TestWaitlist_storesOnlyAHashOfTheConfirmationToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	h.join(ada, "de")
	token := tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage)
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(raw) != 32 {
		t.Errorf("token has %d random bytes, want 32", len(raw))
	}

	var pending []optin.Entry
	for _, e := range h.store.rows() {
		if e.State == optin.StatePending {
			pending = append(pending, e)
		}
	}
	if len(pending) != 1 {
		t.Fatalf("%d pending rows written, want 1", len(pending))
	}
	hash := pending[0].ConfirmHash
	if hash == (optin.TokenHash{}) {
		t.Error("the pending row has no token hash")
	}
	if bytes.Equal(hash[:], raw) {
		t.Error("the pending row holds the token itself")
	}
	for _, e := range h.store.rows() {
		for _, field := range []string{e.Address, e.Language, e.ConsentVersion} {
			if strings.Contains(field, token) {
				t.Errorf("a stored field holds the token: state %s", e.State)
			}
		}
	}
	if got := pending[0].ConsentVersion; got != "2026-11-28" {
		t.Errorf("stored consent version = %q, want the configured one", got)
	}
}

func TestWaitlist_unsubscribeDeletesTheRowAtOnce(t *testing.T) {
	t.Parallel()

	t.Run("a pending row through the page", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, time.Time{})
		h.join(ada, "de")
		body := h.sender.to(ada)[0].Body
		confirm := tokenAfter(t, body, confirmPage)
		unsub := tokenAfter(t, body, unsubPage)

		if w := h.postToken(PathUnsubscribe, unsub); w.Code != http.StatusOK {
			t.Fatalf("unsubscribe: got %d %s", w.Code, w.Body)
		}

		// The row is gone: its confirmation link no longer finds anything,
		// although it has not expired.
		w := h.postToken(PathConfirm, confirm)
		if code := errCode(t, w); code != optin.CodeTokenInvalid {
			t.Errorf("confirm after unsubscribe: got %d with code %q, want %q", w.Code, code, optin.CodeTokenInvalid)
		}
	})

	t.Run("a confirmed row through the one click header", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, time.Time{})
		h.join(ada, "de")
		msg := h.sender.to(ada)[0]
		h.postToken(PathConfirm, tokenAfter(t, msg.Body, confirmPage))
		if got := h.store.confirmedCount(t); got != 1 {
			t.Fatalf("%d confirmed rows, want 1", got)
		}

		// The header names the one click route with the token in the query.
		// A mail provider posts the form from its own servers, with no
		// fetch metadata and no origin.
		link := strings.Trim(msg.Headers["List-Unsubscribe"], "<>")
		target, err := url.Parse(link)
		if err != nil {
			t.Fatalf("List-Unsubscribe is not a URL: %v", err)
		}
		if target.Path != PathUnsubscribe {
			t.Fatalf("List-Unsubscribe names %s, want %s", target.Path, PathUnsubscribe)
		}
		w := h.do(http.MethodPost, target.RequestURI(), []byte("List-Unsubscribe=One-Click"),
			header("Content-Type", "application/x-www-form-urlencoded"),
			header("Sec-Fetch-Site", ""),
		)
		if w.Code != http.StatusOK {
			t.Fatalf("one click: got %d %s", w.Code, w.Body)
		}
		if got := h.store.confirmedCount(t); got != 0 {
			t.Errorf("%d confirmed rows left after the unsubscribe, want 0", got)
		}
	})
}

func TestWaitlist_purgesUnconfirmedRowsAfter48Hours(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	h.join(ada, "de")

	h.clock.advance(optin.DefaultPendingTTL - time.Minute)
	n, err := h.svc.optin.Purge(t.Context())
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if n != 0 {
		t.Fatalf("purge before the expiry deleted %d records, want 0", n)
	}

	h.clock.advance(time.Minute)
	n, err = h.svc.optin.Purge(t.Context())
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if n == 0 {
		t.Fatal("purge at the expiry deleted nothing")
	}

	n, err = h.svc.optin.Purge(t.Context())
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if n != 0 {
		t.Errorf("a second purge deleted %d records, want 0", n)
	}
}

func TestService_deletesConfirmedRowsAfterTheRetention(t *testing.T) {
	t.Parallel()

	launch := time.Date(2026, time.November, 30, 8, 0, 0, 0, time.UTC)
	h := newHarness(t, launch)
	h.join(ada, "de")
	h.postToken(PathConfirm, tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage))

	// One day before the end of the retention nothing is deleted.
	h.clock.t = launch.AddDate(1, 0, -1)
	h.svc.applyRetention(t.Context())
	if got := h.store.confirmedCount(t); got != 1 {
		t.Fatalf("%d confirmed rows the day before the deadline, want 1", got)
	}

	h.clock.t = launch.AddDate(1, 0, 0)
	h.svc.applyRetention(t.Context())
	if got := h.store.confirmedCount(t); got != 0 {
		t.Errorf("%d confirmed rows at the deadline, want 0", got)
	}
}

func TestService_keepsConfirmedRowsWithoutALaunchMail(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	h.join(ada, "de")
	h.postToken(PathConfirm, tokenAfter(t, h.sender.to(ada)[0].Body, confirmPage))

	h.clock.advance(10 * 365 * 24 * time.Hour)
	h.svc.applyRetention(t.Context())

	if got := h.store.confirmedCount(t); got != 1 {
		t.Errorf("%d confirmed rows, want 1: the retention starts with the launch mail", got)
	}
}

func TestConfirmedCutoff(t *testing.T) {
	t.Parallel()

	launch := time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)
	deadline := launch.AddDate(1, 0, 0)

	tests := []struct {
		name    string
		launch  time.Time
		now     time.Time
		wantDue bool
	}{
		{name: "no launch mail yet", launch: time.Time{}, now: deadline.AddDate(5, 0, 0)},
		{name: "on the day of the launch", launch: launch, now: launch},
		{name: "a second before the deadline", launch: launch, now: deadline.Add(-time.Second)},
		{name: "at the deadline", launch: launch, now: deadline, wantDue: true},
		{name: "long after the deadline", launch: launch, now: deadline.AddDate(2, 0, 0), wantDue: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cutoff, due := ConfirmedCutoff(tt.launch, tt.now)
			if due != tt.wantDue {
				t.Fatalf("due = %v, want %v", due, tt.wantDue)
			}
			if due && !cutoff.Equal(tt.now) {
				t.Errorf("cutoff = %v, want now %v", cutoff, tt.now)
			}
		})
	}
}

func TestWaitlist_refusesACrossOriginRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	cross := []reqOpt{header("Sec-Fetch-Site", "cross-site"), header("Origin", "https://evil.example")}

	body := map[string]any{"email": ada, "consent": true, "language": "en", "pow": h.solve()}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"request":     h.do(http.MethodPost, PathRequest, jsonBody(t, body), cross...),
		"confirm":     h.do(http.MethodPost, PathConfirm, []byte(`{"token":"x"}`), cross...),
		"unsubscribe": h.do(http.MethodPost, PathUnsubscribe, []byte(`{"token":"x"}`), cross...),
	} {
		if w.Code != http.StatusForbidden || errCode(t, w) != optin.CodeCrossOrigin {
			t.Errorf("%s: got %d %s, want 403 %s", name, w.Code, w.Body, optin.CodeCrossOrigin)
		}
	}
	h.settle()
	if got := len(h.sender.all()); got != 0 {
		t.Errorf("%d mails sent for refused requests", got)
	}
}

func TestWaitlist_refusesARequestWithoutConsentOrProof(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		body     func(h *harness) map[string]any
		wantCode string
		wantBody string
	}{
		{
			name: "no consent",
			body: func(h *harness) map[string]any {
				return map[string]any{"email": ada, "consent": false, "pow": h.solve()}
			},
			wantBody: "consent",
		},
		{
			name:     "no proof of work",
			body:     func(*harness) map[string]any { return map[string]any{"email": ada, "consent": true} },
			wantCode: optin.CodePowRequired,
		},
		{
			name: "a proof of work used twice",
			body: func(h *harness) map[string]any {
				s := h.solve()
				h.do(http.MethodPost, PathRequest, jsonBody(h.t, map[string]any{"email": bert, "consent": true, "pow": s}))

				return map[string]any{"email": ada, "consent": true, "pow": s}
			},
			wantCode: optin.CodePowReplay,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, time.Time{})
			w := h.do(http.MethodPost, PathRequest, jsonBody(t, tt.body(h)))
			h.settle()

			if w.Code < 400 || w.Code >= 500 {
				t.Fatalf("got %d %s, want a client error", w.Code, w.Body)
			}
			if tt.wantCode != "" && errCode(t, w) != tt.wantCode {
				t.Errorf("code = %q, want %q", errCode(t, w), tt.wantCode)
			}
			if tt.wantBody != "" && !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body %s does not name %s", w.Body, tt.wantBody)
			}
			if got := len(h.sender.to(ada)); got != 0 {
				t.Errorf("%d mails to the refused address, want 0", got)
			}
		})
	}
}

func TestWaitlist_limitsOneClient(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	same := remote("198.51.100.20:5000")

	var last int
	for range optin.DefaultClientBurst + 1 {
		last = h.do(http.MethodPost, PathRequest, []byte(`{}`), same).Code
	}

	if last != http.StatusTooManyRequests {
		t.Errorf("request %d from one client: got %d, want 429", optin.DefaultClientBurst+1, last)
	}
	if w := h.do(http.MethodPost, PathRequest, []byte(`{}`), remote("198.51.100.21:5000")); w.Code == http.StatusTooManyRequests {
		t.Error("a second client was limited by the first one")
	}
}

// TestWaitlist_logsAndMetricsHoldNoAddressAndNoToken runs the whole flow with
// the log at debug level, then reads every byte the process wrote and every
// metric it exposes.
func TestWaitlist_logsAndMetricsHoldNoAddressAndNoToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})
	agent := header("User-Agent", "Waitlist-Test-Agent/1.0")

	h.join(ada, "en", agent)
	h.join(bert, "de", agent)
	msg := h.sender.to(ada)[0]
	confirm := tokenAfter(t, msg.Body, confirmPage)
	unsub := tokenAfter(t, msg.Body, unsubPage)
	h.postToken(PathConfirm, confirm, agent)
	h.postToken(PathConfirm, "not-a-token", agent)
	h.do(http.MethodPost, PathRequest, []byte(`{"email":"`+ada+`","consent":false}`), agent)
	// The one click form carries the token in the query.
	h.do(http.MethodPost, PathUnsubscribe+"?token="+url.QueryEscape(unsub), []byte("List-Unsubscribe=One-Click"),
		header("Content-Type", "application/x-www-form-urlencoded"), header("Sec-Fetch-Site", ""), agent)
	h.settle()

	logs := h.logs.String()
	if !strings.Contains(logs, PathUnsubscribe) && !strings.Contains(logs, "waitlist") {
		t.Fatalf("the log holds no request line, the test proves nothing: %q", logs)
	}
	metrics := h.admin(http.MethodGet, "/metrics").Body.String()
	if metrics == "" {
		t.Fatal("the metrics page is empty, the test proves nothing")
	}

	for _, secret := range []string{ada, bert, confirm, unsub, "Waitlist-Test-Agent", "203.0."} {
		if strings.Contains(logs, secret) {
			t.Errorf("the log holds %q", secret)
		}
		if strings.Contains(metrics, secret) {
			t.Errorf("the metrics hold %q", secret)
		}
	}
}

func TestService_answersAJSONNotFoundAndKeepsTheAdminRoutesOffTheAPI(t *testing.T) {
	t.Parallel()

	h := newHarness(t, time.Time{})

	for _, path := range []string{"/", "/api/v1/other", "/metrics", "/healthz", "/readyz"} {
		w := h.do(http.MethodGet, path, nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("public %s: got %d, want 404", path, w.Code)
		}
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Errorf("public %s: content type %q, want JSON", path, got)
		}
	}

	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		if w := h.admin(http.MethodGet, path); w.Code != http.StatusOK {
			t.Errorf("admin %s: got %d, want 200", path, w.Code)
		}
	}
	if w := h.admin(http.MethodGet, PathRequest); w.Code != http.StatusNotFound {
		t.Errorf("admin %s: got %d, want 404: the API must not be on the admin listener", PathRequest, w.Code)
	}
}

func TestNew_refusesIncompleteDeps(t *testing.T) {
	t.Parallel()

	logger := logging.New(io.Discard, slog.LevelInfo)
	cfg := testConfig(time.Time{})

	tests := []struct {
		name string
		deps Deps
	}{
		{"no store", Deps{Config: cfg, Sender: &recorder{}, Logger: logger}},
		{"no sender", Deps{Config: cfg, Store: optin.NewMemoryStore(0), Logger: logger}},
		{"no logger", Deps{Config: cfg, Store: optin.NewMemoryStore(0), Sender: &recorder{}}},
		{"no proof of work key", Deps{Config: siteapiconfig.Config{}, Store: optin.NewMemoryStore(0), Sender: &recorder{}, Logger: logger}},
		{"a confirm link that is not https", Deps{
			Config: func() siteapiconfig.Config { c := cfg; c.ConfirmURL = "http://solobill.de/c"; return c }(),
			Store:  optin.NewMemoryStore(0), Sender: &recorder{}, Logger: logger,
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, err := New(tt.deps)
			if err == nil {
				t.Fatalf("New accepted the dependencies: %v", svc)
			}
		})
	}
}

func TestConfirmationMail(t *testing.T) {
	t.Parallel()

	data := func(language string) optin.ConfirmationData {
		return optin.ConfirmationData{
			Address:        ada,
			Language:       language,
			ConfirmURL:     confirmPage + "?token=abc",
			UnsubscribeURL: unsubPage + "?token=def",
		}
	}

	tests := []struct {
		language string
		wantText string
	}{
		{"en", "Please confirm"},
		{"en-gb", "Please confirm"},
		{"de", "Bitte bestätigen"},
		{"", "Bitte bestätigen"},
		{"fr", "Bitte bestätigen"},
	}

	for _, tt := range tests {
		t.Run("language "+tt.language, func(t *testing.T) {
			t.Parallel()

			d := data(tt.language)
			c := NewConfirmationMail(time.Now)(d)

			if !strings.Contains(c.Subject, tt.wantText) {
				t.Errorf("subject %q lacks %q", c.Subject, tt.wantText)
			}
			for _, link := range []string{d.ConfirmURL, d.UnsubscribeURL} {
				if !strings.Contains(c.Body, link) {
					t.Errorf("body lacks %s", link)
				}
			}
			if strings.Contains(c.Body, ada) || strings.Contains(c.Subject, ada) {
				t.Error("the mail repeats the address")
			}
		})
	}
}

// TestConfirmationMail_timeLeft checks that the mail names the time left until
// the link expires, rounded down to whole hours, in both languages.
func TestConfirmationMail_timeLeft(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 28, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		language string
		left     time.Duration
		want     string
		notWant  []string
	}{
		{"first request, english", "en", optin.DefaultPendingTTL, "within 48 hours", nil},
		{"first request, german", "de", optin.DefaultPendingTTL, "innerhalb von 48 Stunden", nil},
		{"repeated request with less time left, english", "en", 17*time.Hour + 59*time.Minute, "within 17 hours", []string{"48"}},
		{"repeated request with less time left, german", "de", 17*time.Hour + 59*time.Minute, "innerhalb von 17 Stunden", []string{"48"}},
		{"exactly two hours, english", "en", 2 * time.Hour, "within 2 hours", nil},
		{"one hour and a bit, english", "en", time.Hour + 30*time.Minute, "within one hour", []string{"1 hours"}},
		{"one hour and a bit, german", "de", time.Hour + 30*time.Minute, "innerhalb einer Stunde", []string{"1 Stunden"}},
		{"under one hour, english", "en", 59*time.Minute + 59*time.Second, "in less than one hour", []string{"0 hours"}},
		{"under one hour, german", "de", 59*time.Minute + 59*time.Second, "in weniger als einer Stunde", []string{"0 Stunden"}},
		{"expiry reached, english", "en", 0, "in less than one hour", nil},
		{"expiry passed, german", "de", -time.Hour, "in weniger als einer Stunde", []string{"-1"}},
		{"unknown language falls back to german", "fr", 5 * time.Hour, "innerhalb von 5 Stunden", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := optin.ConfirmationData{
				Language:       tt.language,
				ConfirmURL:     confirmPage + "?token=abc",
				UnsubscribeURL: unsubPage + "?token=def",
				Expires:        now.Add(tt.left),
			}
			body := NewConfirmationMail(func() time.Time { return now })(d).Body

			if !strings.Contains(body, tt.want) {
				t.Errorf("body lacks %q:\n%s", tt.want, body)
			}
			for _, s := range tt.notWant {
				if strings.Contains(body, s) {
					t.Errorf("body contains %q:\n%s", s, body)
				}
			}
		})
	}
}

// TestConfirmationMail_zeroExpiry checks that a zero Expires, which optin
// itself uses for the data of a mail it never sends, builds a mail without
// a negative or a huge number of hours.
func TestConfirmationMail_zeroExpiry(t *testing.T) {
	t.Parallel()

	body := NewConfirmationMail(time.Now)(optin.ConfirmationData{Language: "en"}).Body
	if !strings.Contains(body, "in less than one hour") {
		t.Errorf("body lacks the under one hour phrase:\n%s", body)
	}
}

// TestWaitlist_aRepeatedRequestStatesTheRemainingTime sends two mails for one
// address through the real handler. The second link expires with the first
// entry, so its mail must name the time left, not the full life.
func TestWaitlist_aRepeatedRequestStatesTheRemainingTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		language string
		first    string
		second   string
	}{
		{"english", "en", "within 48 hours", "within 17 hours"},
		{"german", "de", "innerhalb von 48 Stunden", "innerhalb von 17 Stunden"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, time.Time{})

			h.join(ada, tt.language)
			// The harness spends a few seconds per request on the proof of
			// work. Thirty and a half hours after the first request, 17
			// whole hours are left.
			h.clock.advance(30*time.Hour + 30*time.Minute)
			h.join(ada, tt.language)

			mails := h.sender.to(ada)
			if len(mails) != 2 {
				t.Fatalf("%d mails, want 2", len(mails))
			}
			if !strings.Contains(mails[0].Body, tt.first) {
				t.Errorf("first mail lacks %q:\n%s", tt.first, mails[0].Body)
			}
			if !strings.Contains(mails[1].Body, tt.second) {
				t.Errorf("second mail lacks %q:\n%s", tt.second, mails[1].Body)
			}
		})
	}
}
