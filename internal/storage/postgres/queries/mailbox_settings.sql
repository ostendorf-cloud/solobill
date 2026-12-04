-- Tenant isolation is two layers, as in customers.sql: every query names
-- the tenant from the transaction's app.tenant_id setting in its own
-- WHERE clause, and row level security enforces the same scope below.
-- The tenant is never a parameter a caller chooses, except the INSERT's
-- tenant_id, which row level security's WITH CHECK pins to the same value.
--
-- GetMailboxSettings never returns a sealed password column. It returns
-- only whether each is set, so a settings view cannot leak a password by a
-- forgotten field.

-- name: GetMailboxSettings :one
SELECT tenant_id,
       imap_host, imap_port, imap_tls_mode, imap_username,
       (imap_password_sealed IS NOT NULL)::boolean AS imap_password_set,
       smtp_host, smtp_port, smtp_tls_mode, smtp_username,
       (smtp_password_sealed IS NOT NULL)::boolean AS smtp_password_set,
       sender_address, sender_name, folder, processed_folder, failed_folder, processed_action,
       created_at, updated_at
FROM mailbox_settings
WHERE tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid;

-- GetMailboxSealedPasswords is the only read of the sealed columns. Its
-- caller decrypts them in memory for one connection and never stores or
-- logs the result.
--
-- name: GetMailboxSealedPasswords :one
SELECT imap_password_sealed, smtp_password_sealed
FROM mailbox_settings
WHERE tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid;

-- PutMailboxSettings creates or replaces the settings as a whole. A NULL
-- sealed password keeps the stored one, which is how a save that does not
-- change a password leaves it alone. A group set to NULL as a whole drops
-- its password with it, so the group CHECK still holds.
--
-- name: PutMailboxSettings :exec
INSERT INTO mailbox_settings (
    tenant_id,
    imap_host, imap_port, imap_tls_mode, imap_username, imap_password_sealed,
    smtp_host, smtp_port, smtp_tls_mode, smtp_username, smtp_password_sealed,
    sender_address, sender_name, folder, processed_folder, failed_folder, processed_action
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
ON CONFLICT (tenant_id) DO UPDATE
SET imap_host = EXCLUDED.imap_host,
    imap_port = EXCLUDED.imap_port,
    imap_tls_mode = EXCLUDED.imap_tls_mode,
    imap_username = EXCLUDED.imap_username,
    imap_password_sealed = CASE
        WHEN EXCLUDED.imap_host IS NULL THEN NULL
        ELSE COALESCE(EXCLUDED.imap_password_sealed, mailbox_settings.imap_password_sealed)
    END,
    smtp_host = EXCLUDED.smtp_host,
    smtp_port = EXCLUDED.smtp_port,
    smtp_tls_mode = EXCLUDED.smtp_tls_mode,
    smtp_username = EXCLUDED.smtp_username,
    smtp_password_sealed = CASE
        WHEN EXCLUDED.smtp_host IS NULL THEN NULL
        ELSE COALESCE(EXCLUDED.smtp_password_sealed, mailbox_settings.smtp_password_sealed)
    END,
    sender_address = EXCLUDED.sender_address,
    sender_name = EXCLUDED.sender_name,
    folder = EXCLUDED.folder,
    processed_folder = EXCLUDED.processed_folder,
    failed_folder = EXCLUDED.failed_folder,
    processed_action = EXCLUDED.processed_action,
    updated_at = now();

-- name: DeleteMailboxSettings :execrows
DELETE FROM mailbox_settings
WHERE tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid;
