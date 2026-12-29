// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"encoding/base64"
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
	// AppURL is the address of the web app and of the API below /v1, without a path or a final slash.
	// It is also the one allowed origin.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered.
	AllowedHosts     []string
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret secret.String
	// OIDCName is the name of the provider that people read.
	OIDCName string
	// OIDCKind is the icon selected for the sign-in button.
	OIDCKind string
	// OIDCAuthMethod is how the server names itself to the provider.
	OIDCAuthMethod string
	// OIDCPlainHTTP reaches the provider over plain HTTP. It is for a local stand-in only.
	OIDCPlainHTTP bool
	// AccountKeys encrypt the secrets of the second factors, AccountKey names the one in use.
	AccountKeys map[string]secret.String
	AccountKey  string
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
	SMTP  SMTP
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

// accountKeys reads the keys of the second factors: version:base64, separated by commas. New secrets
// use the first one, the others keep old secrets readable. No error holds a key.
func (r *reader) accountKeys(name string) (current string, keys map[string]secret.String) {
	value := r.secret(name)
	if value == "" {
		return "", nil
	}
	keys = map[string]secret.String{}
	for entry := range strings.SplitSeq(value.Reveal(), ",") {
		version, encoded, _ := strings.Cut(strings.TrimSpace(entry), ":")
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != 32 || version == "" || len(version) > 64 || keys[version] != "" {
			r.fail(name, "want entries such as 1:<32 bytes in base64>, separated by commas, each version once")
			return "", nil
		}
		if current == "" {
			current = version
		}
		keys[version] = secret.String(key)
	}
	return current, keys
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
		r.fail(name, "want an address such as https://app.example.com")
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
		OIDCName:           strings.TrimSpace(r.value("OIDC_NAME")),
		OIDCAuthMethod:     r.value("OIDC_AUTH_METHOD"),
		SessionTTL:         r.duration("SESSION_TTL", DefaultSessionTTL, time.Minute, 90*24*time.Hour),
		TrustedProxyHeader: r.value("TRUSTED_PROXY_HEADER"),
	}
	app := r.web("APP_URL")
	s.AppURL = app.String()
	// Plain HTTP sends the session in the clear, so it is for this machine only.
	local := app.Scheme == "http" && loopback(app.Hostname())
	if app.Scheme == "http" && !local {
		r.fail("APP_URL", "needs https, except on a loopback address")
	}
	// The browser sends the cookies of the session to one origin.
	if v := strings.TrimSuffix(r.value("PUBLIC_URL"), "/"); v != "" && v != s.AppURL {
		r.fail("PUBLIC_URL", "the API is served below /v1 of the web app now: remove it, or set it to the value of %sAPP_URL", Prefix)
	}
	if issuer, err := url.Parse(s.OIDCIssuer); s.OIDCIssuer != "" && (err != nil || issuer.Hostname() == "" || issuer.Scheme != "https") {
		r.fail("OIDC_ISSUER", "needs https")
	} else if s.OIDCIssuer != "" {
		host := issuer.Hostname()
		if s.OIDCName == "" {
			s.OIDCName = host
		}
		icon := r.value("OIDC_ICON")
		switch strings.ToLower(host) {
		case "accounts.google.com":
			s.OIDCKind = "google"
		case "login.microsoftonline.com":
			s.OIDCKind = "microsoft"
		case "appleid.apple.com":
			s.OIDCKind = "apple"
		default:
			s.OIDCKind = "oidc"
		}
		if icon != "" {
			if icon != "keycloak" || s.OIDCKind != "oidc" {
				r.fail("OIDC_ICON", "want empty, or keycloak for a custom issuer")
			} else {
				s.OIDCKind = icon
			}
		}
	}
	switch r.value("OIDC_PLAIN_HTTP") {
	case "", "false":
	case "true":
		if s.OIDCPlainHTTP = local; !local {
			r.fail("OIDC_PLAIN_HTTP", "needs a loopback address in %sAPP_URL", Prefix)
		}
	default:
		r.fail("OIDC_PLAIN_HTTP", "want true or false")
	}
	switch s.OIDCAuthMethod {
	case "":
		s.OIDCAuthMethod = "client_secret_basic"
	case "client_secret_basic", "client_secret_post":
	default:
		r.fail("OIDC_AUTH_METHOD", "want client_secret_basic or client_secret_post")
	}
	s.AccountKey, s.AccountKeys = r.accountKeys("ACCOUNT_KEYS")
	s.Secrets = r.sealer("SECRETS_ENCRYPTION_KEY")
	if s.EnableBankingURL = r.value("ENABLEBANKING_URL"); s.EnableBankingURL == "" {
		s.EnableBankingURL = DefaultEnableBankingURL
	}
	if api, err := url.Parse(s.EnableBankingURL); err != nil || api.Host == "" || api.User != nil || api.RawQuery != "" || api.Fragment != "" ||
		(api.Scheme != "https" && (api.Scheme != "http" || !local)) {
		r.fail("ENABLEBANKING_URL", "needs https, except while %sAPP_URL is a loopback address", Prefix)
	}
	s.VAPID = r.vapid()
	s.SMTP = r.smtp()
	for e := range strings.SplitSeq(r.value("ALLOWED_EMAILS"), ",") {
		if e = strings.TrimSpace(e); e != "" {
			s.AllowedEmails = append(s.AllowedEmails, e)
		}
	}
	if len(s.AllowedEmails) == 0 {
		r.fail("ALLOWED_EMAILS", "is required: nobody could sign in")
	}
	if app.Host != "" {
		s.AllowedHosts = []string{app.Host}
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
