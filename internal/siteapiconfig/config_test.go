// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package siteapiconfig

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	fakeSecret = "waitlist-secret-0123456789abcdef0123456789"
	fakePoWKey = "waitlist-pow-key-0123456789abcdef0123456789"
	fakeDBPass = "not-a-real-database-password"
)

// validEnv is the smallest environment Load accepts. The secrets come
// through files, the way the chart mounts them.
func validEnv(t *testing.T) map[string]string {
	t.Helper()

	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}

		return path
	}

	return map[string]string{
		"DATABASE_URL":             "postgres://db.example.org:5432/solobill_site",
		"DATABASE_USER":            "solobill_site",
		"DATABASE_PASSWORD_FILE":   write("db", fakeDBPass+"\n"),
		"WAITLIST_SECRET_FILE":     write("secret", fakeSecret),
		"WAITLIST_POW_KEY_FILE":    write("pow", fakePoWKey),
		"WAITLIST_CONSENT_VERSION": "2026-11-28",
		"WAITLIST_CONFIRM_URL":     "https://solobill.de/waitlist/confirm",
		"WAITLIST_UNSUBSCRIBE_URL": "https://solobill.de/waitlist/unsubscribe",
		"WAITLIST_ONE_CLICK_URL":   "https://solobill.de/api/v1/waitlist/unsubscribe",
		"SMTP_HOST":                "smtp.example.org",
		"SMTP_USERNAME":            "mailer",
		"SMTP_PASSWORD":            "not-a-real-smtp-password",
	}
}

