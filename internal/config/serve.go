// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/seal"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// The defaults of the settings of the service.
const (
	DefaultSessionTTL = 7 * 24 * time.Hour
	DefaultDBWait     = time.Minute
	// DefaultEnableBankingURL is the API of Enable Banking.
	DefaultEnableBankingURL = "https://api.enablebanking.com"
)

// Database holds what the migration and the server need to reach PostgreSQL.
type Database struct {
	URL secret.String
	// Wait is how long the start waits for the database.
	Wait time.Duration
}

// Service holds the settings that only the server needs.
type Service struct {
	Database Database
	// PublicURL is the address of the API, without a path or a final slash.
	PublicURL string
	// AppURL is the address of the web app, which is also the allowed origin.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered.
	AllowedHosts []string
	// InsecureCookies is set for plain HTTP on a loopback address.
	InsecureCookies  bool
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret secret.String
	// AllowedEmails may sign in without an invitation and may create businesses.
	AllowedEmails []string
	SessionTTL    time.Duration
	// TrustedProxyHeader names the header with the address of the client, set by a proxy.
	TrustedProxyHeader string
	// Secrets seals what is stored to reach a bank. It is nil without an encryption key, and then
	// the bank connection is off.
	Secrets *seal.Cipher
	// EnableBankingURL is the address of the API of Enable Banking.
	EnableBankingURL string
	// VAPID are the keys of web push. Without them push is off.
	VAPID VAPID
}

type reader struct {
	getenv Getenv
	errs   []error
}

func (r *reader) value(name string) string {
	v, _ := r.getenv(Prefix + name)
	return v
}

func (r *reader) fail(name, format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf("%s%s: "+format, append([]any{Prefix, name}, args...)...))
}

func (r *reader) required(name string) string {
	v := r.value(name)
	if v == "" {
		r.fail(name, "is required")
	}
	return v
}

// secret reads a required secret from the variable or from the file that <name>_FILE names.
func (r *reader) secret(name string) secret.String {
	value := r.optionalSecret(name)
	if value == "" {
		r.fail(name, "is required")
	}
	return value
}

// optionalSecret reads a secret that may be missing.
func (r *reader) optionalSecret(name string) secret.String {
	value, file := r.value(name), r.value(name+"_FILE")
	switch {
	case value != "" && file != "":
		r.fail(name, "set it or %s%s_FILE, not both", Prefix, name)
	case file != "":
		content, err := os.ReadFile(file) //nolint:gosec // The operator names the file.
		if err != nil {
			r.fail(name+"_FILE", "%v", err)
			break
		}
		value = strings.TrimRight(string(content), "\r\n")
	}
	return secret.String(value)
}

// sealer reads the optional encryption key. No error holds the key.
func (r *reader) sealer(name string) *seal.Cipher {
	value := r.optionalSecret(name)
	if value == "" {
		return nil
	}
	key, err := seal.ParseKey(value.Reveal())
	if err != nil {
		r.fail(name, "%v", err)
		return nil
	}
	c, err := seal.New(key)
	if err != nil {
		r.fail(name, "%v", err)
		return nil
	}
	return c
}

func (r *reader) duration(name string, fallback, minimum, maximum time.Duration) time.Duration {
	v := r.value(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < minimum || d > maximum {
		r.fail(name, "want a duration from %s to %s, got %q", minimum, maximum, v)
		return fallback
	}
	return d
}

func (r *reader) database() Database {
	return Database{URL: r.secret("DATABASE_URL"), Wait: r.duration("DB_WAIT", DefaultDBWait, 0, time.Hour)}
}

// LoadDatabase reads the settings of the database, which is all that `migrate` needs.
func LoadDatabase(getenv Getenv) (Database, error) {
	r := &reader{getenv: getenv}
	d := r.database()
	return d, errors.Join(r.errs...)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// web reads an address of a web server: scheme and host, nothing else.
func (r *reader) web(name string) *url.URL {
	v := r.required(name)
	if v == "" {
		return &url.URL{}
	}
	u, err := url.Parse(strings.TrimSuffix(v, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		r.fail(name, "want an address such as https://api.example.com")
		return &url.URL{}
	}
	return u
}

// LoadService reads the settings of the server. The error lists every problem and holds no secret.
func LoadService(getenv Getenv) (Service, error) {
	r := &reader{getenv: getenv}
	s := Service{
		Database:           r.database(),
		OIDCClientID:       r.required("OIDC_CLIENT_ID"),
		OIDCClientSecret:   r.secret("OIDC_CLIENT_SECRET"),
		OIDCIssuer:         r.required("OIDC_ISSUER"),
		SessionTTL:         r.duration("SESSION_TTL", DefaultSessionTTL, time.Minute, 90*24*time.Hour),
		TrustedProxyHeader: r.value("TRUSTED_PROXY_HEADER"),
	}
	public, app := r.web("PUBLIC_URL"), r.web("APP_URL")
	s.PublicURL, s.AppURL = public.String(), app.String()
	// Plain HTTP sends the session in the clear, so it is for this machine only.
	local := public.Scheme == "http" && loopback(public.Hostname())
	s.InsecureCookies = local
	for name, u := range map[string]*url.URL{"PUBLIC_URL": public, "APP_URL": app} {
		if u.Scheme == "http" && !loopback(u.Hostname()) {
			r.fail(name, "needs https, except on a loopback address")
		}
	}
	if issuer, err := url.Parse(s.OIDCIssuer); s.OIDCIssuer != "" && (err != nil || issuer.Host == "" || (issuer.Scheme != "https" && (issuer.Scheme != "http" || !local))) {
		r.fail("OIDC_ISSUER", "needs https, except while %sPUBLIC_URL is a loopback address", Prefix)
	}
	s.Secrets = r.sealer("SECRETS_ENCRYPTION_KEY")
	if s.EnableBankingURL = r.value("ENABLEBANKING_URL"); s.EnableBankingURL == "" {
		s.EnableBankingURL = DefaultEnableBankingURL
	}
	if api, err := url.Parse(s.EnableBankingURL); err != nil || api.Host == "" || api.User != nil || api.RawQuery != "" || api.Fragment != "" ||
		(api.Scheme != "https" && (api.Scheme != "http" || !local)) {
		r.fail("ENABLEBANKING_URL", "needs https, except while %sPUBLIC_URL is a loopback address", Prefix)
	}
	s.VAPID = r.vapid()
	for e := range strings.SplitSeq(r.value("ALLOWED_EMAILS"), ",") {
		if e = strings.TrimSpace(e); e != "" {
			s.AllowedEmails = append(s.AllowedEmails, e)
		}
	}
	if len(s.AllowedEmails) == 0 {
		r.fail("ALLOWED_EMAILS", "is required: nobody could sign in")
	}
	if public.Host != "" {
		s.AllowedHosts = []string{public.Host}
	}
	for h := range strings.SplitSeq(r.value("ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			if strings.ContainsAny(h, "/ ") {
				r.fail("ALLOWED_HOSTS", "want host names with an optional port, got %q", h)
				continue
			}
			if _, _, err := net.SplitHostPort(h); err != nil {
				h = strings.Trim(h, "[]")
			}
			s.AllowedHosts = append(s.AllowedHosts, h)
		}
	}
	if err := errors.Join(r.errs...); err != nil {
		return Service{}, err
	}
	return s, nil
}
