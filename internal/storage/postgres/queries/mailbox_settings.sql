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
-- The keep and drop rule is resolved in the VALUES list, not in the
-- DO UPDATE clause. Postgres checks the CHECK constraints on the proposed
-- row before it looks for a conflict, so a proposed row with a host and a
-- NULL password would fail even though the update would have kept the
-- stored password. A first save without a password still fails the group
-- CHECK, because no stored value exists to keep.
--
-- name: PutMailboxSettings :exec
INSERT INTO mailbox_settings (
    tenant_id,
    imap_host, imap_port, imap_tls_mode, imap_username, imap_password_sealed,
    smtp_host, smtp_port, smtp_tls_mode, smtp_username, smtp_password_sealed,
    sender_address, sender_name, folder, processed_folder, failed_folder, processed_action
)
VALUES (
    sqlc.arg('tenant_id')::uuid,
    sqlc.narg('imap_host')::text, sqlc.narg('imap_port')::integer, sqlc.narg('imap_tls_mode')::text,
    sqlc.narg('imap_username')::text,
    CASE
        WHEN sqlc.narg('imap_host')::text IS NULL THEN NULL
        ELSE COALESCE(
            sqlc.narg('imap_password_sealed')::bytea,
            (SELECT s.imap_password_sealed FROM mailbox_settings AS s WHERE s.tenant_id = sqlc.arg('tenant_id')::uuid)
        )
    END,
    sqlc.narg('smtp_host')::text, sqlc.narg('smtp_port')::integer, sqlc.narg('smtp_tls_mode')::text,
    sqlc.narg('smtp_username')::text,
    CASE
        WHEN sqlc.narg('smtp_host')::text IS NULL THEN NULL
        ELSE COALESCE(
            sqlc.narg('smtp_password_sealed')::bytea,
            (SELECT s.smtp_password_sealed FROM mailbox_settings AS s WHERE s.tenant_id = sqlc.arg('tenant_id')::uuid)
        )
    END,
    sqlc.narg('sender_address')::text, sqlc.narg('sender_name')::text, sqlc.arg('folder')::text,
    sqlc.narg('processed_folder')::text, sqlc.narg('failed_folder')::text, sqlc.arg('processed_action')::text
)
ON CONFLICT (tenant_id) DO UPDATE
SET imap_host = EXCLUDED.imap_host,
    imap_port = EXCLUDED.imap_port,
    imap_tls_mode = EXCLUDED.imap_tls_mode,
    imap_username = EXCLUDED.imap_username,
    imap_password_sealed = EXCLUDED.imap_password_sealed,
    smtp_host = EXCLUDED.smtp_host,
    smtp_port = EXCLUDED.smtp_port,
    smtp_tls_mode = EXCLUDED.smtp_tls_mode,
    smtp_username = EXCLUDED.smtp_username,
    smtp_password_sealed = EXCLUDED.smtp_password_sealed,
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
