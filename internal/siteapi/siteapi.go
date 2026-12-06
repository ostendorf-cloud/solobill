// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package siteapi builds the waitlist API of solobill.de: govue's optin
// package behind four routes, the confirmation mail text, the jobs that
// delete old rows and the administrative handler. cmd/site-api wires it.
//
// The routes live under /api on the site's own host (ADR 0003), so the form
// and the API share one origin and no CORS is needed.
//
//	GET  /api/v1/waitlist/challenge    a proof of work challenge
//	POST /api/v1/waitlist              the form: address, consent, proof of work
//	POST /api/v1/waitlist/confirm      the token of the confirmation link
//	POST /api/v1/waitlist/unsubscribe  the token of an unsubscribe link, or the
//	                                   one click of RFC 8058 with the token in
//	                                   the query
//
// A GET never changes state, so a mail scanner that follows a link confirms
// nothing: the link opens a page of the site and the page posts the token.
//
// Nothing here reads or logs an address or a token. The access log omits the
// client address, the user agent and the query, and optin's own log lines
// carry codes and type names only.
package siteapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/ostendorf-cloud/govue/api"
	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/mail"
	"github.com/ostendorf-cloud/govue/metrics"
	"github.com/ostendorf-cloud/govue/middleware"
	"github.com/ostendorf-cloud/govue/optin"
	"github.com/ostendorf-cloud/govue/pow"

	"github.com/ostendorf-cloud/solobill/internal/siteapiconfig"
)

// Route paths of the public handler.
const (
	PathChallenge   = "/api/v1/waitlist/challenge"
	PathRequest     = "/api/v1/waitlist"
	PathConfirm     = "/api/v1/waitlist/confirm"
	PathUnsubscribe = "/api/v1/waitlist/unsubscribe"
)

// powAudience is part of every proof of work signature, so a challenge of
// another site or purpose never verifies here.
const powAudience = "solobill.de/waitlist"

// retentionInterval is how often the job for confirmed rows looks at the
// clock. The deadline is a year away, so an hour is exact enough.
const retentionInterval = time.Hour

// Deps is what New needs besides the configuration.
type Deps struct {
	Config siteapiconfig.Config
	// Store keeps the waitlist rows.
	Store optin.Store
	// Sender sends the confirmation mail.
	Sender mail.Sender
	Logger *slog.Logger
	// Health is the registry behind /healthz and /readyz. Nil gets an empty
	// one.
	Health *health.Registry
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
	// Rand is the source of the confirmation tokens. Nil means crypto/rand.
	Rand io.Reader
}

// Service is the built waitlist API.
type Service struct {
	// Public serves the four routes and a JSON 404 for everything else.
	Public http.Handler
	// Admin serves /healthz, /readyz and /metrics, never the API.
	Admin http.Handler

	optin  *optin.Handler
	logger *slog.Logger
	now    func() time.Time
	launch time.Time
}

