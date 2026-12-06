// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"time"

	"github.com/google/uuid"
)

// MailTLSMode is how a connection to a mail server is secured. There is no
// value for a plain text connection: TLS is required.
type MailTLSMode string

const (
	// MailTLSModeImplicit starts TLS before any protocol byte (IMAPS on
	// port 993, SMTPS on port 465).
	MailTLSModeImplicit MailTLSMode = "tls"
	// MailTLSModeStartTLS upgrades a plain connection with STARTTLS before
	// any credential is sent. A server that does not offer it is refused.
	MailTLSModeStartTLS MailTLSMode = "starttls"
)

// ProcessedMailAction is what happens to a mail after solobill processed it.
type ProcessedMailAction string

const (
	// ProcessedMailMove moves the mail to the processed folder, and a failed
	// mail to the failed folder.
	ProcessedMailMove ProcessedMailAction = "move"
	// ProcessedMailDelete deletes a processed mail. A failed mail is never
	// deleted.
	ProcessedMailDelete ProcessedMailAction = "delete"
	// ProcessedMailMarkRead marks the mail as read.
	ProcessedMailMarkRead ProcessedMailAction = "mark_read"
	// ProcessedMailLeave leaves the mail untouched.
	ProcessedMailLeave ProcessedMailAction = "leave"
)

// MailServer is the address and the user of one mail server. The password
// is not part of it: a read reports only PasswordSet, and the sealed value
// comes from MailboxRepository.GetSealedPasswords.
type MailServer struct {
	Host     string
	Port     int
	TLSMode  MailTLSMode
	Username string
	// PasswordSet is true when a password is stored. It is filled by a read
	// and ignored by a write: MailboxPasswords carries what is written.
	PasswordSet bool
}

// MailboxSettings is the one mailbox of a tenant, as stored. The two servers
// are independent and optional: a nil IMAP means nothing is received, a nil
// SMTP means documents go out through the installation's SMTP service.
type MailboxSettings struct {
	TenantID uuid.UUID
	IMAP     *MailServer
	SMTP     *MailServer

	// SenderAddress and SenderName are the From of every mail sent through
	// SMTP. Both are empty while SMTP is nil. SenderName may be empty.
	SenderAddress string
	SenderName    string

	// Folder is the folder solobill reads. ProcessedFolder and FailedFolder
	// are set exactly when Action is ProcessedMailMove.
	Folder          string
	ProcessedFolder string
	FailedFolder    string
	Action          ProcessedMailAction

	CreatedAt time.Time
	UpdatedAt time.Time
}

// MailboxPasswords carries sealed passwords into a write. The values are the
// output of internal/mailbox's Sealer, never a plain password. A nil value
// keeps the stored password of that server.
type MailboxPasswords struct {
	IMAP []byte
	SMTP []byte
}
