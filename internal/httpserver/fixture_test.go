// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/oidcstub"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

func TestMain(m *testing.M) {
	einvoice.ServeWorker()
	os.Exit(dbtest.Run(m))
}

const (
	appURL = "https://app.example.com"
	ada    = "ada@example.com"
	bob    = "bob@example.com"
)

// lockedBuffer is a bytes.Buffer that several goroutines may write to.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// clock is the time of a test: the real one, moved forward by hand.
type clock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset).UTC()
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset += d
}

type fixture struct {
	t       *testing.T
	handler http.Handler
	stub    *oidcstub.Stub
	issuer  string
	// provider is the client of a browser that trusts the stub.
	provider *http.Client
	auth     *auth.Service
	clock    *clock
	logs     *lockedBuffer
	signIns  int
	// database is the DSN of the owner of the schema, who sees every business.
	database string
	// app is the DSN of the role of the API, who sees one business at a time.
	app string
	// checked runs once, after the next check of a payload for printability.
	checked func()
	// check, when set, runs before every check and its error is the answer of the check.
	check func() error
	// conns is the size of the pool of the API.
	conns   int
	queries *queryHook
	// folder holds the stored files, store says what its check answers.
	folder string
	store  *testStore
}

// queryHook runs a function of a test right before a query of the API. The context it returns is the
// one of the query, so a canceled one makes the query fail.
type queryHook struct {
	mu   sync.Mutex
	hook func(ctx context.Context, sql string) context.Context
}

func (h *queryHook) set(hook func(ctx context.Context, sql string) context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hook = hook
}

func (h *queryHook) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	h.mu.Lock()
	hook := h.hook
	h.mu.Unlock()
	if hook == nil {
		return ctx
	}
	return hook(ctx, data.SQL)
}

func (h *queryHook) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// testStore is a folder whose state a test can set.
type testStore struct {
	filestore.Folder
	mu    sync.Mutex
	state filestore.State
}

func (s *testStore) Check(ctx context.Context) filestore.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != "" {
		return s.state
	}
	return s.Folder.Check(ctx)
}

// storeState makes the store answer with a state, the empty one for what it is. The API asks again
// after a minute.
func (f *fixture) storeState(state filestore.State) {
	f.store.mu.Lock()
	f.store.state = state
	f.store.mu.Unlock()
	f.clock.Advance(2 * time.Minute)
}

// upload is the body of an upload: one part with a file.
type upload struct {
	field, name string
	content     []byte
}

func (u upload) encode(t *testing.T) (io.Reader, string) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	field := u.field
	if field == "" {
		field = "file"
	}
	part, err := form.CreateFormFile(field, u.name)
	if err == nil {
		_, err = part.Write(u.content)
	}
	if err = errors.Join(err, form.Close()); err != nil {
		t.Error(err)
	}
	return &body, form.FormDataContentType()
}

// renderer is the real one, with a moment between the check of an invoice and its issue.
type renderer struct {
	*pdf.Renderer
	f *fixture
}

func (r renderer) CheckDocument(ctx context.Context, p docpayload.FrozenPayloadV5) (map[string]string, error) {
	if r.f.check != nil {
		if err := r.f.check(); err != nil {
			return nil, err
		}
	}
	details, err := r.Renderer.CheckDocument(ctx, p)
	if hook := r.f.checked; hook != nil {
		r.f.checked = nil
		hook()
	}
	return details, err
}

// newFixture builds the API with a real database, the stub as provider and the real renderer.
// ada and bob are on the list of allowed addresses.
func newFixture(t *testing.T, change ...func(*httpserver.Options)) *fixture {
	t.Helper()
	return newFixtureWithPool(t, 0, change...)
}

func newFixtureAt(t *testing.T, at time.Time) *fixture {
	t.Helper()
	return accountFixture(t, 0, nil, at)
}

func newClosingFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureAt(t, time.Date(2026, time.January, 11, 12, 0, 0, 0, time.UTC))
}

// newFixtureWithPool is newFixture with a number of connections, 0 for the default of pgx.
func newFixtureWithPool(t *testing.T, conns int32, change ...func(*httpserver.Options)) *fixture {
	return accountFixture(t, conns, nil, time.Time{}, change...)
}

