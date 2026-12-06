// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ostendorf-cloud/solobill/internal/storage"
	"github.com/ostendorf-cloud/solobill/internal/storage/postgres/sqlcgen"
)

// mailboxRepository satisfies storage.MailboxRepository. Every method
// requires a context storage.TenantScope.WithTenant produced; see
// txFromContext.
type mailboxRepository struct{}

// Get implements storage.MailboxRepository.
func (r *mailboxRepository) Get(ctx context.Context) (storage.MailboxSettings, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return storage.MailboxSettings{}, err
	}

	row, err := sqlcgen.New(tx).GetMailboxSettings(ctx)
	if err != nil {
		return storage.MailboxSettings{}, mapReadError(err)
	}

	return storage.MailboxSettings{
		TenantID:        row.TenantID,
		IMAP:            mailServerFromRow(row.ImapHost, row.ImapPort, row.ImapTlsMode, row.ImapUsername, row.ImapPasswordSet),
		SMTP:            mailServerFromRow(row.SmtpHost, row.SmtpPort, row.SmtpTlsMode, row.SmtpUsername, row.SmtpPasswordSet),
		SenderAddress:   row.SenderAddress.String,
		SenderName:      row.SenderName.String,
		Folder:          row.Folder,
		ProcessedFolder: row.ProcessedFolder.String,
		FailedFolder:    row.FailedFolder.String,
		Action:          storage.ProcessedMailAction(row.ProcessedAction),
		CreatedAt:       timeFromTimestamptz(row.CreatedAt),
		UpdatedAt:       timeFromTimestamptz(row.UpdatedAt),
	}, nil
}

// GetSealedPasswords implements storage.MailboxRepository.
func (r *mailboxRepository) GetSealedPasswords(ctx context.Context) (storage.MailboxPasswords, error) {
	tx, err := txFromContext(ctx)
	if err != nil {
		return storage.MailboxPasswords{}, err
	}

	row, err := sqlcgen.New(tx).GetMailboxSealedPasswords(ctx)
	if err != nil {
		return storage.MailboxPasswords{}, mapReadError(err)
	}

	return storage.MailboxPasswords{IMAP: row.ImapPasswordSealed, SMTP: row.SmtpPasswordSealed}, nil
}

// Put implements storage.MailboxRepository.
func (r *mailboxRepository) Put(ctx context.Context, settings storage.MailboxSettings, passwords storage.MailboxPasswords) error {
	tx, err := txFromContext(ctx)
	if err != nil {
		return err
	}

	params := sqlcgen.PutMailboxSettingsParams{
		TenantID:           settings.TenantID,
		ImapPasswordSealed: passwords.IMAP,
		SmtpPasswordSealed: passwords.SMTP,
		SenderAddress:      emptyToNullText(settings.SenderAddress),
		SenderName:         emptyToNullText(settings.SenderName),
		Folder:             settings.Folder,
		ProcessedFolder:    emptyToNullText(settings.ProcessedFolder),
		FailedFolder:       emptyToNullText(settings.FailedFolder),
		ProcessedAction:    string(settings.Action),
	}
	if s := settings.IMAP; s != nil {
		params.ImapHost = pgtype.Text{String: s.Host, Valid: true}
		params.ImapPort = pgtype.Int4{Int32: int32(s.Port), Valid: true} //nolint:gosec // bounded by the table's port CHECK
		params.ImapTlsMode = pgtype.Text{String: string(s.TLSMode), Valid: true}
		params.ImapUsername = pgtype.Text{String: s.Username, Valid: true}
	}
	if s := settings.SMTP; s != nil {
		params.SmtpHost = pgtype.Text{String: s.Host, Valid: true}
		params.SmtpPort = pgtype.Int4{Int32: int32(s.Port), Valid: true} //nolint:gosec // bounded by the table's port CHECK
		params.SmtpTlsMode = pgtype.Text{String: string(s.TLSMode), Valid: true}
		params.SmtpUsername = pgtype.Text{String: s.Username, Valid: true}
	}

	return mapWriteError(sqlcgen.New(tx).PutMailboxSettings(ctx, params))
}

// Delete implements storage.MailboxRepository.
func (r *mailboxRepository) Delete(ctx context.Context) error {
	tx, err := txFromContext(ctx)
	if err != nil {
		return err
	}

	n, err := sqlcgen.New(tx).DeleteMailboxSettings(ctx)
	if err != nil {
		return mapReadError(err)
	}
	if n == 0 {
		return storage.ErrNotFound
	}

	return nil
}

// mailServerFromRow builds one server of a read, or nil when the group is
// not set. The table's group CHECK means the host decides for all fields.
func mailServerFromRow(host pgtype.Text, port pgtype.Int4, mode, username pgtype.Text, passwordSet bool) *storage.MailServer {
	if !host.Valid {
		return nil
	}

	return &storage.MailServer{
		Host:        host.String,
		Port:        int(port.Int32),
		TLSMode:     storage.MailTLSMode(mode.String),
		Username:    username.String,
		PasswordSet: passwordSet,
	}
}
