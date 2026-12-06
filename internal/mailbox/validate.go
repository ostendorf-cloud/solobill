// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"errors"
	"net/mail"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// ErrInvalid is wrapped by every ValidationError.
var ErrInvalid = errors.New("invalid mailbox settings")

// ValidationError lists what is wrong with a save or a connection test. The
// keys are field paths such as "imap.host" and the values are short codes
// ("required", "invalid", "too_long", "mismatch"). It never carries a value
// the caller sent, so it is safe to log and to return to the client.
type ValidationError struct {
	Problems map[string]string
}

// Error implements error.
func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Problems))
	for k := range e.Problems {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Problems[k])
	}

	return ErrInvalid.Error() + " (" + strings.Join(parts, ", ") + ")"
}

// Is makes errors.Is(err, ErrInvalid) true.
func (e *ValidationError) Is(target error) bool { return target == ErrInvalid }

// Limits of the stored text. They are generous and exist to bound what a
// tenant can make the application store and send to a server.
const (
	maxHostBytes     = 253
	maxUsernameBytes = 255
	maxPasswordBytes = 1024
	maxNameBytes     = 200
	maxFolderBytes   = 255
	maxAddressBytes  = 254

	defaultFolder = "INBOX"
)

// ServerInput is one server of a save or a connection test. Password nil
// means "keep the stored password", which a first save refuses.
type ServerInput struct {
	Host     string
	Port     int
	TLSMode  storage.MailTLSMode
	Username string
	Password *string
}

// SettingsInput is a save. A nil server is not configured and drops its
// stored password. Action has no default: the owner of the mailbox says what
// happens to a processed mail.
type SettingsInput struct {
	IMAP *ServerInput
	SMTP *ServerInput

	SenderAddress string
	SenderName    string

	Folder          string
	ProcessedFolder string
	FailedFolder    string
	Action          storage.ProcessedMailAction
}

// problems collects validation findings.
type problems map[string]string

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}

	return &ValidationError{Problems: p}
}

// validateServer checks one server and stores its findings under prefix.
// hasPassword is true when a password is already stored, so a nil Password
// is acceptable.
func validateServer(p problems, prefix string, in ServerInput, hasPassword bool) {
	switch {
	case in.Host == "":
		p[prefix+".host"] = "required"
	case !validHost(in.Host):
		p[prefix+".host"] = "invalid"
	}
	if in.Port < 1 || in.Port > 65535 {
		p[prefix+".port"] = "invalid"
	}
	switch in.TLSMode {
	case storage.MailTLSModeImplicit, storage.MailTLSModeStartTLS:
	case "":
		p[prefix+".tls_mode"] = "required"
	default:
		p[prefix+".tls_mode"] = "invalid"
	}
	switch {
	case strings.TrimSpace(in.Username) == "":
		p[prefix+".username"] = "required"
	case len(in.Username) > maxUsernameBytes:
		p[prefix+".username"] = "too_long"
	case hasControl(in.Username) || !utf8.ValidString(in.Username):
		p[prefix+".username"] = "invalid"
	}
	switch {
	case in.Password == nil && !hasPassword:
		p[prefix+".password"] = "required"
	case in.Password == nil:
	case *in.Password == "":
		p[prefix+".password"] = "required"
	case len(*in.Password) > maxPasswordBytes:
		p[prefix+".password"] = "too_long"
	case hasControl(*in.Password) || !utf8.ValidString(*in.Password):
		p[prefix+".password"] = "invalid"
	}
}

// keepsPassword reports whether the stored password may stay for in: one is
// stored and in names the same host, port and user. A password never follows
// a changed endpoint, so a hijacked session cannot point the stored password
// at a server of its own.
func keepsPassword(stored *storage.MailServer, in ServerInput) bool {
	return stored != nil && stored.PasswordSet &&
		strings.EqualFold(stored.Host, in.Host) && stored.Port == in.Port && stored.Username == in.Username
}

// validHost accepts a bare ASCII host name or IPv4 address. It refuses a
// scheme, a port, a path, user info, white space and an IPv6 literal, so the
// value that reaches the dialer is always one host.
func validHost(h string) bool {
	if len(h) > maxHostBytes {
		return false
	}
	if strings.HasPrefix(h, ".") || strings.HasSuffix(h, ".") || strings.Contains(h, "..") {
		return false
	}
	for _, r := range h {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
		default:
			return false
		}
	}

	return true
}

// hasControl reports a control or format character, which includes CR, LF
// and NUL and so every way to inject a protocol line.
func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
}