func accountFixture(t *testing.T, conns int32, mail *accounts.MailConfig, at time.Time, change ...func(*httpserver.Options)) *fixture {
	t.Helper()
	database := dbtest.NewMigrated(t)
	config, err := pgxpool.ParseConfig(database.App)
	if err != nil {
		t.Fatal(err)
	}
	if conns > 0 {
		config.MaxConns = conns
	}
	queries := &queryHook{}
	config.ConnConfig.Tracer = queries
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f := &fixture{t: t, clock: &clock{}, logs: &lockedBuffer{}, database: database.Owner, app: database.App, conns: int(pool.Config().MaxConns), queries: queries}
	authClock := f.clock
	if !at.IsZero() {
		f.clock.Advance(at.Sub(f.clock.Now()))
		// The OIDC stub timestamps its tokens with the wall clock.
		authClock = &clock{}
	}
	stub, err := oidcstub.New(oidcstub.Options{
		ClientID: "solobill", ClientSecret: "stub-secret", RedirectURLs: []string{appURL + auth.CallbackPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(stub.Handler())
	t.Cleanup(server.Close)
	stub.SetIssuer(server.URL)
	f.stub, f.issuer, f.provider = stub, server.URL, server.Client()
	f.provider.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	logger := slog.New(slog.NewJSONHandler(f.logs, nil))
	connections := &connection.Service{Pool: pool, Logger: logger, Now: f.clock.Now}
	f.auth, err = auth.New(auth.Options{
		Mail: mail, EndConsents: func(ctx context.Context, b, user uuid.UUID, whole bool, accepted time.Time) error {
			return connections.EndConsents(ctx, b, user, whole, accepted)
		},
		Pool: pool, Logger: logger, Issuer: server.URL, ClientID: "solobill", ClientSecret: "stub-secret", ProviderName: "Stub", ProviderKind: "keycloak",
		AllowedEmails: []string{ada, bob, "third@example.com"}, AppURL: appURL, SessionTTL: 800 * 24 * time.Hour, Now: authClock.Now,
		Keys: auth.Keys{Current: "1", ByName: map[string][]byte{"1": bytes.Repeat([]byte("k"), 32)}}, Transport: f.provider.Transport,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.Discover(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.folder = t.TempDir()
	f.store = &testStore{Folder: filestore.NewFolder(f.folder)}
	options := httpserver.Options{
		Logger: logger, Pool: pool, Auth: f.auth, Renderer: renderer{pdf.New(pdf.Options{TempDir: t.TempDir()}), f},
		Files: filestore.NewMonitor(f.store, logger, f.clock.Now),
		Now:   f.clock.Now, AppURL: appURL, AllowedHosts: []string{"app.example.com"}, TrustedProxyHeader: "X-Client",
	}
	for _, c := range change {
		c(&options)
	}
	if options.Connections != nil {
		connections = options.Connections
	}
	f.handler = httpserver.New(options)
	return f
}

// changes reads what the one event of an action in a business recorded.
func (f *fixture) changes(business, action string) []byte {
	f.t.Helper()
	conn, err := pgx.Connect(f.t.Context(), f.database)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(f.t.Context()) }()
	var out []byte
	err = conn.QueryRow(f.t.Context(), "SELECT changes FROM audit_events WHERE business_id = $1 AND action = $2", business, action).Scan(&out)
	if err != nil {
		f.t.Fatalf("%s: %v", action, err)
	}
	return out
}

// request is one call of the API, from the web app unless origin says otherwise.
type request struct {
	method, path, origin string
	body                 any
	cookies              []*http.Cookie
	// client is the address of the caller, csrf replaces the token of the cookies.
	client, csrf string
}

func (f *fixture) do(r request) *httptest.ResponseRecorder {
	var body io.Reader
	contentType := "application/json"
	if u, ok := r.body.(interface {
		encode(*testing.T) (io.Reader, string)
	}); ok {
		body, contentType = u.encode(f.t)
	} else if r.body != nil {
		data, err := json.Marshal(r.body)
		if err != nil {
			f.t.Error(err)
		}
		body = bytes.NewReader(data)
	}
	req := httptest.NewRequestWithContext(f.t.Context(), r.method, appURL+r.path, body)
	if r.origin != "" {
		req.Header.Set("Origin", r.origin)
	}
	req.Header.Set("Content-Type", contentType)
	if r.client != "" {
		req.Header.Set("X-Client", r.client)
	}
	for _, c := range r.cookies {
		req.AddCookie(c)
		if c.Name == csrfName && r.csrf == "" {
			r.csrf = c.Value
		}
	}
	if r.csrf != "" {
		req.Header.Set("X-CSRF-Token", r.csrf)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w
}

const (
	sessionName = "__Host-solobill_session"
	csrfName    = "__Host-solobill_csrf"
)

// jar are the cookies of one browser.
type jar []*http.Cookie

// keep takes the cookies of an answer over.
func (j jar) keep(w *httptest.ResponseRecorder) jar {
	for _, c := range w.Result().Cookies() {
		j = slices.DeleteFunc(slices.Clone(j), func(old *http.Cookie) bool { return old.Name == c.Name })
		if c.MaxAge >= 0 && c.Value != "" {
			j = append(j, c)
		}
	}
	return j
}

// signedIn says whether the cookies hold a session.
func (j jar) signedIn() bool {
	return slices.ContainsFunc(j, func(c *http.Cookie) bool { return c.Name == sessionName })
}

// address is the one of the browser of the last trip.
func (f *fixture) address() string { return fmt.Sprintf("10.0.%d.%d", f.signIns/256, f.signIns%256) }

// trip goes to the provider and back. path starts it, claims are what the provider says about the
// person. It returns the answer that spends the result and the cookies after it.
func (f *fixture) trip(cookies jar, path string, claims map[string]any) (*httptest.ResponseRecorder, jar) {
	f.t.Helper()
	back, attempt, cookies := f.leave(cookies, path, claims)
	if w := f.do(request{method: http.MethodGet, path: back, cookies: cookies, client: f.address()}); w.Code != http.StatusSeeOther ||
		w.Header().Get("Location") != auth.ReturnPath {
		f.t.Logf("callback = %d %s to %q", w.Code, w.Body, w.Header().Get("Location"))
	} else {
		cookies = cookies.keep(w)
	}
	w := f.do(request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": attempt}, cookies: cookies, client: f.address()})
	return w, cookies.keep(w)
}

// leave starts a trip and lets the provider answer. It returns the address the provider sends the
// browser back to.
func (f *fixture) leave(cookies jar, path string, claims map[string]any) (back, attempt string, _ jar) {
	f.t.Helper()
	f.stub.SetClaims(claims)
	f.signIns++
	// Every trip comes from an address of its own, so the rate limit does not end a test.
	w := f.do(request{method: http.MethodPost, path: path, origin: appURL, body: object{"provider": auth.ProviderID, "redirect": true}, cookies: cookies, client: f.address()})
	var start struct {
		URL     string `json:"authorization_url"`
		Attempt string `json:"attempt_id"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &start) != nil {
		f.t.Fatalf("%s = %d %s", path, w.Code, w.Body)
	}
	authorize, err := http.NewRequestWithContext(f.t.Context(), http.MethodGet, start.URL, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := f.provider.Do(authorize)
	if err != nil {
		f.t.Fatal(err)
	}
	_ = res.Body.Close()
	target, err := url.Parse(res.Header.Get("Location"))
	if err != nil || target.Path != auth.CallbackPath {
		f.t.Fatalf("the provider answered %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	return target.RequestURI(), start.Attempt, cookies.keep(w)
}

func claimsOf(email string, claims map[string]any) map[string]any {
	all := map[string]any{"sub": "sub-" + email, "email": email, "email_verified": true, "name": "Name of " + email}
	maps.Copy(all, claims)
	return all
}

// signIn runs the whole flow for a person. It returns the cookies of the session, or nil, and the
// last answer.
func (f *fixture) signIn(email string, claims map[string]any) (jar, *httptest.ResponseRecorder) {
	f.t.Helper()
	w, cookies := f.trip(nil, "/v1/sessions/oidc/start", claimsOf(email, claims))
	if !cookies.signedIn() {
		return nil, w
	}
	return cookies, w
}

// person is someone who is signed in.
type person struct {
	f       *fixture
	cookies jar
}

func (f *fixture) person(email string) person {
	f.t.Helper()
	cookies, w := f.signIn(email, nil)
	if cookies == nil {
		f.t.Fatalf("%s did not sign in: %d %s\n%s", email, w.Code, w.Body, f.logs)
	}
	return person{f, cookies}
}

func (p person) do(method, path string, body any) *httptest.ResponseRecorder {
	return p.f.do(request{method: method, path: path, body: body, origin: appURL, cookies: p.cookies})
}

// sign adds the session to a request that does not go through do.
func (p person) sign(r *http.Request) {
	for _, c := range p.cookies {
		r.AddCookie(c)
		if c.Name == csrfName {
			r.Header.Set("X-CSRF-Token", c.Value)
		}
	}
}

// call does a request that must answer with status and reads the answer into a T.
func call[T any](p person, method, path string, body any, status int) T {
	p.f.t.Helper()
	w := p.do(method, path, body)
	var out T
	if w.Code != status {
		p.f.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, status)
	}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			p.f.t.Fatal(err)
		}
	}
	return out
}

// refused does a request that must fail with status and code.
func refused(p person, method, path string, body any, status int, code gen.ProblemCode) gen.Problem {
	p.f.t.Helper()
	got := call[gen.Problem](p, method, path, body, status)
	if got.Code != code {
		p.f.t.Fatalf("%s %s: code %q, want %q", method, path, got.Code, code)
	}
	return got
}

type object = map[string]any

func (f *fixture) today() string {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		f.t.Fatal(err)
	}
	return f.clock.Now().In(berlin).Format(time.DateOnly)
}

// seller is a complete business that is a Kleinunternehmer, or charges VAT.
func seller(regime string) object {
	return object{
		"legal_name": "Erika Muster IT", "street": "Ring 1", "postal_code": "10115", "city": "Berlin",
		"country_code": "DE", "tax_number": "12/345/67890",
		"vat_regime_period": object{"valid_from": "2020-01-01", "regime": regime},
	}
}

var buyer = object{"name": "Beispiel GmbH", "street": "Hafen 2", "postal_code": "20095", "city": "Hamburg"}

// shop is a business of a person with one customer, a Kleinunternehmer.
type shop struct {
	person
	id, customer, base string
}

func (p person) shop() shop {
	p.f.t.Helper()
	b := call[gen.Business](p, http.MethodPost, "/v1/businesses", seller("kleinunternehmer"), http.StatusCreated)
	s := shop{person: p, id: b.Id.String(), base: "/v1/businesses/" + b.Id.String()}
	s.customer = call[gen.Customer](p, http.MethodPost, s.base+"/customers", buyer, http.StatusCreated).Id.String()
	return s
}

func (s shop) input(rate int) object {
	day := s.f.today()
	return object{
		"customer_id": s.customer, "service_date_from": day, "service_date_to": day,
		"lines": []object{{"description": "Beratung", "quantity_thousandths": 1500, "unit": "hour", "unit_price_cents": 9000, "vat_rate_permyriad": rate}},
	}
}

func (s shop) draft(rate int) gen.Invoice {
	s.f.t.Helper()
	return call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", s.input(rate), http.StatusCreated)
}

func (s shop) issue(invoice gen.Invoice) gen.Invoice {
	s.f.t.Helper()
	return call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices/"+invoice.Id.String()+"/issue",
		object{"revision": invoice.Revision}, http.StatusOK)
}

func (s shop) pdf(invoice gen.Invoice) []byte {
	s.f.t.Helper()
	w := s.do(http.MethodGet, s.base+"/invoices/"+invoice.Id.String()+"/pdf", nil)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" {
		s.f.t.Fatalf("pdf: %d %s", w.Code, w.Body)
	}
	return w.Body.Bytes()
}
