// SPDX-License-Identifier: Elastic-2.0

// Package bankstub is a fake Enable Banking API for tests and Compose. It authorizes at once and
// cannot verify a signature, so it never runs where real data is.
package bankstub

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBody         = 1 << 16
	consentSeconds  = 180 * 24 * 60 * 60
	codeExpired     = "EXPIRED_SESSION"
	codeRevoked     = "REVOKED_SESSION"
	codeClosed      = "CLOSED_SESSION"
	codeRateLimit   = "ASPSP_RATE_LIMIT_EXCEEDED"
	codeRejected    = "UNAUTHORIZED_ACCESS"
	codeWrongInput  = "WRONG_REQUEST_PARAMETERS"
	codeServerError = "ASPSP_ERROR"
)

// Options configure a Server.
type Options struct {
	// BrowserURL is the base URL the browser reaches the stub at. Empty means the host of the
	// request.
	BrowserURL string
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
}

// Server is the fake API. It is safe for concurrent use.
type Server struct {
	browserURL string
	now        func() time.Time
	mux        *http.ServeMux

	mu          sync.Mutex
	accounts    [2][]entry
	codes       map[string]time.Time // code to the end of the consent
	sessions    map[string]*session
	uids        map[string]uid
	rateLimited bool
	rejected    bool
	failPage    int
	ended       int
	psuType     string
	withheld    [2]bool
}

type entry struct {
	Entry
	date  string
	cents int64
}

type session struct {
	// failure is the error code the session answers with, empty while it works.
	failure    string
	validUntil time.Time
	uids       [2]string
}

type uid struct {
	session *session
	account int
}

// New returns a Server. The dates of the history are fixed now, so they stay the same for as long
// as the server runs.
func New(o Options) *Server {
	s := &Server{
		browserURL: strings.TrimSuffix(o.BrowserURL, "/"),
		now:        o.Now,
		mux:        http.NewServeMux(),
		codes:      map[string]time.Time{},
		sessions:   map[string]*session{},
		uids:       map[string]uid{},
	}
	if s.now == nil {
		s.now = time.Now
	}

	for i, list := range history() {
		for _, e := range list {
			cents, _ := parseCents(e.Amount)
			s.accounts[i] = append(s.accounts[i], entry{Entry: e, date: s.day(e.DaysAgo), cents: cents})
		}
	}

	s.mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	s.mux.HandleFunc("GET /authorize", s.authorize)
	s.mux.HandleFunc("GET /aspsps", s.api(s.banks))
	s.mux.HandleFunc("POST /auth", s.api(s.startAuth))
	s.mux.HandleFunc("POST /sessions", s.api(s.createSession))
	s.mux.HandleFunc("DELETE /sessions/{id}", s.api(s.endSession))
	s.mux.HandleFunc("GET /accounts/{uid}/transactions", s.api(s.account(s.transactions)))

	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// ExpireSessions lets every existing session answer that its consent expired.
func (s *Server) ExpireSessions() { s.failSessions(codeExpired) }

// RevokeSessions lets every existing session answer that its consent was revoked.
func (s *Server) RevokeSessions() { s.failSessions(codeRevoked) }

func (s *Server) failSessions(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, v := range s.sessions {
		if v.failure == "" {
			v.failure = code
		}
	}
}

// SetRateLimited lets every call for account data answer that the bank limits the requests.
func (s *Server) SetRateLimited(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rateLimited = on
}

// SetRejectApplications lets every API call, the bank list included, answer 401.
func (s *Server) SetRejectApplications(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejected = on
}

// FailPage lets the n-th and every later transaction page of an account answer 500. Zero ends it.
func (s *Server) FailPage(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failPage = n
}

// EndedSessions counts the sessions ended by the API.
func (s *Server) EndedSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ended
}

// PSUType is the kind of account holder the last consent was started for.
func (s *Server) PSUType() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.psuType
}

// Withhold leaves an account out of every later session, as when a person renews a consent without
// it.
func (s *Server) Withhold(accountIndex int) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.withheld[accountIndex] = true

	return nil
}

// AddTransaction adds an entry to the account with the index CurrentAccount or SavingsAccount.
func (s *Server) AddTransaction(accountIndex int, e Entry) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}

	cents, err := parseCents(e.Amount)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[accountIndex] = append(s.accounts[accountIndex], entry{Entry: e, date: s.day(e.DaysAgo), cents: cents})

	return nil
}