// New builds the handlers. It returns every problem of the configuration
// together, and never one that carries a value.
func New(d Deps) (*Service, error) {
	var problems []error
	if d.Store == nil {
		problems = append(problems, errors.New("siteapi: a store is required"))
	}
	if d.Sender == nil {
		problems = append(problems, errors.New("siteapi: a mail sender is required"))
	}
	if d.Logger == nil {
		problems = append(problems, errors.New("siteapi: a logger is required"))
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}

	now := d.Now
	if now == nil {
		now = time.Now
	}
	cfg := d.Config

	powService, err := pow.New(pow.Config{
		Audience: powAudience,
		Keys:     [][]byte{cfg.PoWKey},
		Now:      now,
		Rand:     d.Rand,
	})
	if err != nil {
		return nil, fmt.Errorf("siteapi: build proof of work: %w", err)
	}

	handler, err := optin.New(optin.Config{
		Secret:         cfg.Secret,
		PoW:            powService,
		Sender:         d.Sender,
		From:           cfg.From,
		Store:          d.Store,
		ConsentVersion: cfg.ConsentVersion,
		ConfirmURL:     cfg.ConfirmURL,
		UnsubscribeURL: cfg.UnsubscribeURL,
		OneClickURL:    cfg.OneClickURL,
		Confirmation:   NewConfirmationMail(now),
		ClientIP:       clientip.NewResolver(cfg.TrustedProxies),
		TrustedOrigins: cfg.TrustedOrigins,
		Logger:         d.Logger,
		Now:            now,
		Rand:           d.Rand,
	})
	if err != nil {
		return nil, fmt.Errorf("siteapi: build waitlist: %w", err)
	}

	registry := d.Health
	if registry == nil {
		registry = health.New()
	}

	metricsRegistry := metrics.NewRegistry()
	httpMetrics := metrics.NewHTTP(metricsRegistry)

	mux := http.NewServeMux()
	// No method in the patterns: optin answers a wrong method with its own
	// JSON 405 and an Allow header.
	mux.Handle(PathChallenge, handler.Challenge())
	mux.Handle(PathRequest, handler.Request())
	mux.Handle(PathConfirm, handler.Confirm())
	mux.Handle(PathUnsubscribe, handler.Unsubscribe())
	mux.Handle("/", api.NotFoundHandler())

	// The access log gets no ClientIP and no UserAgent: the waitlist stores
	// and logs no visitor address, see the privacy facts of optin. The log
	// names the route pattern, never the path or the query, because the
	// one click unsubscribe carries its token in the query.
	accessLog := middleware.AccessLog{Now: now}
	security := middleware.DefaultSecurity()

	public := middleware.Chain(mux,
		middleware.Recover(d.Logger),
		middleware.RequestID(d.Logger),
		security.Middleware,
		httpMetrics.Middleware,
		accessLog.Middleware,
	)

	adminMux := http.NewServeMux()
	registry.Handle(adminMux)
	adminMux.Handle("GET /metrics", metrics.Handler(metricsRegistry))
	admin := middleware.Chain(adminMux,
		middleware.Recover(d.Logger),
		middleware.RequestID(d.Logger),
	)

	return &Service{
		Public: public,
		Admin:  admin,
		optin:  handler,
		logger: d.Logger,
		now:    now,
		launch: cfg.LaunchMailAt,
	}, nil
}

// RunJobs runs the two deletion jobs until ctx ends. The first deletes
// unconfirmed rows past their expiry (optin's purge, hourly). The second
// deletes confirmed rows once the retention after the launch mail has
// passed. A failed run is logged and tried again at the next tick.
func (s *Service) RunJobs(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() {
		if err := s.optin.RunPurge(ctx); err != nil {
			s.logger.ErrorContext(ctx, "waitlist: purge stopped", "error_type", fmt.Sprintf("%T", err))
		}
	})
	wg.Go(func() { s.runRetention(ctx) })
	wg.Wait()
}

func (s *Service) runRetention(ctx context.Context) {
	if s.launch.IsZero() {
		s.logger.InfoContext(ctx, "waitlist: no launch mail time set, confirmed rows are kept")

		return
	}

	t := time.NewTicker(retentionInterval)
	defer t.Stop()

	for {
		s.applyRetention(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) applyRetention(ctx context.Context) {
	cutoff, due := ConfirmedCutoff(s.launch, s.now())
	if !due {
		return
	}
	n, err := s.optin.DeleteConfirmedBefore(ctx, cutoff)
	if err != nil {
		s.logger.ErrorContext(ctx, "waitlist: retention run failed", "error_type", fmt.Sprintf("%T", err))

		return
	}
	if n > 0 {
		s.logger.InfoContext(ctx, "waitlist: confirmed rows past retention deleted", "count", n)
	}
}

// ConfirmedCutoff reports whether the retention of confirmed rows has ended
// and, if so, the time to pass to DeleteConfirmedBefore. The retention is
// siteapiconfig.ConfirmedRetentionYears after the launch mail, and it ends
// the whole list at once, so the cutoff is now. A zero launch time means
// the launch mail is not sent yet and nothing is due.
func ConfirmedCutoff(launch, now time.Time) (time.Time, bool) {
	if launch.IsZero() {
		return time.Time{}, false
	}
	deadline := launch.AddDate(siteapiconfig.ConfirmedRetentionYears, 0, 0)
	if now.Before(deadline) {
		return time.Time{}, false
	}

	return now, true
}

// Wait blocks until every confirmation mail in flight has been handed to
// the sender, or ctx ends. cmd/site-api calls it after the server stopped
// taking requests.
func (s *Service) Wait(ctx context.Context) error {
	return s.optin.Wait(ctx)
}
