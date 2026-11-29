package frontendserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/ostendorf-cloud/govue/frontend"
	"github.com/ostendorf-cloud/govue/httpserver"
	"github.com/ostendorf-cloud/govue/language"
	"github.com/ostendorf-cloud/govue/middleware"
)

// legalPages are the pages of the marketing site the app links to in its
// footer: the imprint, the privacy notice and the data processing agreement.
// The pages live on the site, never in the app, so the app answers each of
// its paths with a redirect to the site.
var legalPages = []string{"imprint", "privacy", "dpa"}

// Server is govue's frontend server with the redirects of the legal pages in
// front of it. Handler and Run serve them, the rest is the embedded server's.
type Server struct {
	*frontend.Server

	handler http.Handler
	logger  *slog.Logger
}

// Handler is the public handler: the redirects of the legal pages, then
// govue's own handler for every other path.
func (s *Server) Handler() http.Handler { return s.handler }

// Run is frontend.Server.Run with Handler as the public handler: the same
// two listeners, the same readiness drain before shutdown. The embedded Run
// serves its own handler and has no hook for another one. No analytics is
// configured, so there is nothing for frontend.Server.Close to flush.
func (s *Server) Run(ctx context.Context, addr, adminAddr string) error {
	if adminAddr == "" {
		return errors.New("frontendserver: run: the admin address is required, the probes and the metrics live there")
	}

	return httpserver.RunAdmin(ctx, httpserver.Config{
		Addr:           addr,
		Handler:        s.handler,
		Logger:         s.logger,
		BeforeShutdown: s.Health().Drain,
	}, httpserver.AdminConfig{
		Addr:    adminAddr,
		Handler: s.AdminHandler(),
	})
}

// withLegalRedirects returns a handler that answers the legal paths with a 302
// to site and every other path with next.
//
// Two sets of paths redirect:
//   - /imprint, /privacy and the German aliases, through govue's
//     language.HandleLegal, so the set and the locale rules stay govue's. Its
//     Location is /<lang>/<page>, made absolute by prefixing site.
//   - /<lang>/imprint, /<lang>/privacy and /<lang>/dpa, the links of the app's
//     footer, to the same path on site. govue has no helper for this set.
//
// The redirects carry the security headers of the app but are not counted by
// its metrics and its access log, which sit inside govue's own chain.
func withLegalRedirects(next http.Handler, site string, security middleware.Security, logger *slog.Logger) (http.Handler, error) {
	mux := http.NewServeMux()
	wrap := func(h http.Handler) http.Handler {
		return middleware.Chain(h, middleware.Recover(logger), security.Middleware)
	}

	err := language.HandleLegal(mux, language.LegalConfig{}, func(h http.Handler) http.Handler {
		return wrap(absoluteLocation(h, site))
	})
	if err != nil {
		return nil, fmt.Errorf("frontendserver: legal redirects: %w", err)
	}

	codes, _, err := language.Config{}.Resolve()
	if err != nil {
		return nil, fmt.Errorf("frontendserver: legal redirects: %w", err)
	}
	for _, code := range codes {
		for _, page := range legalPages {
			path := "/" + code + "/" + page
			h := wrap(redirectTo(site + path))
			for _, p := range []string{path, path + "/{$}"} {
				mux.Handle("GET "+p, h)
				mux.Handle(p, h)
			}
		}
	}

	// A method-less catch-all, which HandleLegal's method-less patterns need
	// to coexist with.
	mux.Handle("/", next)

	return mux, nil
}

// redirectTo answers GET and HEAD with a 302 to location, anything else with
// 405. The location is built from the configured origin and a fixed path.
func redirectTo(location string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)

			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Location", location)
		w.WriteHeader(http.StatusFound)
	})
}

// absoluteLocation makes the relative Location of next absolute by prefixing
// site.
func absoluteLocation(next http.Handler, site string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&locationWriter{ResponseWriter: w, site: site}, r)
	})
}

type locationWriter struct {
	http.ResponseWriter

	site string
}

// WriteHeader prefixes a relative Location with the site origin, then writes
// the status.
func (w *locationWriter) WriteHeader(code int) {
	if loc := w.Header().Get("Location"); strings.HasPrefix(loc, "/") {
		w.Header().Set("Location", w.site+loc)
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *locationWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