var amountPattern = regexp.MustCompile(`^-?[0-9]{1,12}(\.[0-9]{1,2})?$`)

func parseCents(amount string) (int64, error) {
	if !amountPattern.MatchString(amount) {
		return 0, errors.New("bankstub: invalid amount")
	}

	whole, fraction, _ := strings.Cut(amount, ".")

	return strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
}

func formatCents(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}

	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

func (s *Server) day(ago int) string {
	return s.now().UTC().AddDate(0, 0, -ago).Format(time.DateOnly)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"code": status, "error": code, "message": "stub error"})
}

// api checks the token of a call.
func (s *Server) api(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		rejected := s.rejected
		s.mu.Unlock()

		if rejected || !wellFormed(r.Header.Get("Authorization")) {
			fail(w, http.StatusUnauthorized, codeRejected)

			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next(w, r)
	}
}

// wellFormed reports whether the header holds an RS256 JWT with a key id.
func wellFormed(header string) bool {
	token, ok := strings.CutPrefix(header, "Bearer ")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 {
		return false
	}

	var decoded [3][]byte
	for i, p := range parts {
		b, err := base64.RawURLEncoding.DecodeString(p)
		if err != nil || len(b) == 0 {
			return false
		}
		decoded[i] = b
	}

	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}

	return json.Unmarshal(decoded[0], &head) == nil && head.Alg == "RS256" && head.Kid != "" && json.Valid(decoded[1])
}

func (s *Server) banks(w http.ResponseWriter, r *http.Request) {
	list := []map[string]any{}
	if c := r.URL.Query().Get("country"); c == "" || c == BankCountry {
		list = append(list, map[string]any{
			"name": BankName, "country": BankCountry, "psu_types": []string{"personal", "business"},
			"maximum_consent_validity": consentSeconds,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"aspsps": list})
}

func webURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)

	return u, err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *Server) startAuth(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Access struct {
			ValidUntil time.Time `json:"valid_until"`
		} `json:"access"`
		ASPSP struct {
			Name    string `json:"name"`
			Country string `json:"country"`
		} `json:"aspsp"`
		State       string `json:"state"`
		RedirectURL string `json:"redirect_url"`
		PSUType     string `json:"psu_type"`
	}

	err := json.NewDecoder(r.Body).Decode(&in)
	_, ok := webURL(in.RedirectURL)
	if err != nil || !ok || in.State == "" || (in.PSUType != "personal" && in.PSUType != "business") || in.ASPSP.Name != BankName || in.ASPSP.Country != BankCountry || in.Access.ValidUntil.IsZero() {
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}

	s.mu.Lock()
	s.psuType = in.PSUType
	s.mu.Unlock()

	base := s.browserURL
	if base == "" {
		base = "http://" + r.Host
	}

	query := url.Values{
		"redirect_url": {in.RedirectURL},
		"state":        {in.State},
		"valid_until":  {in.Access.ValidUntil.Format(time.RFC3339)},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url":              base + "/authorize?" + query.Encode(),
		"authorization_id": rand.Text(),
	})
}

// authorize is the page of the bank. It grants at once and sends the browser back.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target, ok := webURL(q.Get("redirect_url"))
	until, err := time.Parse(time.RFC3339, q.Get("valid_until"))
	if !ok || err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)

		return
	}

	code := rand.Text()
	s.mu.Lock()
	s.codes[code] = until
	s.mu.Unlock()

	back := target.Query()
	back.Set("code", code)
	back.Set("state", q.Get("state"))
	target.RawQuery = back.Encode()
	// The stub redirects wherever it is told, as it serves tests and Compose only.
	http.Redirect(w, r, target.String(), http.StatusFound) //nolint:gosec // see above
}

var accountInfo = [2]struct{ iban, name, kind, hash string }{
	CurrentAccount: {CurrentIBAN, CurrentName, "CACC", "stub-hash-current"},
	SavingsAccount: {SavingsIBAN, SavingsName, "SVGS", "stub-hash-savings"},
}

