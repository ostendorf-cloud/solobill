// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/bankstub"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/seal"
	"github.com/ostendorf-cloud/solobill/internal/worker"
)

var bankKey = sync.OnceValue(func() string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
})

const applicationID = "stub-application"

// banking is a fixture with the bank connection on and the stub as the bank.
type banking struct {
	books
	stub        *bankstub.Server
	connections *connection.Service
	worker      *worker.Worker
	// secrets are values that no log line may hold.
	secrets []string
	// counted are the results of the syncs that were counted.
	counted tally
}

// tally is a counter of syncs for the service and the worker.
type tally []string

func (t *tally) BankSync(_ context.Context, result string) { *t = append(*t, result) }

func newBanking(t *testing.T) *banking {
	t.Helper()
	b := &banking{}
	// The stub fixes the dates of its history now, which is the day of the test clock.
	b.stub = bankstub.New(bankstub.Options{})
	server := httptest.NewServer(b.stub)
	t.Cleanup(server.Close)
	key := bytes.Repeat([]byte{7}, seal.KeySize)
	cipher, err := seal.New(key)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, func(o *httpserver.Options) {
		b.connections = &connection.Service{
			Pool: o.Pool, Secrets: cipher, Provider: enablebanking.New(server.URL, nil), PublicURL: appURL, Counter: &b.counted, Now: o.Now,
		}
		o.Connections = b.connections
		b.worker = &worker.Worker{Pool: o.Pool, Connections: b.connections, Counter: &b.counted, Now: o.Now}
	})
	logger := slog.New(slog.NewJSONHandler(f.logs, nil))
	b.connections.Logger, b.worker.Logger = logger, logger
	b.secrets = []string{base64.StdEncoding.EncodeToString(key), bankKey()[40:100]}
	b.books = f.person(ada).taxed()
	return b
}

func (b *banking) addApplication() {
	b.f.t.Helper()
	call[gen.BankApplication](b.person, http.MethodPost, b.base+"/bank-application",
		object{"application_id": applicationID, "private_key": bankKey()}, http.StatusCreated)
}

func (b *banking) add() gen.BankConnection {
	b.f.t.Helper()
	return call[gen.BankConnection](b.person, http.MethodPost, b.base+"/bank-connections",
		object{"bank_name": bankstub.BankName, "country": "DE", "psu_type": "business"}, http.StatusCreated)
}

func (b *banking) path(c gen.BankConnection) string {
	return b.base + "/bank-connections/" + c.Id.String()
}

// consent starts the consent, follows the bank and returns the address it sends the browser to.
func (b *banking) consent(c gen.BankConnection) *url.URL {
	b.f.t.Helper()
	got := call[gen.BankAuthorization](b.person, http.MethodPost, b.path(c)+"/authorize", object{"locale": "de-DE"}, http.StatusOK)
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(b.f.t.Context(), http.MethodGet, got.Url, nil)
	if err != nil {
		b.f.t.Fatal(err)
	}
	res, err := browser.Do(req)
	if err != nil {
		b.f.t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		b.f.t.Fatal(err)
	}
	b.secrets = append(b.secrets, back.Query().Get("state"), back.Query().Get("code"))
	return back
}

// back calls the redirect address as the browser of a person does, and returns the result it
// redirects with.
func (b *banking) back(address *url.URL, cookies jar) string {
	b.f.t.Helper()
	w := b.f.do(request{method: http.MethodGet, path: address.RequestURI(), cookies: cookies})
	if w.Code != http.StatusFound {
		b.f.t.Fatalf("callback: %d %s", w.Code, w.Body)
	}
	target, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		b.f.t.Fatal(err)
	}
	if want := appURL + "/de-DE/businesses/" + b.id + "/bank/connection"; target.Scheme+"://"+target.Host+target.Path != want {
		b.f.t.Fatalf("redirected to %s", target)
	}
	return target.Query().Get("result")
}

// connect makes a connection with a consent.
func (b *banking) connect() gen.BankConnection {
	b.f.t.Helper()
	c := b.add()
	if got := b.back(b.consent(c), b.cookies); got != connection.Connected {
		b.f.t.Fatalf("the consent: %s", got)
	}
	return b.connection(c)
}

func (b *banking) connection(c gen.BankConnection) gen.BankConnection {
	b.f.t.Helper()
	for _, got := range call[gen.BankConnectionList](b.person, http.MethodGet, b.base+"/bank-connections", nil, http.StatusOK).Items {
		if got.Id == c.Id {
			return got
		}
	}
	b.f.t.Fatal("the connection is gone")
	return gen.BankConnection{}
}

