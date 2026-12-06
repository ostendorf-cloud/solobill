// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

func ptr(s string) *string { return &s }

func goodIMAP() *ServerInput {
	return &ServerInput{Host: "imap.example.org", Port: 993, TLSMode: storage.MailTLSModeImplicit, Username: "inbox-user", Password: ptr(placeholderPassword)}
}

func goodSMTP() *ServerInput {
	return &ServerInput{Host: "smtp.example.org", Port: 587, TLSMode: storage.MailTLSModeStartTLS, Username: "send-user", Password: ptr(placeholderPassword)}
}

func goodInput() SettingsInput {
	return SettingsInput{
		IMAP:          goodIMAP(),
		SMTP:          goodSMTP(),
		SenderAddress: "billing@example.org",
		SenderName:    "Example Billing",
		Action:        storage.ProcessedMailLeave,
	}
}

func TestValidateSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*SettingsInput)
		want   map[string]string
	}{
		{name: "valid", mutate: func(*SettingsInput) {}},
		{name: "imap only", mutate: func(in *SettingsInput) {
			in.SMTP, in.SenderAddress, in.SenderName = nil, "", ""
		}},
		{name: "smtp only", mutate: func(in *SettingsInput) {
			in.IMAP, in.Action = nil, ""
		}},
		{name: "no server", mutate: func(in *SettingsInput) {
			in.IMAP, in.SMTP, in.SenderAddress, in.SenderName, in.Action = nil, nil, "", "", ""
		}, want: map[string]string{"imap": "required", "smtp": "required"}},
		{
			name: "action missing", mutate: func(in *SettingsInput) { in.Action = "" },
			want: map[string]string{"action": "required"},
		},
		{
			name: "action unknown", mutate: func(in *SettingsInput) { in.Action = "archive" },
			want: map[string]string{"action": "invalid"},
		},
		{
			name: "action without imap", mutate: func(in *SettingsInput) { in.IMAP = nil },
			want: map[string]string{"action": "mismatch"},
		},
		{name: "move with folders", mutate: func(in *SettingsInput) {
			in.Action, in.ProcessedFolder, in.FailedFolder = storage.ProcessedMailMove, "Done", "Failed"
		}},
		{
			name: "move without folders", mutate: func(in *SettingsInput) { in.Action = storage.ProcessedMailMove },
			want: map[string]string{"processed_folder": "required", "failed_folder": "required"},
		},
		{name: "move onto the same folder", mutate: func(in *SettingsInput) {
			in.Action, in.ProcessedFolder, in.FailedFolder = storage.ProcessedMailMove, "Done", "done"
		}, want: map[string]string{"failed_folder": "mismatch"}},
		{name: "move back into the source folder", mutate: func(in *SettingsInput) {
			in.Action, in.ProcessedFolder, in.FailedFolder = storage.ProcessedMailMove, "inbox", "Failed"
		}, want: map[string]string{"processed_folder": "mismatch"}},
		{
			name: "folders without move", mutate: func(in *SettingsInput) { in.ProcessedFolder = "Done" },
			want: map[string]string{"processed_folder": "mismatch"},
		},
		{
			name: "host with scheme", mutate: func(in *SettingsInput) { in.IMAP.Host = "imaps://imap.example.org" },
			want: map[string]string{"imap.host": "invalid"},
		},
		{
			name: "host with port", mutate: func(in *SettingsInput) { in.SMTP.Host = "smtp.example.org:25" },
			want: map[string]string{"smtp.host": "invalid"},
		},
		{
			name: "host with user info", mutate: func(in *SettingsInput) { in.SMTP.Host = "user@smtp.example.org" },
			want: map[string]string{"smtp.host": "invalid"},
		},
		{
			name: "host ipv6 literal", mutate: func(in *SettingsInput) { in.IMAP.Host = "::1" },
			want: map[string]string{"imap.host": "invalid"},
		},
		{
			name: "host empty", mutate: func(in *SettingsInput) { in.IMAP.Host = "" },
			want: map[string]string{"imap.host": "required"},
		},
		{
			name: "port zero", mutate: func(in *SettingsInput) { in.IMAP.Port = 0 },
			want: map[string]string{"imap.port": "invalid"},
		},
		{
			name: "port too high", mutate: func(in *SettingsInput) { in.SMTP.Port = 65536 },
			want: map[string]string{"smtp.port": "invalid"},
		},
		{
			name: "tls mode missing", mutate: func(in *SettingsInput) { in.IMAP.TLSMode = "" },
			want: map[string]string{"imap.tls_mode": "required"},
		},
		{
			name: "plain text mode", mutate: func(in *SettingsInput) { in.IMAP.TLSMode = "plain" },
			want: map[string]string{"imap.tls_mode": "invalid"},
		},
		{
			name: "username missing", mutate: func(in *SettingsInput) { in.SMTP.Username = "  " },
			want: map[string]string{"smtp.username": "required"},
		},
		{
			name: "username with line break", mutate: func(in *SettingsInput) { in.SMTP.Username = "user\r\nRCPT TO" },
			want: map[string]string{"smtp.username": "invalid"},
		},
		{
			name: "first save without password", mutate: func(in *SettingsInput) { in.IMAP.Password = nil },
			want: map[string]string{"imap.password": "required"},
		},
		{
			name: "empty password", mutate: func(in *SettingsInput) { in.SMTP.Password = ptr("") },
			want: map[string]string{"smtp.password": "required"},
		},
		{
			name: "password with control character", mutate: func(in *SettingsInput) { in.SMTP.Password = ptr("a\x00b") },
			want: map[string]string{"smtp.password": "invalid"},
		},
		{
			name: "password too long", mutate: func(in *SettingsInput) { in.SMTP.Password = ptr(strings.Repeat("x", maxPasswordBytes+1)) },
			want: map[string]string{"smtp.password": "too_long"},
		},
		{
			name: "sender missing", mutate: func(in *SettingsInput) { in.SenderAddress = "" },
			want: map[string]string{"sender_address": "required"},
		},
		{
			name: "sender with display name", mutate: func(in *SettingsInput) { in.SenderAddress = "Billing <billing@example.org>" },
			want: map[string]string{"sender_address": "invalid"},
		},
		{
			name: "sender list", mutate: func(in *SettingsInput) { in.SenderAddress = "a@example.org, b@example.org" },
			want: map[string]string{"sender_address": "invalid"},
		},
		{
			name: "sender with header injection", mutate: func(in *SettingsInput) { in.SenderAddress = "a@example.org\r\nBcc: x@example.org" },
			want: map[string]string{"sender_address": "invalid"},
		},
		{
			name: "sender name with line break", mutate: func(in *SettingsInput) { in.SenderName = "Billing\nBcc: x@example.org" },
			want: map[string]string{"sender_name": "invalid"},
		},
		{
			name: "sender without smtp", mutate: func(in *SettingsInput) { in.SMTP = nil },
			want: map[string]string{"sender_address": "mismatch", "sender_name": "mismatch"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			in := goodInput()
			tc.mutate(&in)
			_, p := validateSettings(in, nil)
			if len(p) != len(tc.want) {
				t.Fatalf("problems = %v, want %v", p, tc.want)
			}
			for k, v := range tc.want {
				if p[k] != v {
					t.Fatalf("problems = %v, want %v", p, tc.want)
				}
			}
		})
	}
}

