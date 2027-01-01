// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// accountRoutes belong to accounts-go.
var accountRoutes = []string{"/v1/account-deletions/", "/v1/email-confirmations/", "/v1/accounts/", "/v1/sessions", "/v1/sessions/", "/v1/oidc/", "/v1/sign-in-methods"}

// publicRoutes need no session. Every other route needs one, and the
// routes of accounts-go decide for themselves.
var publicRoutes = []string{
	"GET /healthz",
	"GET /readyz",
	// The return from a bank checks the session itself, so that it can answer with a redirect.
	"GET " + connection.CallbackPath,
}

// guardedMux registers every route behind the check of who calls.
type guardedMux struct {
	mux    *http.ServeMux
	server *server
}

func (g *guardedMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	g.mux.HandleFunc(pattern, g.server.guard(pattern, h))
}

func (g *guardedMux) ServeHTTP(w http.ResponseWriter, r *http.Request) { g.mux.ServeHTTP(w, r) }

type userKey struct{}

func userFrom(ctx context.Context) auth.User {
	u, _ := ctx.Value(userKey{}).(auth.User)
	return u
}

func writing(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (s *server) clientKey(r *http.Request) string { return auth.ClientKey(r, s.TrustedProxyHeader) }

var tokenPermissions = map[string]string{
	"GET /v1/businesses/{business_id}":                                                 "read",
	"GET /v1/businesses/{business_id}/vat-regime-periods":                              "read",
	"GET /v1/businesses/{business_id}/number-series":                                   "read",
	"GET /v1/businesses/{business_id}/customers":                                       "listCustomers",
	"POST /v1/businesses/{business_id}/customers":                                      "full",
	"GET /v1/businesses/{business_id}/customers/{customer_id}":                         "getCustomer",
	"PUT /v1/businesses/{business_id}/customers/{customer_id}":                         "full",
	"POST /v1/businesses/{business_id}/customers/{customer_id}/archive":                "full",
	"POST /v1/businesses/{business_id}/customers/{customer_id}/unarchive":              "full",
	"GET /v1/businesses/{business_id}/overview":                                        "read",
	"GET /v1/businesses/{business_id}/invoices":                                        "read",
	"POST /v1/businesses/{business_id}/invoices":                                       "draft",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}":                           "read",
	"PUT /v1/businesses/{business_id}/invoices/{invoice_id}":                           "full",
	"DELETE /v1/businesses/{business_id}/invoices/{invoice_id}":                        "full",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/issue":                    "full",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/correct":                  "full",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/cancel":                   "full",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/pdf":                       "read",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/xrechnung":                 "read",
	"GET /v1/businesses/{business_id}/quotes":                                          "read",
	"POST /v1/businesses/{business_id}/quotes":                                         "createQuote",
	"GET /v1/businesses/{business_id}/quotes/{quote_id}":                               "read",
	"PUT /v1/businesses/{business_id}/quotes/{quote_id}":                               "full",
	"DELETE /v1/businesses/{business_id}/quotes/{quote_id}":                            "full",
	"POST /v1/businesses/{business_id}/quotes/{quote_id}/issue":                        "full",
	"GET /v1/businesses/{business_id}/quotes/{quote_id}/pdf":                           "read",
	"POST /v1/businesses/{business_id}/quotes/{quote_id}/convert":                      "full",
	"GET /v1/businesses/{business_id}/money-accounts":                                  "read",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/payments":                  "read",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/payments":                 "full",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/write-offs":                "read",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/write-offs":               "full",
	"POST /v1/businesses/{business_id}/write-offs/{write_off_id}/reverse":              "full",
	"GET /v1/businesses/{business_id}/other-income":                                    "read",
	"POST /v1/businesses/{business_id}/other-income":                                   "full",
	"GET /v1/businesses/{business_id}/bookings/{booking_id}":                           "read",
	"PUT /v1/businesses/{business_id}/bookings/{booking_id}/receipt":                   "full",
	"POST /v1/businesses/{business_id}/bookings/{booking_id}/reverse":                  "full",
	"POST /v1/businesses/{business_id}/money-accounts/{money_account_id}/bank-imports": "full",
	"GET /v1/businesses/{business_id}/bank-imports":                                    "read",
	"GET /v1/businesses/{business_id}/bank-transactions":                               "read",
	"GET /v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}":         "read",
	"POST /v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}/mark":   "full",
	"POST /v1/businesses/{business_id}/bookings/{booking_id}/match":                    "full",
	"POST /v1/businesses/{business_id}/bookings/{booking_id}/unmatch":                  "full",
	"GET /v1/businesses/{business_id}/receipts":                                        "read",
	"POST /v1/businesses/{business_id}/receipts":                                       "full",
	"GET /v1/businesses/{business_id}/receipts/{receipt_id}":                           "read",
	"GET /v1/businesses/{business_id}/receipts/{receipt_id}/content":                   "read",
	"GET /v1/businesses/{business_id}/receipts/{receipt_id}/e-invoice":                 "read",
	"GET /v1/businesses/{business_id}/expenses":                                        "read",
	"POST /v1/businesses/{business_id}/expenses":                                       "full",
	"GET /v1/businesses/{business_id}/assets":                                          "read",
	"POST /v1/businesses/{business_id}/assets":                                         "full",
	"GET /v1/businesses/{business_id}/assets/{asset_id}":                               "read",
	"POST /v1/businesses/{business_id}/assets/{asset_id}/reverse":                      "full",
	"POST /v1/businesses/{business_id}/assets/{asset_id}/dispose":                      "full",
	"POST /v1/businesses/{business_id}/assets/{asset_id}/reverse-disposal":             "full",
	"GET /v1/businesses/{business_id}/asset-purchases":                                 "read",
	"GET /v1/businesses/{business_id}/depreciation/{year}":                             "read",
	"GET /v1/businesses/{business_id}/payment-terms":                                   "read",
	"GET /v1/businesses/{business_id}/logo":                                            "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/income-surplus-statement":       "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/asset-schedule":                 "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/entries":                        "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/turn-of-year-entries":           "read",
	"POST /v1/businesses/{business_id}/bookings/{booking_id}/assign-tax-year":          "full",
	"GET /v1/businesses/{business_id}/tax-years/{year}/manual-amounts":                 "read",
	"POST /v1/businesses/{business_id}/tax-years/{year}/manual-amounts":                "full",
	"GET /v1/businesses/{business_id}/tax-years/{year}/closing-check":                  "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/closings":                       "read",
	"GET /v1/businesses/{business_id}/tax-years/{year}/filed-figures":                  "read",
	"POST /v1/businesses/{business_id}/tax-years/{year}/filed-figures":                 "full",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/mail-preview":              "full",
	"GET /v1/businesses/{business_id}/invoices/{invoice_id}/mail-attempts":             "full",
	"POST /v1/businesses/{business_id}/invoices/{invoice_id}/mail-attempts":            "full",
	"GET /v1/businesses/{business_id}/quotes/{quote_id}/mail-preview":                  "full",
	"GET /v1/businesses/{business_id}/quotes/{quote_id}/mail-attempts":                 "full",
	"POST /v1/businesses/{business_id}/quotes/{quote_id}/mail-attempts":                "full",
}

