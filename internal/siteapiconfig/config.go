// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package siteapiconfig loads and validates the configuration of the site's
// API, cmd/site-api, from the environment, once, at startup. Every problem
// is collected and returned together, and an error names a variable, never
// a value.
//
// The API holds secrets: the database password, the SMTP credentials, the
// key every opt in token derives from and the key of the proof of work.
// Each has a _FILE twin that names a file with the value, see govue's
// envconf. The SMTP variables are govue's mail package's own.
package siteapiconfig

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"time"

	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/envconf"
	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/mail"
	"github.com/ostendorf-cloud/govue/optin"
	"github.com/ostendorf-cloud/govue/pow"
)

// Defaults applied to a variable left unset. The listen addresses and the
// log level are the app's own.
const (
	DefaultListenAddr      = ":8080"
	DefaultAdminListenAddr = ":8081"
	DefaultLogLevel        = "info"
	// DefaultFrom is the sender of every mail of the waitlist. It sends and
	// never receives, so a reply goes nowhere.
	DefaultFrom = "noreply@solobill.de"
)

// ConfirmedRetentionYears is how long a confirmed address stays after the
// launch mail (docs/concepts/site.md): 12 months.
const ConfirmedRetentionYears = 1

// Config is the site API's whole configuration.
type Config struct {
	ListenAddr string
	// AdminListenAddr serves health, readiness and metrics, never the API.
	AdminListenAddr string
	LogLevel        slog.Level

	// TrustedProxies are the TCP peers whose X-Forwarded-For entry is
	// trusted for the per client limits. Behind an Ingress it names the
	// ingress controller, or every visitor shares one bucket.
	TrustedProxies []netip.Prefix
	// TrustedOrigins are the cross origin callers of the form, besides the
	// host that serves it. Empty is right when the page and the API share
	// each host, as ADR 0003 has it.
	TrustedOrigins []string

	// The own database of the waitlist and the role that reaches only it.
	DatabaseURL      string
	DatabaseUser     string
	DatabasePassword string

	SMTP mail.Config
	From string

	// Secret is the key every token and every record key derives from. It
	// serves nothing else. A change invalidates every unsubscribe link and
	// every send counter.
	Secret []byte
	// PoWKey signs the proof of work challenges.
	PoWKey []byte

	// ConsentVersion names the consent text the form showed. It is stored
	// with each record.
	ConsentVersion string

	// ConfirmURL and UnsubscribeURL are the pages the mail links to, which
	// post the token of the link to the API. OneClickURL is the API route
	// the List-Unsubscribe header names. optin checks all three.
	ConfirmURL     string
	UnsubscribeURL string
	OneClickURL    string

	// LaunchMailAt is when the launch mail went out, zero until then.
	// Confirmed records are deleted ConfirmedRetentionYears after it.
	LaunchMailAt time.Time
}

// Load reads every setting through getenv and validates the result. A nil
// getenv reads the real process environment.
func Load(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	l := envconf.New(getenv)

	cfg := Config{
		ListenAddr:      l.String("LISTEN_ADDR", DefaultListenAddr),
		AdminListenAddr: l.String("ADMIN_LISTEN_ADDR", DefaultAdminListenAddr),
		TrustedOrigins:  l.List("WAITLIST_TRUSTED_ORIGINS"),

		DatabaseURL:      l.Required("DATABASE_URL"),
		DatabaseUser:     l.Required("DATABASE_USER"),
		DatabasePassword: l.RequiredSecretOrFile("DATABASE_PASSWORD"),

		From:           l.String("WAITLIST_FROM", DefaultFrom),
		Secret:         []byte(l.RequiredSecretOrFile("WAITLIST_SECRET")),
		PoWKey:         []byte(l.RequiredSecretOrFile("WAITLIST_POW_KEY")),
		ConsentVersion: l.Required("WAITLIST_CONSENT_VERSION"),
		ConfirmURL:     l.Required("WAITLIST_CONFIRM_URL"),
		UnsubscribeURL: l.Required("WAITLIST_UNSUBSCRIBE_URL"),
		OneClickURL:    l.Required("WAITLIST_ONE_CLICK_URL"),
	}

	var problems []error
	fail := func(name string, err error) {
		if err != nil {
			problems = append(problems, fmt.Errorf("siteapiconfig: %s: %w", name, err))
		}
	}

	level, err := logging.Level(l.String("LOG_LEVEL", DefaultLogLevel))
	fail("LOG_LEVEL", err)
	cfg.LogLevel = level

	proxies, err := clientip.ParseCIDRs(l.String("TRUSTED_PROXIES", ""))
	fail("TRUSTED_PROXIES", err)
	cfg.TrustedProxies = proxies

	if raw := l.String("WAITLIST_LAUNCH_MAIL_AT", ""); raw != "" {
		// time.Parse quotes its input, so the error text is a fixed one.
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			fail("WAITLIST_LAUNCH_MAIL_AT", errors.New("must be an RFC 3339 time such as 2027-03-01T08:00:00Z"))
		}
		cfg.LaunchMailAt = at
	}

	if cfg.AdminListenAddr == "" {
		fail("ADMIN_LISTEN_ADDR", errors.New("must not be empty, the probes and the metrics live there"))
	}
	if n := len(cfg.Secret); n > 0 && n < optin.MinSecretLen {
		fail("WAITLIST_SECRET", fmt.Errorf("must be at least %d bytes", optin.MinSecretLen))
	}
	if n := len(cfg.PoWKey); n > 0 && n < pow.MinKeyLen {
		fail("WAITLIST_POW_KEY", fmt.Errorf("must be at least %d bytes", pow.MinKeyLen))
	}
	// optin requires a secret that serves nothing else, so the key of the
	// proof of work must differ from it.
	if len(cfg.Secret) > 0 && bytes.Equal(cfg.Secret, cfg.PoWKey) {
		fail("WAITLIST_POW_KEY", errors.New("must differ from WAITLIST_SECRET, which serves nothing else"))
	}

	smtp, err := mail.LoadConfig(getenv)
	if err != nil {
		problems = append(problems, err)
	}
	cfg.SMTP = smtp

	if err := errors.Join(append(problems, l.Err())...); err != nil {
		return Config{}, err
	}

	return cfg, nil
}
