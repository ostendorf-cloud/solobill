// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The cookies as the library knows them. Over plain HTTP the browser gets other names, because it
// takes the prefix __Host- over HTTPS only.
const (
	sessionCookie = "__Host-solobill_session"
	csrfCookie    = "__Host-solobill_csrf"
	oidcCookie    = "__Host-solobill_oidc"
)

// cookieNames are the names in the browser.
type cookieNames struct {
	// plain is set for plain HTTP on a loopback address.
	plain         bool
	session, csrf string
}

func namesFor(plain bool) cookieNames {
	if plain {
		return cookieNames{true, localName(sessionCookie), localName(csrfCookie)}
	}
	return cookieNames{false, sessionCookie, csrfCookie}
}

func localName(name string) string {
	if rest, ok := strings.CutPrefix(name, "__Host-solobill_"); ok {
		return "solobill_local_" + rest
	}
	return name
}

func hostName(name string) string {
	if rest, ok := strings.CutPrefix(name, "solobill_local_"); ok {
		return "__Host-solobill_" + rest
	}
	return name
}

// legacyCookie names the cookies of the sign-in before accounts-go. They open nothing any more.
func legacyCookie(name string) bool {
	return name == "__Host-session" || name == "solobill_session" ||
		strings.HasPrefix(name, "__Host-login_") || strings.HasPrefix(name, "solobill_login_")
}

func one(r *http.Request, name string) string {
	if found := r.CookiesNamed(name); len(found) == 1 {
		return found[0].Value
	}
	return ""
}

func (s *Service) sessionOf(r *http.Request) string { return one(r, s.names.session) }

type outcomeKey struct{}

// outcome is what a rule of solobill says beyond the errors of the library.
type outcome struct {
	client           string
	providerEmailKey string
	confirmed        *businessConfirmation
	// refused says that nobody lets the person in, unchecked that solobill could not find out.
	refused, unchecked bool
}

func outcomeFrom(ctx context.Context) *outcome {
	o, _ := ctx.Value(outcomeKey{}).(*outcome)
	return o
}

// Handler serves the account routes of accounts-go. client names who calls, for the rate limits.
func (s *Service) Handler(client func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := &outcome{client: client(r)}
		answer := &captured{header: http.Header{}}
		ctx := context.WithValue(r.Context(), outcomeKey{}, o)
		r = r.WithContext(ctx)
		if r.Method == http.MethodPost && r.URL.Path == "/v1/accounts/current/deletion" {
			o.confirmed = &businessConfirmation{}
			if !o.confirmed.read(w, r) {
				return
			}
		}
		s.current.Load().handler.ServeHTTP(answer, s.toLibrary(r))

		switch path := r.URL.Path; {
		case o.unchecked && answer.status == http.StatusForbidden:
			// The session stays: the next request asks again.
			answer.problem(http.StatusInternalServerError, "internal")
		case path == "/v1/sign-in-methods" && answer.status == http.StatusOK:
			answer.withoutSignup()
		case path == "/v1/sessions/current" && r.Method == http.MethodGet && o.refused:
			// Nobody lets this person in any more, so the session ends here as it does everywhere.
			if err := s.store.Revoke(ctx, sha256.Sum256([]byte(s.sessionOf(r))), s.o.Now()); err != nil {
				s.o.Logger.ErrorContext(ctx, "ending a session failed", "error", err)
			}
			answer.problem(http.StatusUnauthorized, "unauthorized")
		default:
			s.welcome(ctx, answer)
		}
		for _, c := range r.Cookies() {
			if legacyCookie(c.Name) {
				gone := &http.Cookie{Name: c.Name, Path: "/", MaxAge: -1, HttpOnly: true, Secure: !s.names.plain, SameSite: http.SameSiteLaxMode} //nolint:gosec // Secure is off for plain HTTP on a loopback address only.
				answer.header.Add("Set-Cookie", gone.String())
			}
		}
		if s.names.plain {
			answer.toPlainHTTP()
		}
		answer.send(w)
	})
}

// welcome lets a person in whose session starts with this answer. When that fails, the session ends
// and the browser never sees it.
func (s *Service) welcome(ctx context.Context, answer *captured) {
	token := ""
	for _, c := range answer.cookies() {
		if c.Name == sessionCookie {
			token = c.Value
		}
	}
	if token == "" {
		return
	}
	digest := sha256.Sum256([]byte(token))
	c, _, err := s.store.Active(ctx, digest, s.o.Now())
	if err == nil {
		err = s.enter(ctx, c.Account)
	}
	if err == nil {
		return
	}
	if stop := s.store.Revoke(context.WithoutCancel(ctx), digest, s.o.Now()); stop != nil {
		s.o.Logger.ErrorContext(ctx, "ending a session failed", "error", stop)
	}
	answer.header.Del("Set-Cookie")
	if errors.Is(err, ErrNotAllowed) {
		answer.problem(http.StatusForbidden, "forbidden")
		return
	}
	s.o.Logger.ErrorContext(ctx, "letting a person in failed", "error", err)
	answer.problem(http.StatusInternalServerError, "internal")
}

