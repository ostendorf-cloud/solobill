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

func complete() map[string]string {
	return map[string]string{ //nolint:gosec // Made up values.
		"SOLOBILL_DATABASE_URL": "postgres://u:hunter2@db/x", "SOLOBILL_PUBLIC_URL": "https://api.example.com/",
		"SOLOBILL_APP_URL": "https://app.example.com", "SOLOBILL_OIDC_ISSUER": "https://id.example.com/realms/x",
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
	if got.PublicURL != "https://api.example.com" || got.InsecureCookies {
		t.Errorf("public URL = %q, insecure %v", got.PublicURL, got.InsecureCookies)
	}
	if diff := cmp.Diff([]string{"a@example.com", "b@example.com"}, got.AllowedEmails); diff != "" {
		t.Errorf("emails:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"api.example.com"}, got.AllowedHosts); diff != "" {
		t.Errorf("hosts:\n%s", diff)
	}
	if printed := fmt.Sprintf("%v %+v", got, got.Database); strings.Contains(printed, "hunter2") || strings.Contains(printed, "s3cret") {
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
		"SOLOBILL_PUBLIC_URL":         {"SOLOBILL_PUBLIC_URL": "http://api.example.com"},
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
	local["SOLOBILL_PUBLIC_URL"], local["SOLOBILL_APP_URL"] = "http://localhost:8080", "http://127.0.0.1:3000"
	local["SOLOBILL_OIDC_ISSUER"] = "http://oidc-stub:8090"
	if got, err := load(local); err != nil || !got.InsecureCookies {
		t.Errorf("loopback: %v", err)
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
	env["SOLOBILL_PUBLIC_URL"], env["SOLOBILL_APP_URL"] = "http://localhost:8080", "http://localhost:3000"
	env["SOLOBILL_OIDC_ISSUER"] = "http://localhost:8090"
	if got, err := load(env); err != nil || got.EnableBankingURL != "http://bank-stub:8091" {
		t.Errorf("plain HTTP on this machine: %v", err)
	}
}
