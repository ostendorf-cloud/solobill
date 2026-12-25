// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

// The reasons the web app gets for a sign-in that did not work.
const (
	reasonNotAllowed = "not_allowed"
	reasonFailed     = "sign_in_failed"
)

func locale(value string) string {
	if value == docpayload.LanguageGerman {
		return value
	}
	return docpayload.LanguageEnglish
}

// toApp sends the browser to a page of the web app, built from the configured address and a fixed
// path, never from the request.
func (s *server) toApp(w http.ResponseWriter, r *http.Request, language, reason string) {
	target := s.AppURL + "/" + locale(language) + "/"
	if reason != "" {
		target += "sign-in?" + url.Values{"error": {reason}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: the address is the configured one.
}

func (s *server) startSignIn(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.limits.signIn.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	language := locale(r.URL.Query().Get("locale"))
	target, cookie, err := s.Auth.Start(r.Context(), language)
	if err != nil {
		loggerFrom(r.Context()).ErrorContext(r.Context(), "starting the sign-in failed", "error", err)
		s.toApp(w, r, language, reasonFailed)
		return
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: the address of the configured provider.
}

func (s *server) finishSignIn(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.limits.signIn.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	state, code := r.URL.Query().Get("state"), r.URL.Query().Get("code")
	name := s.Auth.LoginCookieName(state)
	verifier := ""
	if c, err := r.Cookie(name); err == nil {
		verifier = c.Value
	}
	http.SetCookie(w, s.Auth.Cookie(name, "", 0))
	done, err := s.Auth.Finish(r.Context(), state, code, verifier)
	switch {
	case errors.Is(err, auth.ErrNotAllowed):
		s.toApp(w, r, done.Locale, reasonNotAllowed)
	case err != nil:
		loggerFrom(r.Context()).WarnContext(r.Context(), "the sign-in failed", "error", err)
		s.toApp(w, r, done.Locale, reasonFailed)
	default:
		http.SetCookie(w, done.Session)
		s.toApp(w, r, done.Locale, "")
	}
}

func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.SignOut(r.Context(), userFrom(r.Context()).SessionID); err != nil {
		writeInternal(w, r, "signing out failed", err)
		return
	}
	http.SetCookie(w, s.Auth.Cookie(s.Auth.SessionCookieName(), "", 0))
	w.WriteHeader(http.StatusNoContent)
}
