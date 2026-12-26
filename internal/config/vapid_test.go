// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pair(t *testing.T) (public, private string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
}

func TestVAPID(t *testing.T) {
	t.Parallel()
	public, private := pair(t)
	otherPublic, _ := pair(t)
	with := func(publicKey, privateKey, subject string) map[string]string {
		env := complete()
		maps.Copy(env, map[string]string{
			"SOLOBILL_VAPID_PUBLIC_KEY": publicKey, "SOLOBILL_VAPID_PRIVATE_KEY": privateKey, "SOLOBILL_VAPID_SUBJECT": subject,
		})
		return env
	}

	for name, env := range map[string]map[string]string{"nothing": complete(), "a subject alone": with("", "", "mailto:a@example.com")} {
		if got, err := load(env); err != nil || got.VAPID.Enabled() {
			t.Errorf("%s: push is on, %v", name, err)
		}
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(private+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile := with(public, "", "https://example.com")
	fromFile["SOLOBILL_VAPID_PRIVATE_KEY_FILE"] = file
	for name, env := range map[string]map[string]string{
		"mailto": with(public, private, "mailto:a@example.com"), "a key in a file": fromFile,
		"padded keys": with(public+"=", private+"=", "mailto:a@example.com"),
	} {
		got, err := load(env)
		if err != nil || !got.VAPID.Enabled() || got.VAPID.PublicKey != public || got.VAPID.PrivateKey.Reveal() != private {
			t.Errorf("%s: %v", name, err)
		}
	}

	for name, tc := range map[string]struct {
		env   map[string]string
		names string
	}{
		"only the public key":  {with(public, "", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"only the private key": {with("", private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no pair":              {with(otherPublic, private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no key":               {with(public, "not-a-key", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no subject":           {with(public, private, ""), "VAPID_SUBJECT"},
		"a bare address":       {with(public, private, "a@example.com"), "VAPID_SUBJECT"},
	} {
		_, err := load(tc.env)
		if err == nil || !strings.Contains(err.Error(), "SOLOBILL_"+tc.names) {
			t.Errorf("%s: error = %v, want one that names %s", name, err, tc.names)
			continue
		}
		if strings.Contains(err.Error(), private) || strings.Contains(err.Error(), public) || strings.Contains(err.Error(), "not-a-key") {
			t.Errorf("%s: the error holds a key: %v", name, err)
		}
	}
}
