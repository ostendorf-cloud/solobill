// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/config"
)

// accountKey is made up: 32 times the letter k.
var accountKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

func complete() map[string]string {
	return map[string]string{ //nolint:gosec // Made up values.
		"SOLOBILL_DATABASE_URL": "postgres://u:hunter2@db/x", "SOLOBILL_APP_URL": "https://app.example.com/",
		"SOLOBILL_ACCOUNT_KEYS": "2:" + accountKey + ", 1:" + accountKey, "SOLOBILL_OIDC_ISSUER": "https://id.example.com/realms/x",
		"SOLOBILL_OIDC_CLIENT_ID": "solobill", "SOLOBILL_OIDC_CLIENT_SECRET": "s3cret",
		"SOLOBILL_ALLOWED_EMAILS": " a@example.com, b@example.com ",
	}
}

func load(env map[string]string) (config.Service, error) {
	return config.LoadService(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
}

func TestLoadService(t *testing.T) {
	t.Parallel()
	got, err := load(complete())
	if err != nil {
		t.Fatal(err)
	}
	if got.AppURL != "https://app.example.com" || got.OIDCName != "id.example.com" || got.OIDCAuthMethod != "client_secret_basic" || got.OIDCPlainHTTP {
		t.Errorf("service = %+v", got)
	}
	if got.AccountKey != "2" || len(got.AccountKeys) != 2 || len(got.AccountKeys["1"].Reveal()) != 32 {
		t.Errorf("%d account keys, %q in use", len(got.AccountKeys), got.AccountKey)
	}
	if diff := cmp.Diff([]string{"a@example.com", "b@example.com"}, got.AllowedEmails); diff != "" {
		t.Errorf("emails:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"app.example.com"}, got.AllowedHosts); diff != "" {
		t.Errorf("hosts:\n%s", diff)
	}
	if printed := fmt.Sprintf("%v %+v", got, got.Database); strings.Contains(printed, "hunter2") || strings.Contains(printed, "s3cret") ||
		strings.Contains(printed, "kkkk") || strings.Contains(printed, "107 107") {
		t.Errorf("a secret is printed: %s", printed)
	}
}

func TestLoadServiceReadsSecretFiles(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := complete()
	delete(env, "SOLOBILL_OIDC_CLIENT_SECRET")
	env["SOLOBILL_OIDC_CLIENT_SECRET_FILE"] = file
	got, err := load(env)
	if err != nil || got.OIDCClientSecret.Reveal() != "from-a-file" {
		t.Errorf("secret from the file: %v", err)
	}
}

func TestLoadServiceRefuses(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]map[string]string{
		"SOLOBILL_DATABASE_URL":       {"SOLOBILL_DATABASE_URL": ""},
		"SOLOBILL_PUBLIC_URL":         {"SOLOBILL_PUBLIC_URL": "https://api.example.com"},
		"SOLOBILL_OIDC_AUTH_METHOD":   {"SOLOBILL_OIDC_AUTH_METHOD": "none"},
		"SOLOBILL_OIDC_PLAIN_HTTP":    {"SOLOBILL_OIDC_PLAIN_HTTP": "true"},
		"SOLOBILL_ACCOUNT_KEYS":       {"SOLOBILL_ACCOUNT_KEYS": "1:c2hvcnQ="},
		"SOLOBILL_APP_URL":            {"SOLOBILL_APP_URL": "https://app.example.com/board"},
		"SOLOBILL_OIDC_ISSUER":        {"SOLOBILL_OIDC_ISSUER": "http://id.example.com"},
		"SOLOBILL_ALLOWED_EMAILS":     {"SOLOBILL_ALLOWED_EMAILS": " , "},
		"SOLOBILL_SESSION_TTL":        {"SOLOBILL_SESSION_TTL": "1s"},
		"SOLOBILL_OIDC_CLIENT_SECRET": {"SOLOBILL_OIDC_CLIENT_SECRET_FILE": "/does/not/matter"},
	} {
		env := complete()
		maps.Copy(env, change)
		_, err := load(env)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%v: error = %v, want one that names %s", change, err, name)
		}
	}
	local := complete()
	local["SOLOBILL_APP_URL"], local["SOLOBILL_PUBLIC_URL"] = "http://127.0.0.1:3000", "http://127.0.0.1:3000"
	local["SOLOBILL_OIDC_ISSUER"], local["SOLOBILL_OIDC_PLAIN_HTTP"] = "https://oidc-stub:8090", "true"
	if got, err := load(local); err != nil || !got.OIDCPlainHTTP {
		t.Errorf("loopback: %v", err)
	}
	for name, keys := range map[string]string{
		"a version twice": "1:" + accountKey + ",1:" + accountKey, "no version": accountKey, "nothing": "",
	} {
		env := complete()
		env["SOLOBILL_ACCOUNT_KEYS"] = keys
		if _, err := load(env); err == nil || strings.Contains(err.Error(), accountKey) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestLoadServiceReadsTheEncryptionKey(t *testing.T) {
	t.Parallel()
	got, err := load(complete())
	if err != nil || got.Secrets != nil || got.EnableBankingURL != "https://api.enablebanking.com" {
		t.Fatalf("without a key: %v, %v, %q", err, got.Secrets != nil, got.EnableBankingURL)
	}

	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	env := complete()
	env["SOLOBILL_SECRETS_ENCRYPTION_KEY"] = key
	if got, err = load(env); err != nil || got.Secrets == nil {
		t.Fatalf("with a key: %v", err)
	}
	if printed := fmt.Sprintf("%v %+v", got, got); strings.Contains(printed, key) {
		t.Error("the key is printed")
	}

	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env = complete()
	env["SOLOBILL_SECRETS_ENCRYPTION_KEY_FILE"] = file
	if got, err = load(env); err != nil || got.Secrets == nil {
		t.Fatalf("with a key from a file: %v", err)
	}

	for name, value := range map[string]string{"no base64": "not base64!", "too short": "c2hvcnQ="} {
		env := complete()
		env["SOLOBILL_SECRETS_ENCRYPTION_KEY"] = value
		if _, err := load(env); err == nil || !strings.Contains(err.Error(), "SOLOBILL_SECRETS_ENCRYPTION_KEY") || strings.Contains(err.Error(), value) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadServiceChecksTheAddressOfTheBank(t *testing.T) {
	t.Parallel()
	env := complete()
	env["SOLOBILL_ENABLEBANKING_URL"] = "http://bank-stub:8091"
	if _, err := load(env); err == nil || !strings.Contains(err.Error(), "SOLOBILL_ENABLEBANKING_URL") {
		t.Errorf("plain HTTP behind a public address: %v", err)
	}
	env["SOLOBILL_APP_URL"] = "http://localhost:3000"
	if got, err := load(env); err != nil || got.EnableBankingURL != "http://bank-stub:8091" {
		t.Errorf("plain HTTP on this machine: %v", err)
	}
}

func TestProviderPresentation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ host, name, icon, wantName, kind string }{
		{"accounts.google.com", " Google ", "", "Google", "google"},
		{"login.microsoftonline.com", "Microsoft", "", "Microsoft", "microsoft"},
		{"appleid.apple.com", "   ", "", "appleid.apple.com", "apple"},
		{"id.example.com:8443/realms/main", "", "", "id.example.com", "oidc"},
		{"id.example.com", "Example", "keycloak", "Example", "keycloak"},
		{"accounts.google.com.example.com", "", "", "accounts.google.com.example.com", "oidc"},
		{"id.example.com", "", "Keycloak", "", ""},
		{"id.example.com", "", "other", "", ""},
		{"accounts.google.com", "", "keycloak", "", ""},
	} {
		t.Run(tc.host+"/"+tc.icon, func(t *testing.T) {
			t.Parallel()
			env := complete()
			env["SOLOBILL_OIDC_ISSUER"] = "https://" + tc.host
			if tc.name != "" {
				env["SOLOBILL_OIDC_NAME"] = tc.name
			}
			env["SOLOBILL_OIDC_ICON"] = tc.icon
			got, err := load(env)
			if tc.kind == "" {
				if err == nil || !strings.Contains(err.Error(), "SOLOBILL_OIDC_ICON") {
					t.Errorf("want OIDC_ICON error, got %v", err)
				}
				return
			}
			if err != nil || got.OIDCName != tc.wantName || got.OIDCKind != tc.kind {
				t.Errorf("provider = %q, %q, %v", got.OIDCName, got.OIDCKind, err)
			}
		})
	}
}

func TestAccountSMTP(t *testing.T) {
	env := complete()
	env["SOLOBILL_SMTP_HOST"] = "relay.example.org"
	env["SOLOBILL_SMTP_USERNAME"] = "user"
	env["SOLOBILL_SMTP_FROM"] = "mail@example.org"
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("example-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env["SOLOBILL_SMTP_PASSWORD_FILE"] = file
	s, err := load(env)
	if err != nil || !s.SMTP.Enabled() || s.SMTP.Relay.Name != "Solobill" || s.SMTP.Relay.Port != 587 || s.SMTP.Relay.Implicit || s.SMTP.Relay.Password.Reveal() != "example-value" {
		t.Fatal("wrong defaults or password file")
	}
	for _, key := range []string{"HOST", "USERNAME", "FROM", "PASSWORD_FILE"} {
		bad := maps.Clone(env)
		delete(bad, "SOLOBILL_SMTP_"+key)
		if _, err := load(bad); err == nil || strings.Contains(err.Error(), "example-value") {
			t.Error(key)
		}
	}
	for key, value := range map[string]string{"PORT": "65536", "TLS": "plain", "FROM": "a@example.org\nBcc: b@example.org", "PASSWORD": "example-value"} {
		bad := maps.Clone(env)
		bad["SOLOBILL_SMTP_"+key] = value
		if _, err := load(bad); err == nil || strings.Contains(err.Error(), "example-value") {
			t.Error(key)
		}
	}
}