// toLibrary translates a request over plain HTTP into the one the library expects.
func (s *Service) toLibrary(r *http.Request) *http.Request {
	if !s.names.plain {
		return r
	}
	out := r.Clone(r.Context())
	if out.Header.Get("Origin") == s.o.AppURL {
		out.Header.Set("Origin", s.secureOrigin())
	}
	out.Header.Del("Cookie")
	for _, c := range r.Cookies() {
		out.AddCookie(&http.Cookie{Name: hostName(c.Name), Value: c.Value}) //nolint:gosec // A cookie of a request has no attributes.
	}
	return out
}

// captured holds an answer of the library until solobill has added its part. The largest one is a
// profile picture.
type captured struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captured) Header() http.Header { return c.header }

func (c *captured) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *captured) Write(b []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	return c.body.Write(b)
}

func (c *captured) cookies() []*http.Cookie {
	return (&http.Response{Header: c.header}).Cookies()
}

// problem replaces the answer by one in the form of the library.
func (c *captured) problem(status int, code string) {
	c.replace(map[string]any{"status": status, "code": code, "detail": http.StatusText(status)})
	c.status = status
	c.header.Set("Content-Type", "application/problem+json")
}

func (c *captured) replace(v any) {
	c.body.Reset()
	// A bytes.Buffer takes everything, and the values are plain.
	_ = json.NewEncoder(&c.body).Encode(v)
}

// withoutSignup hides the account with a password: a first account comes from the provider.
func (c *captured) withoutSignup() {
	var methods map[string]json.RawMessage
	if json.Unmarshal(c.body.Bytes(), &methods) != nil {
		return
	}
	methods["signup"], methods["signup_mode"] = json.RawMessage("false"), json.RawMessage(`"invitation_only"`)
	c.replace(methods)
}

// toPlainHTTP is the way back of toLibrary. The address of the provider keeps its scheme, but tells
// the provider the redirect address the browser can reach.
func (c *captured) toPlainHTTP() {
	set := c.cookies()
	c.header.Del("Set-Cookie")
	for _, cookie := range set {
		cookie.Name, cookie.Secure = localName(cookie.Name), false
		c.header.Add("Set-Cookie", cookie.String())
	}
	var start map[string]any
	if json.Unmarshal(c.body.Bytes(), &start) != nil {
		return
	}
	raw, _ := start["authorization_url"].(string)
	if raw == "" {
		return
	}
	address, err := url.Parse(raw)
	if err != nil {
		return
	}
	query := address.Query()
	query.Set("redirect_uri", plain(query.Get("redirect_uri")))
	address.RawQuery = query.Encode()
	start["authorization_url"] = address.String()
	c.replace(start)
}

func (c *captured) send(w http.ResponseWriter) {
	for name, values := range c.header {
		w.Header()[name] = values
	}
	if c.status == 0 {
		c.status = http.StatusOK
	}
	w.WriteHeader(c.status)
	_, _ = w.Write(c.body.Bytes())
}

// limits are the rate limits of the account routes.
type limits struct {
	// client counts one kind of attempt of one client, address every attempt on one address.
	client, address *Limiter
}

func newLimits(now func() time.Time) limits {
	return limits{client: NewLimiter(30, time.Minute, now), address: NewLimiter(100, time.Hour, now)}
}

// allow is the limit of the library. An address in the key is that of an attempt with a password.
func (l limits) allow(ctx context.Context, key string) bool {
	client := ""
	if o := outcomeFrom(ctx); o != nil {
		client = o.client
	}
	kind := key
	if strings.Contains(key, "@") {
		kind = "password"
	}
	if ok, _ := l.client.Allow(client + "\x00" + kind); !ok {
		return false
	}
	if kind == "password" {
		ok, _ := l.address.Allow(key)
		return ok
	}
	return true
}

// A request has a confirmation even when the field is absent. A link has none.
type businessConfirmation struct {
	ids []uuid.UUID
}

func (c *businessConfirmation) read(w http.ResponseWriter, r *http.Request) bool {
	const limit = 64 << 10
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	answer := &captured{header: http.Header{}}
	switch {
	case len(body) > limit:
		answer.problem(http.StatusRequestEntityTooLarge, "large")
	case err != nil || !c.extract(r, body):
		answer.problem(http.StatusBadRequest, "invalid")
	default:
		return true
	}
	answer.send(w)
	return false
}

func (c *businessConfirmation) extract(r *http.Request, body []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return false
	}
	if raw, ok := fields["business_ids"]; ok {
		var values []string
		if json.Unmarshal(raw, &values) != nil || values == nil || len(values) > 1000 {
			return false
		}
		c.ids = make([]uuid.UUID, 0, len(values))
		seen := make(map[uuid.UUID]bool, len(values))
		for _, v := range values {
			id, err := uuid.Parse(v)
			if err != nil || len(v) != 36 || seen[id] {
				return false
			}
			seen[id] = true
			c.ids = append(c.ids, id)
		}
		delete(fields, "business_ids")
		body, _ = json.Marshal(fields)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}