// validateSettings checks a whole save. stored is the current state, nil for
// a first save.
func validateSettings(in SettingsInput, stored *storage.MailboxSettings) (storage.MailboxSettings, problems) {
	p := problems{}
	out := storage.MailboxSettings{}

	if in.IMAP == nil && in.SMTP == nil {
		p["imap"] = "required"
		p["smtp"] = "required"
	}
	var storedIMAP, storedSMTP *storage.MailServer
	if stored != nil {
		storedIMAP, storedSMTP = stored.IMAP, stored.SMTP
	}
	if in.IMAP != nil {
		validateServer(p, "imap", *in.IMAP, keepsPassword(storedIMAP, *in.IMAP))
		out.IMAP = &storage.MailServer{
			Host: in.IMAP.Host, Port: in.IMAP.Port, TLSMode: in.IMAP.TLSMode, Username: in.IMAP.Username,
		}
	}
	if in.SMTP != nil {
		validateServer(p, "smtp", *in.SMTP, keepsPassword(storedSMTP, *in.SMTP))
		out.SMTP = &storage.MailServer{
			Host: in.SMTP.Host, Port: in.SMTP.Port, TLSMode: in.SMTP.TLSMode, Username: in.SMTP.Username,
		}
	}

	validateSender(p, in, &out)
	validateFolders(p, in, &out)

	return out, p
}

func validateSender(p problems, in SettingsInput, out *storage.MailboxSettings) {
	if in.SMTP == nil {
		if in.SenderAddress != "" {
			p["sender_address"] = "mismatch"
		}
		if in.SenderName != "" {
			p["sender_name"] = "mismatch"
		}

		return
	}

	addr := strings.TrimSpace(in.SenderAddress)
	switch {
	case addr == "":
		p["sender_address"] = "required"
	case len(addr) > maxAddressBytes || hasControl(addr) || !plainAddress(addr):
		p["sender_address"] = "invalid"
	default:
		out.SenderAddress = addr
	}

	name := strings.TrimSpace(in.SenderName)
	switch {
	case len(name) > maxNameBytes:
		p["sender_name"] = "too_long"
	case hasControl(name) || !utf8.ValidString(name):
		p["sender_name"] = "invalid"
	default:
		out.SenderName = name
	}
}

// plainAddress reports whether s is exactly one mailbox without a display
// name, a list or a group.
func plainAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	if err != nil {
		return false
	}

	return a.Name == "" && a.Address == s && !strings.ContainsAny(s, "<>,;\"") && strings.Count(s, "@") == 1
}

func validateFolders(p problems, in SettingsInput, out *storage.MailboxSettings) {
	folder := strings.TrimSpace(in.Folder)
	if folder == "" {
		folder = defaultFolder
	}
	checkFolder := func(key, v string) bool {
		if len(v) > maxFolderBytes || hasControl(v) || !utf8.ValidString(v) {
			p[key] = "invalid"

			return false
		}

		return true
	}
	checkFolder("folder", folder)
	out.Folder = folder

	actions := []storage.ProcessedMailAction{
		storage.ProcessedMailMove, storage.ProcessedMailDelete, storage.ProcessedMailMarkRead, storage.ProcessedMailLeave,
	}
	action := in.Action
	if in.IMAP == nil {
		// Nothing is received, so no mail is ever processed. The column is
		// not null, and "leave" is the value that changes nothing. Setting an
		// IMAP server later demands an explicit action again.
		action = storage.ProcessedMailLeave
		if in.Action != "" || in.ProcessedFolder != "" || in.FailedFolder != "" {
			p["action"] = "mismatch"
		}
	}
	switch {
	case in.IMAP == nil:
	case action == "":
		p["action"] = "required"
	case !slices.Contains(actions, action):
		p["action"] = "invalid"
	}
	out.Action = action

	processed := strings.TrimSpace(in.ProcessedFolder)
	failed := strings.TrimSpace(in.FailedFolder)
	if in.IMAP == nil {
		return
	}
	if action == storage.ProcessedMailMove {
		for _, f := range []struct{ key, v string }{{"processed_folder", processed}, {"failed_folder", failed}} {
			switch {
			case f.v == "":
				p[f.key] = "required"
			case !checkFolder(f.key, f.v):
			case strings.EqualFold(f.v, folder):
				p[f.key] = "mismatch"
			}
		}
		if processed != "" && strings.EqualFold(processed, failed) {
			p["failed_folder"] = "mismatch"
		}
		out.ProcessedFolder, out.FailedFolder = processed, failed

		return
	}
	if processed != "" {
		p["processed_folder"] = "mismatch"
	}
	if failed != "" {
		p["failed_folder"] = "mismatch"
	}
}
