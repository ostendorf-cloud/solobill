// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// VAPID is the key pair and the sender of web push.
type VAPID struct {
	// PublicKey is the public key in base64url without padding. The browser needs it to subscribe.
	PublicKey string
	// PrivateKey signs the messages, in base64url without padding.
	PrivateKey secret.String
	// Subject names the sender: a mailto: or https:// address.
	Subject string
}

// Enabled reports whether push is configured.
func (v VAPID) Enabled() bool { return v.PublicKey != "" && v.PrivateKey != "" }

// vapid reads the settings of web push. All empty means that push is off. No error names a key.
func (r *reader) vapid() VAPID {
	public := strings.TrimRight(r.value("VAPID_PUBLIC_KEY"), "=")
	private := strings.TrimRight(r.optionalSecret("VAPID_PRIVATE_KEY").Reveal(), "=")
	subject := r.value("VAPID_SUBJECT")
	if public == "" && private == "" {
		// A subject alone switches nothing on.
		return VAPID{}
	}
	if public == "" || private == "" {
		r.fail("VAPID_PRIVATE_KEY", "set both %sVAPID_PUBLIC_KEY and %sVAPID_PRIVATE_KEY, or neither", Prefix, Prefix)
		return VAPID{}
	}
	if !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
		r.fail("VAPID_SUBJECT", "needs a mailto: or https:// address while push is on")
	}
	if !keyPair(public, private) {
		r.fail("VAPID_PRIVATE_KEY", "is not the private key of %sVAPID_PUBLIC_KEY: want a P-256 pair in base64url", Prefix)
	}
	return VAPID{PublicKey: public, PrivateKey: secret.String(private), Subject: subject}
}

// keyPair reports whether both are the two halves of one P-256 key in base64url.
func keyPair(public, private string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(private)
	if err != nil {
		return false
	}
	key, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		return false
	}
	want, err := base64.RawURLEncoding.DecodeString(public)
	return err == nil && bytes.Equal(key.PublicKey().Bytes(), want)
}