func lookup(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoad_readsAValidEnvironment(t *testing.T) {
	t.Parallel()

	env := validEnv(t)
	env["TRUSTED_PROXIES"] = "10.0.0.0/8, 192.0.2.0/24"
	env["LOG_LEVEL"] = "debug"
	env["WAITLIST_LAUNCH_MAIL_AT"] = "2027-03-01T08:00:00Z"
	env["WAITLIST_TRUSTED_ORIGINS"] = "https://www.solobill.de"

	cfg, err := Load(lookup(env))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.ListenAddr != DefaultListenAddr || cfg.AdminListenAddr != DefaultAdminListenAddr {
		t.Errorf("listen addresses = %q and %q, want the defaults", cfg.ListenAddr, cfg.AdminListenAddr)
	}
	if cfg.From != DefaultFrom {
		t.Errorf("From = %q, want %q", cfg.From, DefaultFrom)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
	if got := len(cfg.TrustedProxies); got != 2 {
		t.Errorf("TrustedProxies has %d entries, want 2", got)
	}
	if got := cfg.TrustedOrigins; len(got) != 1 || got[0] != "https://www.solobill.de" {
		t.Errorf("TrustedOrigins = %v, want one origin", got)
	}
	if want := time.Date(2027, time.March, 1, 8, 0, 0, 0, time.UTC); !cfg.LaunchMailAt.Equal(want) {
		t.Errorf("LaunchMailAt = %v, want %v", cfg.LaunchMailAt, want)
	}
	if string(cfg.Secret) != fakeSecret || string(cfg.PoWKey) != fakePoWKey {
		t.Error("a secret was not read from its file")
	}
	if cfg.DatabasePassword != fakeDBPass {
		t.Error("the database password was not read from its file, or kept its trailing newline")
	}
	if cfg.SMTP.Host != "smtp.example.org" {
		t.Errorf("SMTP host = %q, want smtp.example.org", cfg.SMTP.Host)
	}
}

func TestLoad_launchMailIsOptional(t *testing.T) {
	t.Parallel()

	cfg, err := Load(lookup(validEnv(t)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.LaunchMailAt.IsZero() {
		t.Errorf("LaunchMailAt = %v, want the zero time", cfg.LaunchMailAt)
	}
}

// TestLoad_emptyEnvironment is the case of a process started with nothing:
// every required variable is named in one error, and the process does not
// read the real environment.
func TestLoad_emptyEnvironment(t *testing.T) {
	t.Parallel()

	_, err := Load(func(string) string { return "" })
	if err == nil {
		t.Fatal("Load accepted an empty environment")
	}

	for _, name := range []string{
		"DATABASE_URL", "DATABASE_USER", "DATABASE_PASSWORD",
		"WAITLIST_SECRET", "WAITLIST_POW_KEY", "WAITLIST_CONSENT_VERSION",
		"WAITLIST_CONFIRM_URL", "WAITLIST_UNSUBSCRIBE_URL", "WAITLIST_ONE_CLICK_URL",
		"SMTP_HOST",
	} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
}

func TestLoad_refusals(t *testing.T) {
	t.Parallel()

	short := func(t *testing.T, env map[string]string, file string) {
		t.Helper()
		if err := os.WriteFile(env[file], []byte("too-short"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name     string
		mutate   func(t *testing.T, env map[string]string)
		wantName string
	}{
		{"short secret", func(t *testing.T, env map[string]string) { short(t, env, "WAITLIST_SECRET_FILE") }, "WAITLIST_SECRET"},
		{"short proof of work key", func(t *testing.T, env map[string]string) { short(t, env, "WAITLIST_POW_KEY_FILE") }, "WAITLIST_POW_KEY"},
		{"unknown log level", func(_ *testing.T, env map[string]string) { env["LOG_LEVEL"] = "loud" }, "LOG_LEVEL"},
		{"bad proxy list", func(_ *testing.T, env map[string]string) { env["TRUSTED_PROXIES"] = "not-a-cidr" }, "TRUSTED_PROXIES"},
		{"bad launch time", func(_ *testing.T, env map[string]string) { env["WAITLIST_LAUNCH_MAIL_AT"] = "next spring" }, "WAITLIST_LAUNCH_MAIL_AT"},
		{"secret in both forms", func(_ *testing.T, env map[string]string) { env["WAITLIST_SECRET"] = fakeSecret }, "WAITLIST_SECRET"},
		{"missing secret file", func(_ *testing.T, env map[string]string) { env["WAITLIST_POW_KEY_FILE"] = "/nonexistent/pow" }, "WAITLIST_POW_KEY"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv(t)
			tt.mutate(t, env)

			_, err := Load(lookup(env))
			if err == nil {
				t.Fatal("Load accepted the environment")
			}
			if !strings.Contains(err.Error(), tt.wantName) {
				t.Errorf("error does not name %s: %v", tt.wantName, err)
			}
		})
	}
}

// TestLoad_refusesOneKeyForBothPurposes proves that the secret of the opt in
// tokens and the key of the proof of work must differ, and that the refusal
// names both variables and neither value.
func TestLoad_refusesOneKeyForBothPurposes(t *testing.T) {
	t.Parallel()

	env := validEnv(t)
	if err := os.WriteFile(env["WAITLIST_POW_KEY_FILE"], []byte(fakeSecret), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(lookup(env))
	if err == nil {
		t.Fatal("Load accepted one value for the secret and the proof of work key")
	}

	for _, name := range []string{"WAITLIST_SECRET", "WAITLIST_POW_KEY"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), fakeSecret) {
		t.Error("error text repeats the shared value")
	}
}

// TestLoad_errorsCarryNoValue proves that no refusal repeats a secret or a
// setting it was given, since the error reaches the startup log.
func TestLoad_errorsCarryNoValue(t *testing.T) {
	t.Parallel()

	env := validEnv(t)
	env["WAITLIST_SECRET"] = fakeSecret
	env["TRUSTED_PROXIES"] = "203.0.113.77/not-a-prefix"
	env["WAITLIST_LAUNCH_MAIL_AT"] = "spring-2027-secret-ish"

	_, err := Load(lookup(env))
	if err == nil {
		t.Fatal("Load accepted the environment")
	}

	for _, value := range []string{fakeSecret, fakePoWKey, fakeDBPass, "203.0.113.77", "spring-2027-secret-ish", "not-a-real-smtp-password"} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("error text repeats a value: %q", value)
		}
	}
}
