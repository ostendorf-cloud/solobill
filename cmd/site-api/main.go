// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Command site-api serves the waitlist API of solobill.de: govue's optin
// package behind /api/v1/waitlist on the public listener, and /healthz,
// /readyz and /metrics on a second, administrative listener. It reads the
// waitlist from its own database, through a role that holds no grant on the
// app's tables, and sends the confirmation mail by SMTP. It runs as one
// replica: govue's limiters and the proof of work replay set live in process
// memory. This file only wires configuration, logger, jobs and shutdown, see
// internal/siteapi for the rest.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/httpserver"
	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/mail"

	"github.com/ostendorf-cloud/solobill/internal/siteapi"
	"github.com/ostendorf-cloud/solobill/internal/siteapi/pgstore"
	"github.com/ostendorf-cloud/solobill/internal/siteapiconfig"
)

// mailDrainTimeout bounds how long shutdown waits for confirmation mails
// that were accepted before the listeners stopped.
const mailDrainTimeout = 15 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := siteapiconfig.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgstore.Open(ctx, cfg.DatabaseURL, cfg.DatabaseUser, cfg.DatabasePassword)
	if err != nil {
		return fmt.Errorf("site-api: open database: %w", err)
	}
	defer pool.Close()

	sender, err := mail.NewSMTP(cfg.SMTP)
	if err != nil {
		return fmt.Errorf("site-api: build mail sender: %w", err)
	}

	registry := health.New()
	registry.Add("database", 0, pool.Ping)

	svc, err := siteapi.New(siteapi.Deps{
		Config: cfg,
		Store:  pgstore.New(pool),
		Sender: sender,
		Logger: logger,
		Health: registry,
	})
	if err != nil {
		return fmt.Errorf("site-api: %w", err)
	}

	jobs := make(chan struct{})
	go func() {
		defer close(jobs)
		svc.RunJobs(ctx)
	}()

	// RunMetrics fails the readiness probe before the drain delay, then stops
	// both listeners together.
	serveErr := httpserver.RunMetrics(ctx, httpserver.Config{
		Addr:           cfg.ListenAddr,
		Handler:        svc.Public,
		Logger:         logger,
		BeforeShutdown: registry.Drain,
	}, httpserver.MetricsConfig{
		Addr:    cfg.AdminListenAddr,
		Handler: svc.Admin,
	})

	// The listeners are down. Stop the jobs, then let the mails that were
	// accepted before the shutdown reach the sender.
	stop()
	<-jobs

	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailDrainTimeout)
	defer cancel()
	if err := svc.Wait(drain); err != nil {
		logger.Warn("site-api: confirmation mails in flight were dropped at shutdown")
	}

	return serveErr
}