func TestValidateSettings_normalises(t *testing.T) {
	t.Parallel()

	in := goodInput()
	in.SenderAddress = "  billing@example.org "
	in.SenderName = " Example Billing "
	got, p := validateSettings(in, nil)
	if len(p) != 0 {
		t.Fatalf("problems = %v", p)
	}
	if got.SenderAddress != "billing@example.org" || got.SenderName != "Example Billing" {
		t.Fatalf("sender not trimmed: %q %q", got.SenderAddress, got.SenderName)
	}
	if got.Folder != "INBOX" {
		t.Fatalf("folder = %q, want the INBOX default", got.Folder)
	}
}

func TestValidateSettings_keepPassword(t *testing.T) {
	t.Parallel()

	stored := storage.MailboxSettings{
		IMAP: &storage.MailServer{Host: "imap.example.org", Port: 993, TLSMode: storage.MailTLSModeImplicit, Username: "inbox-user", PasswordSet: true},
	}
	tests := []struct {
		name   string
		mutate func(*ServerInput)
		want   string
	}{
		{name: "same endpoint keeps the password", mutate: func(*ServerInput) {}},
		{name: "host spelled in capitals", mutate: func(s *ServerInput) { s.Host = "IMAP.Example.org" }},
		{name: "other host", mutate: func(s *ServerInput) { s.Host = "imap.example.net" }, want: "required"},
		{name: "other port", mutate: func(s *ServerInput) { s.Port = 143 }, want: "required"},
		{name: "other user", mutate: func(s *ServerInput) { s.Username = "someone-else" }, want: "required"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			in := SettingsInput{IMAP: goodIMAP(), Action: storage.ProcessedMailLeave}
			in.IMAP.Password = nil
			tc.mutate(in.IMAP)
			_, p := validateSettings(in, &stored)
			if got := p["imap.password"]; got != tc.want {
				t.Fatalf("imap.password = %q, want %q (problems %v)", got, tc.want, p)
			}
		})
	}
}

func TestValidationError(t *testing.T) {
	t.Parallel()

	err := error(&ValidationError{Problems: map[string]string{"imap.host": "invalid", "action": "required"}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatal("a ValidationError must match ErrInvalid")
	}
	if strings.Contains(err.Error(), "example") {
		t.Fatal("the message must not carry a value")
	}
}
