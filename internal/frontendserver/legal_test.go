package frontendserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/frontendserver"
)

const site = "https://site.example.test"

// TestLegalRedirects pins that the legal pages are not in the app: every
// path of the footer and of the unprefixed set answers a 302 to the site,
// never index.html.
func TestLegalRedirects(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, testConfig(), frontendserver.Options{})

	tests := []struct {
		name       string
		path       string
		acceptLang string
		want       string
	}{
		{name: "german imprint of the footer", path: "/de/imprint", want: site + "/de/imprint"},
		{name: "english imprint of the footer", path: "/en/imprint", want: site + "/en/imprint"},
		{name: "german privacy of the footer", path: "/de/privacy", want: site + "/de/privacy"},
		{name: "english privacy of the footer", path: "/en/privacy", want: site + "/en/privacy"},
		{name: "german agreement of the footer", path: "/de/dpa", want: site + "/de/dpa"},
		{name: "english agreement of the footer", path: "/en/dpa", want: site + "/en/dpa"},
		{name: "trailing slash", path: "/en/privacy/", want: site + "/en/privacy"},
		{name: "unprefixed imprint follows the header", path: "/imprint", acceptLang: "en", want: site + "/en/imprint"},
		{name: "unprefixed privacy defaults to german", path: "/privacy", want: site + "/de/privacy"},
		{name: "german alias imprint", path: "/impressum", acceptLang: "en", want: site + "/de/imprint"},
		{name: "german alias privacy", path: "/datenschutz", want: site + "/de/privacy"},
		{name: "long german alias privacy", path: "/datenschutzerklaerung", want: site + "/de/privacy"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			if tt.acceptLang != "" {
				req.Header.Set("Accept-Language", tt.acceptLang)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusFound {
				t.Fatalf("GET %s status = %d, want %d", tt.path, rec.Code, http.StatusFound)
			}
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Errorf("Location = %q, want %q", got, tt.want)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := rec.Header().Get("Content-Security-Policy"); got == "" {
				t.Error("Content-Security-Policy is empty, want the app's security headers on a redirect")
			}
			if strings.Contains(rec.Body.String(), `<div id="app">`) {
				t.Errorf("body holds the app's index.html")
			}
		})
	}
}

// TestLegalRedirectsKeepTheRestOfTheApp pins that the redirects take nothing
// else: a path of the app, a path that only starts like a legal one and the
// methods the redirects do not allow.
func TestLegalRedirectsKeepTheRestOfTheApp(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, testConfig(), frontendserver.Options{})

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantApp    bool
	}{
		{name: "login", method: http.MethodGet, path: "/login", wantStatus: http.StatusOK, wantApp: true},
		{name: "prefixed app route", method: http.MethodGet, path: "/de/documents/42", wantStatus: http.StatusOK, wantApp: true},
		{name: "prefix of a legal path", method: http.MethodGet, path: "/de/privacy-settings", wantStatus: http.StatusOK, wantApp: true},
		{name: "terms are not in this app", method: http.MethodGet, path: "/de/terms", wantStatus: http.StatusOK, wantApp: true},
		{name: "api stays a json 404", method: http.MethodGet, path: "/api/v1/me", wantStatus: http.StatusNotFound},
		{name: "head redirects", method: http.MethodHead, path: "/en/dpa", wantStatus: http.StatusFound},
		{name: "post to a legal path", method: http.MethodPost, path: "/en/dpa", wantStatus: http.StatusMethodNotAllowed},
		{name: "post to an alias", method: http.MethodPost, path: "/impressum", wantStatus: http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := get(t, h, tt.method, tt.path)
			if rec.Code != tt.wantStatus {
				t.Fatalf("%s %s status = %d, want %d", tt.method, tt.path, rec.Code, tt.wantStatus)
			}
			if got := strings.Contains(rec.Body.String(), `<div id="app">`); got != tt.wantApp {
				t.Errorf("body holds index.html = %v, want %v", got, tt.wantApp)
			}
		})
	}
}

func TestNewNeedsTheSiteURL(t *testing.T) {
	t.Parallel()

	cfg := testConfig()
	cfg.SiteURL = ""
	if _, err := frontendserver.New(cfg, testBuild(), testLogger(), frontendserver.Options{}); err == nil {
		t.Fatal("New() error = nil, want one for an empty SiteURL")
	}
}