// current is the current account of the stub in a connection.
func current(c gen.BankConnection) gen.BankConnectionAccount {
	for _, a := range c.Accounts {
		if a.Iban == bankstub.CurrentIBAN {
			return a
		}
	}
	return gen.BankConnectionAccount{}
}

// assign gives the current account of the stub the money account of the books.
func (b *banking) assign(c gen.BankConnection) gen.BankConnection {
	b.f.t.Helper()
	return call[gen.BankConnection](b.person, http.MethodPut, b.path(c)+"/accounts",
		object{"accounts": []object{{"id": current(c).Id, "money_account_id": b.account}}}, http.StatusOK)
}

// work runs every queued sync.
func (b *banking) work() {
	b.f.t.Helper()
	for {
		worked, err := b.worker.Once(b.f.t.Context())
		if err != nil {
			b.f.t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

// synced runs the queue and checks the last sync of a connection, as "state code added".
func (b *banking) synced(c gen.BankConnection, want string) {
	b.f.t.Helper()
	b.work()
	s := b.connection(c).LastSync
	if s == nil {
		b.f.t.Fatal("no sync")
	}
	code := ""
	if s.ErrorCode != nil {
		code = *s.ErrorCode
	}
	if got := fmt.Sprintf("%s %s %d", s.State, code, s.AddedCount); got != want {
		b.f.t.Errorf("last sync is %q, want %q", got, want)
	}
}

func (b *banking) sync(c gen.BankConnection) {
	b.f.t.Helper()
	call[gen.BankConnection](b.person, http.MethodPost, b.path(c)+"/sync", nil, http.StatusAccepted)
}

func (b *banking) transactions() []gen.BankTransaction {
	b.f.t.Helper()
	return call[gen.BankTransactionList](b.person, http.MethodGet, b.base+"/bank-transactions?limit=200", nil, http.StatusOK).Items
}

func (b *banking) imports() []gen.BankImport {
	b.f.t.Helper()
	return call[gen.BankImportList](b.person, http.MethodGet, b.base+"/bank-imports", nil, http.StatusOK).Items
}

func (b *banking) owner(sql string, args ...any) {
	b.f.t.Helper()
	conn, err := pgx.Connect(b.f.t.Context(), b.f.database)
	if err != nil {
		b.f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(b.f.t.Context()) }()
	if _, err := conn.Exec(b.f.t.Context(), sql, args...); err != nil {
		b.f.t.Fatal(err)
	}
}

// age moves every sync into the past. The functions of the database compare with its own clock.
func (b *banking) age(d time.Duration) {
	b.f.t.Helper()
	b.owner("UPDATE bank_sync_runs SET created_at = created_at - $1::interval, finished_at = finished_at - $1::interval", d.String())
}

// scheduled queues the due syncs and reports how many wait.
func (b *banking) scheduled() int {
	b.f.t.Helper()
	if err := b.connections.QueueDue(b.f.t.Context()); err != nil {
		b.f.t.Fatal(err)
	}
	conn, err := pgx.Connect(b.f.t.Context(), b.f.database)
	if err != nil {
		b.f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(b.f.t.Context()) }()
	n := 0
	if err := conn.QueryRow(b.f.t.Context(), "SELECT count(*) FROM bank_sync_runs WHERE state = 'queued'").Scan(&n); err != nil {
		b.f.t.Fatal(err)
	}
	return n
}

// clean checks that no log line holds anything of the bank or a secret.
func (b *banking) clean() {
	b.f.t.Helper()
	// The time, the duration and the id of a request are numbers that can read like an amount.
	logs := regexp.MustCompile(`"(time|request_id|duration_ms)":("[^"]*"|[0-9.e+-]+)`).ReplaceAllString(b.f.logs.String(), "")
	for _, s := range append(bankstub.Sensitive(), b.secrets...) {
		if s != "" && strings.Contains(logs, s) {
			b.f.t.Errorf("the log holds %q", s)
		}
	}
}

func TestConnectAssignAndSync(t *testing.T) {
	b := newBanking(t)
	setup := call[gen.BankApplicationSetup](b.person, http.MethodGet, b.base+"/bank-application", nil, http.StatusOK)
	if !setup.Enabled || setup.Application != nil || setup.RedirectUrl != appURL+"/v1/bank-callback" {
		t.Fatalf("setup = %+v", setup)
	}
	refused(b.person, http.MethodPost, b.base+"/bank-connections", object{"bank_name": "x", "country": "DE", "psu_type": "business"},
		http.StatusConflict, gen.BankApplicationMissing)
	refused(b.person, http.MethodPost, b.base+"/bank-application", object{"application_id": "a", "private_key": "no key"},
		http.StatusConflict, gen.BankApplicationRejected)
	b.addApplication()
	refused(b.person, http.MethodPost, b.base+"/bank-application", object{"application_id": "a", "private_key": bankKey()},
		http.StatusConflict, gen.BankApplicationExists)
	got := b.f.do(request{method: http.MethodGet, path: b.base + "/bank-application", origin: appURL, cookies: b.cookies})
	if strings.Contains(got.Body.String(), "PRIVATE") {
		t.Errorf("the key is returned: %s", got.Body)
	}

	banks := call[gen.BankList](b.person, http.MethodGet, b.base+"/banks?country=DE", nil, http.StatusOK)
	if len(banks.Items) != 1 || banks.Items[0].Name != bankstub.BankName || len(banks.Items[0].PsuTypes) != 2 || banks.NextCursor != "" {
		t.Errorf("banks = %+v", banks)
	}

	c := b.connect()
	if c.State != "active" || len(c.Accounts) != 2 || c.LastSync != nil || !c.ConsentByMember || c.ConsentExpiresAt == nil {
		t.Fatalf("connection = %+v", c)
	}
	if b.stub.PSUType() != "business" {
		t.Errorf("asked for %q", b.stub.PSUType())
	}
	refused(b.person, http.MethodDelete, b.base+"/bank-application", nil, http.StatusConflict, gen.BankApplicationInUse)
	// Nothing is read before an account is assigned.
	b.work()
	if len(b.transactions()) != 0 {
		t.Fatal("read without an assignment")
	}

	c = b.assign(c)
	if c.LastSync == nil || c.LastSync.State != "queued" {
		t.Fatalf("no sync after the assignment: %+v", c.LastSync)
	}
	b.synced(c, "succeeded  7")
	rows, imports := b.transactions(), b.imports()
	if len(rows) != 7 || rows[0].Source != "enable_banking" || rows[0].State != "open" {
		t.Errorf("%d transactions: %+v", len(rows), rows)
	}
	if len(imports) != 1 || imports[0].Source != "enable_banking" || imports[0].FileName != bankstub.BankName ||
		imports[0].AccountIdentifier != bankstub.CurrentIBAN || imports[0].ClosingBalanceCents != nil {
		t.Errorf("imports = %+v", imports)
	}
	event := string(b.f.changes(b.id, "bank_import.added"))
	if !strings.Contains(event, `"source": "enable_banking"`) {
		t.Errorf("event = %s", event)
	}

	// A second sync adds nothing and stores no import. A new entry arrives once.
	b.sync(c)
	b.synced(c, "succeeded  0")
	if len(b.imports()) != 1 {
		t.Errorf("%d imports", len(b.imports()))
	}
	if err := b.stub.AddTransaction(bankstub.CurrentAccount, bankstub.Entry{Reference: "new", Amount: "-1.00", Purpose: "new"}); err != nil {
		t.Fatal(err)
	}
	for _, added := range []string{"1", "0"} {
		b.sync(c)
		b.synced(c, "succeeded  "+added)
	}
	if len(b.transactions()) != 8 || len(b.imports()) != 2 {
		t.Errorf("%d transactions, %d imports", len(b.transactions()), len(b.imports()))
	}
	if got := current(b.connection(c)); got.SyncedUntil == nil || got.SyncedUntil.Format(time.DateOnly) != b.f.clock.Now().Format(time.DateOnly) {
		t.Errorf("synced until %v", got.SyncedUntil)
	}

	// Removing ends the consent and keeps what was fetched. Then the application can go.
	call[struct{}](b.person, http.MethodDelete, b.path(c), nil, http.StatusNoContent)
	if b.stub.EndedSessions() != 1 || len(b.transactions()) != 8 {
		t.Errorf("%d sessions ended, %d transactions", b.stub.EndedSessions(), len(b.transactions()))
	}
	refused(b.person, http.MethodDelete, b.path(c), nil, http.StatusNotFound, gen.NotFound)
	call[struct{}](b.person, http.MethodDelete, b.base+"/bank-application", nil, http.StatusNoContent)

	// Connecting again finds what is stored already.
	b.addApplication()
	again := b.assign(b.connect())
	b.synced(again, "succeeded  0")
	b.clean()
}

// camtFile is a CAMT.053 file with the two coffees of the stub.
func camtFile(day string) []byte {
	entry := `<Ntry><Amt Ccy="EUR">3.95</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>` + day + `</Dt></BookgDt></Ntry>`
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02"><BkToCstmrStmt><Stmt><Acct><Id><IBAN>` +
		bankstub.CurrentIBAN + `</IBAN></Id><Ccy>EUR</Ccy></Acct>` + entry + entry + `</Stmt></BkToCstmrStmt></Document>`)
}

func TestTheSamePaymentsFromAFileAndTheConnectionAreStoredOnce(t *testing.T) {
	for _, fileFirst := range []bool{true, false} {
		t.Run(fmt.Sprint("file first ", fileFirst), func(t *testing.T) {
			b := newBanking(t)
			day := b.f.clock.Now().AddDate(0, 0, -2).Format(time.DateOnly)
			file := func() gen.BankImport {
				return call[gen.BankImport](b.person, http.MethodPost, b.base+"/money-accounts/"+b.account+"/bank-imports",
					upload{name: "k.xml", content: camtFile(day)}, http.StatusCreated)
			}
			b.addApplication()
			c := b.connect()
			if fileFirst {
				if got := file(); got.AddedCount != 2 {
					t.Fatalf("file = %+v", got)
				}
				c = b.assign(c)
				b.synced(c, "succeeded  5")
			} else {
				c = b.assign(c)
				b.synced(c, "succeeded  7")
				if got := file(); got.AddedCount != 0 || got.KnownCount != 2 {
					t.Errorf("file = %+v", got)
				}
			}
			coffees := 0
			for _, row := range b.transactions() {
				if row.AmountCents == -395 {
					coffees++
				}
			}
			if coffees != 2 || len(b.transactions()) != 7 {
				t.Errorf("%d coffees of %d transactions", coffees, len(b.transactions()))
			}
		})
	}
}

func TestARenewalKeepsTheAssignment(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.synced(c, "succeeded  7")
	before := current(b.connection(c))
	if got := b.back(b.consent(c), b.cookies); got != connection.Connected {
		t.Fatalf("renewal: %s", got)
	}
	after := current(b.connection(c))
	if after.Id != before.Id || after.MoneyAccountId == nil || after.SyncedUntil == nil || b.stub.EndedSessions() != 1 {
		t.Errorf("after the renewal %+v, %d sessions ended", after, b.stub.EndedSessions())
	}
	b.synced(c, "succeeded  0")

	// An account the new consent does not name leaves the list.
	if err := b.stub.Withhold(bankstub.SavingsAccount); err != nil {
		t.Fatal(err)
	}
	b.back(b.consent(c), b.cookies)
	if got := b.connection(c).Accounts; len(got) != 1 {
		t.Errorf("accounts = %+v", got)
	}
	b.clean()
}

func TestTheReturnNamesTheConnection(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	for _, c := range []gen.BankConnection{b.add(), b.add()} {
		w := b.f.do(request{method: http.MethodGet, path: b.consent(c).RequestURI(), cookies: b.cookies})
		want := appURL + "/de-DE/businesses/" + strings.TrimPrefix(b.base, "/v1/businesses/") +
			"/bank/connection?connection=" + c.Id.String() + "&result=connected"
		if got := w.Header().Get("Location"); got != want {
			t.Errorf("redirected to %q, want %q", got, want)
		}
	}
	// Without a consent there is no connection to name.
	w := b.f.do(request{method: http.MethodGet, path: b.consent(b.add()).RequestURI()})
	if got := w.Header().Get("Location"); !strings.HasSuffix(got, "/bank/connection?result=failed") {
		t.Errorf("redirected to %q", got)
	}
}

// A sync that a renewal or a removal ends is counted once, with the code that is stored.
func TestAnEndedRunningSyncIsCounted(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	start := func() {
		b.owner("UPDATE bank_sync_runs SET state = 'running', lease_expires_at = now() + interval '1 hour' WHERE state = 'queued'")
	}
	start()
	if got := b.back(b.consent(c), b.cookies); got != connection.Connected {
		t.Fatalf("renewal: %s", got)
	}
	if want := []string{connection.CodeRenewed}; !slices.Equal(b.counted, want) {
		t.Errorf("after the renewal %v, want %v", b.counted, want)
	}
	b.synced(c, "succeeded  7")

	b.sync(c)
	start()
	call[any](b.person, http.MethodDelete, b.path(c), nil, http.StatusNoContent)
	b.work()
	if want := []string{connection.CodeRenewed, "succeeded", connection.CodeUnavailable}; !slices.Equal(b.counted, want) {
		t.Errorf("after the removal %v, want %v", b.counted, want)
	}
	b.clean()
}

func TestAFailedReadMovesNothing(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	b.stub.FailPage(2)
	c := b.assign(b.connect())
	b.synced(c, "failed bank_unavailable 0")
	if len(b.transactions()) != 0 || current(b.connection(c)).SyncedUntil != nil {
		t.Errorf("%d transactions after a failed page", len(b.transactions()))
	}
	b.stub.FailPage(0)
	b.sync(c)
	b.synced(c, "succeeded  7")

	// A run whose lease ended starts again.
	b.sync(c)
	b.owner("UPDATE bank_sync_runs SET state = 'running', lease_expires_at = now() + interval '1 hour' WHERE state = 'queued'")
	if worked, err := b.worker.Once(t.Context()); worked || err != nil {
		t.Fatalf("a claimed run was taken: %v %v", worked, err)
	}
	b.owner("UPDATE bank_sync_runs SET lease_expires_at = now() - interval '1 second' WHERE state = 'running'")
	b.synced(c, "succeeded  0")
	b.clean()
}

func TestTheSchedule(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.synced(c, "succeeded  7")
	// The next scheduled sync is due 8 hours after the last one.
	if got := b.scheduled(); got != 0 {
		t.Fatalf("%d queued at once", got)
	}
	b.age(7 * time.Hour)
	if got := b.scheduled(); got != 0 {
		t.Fatalf("%d queued after 7 hours", got)
	}
	b.age(time.Hour + time.Minute)
	if got := b.scheduled(); got != 1 {
		t.Fatalf("%d queued after 8 hours", got)
	}
	// A waiting sync stays the only one.
	if got := b.scheduled(); got != 1 {
		t.Fatalf("%d queued twice", got)
	}
	b.synced(c, "succeeded  0")
}

func TestTheLimitsOfSyncs(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.work()
	// 4 syncs in 24 hours, the one after the assignment included.
	for range 3 {
		b.sync(c)
		b.work()
	}
	w := b.do(http.MethodPost, b.path(c)+"/sync", nil)
	refused(b.person, http.MethodPost, b.path(c)+"/sync", nil, http.StatusTooManyRequests, gen.BankSyncLimit)
	if w.Header().Get("Retry-After") == "" || b.connection(c).NextSyncAt == nil {
		t.Errorf("no time to try again: %v", w.Header())
	}
	b.age(25 * time.Hour)
	b.sync(c)
	b.synced(c, "succeeded  0")
	b.clean()
}

func TestTheScheduleLeavesOneSyncToThePerson(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.work()
	b.owner("UPDATE bank_sync_runs SET scheduled = true")
	for range 2 {
		b.sync(c)
		b.work()
	}
	b.owner("UPDATE bank_sync_runs SET scheduled = true, created_at = created_at - interval '9 hours'")
	if got := b.scheduled(); got != 0 {
		t.Errorf("a fourth scheduled sync: %d queued", got)
	}
	b.sync(c)
}

func TestARateLimitPausesTheSyncs(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	b.stub.SetRateLimited(true)
	c := b.assign(b.connect())
	b.synced(c, "failed bank_rate_limited 0")
	refused(b.person, http.MethodPost, b.path(c)+"/sync", nil, http.StatusTooManyRequests, gen.BankSyncLimit)
	b.stub.SetRateLimited(false)
	b.age(5 * time.Hour)
	if got := b.scheduled(); got != 0 {
		t.Errorf("queued within the pause: %d", got)
	}
	b.age(time.Hour + time.Minute)
	if got := b.scheduled(); got != 1 {
		t.Errorf("after the pause: %d queued", got)
	}
}

func TestAnEndedConsent(t *testing.T) {
	for state, end := range map[string]func(*bankstub.Server){
		"expired": (*bankstub.Server).ExpireSessions, "revoked": (*bankstub.Server).RevokeSessions,
	} {
		t.Run(state, func(t *testing.T) {
			b := newBanking(t)
			b.addApplication()
			c := b.assign(b.connect())
			b.work()
			end(b.stub)
			b.sync(c)
			b.synced(c, "failed consent_"+state+" 0")
			if got := b.connection(c).State; string(got) != state {
				t.Errorf("state = %s", got)
			}
			refused(b.person, http.MethodPost, b.path(c)+"/sync", nil, http.StatusConflict, gen.BankConnectionNotActive)
			b.age(48 * time.Hour)
			if got := b.scheduled(); got != 0 {
				t.Errorf("%d queued", got)
			}
			// It can still be removed.
			call[struct{}](b.person, http.MethodDelete, b.path(c), nil, http.StatusNoContent)
			b.clean()
		})
	}
}

func TestSyncsStopWhenThePersonOfTheConsentLeaves(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.work()
	second := b.join("member@example.com", "owner")
	b.sync(c)
	b.owner("UPDATE memberships SET removed_at = now() WHERE user_id = (SELECT id FROM users WHERE email = $1)", ada)
	b.work()
	b.person = second
	got := b.connection(c)
	if got.ConsentByMember || got.NextScheduledAt != nil || got.LastSync.State != "failed" {
		t.Errorf("connection = %+v", got)
	}
	refused(second, http.MethodPost, b.path(c)+"/sync", nil, http.StatusConflict, gen.BankConnectionNotActive)
	b.age(48 * time.Hour)
	if n := b.scheduled(); n != 0 {
		t.Errorf("%d queued", n)
	}
	// An owner renews the consent, and it is read again.
	if result := b.back(b.consent(c), second.cookies); result != connection.Connected {
		t.Fatalf("renewal: %s", result)
	}
	b.synced(c, "succeeded  0")
}

func TestAStateWorksOnceForItsPersonAndForTenMinutes(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.add()
	other := b.join("second@example.com", "owner")

	theirs := b.f.person(bob).taxed()

	address := b.consent(c)
	if got := b.back(address, nil); got != connection.Failed {
		t.Errorf("without a session: %s", got)
	}
	if got := b.back(address, other.cookies); got != connection.Failed {
		t.Errorf("another person: %s", got)
	}
	if got := b.back(address, b.cookies); got != connection.Connected {
		t.Errorf("its person: %s", got)
	}
	if got := b.back(address, b.cookies); got != connection.Failed {
		t.Errorf("a second time: %s", got)
	}

	address = b.consent(c)
	b.f.clock.Advance(11 * time.Minute)
	if got := b.back(address, b.cookies); got != connection.Failed {
		t.Errorf("after ten minutes: %s", got)
	}

	refusedConsent := b.consent(c)
	query := refusedConsent.Query()
	query.Del("code")
	query.Set("error", "access_denied")
	refusedConsent.RawQuery = query.Encode()
	if got := b.back(refusedConsent, b.cookies); got != connection.Refused {
		t.Errorf("refused at the bank: %s", got)
	}

	// Without the id of a business there is no page to go to.
	w := b.f.do(request{method: http.MethodGet, path: "/v1/bank-callback?state=de-DE.nonsense&code=x", cookies: b.cookies})
	if w.Code != http.StatusFound || w.Header().Get("Location") != appURL+"/de-DE/" {
		t.Errorf("%d %s", w.Code, w.Header().Get("Location"))
	}
	// Another business knows nothing of the connection.
	refused(theirs.person, http.MethodDelete, theirs.base+"/bank-connections/"+c.Id.String(), nil, http.StatusNotFound, gen.NotFound)
	b.clean()
}

func TestTheCallbackIsRateLimited(t *testing.T) {
	f := newFixture(t)
	codes := []int{}
	for range 21 {
		codes = append(codes, f.do(request{method: http.MethodGet, path: "/v1/bank-callback"}).Code)
	}
	if !slices.Contains(codes, http.StatusTooManyRequests) {
		t.Errorf("codes = %v", codes)
	}
}

func TestAssignmentRules(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.connect()
	before := current(c)
	assign := func(c gen.BankConnection, to any) object {
		return object{"accounts": []object{{"id": current(c).Id, "money_account_id": to}}}
	}
	cash := call[gen.MoneyAccount](b.person, http.MethodPost, b.base+"/money-accounts", object{"type": "cash", "name": "Cash"}, http.StatusCreated)
	refused(b.person, http.MethodPut, b.path(c)+"/accounts", assign(c, cash.Id), http.StatusBadRequest, gen.InvalidRequest)
	b.assign(c)

	// The same bank account through another connection.
	second := b.connect()
	other := call[gen.MoneyAccount](b.person, http.MethodPost, b.base+"/money-accounts", object{"type": "bank", "name": "Other"}, http.StatusCreated)
	refused(b.person, http.MethodPut, b.path(second)+"/accounts", assign(second, other.Id), http.StatusConflict, gen.BankAccountMismatch)

	// A file of another account of the bank.
	call[struct{}](b.person, http.MethodDelete, b.path(second), nil, http.StatusNoContent)
	file := strings.ReplaceAll(string(camtFile("2026-01-15")), bankstub.CurrentIBAN, bankstub.SavingsIBAN)
	call[gen.BankImport](b.person, http.MethodPost, b.base+"/money-accounts/"+other.Id.String()+"/bank-imports",
		upload{name: "k.xml", content: []byte(file)}, http.StatusCreated)
	refused(b.person, http.MethodPut, b.path(c)+"/accounts", assign(c, other.Id), http.StatusConflict, gen.BankAccountMismatch)

	// No money account reads it no more.
	got := call[gen.BankConnection](b.person, http.MethodPut, b.path(c)+"/accounts", assign(c, nil), http.StatusOK)
	if current(got).MoneyAccountId != nil || current(got).Id != before.Id {
		t.Errorf("accounts = %+v", got.Accounts)
	}
}

func TestAKeyThatCannotBeOpened(t *testing.T) {
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	b.work()
	another, err := seal.New(bytes.Repeat([]byte{9}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	b.connections.Secrets = another
	b.sync(c)
	b.synced(c, "failed application_unreadable 0")
	refused(b.person, http.MethodGet, b.base+"/banks?country=DE", nil, http.StatusConflict, gen.BankApplicationUnreadable)
	// The connection and the application are removed and added again.
	call[struct{}](b.person, http.MethodDelete, b.path(c), nil, http.StatusNoContent)
	call[struct{}](b.person, http.MethodDelete, b.base+"/bank-application", nil, http.StatusNoContent)
	b.addApplication()
}

func TestTheConnectionIsOffWithoutAKey(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	setup := call[gen.BankApplicationSetup](s.person, http.MethodGet, s.base+"/bank-application", nil, http.StatusOK)
	if setup.Enabled || setup.Application != nil {
		t.Errorf("setup = %+v", setup)
	}
	x := "/0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e"
	for _, o := range []operation{
		{"POST", "/bank-application", "", object{"application_id": "a", "private_key": "k"}},
		{"DELETE", "/bank-application", "", nil},
		{"GET", "/banks?country=DE", "", nil},
		{"GET", "/bank-connections", "", nil},
		{"POST", "/bank-connections", "", object{"bank_name": "x", "country": "DE", "psu_type": "business"}},
		{"DELETE", "/bank-connections" + x, "", nil},
		{"POST", "/bank-connections" + x + "/authorize", "", object{"locale": "en-US"}},
		{"PUT", "/bank-connections" + x + "/accounts", "", object{"accounts": []object{}}},
		{"POST", "/bank-connections" + x + "/sync", "", nil},
	} {
		refused(s.person, o.method, s.base+o.path, o.body, http.StatusConflict, gen.BankConnectionOff)
	}
}

func TestDeletionEndsBankConsent(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	other := b.join(bob, "owner")
	b.consent(c)
	b.sync(c)
	proof := object{"challenge": b.proveDeletion(ada)}
	call[object](b.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
	if err := b.f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := b.f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.person = other
	got := b.connection(c)
	if got.State != "revoked" || current(got).MoneyAccountId == nil || b.stub.EndedSessions() != 1 {
		t.Fatalf("after deletion: %v, %d sessions ended", got.State, b.stub.EndedSessions())
	}
	b.work()
	if got := b.f.rows("SELECT state || ':' || error_code FROM bank_sync_runs WHERE bank_connection_id=$1", c.Id); !slices.Equal(got, []string{"failed:" + connection.CodeRevoked}) {
		t.Fatal(got)
	}
	if got := b.f.rows("SELECT id::text FROM bank_connections WHERE id=$1 AND auth_state_user_id IS NOT NULL", c.Id); len(got) != 0 {
		t.Fatal("the pending authorization survived")
	}
	if got := b.back(b.consent(c), b.cookies); got != connection.Connected {
		t.Fatal(got)
	}
	if current(b.connection(c)).MoneyAccountId == nil {
		t.Fatal("lost the assignment after renewal")
	}
}

func TestDeletionEndsAllBusinessConsents(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	b.addApplication()
	b.connect()
	owner := b.person
	b.person = b.join(bob, "owner")
	b.connect()
	call[struct{}](owner, http.MethodDelete, b.base+"/members/"+b.userID(), nil, http.StatusNoContent)
	b.person = owner
	proof := object{"challenge": b.proveDeletion(ada), "business_ids": []string{b.id}}
	call[object](b.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
	if err := b.f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if b.stub.EndedSessions() != 2 || len(b.f.rows("SELECT id::text FROM businesses WHERE id=$1", b.id)) != 0 {
		t.Fatal("business or consent left")
	}
}

func TestDeletionRetriesBankFailure(t *testing.T) {
	t.Parallel()
	for _, expired := range []bool{false, true} {
		b := newBanking(t)
		b.addApplication()
		c := b.connect()
		original := b.connections.Provider
		unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(unavailable.Close)
		b.connections.Provider = enablebanking.New(unavailable.URL, nil)
		proof := object{"challenge": b.proveDeletion(ada), "business_ids": []string{b.id}}
		call[object](b.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
		if err := b.f.auth.CleanUp(t.Context()); err == nil {
			t.Fatal("cleanup finished despite the bank failure")
		}
		if got := b.f.rows("SELECT id::text FROM bank_connections WHERE id=$1 AND session_id IS NOT NULL", c.Id); len(got) != 1 {
			t.Fatal("the session was lost before retry")
		}
		if expired {
			b.f.clock.Advance(24 * time.Hour)
		} else {
			b.connections.Provider = original
		}
		if err := b.f.auth.CleanUp(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := b.f.rows("SELECT id::text FROM businesses WHERE id=$1", b.id); len(got) != 0 {
			t.Fatal("the business was left behind")
		}
		if (b.stub.EndedSessions() == 0) != expired {
			t.Fatal("unexpected remote revocation")
		}
	}
}

func TestDeletionEndsFormerMembersConsent(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	// More businesses than one page of consents, none with a current membership.
	id := b.userID()
	const count = 11
	for i := range count {
		if i > 0 {
			b.books = b.person.taxed()
		}
		b.addApplication()
		b.connect()
		other := b.join(bob, "owner")
		call[struct{}](other, http.MethodDelete, b.base+"/members/"+id, nil, http.StatusNoContent)
	}
	call[object](b.person, http.MethodPost, deletePath, object{"challenge": b.proveDeletion(ada)}, http.StatusAccepted)
	if err := b.f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if b.stub.EndedSessions() != count || len(b.f.rows("SELECT id::text FROM bank_connections WHERE state='revoked' AND session_id IS NULL")) != count {
		t.Fatal("former member's consent survived")
	}
}

func TestRenewalDuringDeletion(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	b.addApplication()
	c := b.connect()
	other := b.join(bob, "owner")
	call[object](b.person, http.MethodPost, deletePath, object{"challenge": b.proveDeletion(ada)}, http.StatusAccepted)
	b.person = other
	back := b.consent(c)
	original := b.connections.Provider
	// Renew when the old session is being ended, before the cleanup takes the business lock.
	ending := make(chan struct{})
	renewed := make(chan struct{})
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(ending)
		<-renewed
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(relay.Close)
	b.connections.Provider = enablebanking.New(relay.URL, nil)
	finished := make(chan error, 1)
	go func() { finished <- b.f.auth.CleanUp(t.Context()) }()
	select {
	case err := <-finished:
		t.Fatalf("cleanup returned before ending the session: %v", err)
	case <-ending:
	}
	func() {
		defer close(renewed)
		b.connections.Provider = original
		if b.back(back, other.cookies) != connection.Connected {
			t.Fatal("renewal failed")
		}
	}()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if got := b.connection(c); got.State != "active" {
		t.Fatal("renewal was revoked")
	}
}

func TestDeletionWithUnreadableSession(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	b.addApplication()
	c := b.connect()
	other := b.join(bob, "owner")
	b.owner("UPDATE bank_connections SET session_id = 'broken' WHERE id=$1", c.Id)
	call[object](b.person, http.MethodPost, deletePath, object{"challenge": b.proveDeletion(ada)}, http.StatusAccepted)
	if err := b.f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.person = other
	if b.stub.EndedSessions() != 0 || b.connection(c).State != "revoked" {
		t.Fatal("unreadable session was not retired locally")
	}
}

func TestRunningSyncDuringDeletion(t *testing.T) {
	t.Parallel()
	b := newBanking(t)
	b.addApplication()
	c := b.assign(b.connect())
	other := b.join(bob, "owner")
	b.sync(c)
	reading, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		once.Do(func() { close(reading); <-resume })
		b.stub.ServeHTTP(w, r)
	}))
	t.Cleanup(relay.Close)
	b.connections.Provider = enablebanking.New(relay.URL, nil)
	done := make(chan error, 1)
	go func() { _, err := b.worker.Once(t.Context()); done <- err }()
	func() {
		defer close(resume)
		select {
		case <-reading:
		case err := <-done:
			t.Fatalf("sync returned before reading: %v", err)
		}
		call[object](b.person, http.MethodPost, deletePath, object{"challenge": b.proveDeletion(ada)}, http.StatusAccepted)
		if err := b.f.auth.CleanUp(t.Context()); err == nil {
			t.Fatal("expected a retry")
		}
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	b.person = other
	if len(b.transactions()) != 0 || len(b.imports()) != 0 {
		t.Fatal("imported after membership ended")
	}
}