func accountJSON(id string, i int) map[string]any {
	a := accountInfo[i]

	return map[string]any{
		"uid": id, "identification_hash": a.hash, "account_id": map[string]any{"iban": a.iban},
		"name": a.name, "currency": "EUR", "cash_account_type": a.kind,
	}
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)

	s.mu.Lock()
	defer s.mu.Unlock()

	until, ok := s.codes[in.Code]
	if !ok {
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}
	delete(s.codes, in.Code)

	id := rand.Text()
	v := &session{validUntil: until}
	accounts := []map[string]any{}
	for i := range v.uids {
		if s.withheld[i] {
			continue
		}
		v.uids[i] = rand.Text()
		s.uids[v.uids[i]] = uid{session: v, account: i}
		accounts = append(accounts, accountJSON(v.uids[i], i))
	}
	s.sessions[id] = v

	writeJSON(w, http.StatusOK, map[string]any{
		"session_id": id,
		"accounts":   accounts,
		"aspsp":      map[string]any{"name": BankName, "country": BankCountry},
		"access":     map[string]any{"valid_until": until.Format(time.RFC3339)},
	})
}

// lookup returns the session, or answers why it cannot be used. An unknown one is closed, as
// after a restart of the stub. The caller holds the lock.
func (s *Server) lookup(w http.ResponseWriter, v *session) bool {
	switch {
	case v == nil:
		fail(w, http.StatusUnauthorized, codeClosed)
	case v.failure != "":
		fail(w, http.StatusUnauthorized, v.failure)
	default:
		return true
	}

	return false
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := s.sessions[r.PathValue("id")]
	if !s.lookup(w, v) {
		return
	}

	v.failure = codeClosed
	s.ended++
	w.WriteHeader(http.StatusNoContent)
}

// account resolves the uid of a call. The next handler runs with the lock held.
func (s *Server) account(next func(http.ResponseWriter, *http.Request, int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()

		u, ok := s.uids[r.PathValue("uid")]
		if !s.lookup(w, u.session) || !ok {
			return
		}

		if s.rateLimited {
			fail(w, http.StatusTooManyRequests, codeRateLimit)

			return
		}

		next(w, r, u.account)
	}
}

// transactions serves the history in two pages, newest first. It ignores the date filter, as some
// banks do.
func (s *Server) transactions(w http.ResponseWriter, r *http.Request, i int) {
	page := 1
	switch r.URL.Query().Get("continuation_key") {
	case "":
	case "page-2":
		page = 2
	default:
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}

	if s.failPage > 0 && page >= s.failPage {
		fail(w, http.StatusInternalServerError, codeServerError)

		return
	}

	all := slices.Clone(s.accounts[i])
	slices.SortStableFunc(all, func(a, b entry) int { return strings.Compare(b.date, a.date) })

	half := (len(all) + 1) / 2
	rows, next := all[:half], any("page-2")
	if page == 2 {
		rows, next = all[half:], nil
	}

	list := []map[string]any{}
	for _, e := range rows {
		list = append(list, transactionJSON(e))
	}

	writeJSON(w, http.StatusOK, map[string]any{"transactions": list, "continuation_key": next})
}

func transactionJSON(e entry) map[string]any {
	indicator, party, cents := "CRDT", "debtor", e.cents
	if cents < 0 {
		indicator, party, cents = "DBIT", "creditor", -cents
	}

	status := "BOOK"
	if e.Pending {
		status = "PDNG"
	}

	t := map[string]any{
		// A bank may give the same entry a new id on every call.
		"transaction_id":         rand.Text(),
		"transaction_amount":     map[string]any{"currency": "EUR", "amount": formatCents(cents)},
		"credit_debit_indicator": indicator,
		"status":                 status,
		"booking_date":           e.date,
		"value_date":             e.date,
		"remittance_information": []string{e.Purpose},
		"bank_transaction_code":  map[string]any{"code": "PMNT"},
	}
	if e.Reference != "" {
		t["entry_reference"] = e.Reference
	}
	if e.Counterparty != "" {
		t[party] = map[string]any{"name": e.Counterparty}
	}
	if e.CounterpartyIBAN != "" {
		t[party+"_account"] = map[string]any{"iban": e.CounterpartyIBAN}
	}
	if e.MerchantCode != "" {
		t["merchant_category_code"] = e.MerchantCode
	}

	return t
}