func tokenPermission(method, pattern string) string {
	if !strings.HasPrefix(pattern, method+" ") {
		return ""
	}
	return tokenPermissions[pattern]
}

// guard lets a request reach its route when the caller may call it. What a role may do is checked
// with the operation, in the transaction of its work.
func (s *server) guard(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if slices.Contains(publicRoutes, pattern) {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != s.AppURL {
			writeForbidden(w, "This origin is not allowed.")
			return
		}
		var user auth.User
		var err error
		if len(r.Header.Values("Authorization")) != 0 {
			user, err = s.Auth.AuthenticateKey(r, tokenPermission(r.Method, pattern))
		} else {
			user, err = s.Auth.Authenticate(r)
		}
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeUnauthenticated(w)
			return
		}
		if err != nil {
			writeInternal(w, r, "checking the session failed", err)
			return
		}
		// A browser names the origin of every writing request, so one without it is not the app.
		if user.Token {
			r = r.WithContext(business.WithToken(r.Context()))
		}
		if user.Token && tokenPermissions[pattern] == "createQuote" {
			keys := r.Header.Values("Idempotency-Key")
			if len(keys) != 1 || len(keys[0]) != 36 || uuid.Validate(keys[0]) != nil {
				writeProblemError(w, problem.Invalid("Idempotency-Key", "supply one UUID"))
				return
			}
		}
		if !user.Token && writing(r.Method) && origin == "" {
			writeForbidden(w, "The Origin header is missing.")
			return
		}
		if !user.Token && writing(r.Method) && !s.Auth.ProvesOrigin(r, user) {
			writeForbidden(w, "The X-CSRF-Token header does not match the session.")
			return
		}
		if raw := r.PathValue("business_id"); raw != "" && !s.belongs(w, r, raw, user.ID) {
			return
		}
		extendDeadlines(w, r, pattern)
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

// belongs answers 404 for a business the user is no member of: whether it exists is not said.
func (s *server) belongs(w http.ResponseWriter, r *http.Request, raw string, user uuid.UUID) bool {
	id, err := uuid.Parse(raw)
	if err != nil {
		writeNotFound(w)
		return false
	}
	check := business.Allow(id, user, business.ReadOnly)
	err = db.InBusinessTx(r.Context(), s.Pool, id, s.run(r.Context(), check))
	var p *problem.Error
	if errors.As(err, &p) {
		writeProblemError(w, p)
		return false
	}
	if err != nil {
		writeInternal(w, r, "checking the membership failed", err)
		return false
	}
	return true
}

func writeRateLimited(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
	WriteProblem(w, http.StatusTooManyRequests, gen.RateLimited, "Too many requests", "")
}

// limits are the rate limits of the process.
type limits struct {
	bankReturn *auth.Limiter
	previews   *previewLimiter
}

func newLimits(now func() time.Time) limits {
	return limits{bankReturn: auth.NewLimiter(20, time.Minute, now), previews: newPreviewLimiter(now)}
}

func securityHeadersMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Strict-Transport-Security", "max-age=31536000")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
}

// hostMiddleware answers only the configured hosts, which stops DNS rebinding. The probes are
// called by address. No list means no check.
func hostMiddleware(allowed []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probe := r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
			if len(allowed) > 0 && !probe && !hostAllowed(allowed, r.Host) {
				WriteProblem(w, http.StatusMisdirectedRequest, gen.InvalidRequest, "This host is not served", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostAllowed compares a Host header with the list. An entry without a port allows every port.
func hostAllowed(allowed []string, host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	return slices.ContainsFunc(allowed, func(a string) bool {
		return strings.EqualFold(a, host) || strings.EqualFold(a, name)
	})
}
