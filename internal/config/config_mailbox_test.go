// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testMailboxKey returns a hex key of MailboxKeyBytes bytes, all set to fill.
func testMailboxKey(fill byte) string {
	return hex.EncodeToString(bytes.Repeat([]byte{fill}, MailboxKeyBytes))
}

func TestLoadMailbox(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		env     map[string]string
		want    MailboxConfig
		wantErr bool
		// leak is text the error must not contain: a key value.
		leak string
	}{
		{name: "unset leaves the mailbox off", env: map[string]string{}, want: MailboxConfig{}},
		{
			name: "private targets stay off by default",
			env:  map[string]string{"MAILBOX_CREDENTIAL_KEY": testMailboxKey(1)},
			want: MailboxConfig{Enabled: true, CredentialKey: bytes.Repeat([]byte{1}, MailboxKeyBytes)},
		},
		{
			name: "operator allows private targets",
			env:  map[string]string{"MAILBOX_CREDENTIAL_KEY": testMailboxKey(1), "MAILBOX_ALLOW_PRIVATE_TARGETS": "true"},
			want: MailboxConfig{Enabled: true, CredentialKey: bytes.Repeat([]byte{1}, MailboxKeyBytes), AllowPrivateTargets: true},
		},
		{
			name: "a key change keeps the previous key",
			env:  map[string]string{"MAILBOX_CREDENTIAL_KEY": testMailboxKey(2), "MAILBOX_CREDENTIAL_KEY_PREVIOUS": testMailboxKey(1)},
			want: MailboxConfig{
				Enabled:               true,
				CredentialKey:         bytes.Repeat([]byte{2}, MailboxKeyBytes),
				PreviousCredentialKey: bytes.Repeat([]byte{1}, MailboxKeyBytes),
			},
		},
		{
			name:    "key that is not hex",
			env:     map[string]string{"MAILBOX_CREDENTIAL_KEY": strings.Repeat("zz", MailboxKeyBytes)},
			wantErr: true,
			leak:    "zz",
		},
		{
			name:    "key of the wrong length",
			env:     map[string]string{"MAILBOX_CREDENTIAL_KEY": hex.EncodeToString(bytes.Repeat([]byte{3}, 16))},
			wantErr: true,
		},
		{
			name:    "previous key without a current key",
			env:     map[string]string{"MAILBOX_CREDENTIAL_KEY_PREVIOUS": testMailboxKey(1)},
			wantErr: true,
		},
		{
			name:    "previous key equal to the current key",
			env:     map[string]string{"MAILBOX_CREDENTIAL_KEY": testMailboxKey(1), "MAILBOX_CREDENTIAL_KEY_PREVIOUS": testMailboxKey(1)},
			wantErr: true,
		},
		{
			name:    "private targets value that is not a boolean",
			env:     map[string]string{"MAILBOX_ALLOW_PRIVATE_TARGETS": "sometimes"},
			wantErr: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(validEnv(t, tt.env))
			if tt.wantErr {
				if err == nil {
					t.Fatal("Load() error = nil, want an error")
				}
				if tt.leak != "" && strings.Contains(err.Error(), tt.leak) {
					t.Errorf("error %q carries the key value", err)
				}

				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			got := cfg.Mailbox
			if got.Enabled != tt.want.Enabled || got.AllowPrivateTargets != tt.want.AllowPrivateTargets ||
				!bytes.Equal(got.CredentialKey, tt.want.CredentialKey) ||
				!bytes.Equal(got.PreviousCredentialKey, tt.want.PreviousCredentialKey) {
				t.Errorf("Mailbox = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadMailbox_keyFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "mailbox-key")
	if err := os.WriteFile(path, []byte(testMailboxKey(4)+"\n"), 0o600); err != nil {
		t.Fatalf("write key file: %v", err)
	}

	cfg, err := Load(validEnv(t, map[string]string{"MAILBOX_CREDENTIAL_KEY_FILE": path}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.Mailbox.Enabled || !bytes.Equal(cfg.Mailbox.CredentialKey, bytes.Repeat([]byte{4}, MailboxKeyBytes)) {
		t.Errorf("Mailbox = %+v, want the key read from the file", cfg.Mailbox)
	}
}

func TestLoadMailbox_keyAndFileTogether(t *testing.T) {
	t.Parallel()

	_, err := Load(validEnv(t, map[string]string{
		"MAILBOX_CREDENTIAL_KEY":      testMailboxKey(1),
		"MAILBOX_CREDENTIAL_KEY_FILE": filepath.Join(t.TempDir(), "unused"),
	}))
	if err == nil {
		t.Fatal("Load() error = nil, want an error for the variable and its _FILE twin set together")
	}
}
