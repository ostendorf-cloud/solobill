// SPDX-License-Identifier: Elastic-2.0

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/oidcstub"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

func options(t *testing.T) auth.Options {
	t.Helper()
	pool, err := db.Connect(t.Context(), dbtest.NewMigrated(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return auth.Options{
		Pool: pool, Logger: slog.New(slog.DiscardHandler), ClientID: "solobill", ClientSecret: "stub-secret", ProviderName: "Stub",
		AllowedEmails: []string{"ada@example.com"}, AppURL: "https://app.example.com", SessionTTL: time.Hour,
		Keys: auth.Keys{Current: "1", ByName: map[string][]byte{"1": bytes.Repeat([]byte("k"), 32)}},
	}
}

func stub(t *testing.T, app string) *oidcstub.Stub {
	t.Helper()
	s, err := oidcstub.New(oidcstub.Options{
		ClientID: "solobill", ClientSecret: "stub-secret", RedirectURLs: []string{app + auth.CallbackPath},
		Claims: map[string]any{"sub": "ada", "email": "ada@example.com", "email_verified": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func client(*http.Request) string { return "192.0.2.1" }

// The server starts while the provider is down and offers it as soon as it answers.
func TestTheProviderMayComeLater(t *testing.T) {
	t.Parallel()
	o := options(t)
	provider := stub(t, o.AppURL)
	var up atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		provider.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	provider.SetIssuer(server.URL)
	o.Issuer, o.Transport = server.URL, server.Client().Transport
	s, err := auth.New(o)
	if err != nil {
		t.Fatal(err)
	}
	handler := s.Handler(client)
	offered := func() bool {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, o.AppURL+"/v1/sign-in-methods", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("methods = %d %s", w.Code, w.Body)
		}
		return strings.Contains(w.Body.String(), `"Stub"`)
	}
	if err := s.Discover(t.Context()); err == nil || offered() || strings.Contains(err.Error(), "stub-secret") {
		t.Errorf("with a provider that is down: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { s.Run(ctx); close(ended) }()
	up.Store(true)
	for deadline := time.Now().Add(20 * time.Second); !offered(); {
		if time.Now().After(deadline) {
			t.Fatal("the provider is not offered after it came back")
		}
		<-time.After(20 * time.Millisecond)
	}
	stop()
	<-ended
}

// createdToken makes the provider answer the token request with another success status.
type createdToken struct{ http.ResponseWriter }

func (w createdToken) WriteHeader(status int) {
	if status == http.StatusOK {
		status = http.StatusCreated
	}
	w.ResponseWriter.WriteHeader(status)
}

// On this machine everything speaks plain HTTP, and the web app follows the trip by a request.
func TestPlainHTTPOnThisMachine(t *testing.T) {
	t.Parallel()
	o := options(t)
	mux := http.NewServeMux()
	app := httptest.NewServer(mux)
	t.Cleanup(app.Close)
	provider := stub(t, app.URL)
	local := http.StripPrefix("/local-provider", provider.Handler())
	mux.HandleFunc("/local-provider/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w = createdToken{w}
		}
		local.ServeHTTP(w, r)
	})
	issuer := strings.Replace(app.URL, "http://", "https://", 1) + "/local-provider"
	provider.SetIssuer(issuer)
	o.AppURL, o.Issuer, o.PlainProvider = app.URL, issuer, true
	s, err := auth.New(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Discover(t.Context()); err != nil {
		t.Fatal(err)
	}
	mux.Handle("/v1/", s.Handler(client))

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar}
	ask := func(method, address, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", app.URL)
		req.Header.Set("Content-Type", "application/json")
		here, _ := url.Parse(app.URL)
		for _, c := range jar.Cookies(here) {
			if c.Name == "solobill_local_csrf" {
				req.Header.Set("X-CSRF-Token", c.Value)
			}
		}
		res, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		out, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(out)
	}
	status, body := ask(http.MethodPost, app.URL+"/v1/sessions/oidc/start", `{"provider":"oidc"}`)
	var start struct {
		URL string `json:"authorization_url"`
	}
	if err := json.Unmarshal([]byte(body), &start); err != nil || !strings.HasPrefix(start.URL, "https://") {
		t.Fatalf("start = %d %s", status, body)
	}
	if status, body = ask(http.MethodGet, strings.Replace(start.URL, "https://", "http://", 1), ""); status != http.StatusOK || !strings.Contains(body, "ada@example.com") {
		t.Fatalf("the trip ended with %d %s", status, body)
	}
	if status, body = ask(http.MethodGet, app.URL+"/v1/sessions/current", ""); status != http.StatusOK {
		t.Errorf("session = %d %s", status, body)
	}
	if status, _ = ask(http.MethodDelete, app.URL+"/v1/sessions/current", ""); status != http.StatusNoContent {
		t.Errorf("sign-out = %d", status)
	}
	if status, _ = ask(http.MethodGet, app.URL+"/v1/sessions/current", ""); status != http.StatusUnauthorized {
		t.Errorf("after the sign-out = %d", status)
	}
	provider.SetClaims(map[string]any{"sub": "ada", "email": "ada@example.com", "email_verified": false})
	status, body = ask(http.MethodPost, app.URL+"/v1/sessions/oidc/start", `{"provider":"oidc"}`)
	if err := json.Unmarshal([]byte(body), &start); err != nil || status != http.StatusOK {
		t.Fatalf("start = %d", status)
	}
	if status, _ = ask(http.MethodGet, strings.Replace(start.URL, "https://", "http://", 1), ""); status != http.StatusUnauthorized {
		t.Errorf("unverified address = %d", status)
	}
}

// A public installation has one way to sign in, the one through the return page.
func TestTheDirectWayIsForThisMachine(t *testing.T) {
	t.Parallel()
	o := options(t)
	provider := stub(t, o.AppURL)
	server := httptest.NewTLSServer(provider.Handler())
	t.Cleanup(server.Close)
	provider.SetIssuer(server.URL)
	o.Issuer, o.Transport = server.URL, server.Client().Transport
	s, err := auth.New(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Discover(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, o.AppURL+"/v1/sessions/oidc/start", strings.NewReader(`{"provider":"oidc"}`))
	r.Header.Set("Origin", o.AppURL)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler(client).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("direct sign-in = %d %s", w.Code, w.Body)
	}
}
