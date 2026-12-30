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

func handoverPermission(method, pattern string) string {
	switch pattern {
	case "POST /v1/businesses/{business_id}/quotes":
		if method == http.MethodPost {
			return "createQuote"
		}
	case "GET /v1/businesses/{business_id}/customers":
		if method == http.MethodGet {
			return "listCustomers"
		}
	case "GET /v1/businesses/{business_id}/customers/{customer_id}":
		if method == http.MethodGet {
			return "getCustomer"
		}
	}
	return ""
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
			user, err = s.Auth.AuthenticateKey(r, handoverPermission(r.Method, pattern))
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
		if user.Handover && writing(r.Method) {
			keys := r.Header.Values("Idempotency-Key")
			if len(keys) != 1 || len(keys[0]) != 36 || uuid.Validate(keys[0]) != nil {
				writeProblemError(w, problem.Invalid("Idempotency-Key", "supply one UUID"))
				return
			}
		}
		if !user.Handover && writing(r.Method) && origin == "" {
			writeForbidden(w, "The Origin header is missing.")
			return
		}
		if !user.Handover && writing(r.Method) && !s.Auth.ProvesOrigin(r, user) {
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
}

func newLimits(now func() time.Time) limits {
	return limits{bankReturn: auth.NewLimiter(20, time.Minute, now)}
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
