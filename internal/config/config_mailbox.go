// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/ostendorf-cloud/govue/envconf"
)

// MailboxKeyBytes is the length of a mailbox credential key: AES-256.
const MailboxKeyBytes = 32

// MailboxConfig is the installation wide part of issue #46's tenant mailbox:
// the key that encrypts the tenants' mail passwords and the operator's
// decision about private mail server addresses. The mail server of each
// tenant is tenant data, stored in the database, not configuration.
//
// No MAILBOX_CREDENTIAL_KEY is a valid configuration: the process starts and
// the mailbox settings routes answer 503, like the file routes without an
// object store.
type MailboxConfig struct {
	// Enabled is true exactly when a credential key is configured.
	Enabled bool

	// CredentialKey comes from MAILBOX_CREDENTIAL_KEY or its _FILE twin:
	// 32 bytes, hex encoded, for example from "openssl rand -hex 32". It
	// encrypts every tenant's mailbox passwords.
	CredentialKey []byte
	// PreviousCredentialKey comes from MAILBOX_CREDENTIAL_KEY_PREVIOUS or
	// its _FILE twin. It is only used to read a value written under the
	// key it replaced, during a key change. Empty when no change is in
	// progress.
	PreviousCredentialKey []byte

	// AllowPrivateTargets lets a tenant's mail server sit on a loopback,
	// private, link local or shared address. Default false. The cloud
	// metadata addresses stay refused either way. See internal/netguard.
	AllowPrivateTargets bool
}

// loadMailbox reads the MAILBOX_* variables into cfg and reports every
// problem through fail. A key value never reaches a message.
func loadMailbox(l *envconf.Loader, cfg *MailboxConfig, fail func(error)) {
	cfg.AllowPrivateTargets = l.Bool("MAILBOX_ALLOW_PRIVATE_TARGETS", false)

	raw := l.SecretOrFile("MAILBOX_CREDENTIAL_KEY")
	previous := l.SecretOrFile("MAILBOX_CREDENTIAL_KEY_PREVIOUS")

	if raw == "" {
		if previous != "" {
			fail(errors.New("MAILBOX_CREDENTIAL_KEY_PREVIOUS: is set without MAILBOX_CREDENTIAL_KEY"))
		}

		return
	}
	cfg.Enabled = true

	key, err := decodeMailboxKey("MAILBOX_CREDENTIAL_KEY", raw)
	fail(err)
	cfg.CredentialKey = key

	if previous == "" {
		return
	}
	prev, err := decodeMailboxKey("MAILBOX_CREDENTIAL_KEY_PREVIOUS", previous)
	fail(err)
	cfg.PreviousCredentialKey = prev
	if key != nil && prev != nil && bytes.Equal(key, prev) {
		fail(errors.New("MAILBOX_CREDENTIAL_KEY_PREVIOUS: must differ from MAILBOX_CREDENTIAL_KEY"))
	}
}

// decodeMailboxKey decodes raw as hex and requires exactly MailboxKeyBytes
// bytes. The message names the variable, never the value.
func decodeMailboxKey(name, raw string) ([]byte, error) {
	key, err := hex.DecodeString(raw)
	if err != nil {
		// hex's own error can quote the offending byte of the secret.
		return nil, fmt.Errorf("%s: must be hex encoded", name)
	}

	if len(key) != MailboxKeyBytes {
		return nil, fmt.Errorf("%s: decodes to %d bytes, exactly %d are required", name, len(key), MailboxKeyBytes)
	}

	return key, nil
}
