// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/db"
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
	apiURL = "https://api.example.com"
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
	auth    *auth.Service
	clock   *clock
	logs    *lockedBuffer
	signIns int
	// database is the DSN of the owner of the schema, who sees every business.
	database string
	// checked runs once, after the next check of a payload for printability.
	checked func()
	// check, when set, runs before every check and its error is the answer of the check.
	check func() error
	// conns is the size of the pool of the API.
	conns int
	// folder holds the stored files, store says what its check answers.
	folder string
	store  *testStore
}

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

func (r renderer) CheckPayload(ctx context.Context, p docpayload.FrozenPayloadV2) (map[string]string, error) {
	if r.f.check != nil {
		if err := r.f.check(); err != nil {
			return nil, err
		}
	}
	details, err := r.Renderer.CheckPayload(ctx, p)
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
	database := dbtest.NewMigrated(t)
	pool, err := db.Connect(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f := &fixture{t: t, clock: &clock{}, logs: &lockedBuffer{}, database: database.Owner, conns: int(pool.Config().MaxConns)}
	stub, err := oidcstub.New(oidcstub.Options{
		ClientID: "solobill", ClientSecret: "stub-secret", RedirectURLs: []string{apiURL + auth.CallbackPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(stub.Handler())
	t.Cleanup(server.Close)
	stub.SetIssuer(server.URL)
	f.stub, f.issuer = stub, server.URL
	f.auth = auth.New(auth.Options{
		Pool: pool, Issuer: server.URL, ClientID: "solobill", ClientSecret: "stub-secret",
		AllowedEmails: []string{ada, bob}, PublicURL: apiURL, SessionTTL: 800 * 24 * time.Hour, Now: f.clock.Now,
	})
	logger := slog.New(slog.NewJSONHandler(f.logs, nil))
	f.folder = t.TempDir()
	f.store = &testStore{Folder: filestore.NewFolder(f.folder)}
	options := httpserver.Options{
		Logger: logger, Pool: pool, Auth: f.auth, Renderer: renderer{pdf.New(pdf.Options{TempDir: t.TempDir()}), f},
		Files: filestore.NewMonitor(f.store, logger, f.clock.Now),
		Now:   f.clock.Now, AppURL: appURL, AllowedHosts: []string{"api.example.com"}, TrustedProxyHeader: "X-Client",
	}
	for _, c := range change {
		c(&options)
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
}

func (f *fixture) do(r request) *httptest.ResponseRecorder {
	var body io.Reader
	contentType := "application/json"
	if u, ok := r.body.(upload); ok {
		body, contentType = u.encode(f.t)
	} else if r.body != nil {
		data, err := json.Marshal(r.body)
		if err != nil {
			f.t.Error(err)
		}
		body = bytes.NewReader(data)
	}
	req := httptest.NewRequestWithContext(f.t.Context(), r.method, apiURL+r.path, body)
	if r.origin != "" {
		req.Header.Set("Origin", r.origin)
	}
	req.Header.Set("Content-Type", contentType)
	for _, c := range r.cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w
}

// signIn runs the whole flow for a person. It returns the session cookie, or nil with the page the
// browser ended on.
func (f *fixture) signIn(email string, claims map[string]any) (*http.Cookie, string) {
	f.t.Helper()
	all := map[string]any{"sub": "sub-" + email, "email": email, "email_verified": true, "name": "Name of " + email}
	for k, v := range claims {
		all[k] = v
	}
	f.stub.SetClaims(all)
	f.signIns++
	// Every sign-in comes from an address of its own, so the rate limit does not end a test.
	client := strconv.Itoa(f.signIns)

	start := httptest.NewRequestWithContext(f.t.Context(), http.MethodGet, apiURL+"/v1/auth/login?locale=de-DE", nil)
	start.Header.Set("X-Client", client)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, start)
	if w.Code != http.StatusFound {
		f.t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	provider := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	authorize, err := http.NewRequestWithContext(f.t.Context(), http.MethodGet, w.Header().Get("Location"), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := provider.Do(authorize)
	if err != nil {
		f.t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		f.t.Fatal(err)
	}
	finish := httptest.NewRequestWithContext(f.t.Context(), http.MethodGet, apiURL+back.RequestURI(), nil)
	finish.Header.Set("X-Client", client)
	for _, c := range w.Result().Cookies() {
		finish.AddCookie(c)
	}
	done := httptest.NewRecorder()
	f.handler.ServeHTTP(done, finish)
	for _, c := range done.Result().Cookies() {
		if c.Name == f.auth.SessionCookieName() && c.Value != "" {
			return c, done.Header().Get("Location")
		}
	}
	return nil, done.Header().Get("Location")
}

// person is someone who is signed in.
type person struct {
	f      *fixture
	cookie *http.Cookie
}

func (f *fixture) person(email string) person {
	f.t.Helper()
	cookie, target := f.signIn(email, nil)
	if cookie == nil {
		f.t.Fatalf("%s did not sign in: %s", email, target)
	}
	return person{f, cookie}
}

func (p person) do(method, path string, body any) *httptest.ResponseRecorder {
	return p.f.do(request{method: method, path: path, body: body, origin: appURL, cookies: []*http.Cookie{p.cookie}})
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
