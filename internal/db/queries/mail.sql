-- SPDX-License-Identifier: Elastic-2.0

-- name: GetMailSettings :one
SELECT id, business_id, host, port, encryption, username, sender_name, sender, reply_to, bcc, sealed_password, key_id, created_at, updated_at FROM mail_settings WHERE business_id = @business_id;

-- name: SaveMailSettings :one
INSERT INTO mail_settings (id, business_id, host, port, encryption, username, sender_name, sender, reply_to, bcc, sealed_password, key_id)
VALUES (@id, @business_id, @host, @port, @encryption, @username, @sender_name, @sender, @reply_to, @bcc, @sealed_password, @key_id)
ON CONFLICT (business_id) DO UPDATE SET
    host = excluded.host,
    port = excluded.port,
    encryption = excluded.encryption,
    username = excluded.username,
    sender_name = excluded.sender_name,
    sender = excluded.sender,
    reply_to = excluded.reply_to,
    bcc = excluded.bcc,
    sealed_password = excluded.sealed_password,
    key_id = excluded.key_id, updated_at = now()
RETURNING id, business_id, host, port, encryption, username, sender_name, sender, reply_to, bcc, sealed_password, key_id, created_at, updated_at;

-- name: GetMailTemplate :one
SELECT id, business_id, kind, locale, subject, body, created_at, updated_at FROM mail_templates WHERE business_id = @business_id AND kind = @kind AND locale = @locale;

-- name: SaveMailTemplate :one
INSERT INTO mail_templates (id, business_id, kind, locale, subject, body)
VALUES (@id, @business_id, @kind, @locale, @subject, @body)
ON CONFLICT (business_id, kind, locale) DO UPDATE SET
    subject = excluded.subject,
    body = excluded.body, updated_at = now()
RETURNING id, business_id, kind, locale, subject, body, created_at, updated_at;

-- name: GetMailAttempt :one
SELECT id, business_id, document_id, actor_id, recipient, bcc, subject, body, expected_latest_id, confirm_copy, state, failure, deadline, completed_at, created_at, updated_at FROM mail_attempts WHERE business_id = @business_id AND id = @id;

-- name: SaveMailAttempt :one
INSERT INTO mail_attempts (id, business_id, document_id, actor_id, recipient, bcc, subject, body, expected_latest_id, confirm_copy, state, deadline, created_at)
VALUES (@id, @business_id, @document_id, @actor_id, @recipient, @bcc, @subject, @body, sqlc.narg(expected_latest_id), @confirm_copy, @state, @deadline, @created_at)
RETURNING id, business_id, document_id, actor_id, recipient, bcc, subject, body, expected_latest_id, confirm_copy, state, failure, deadline, completed_at, created_at, updated_at;

-- name: LockMail :exec
SELECT pg_advisory_xact_lock(hashtextextended(@resource::text, 0));

-- name: MailDocument :one
SELECT d.frozen_payload, d.frozen_payload_sha256, c.email FROM documents d
JOIN customers c ON c.business_id = d.business_id AND c.id = d.customer_id
WHERE d.business_id = @business_id AND d.id = @id AND d.state = 'issued' AND d.type = ANY(@types::text[]);

-- name: MailHistory :many
SELECT id, business_id, document_id, actor_id, recipient, bcc, subject, body, expected_latest_id, confirm_copy, state, failure, deadline, completed_at, created_at, updated_at FROM mail_attempts
WHERE business_id = @business_id AND document_id = @document_id AND created_at > @cutoff
    AND (created_at, id) < (@before_time::timestamptz, @before_id::uuid)
ORDER BY created_at DESC, id DESC LIMIT @max_rows;

-- name: FinishMail :one
UPDATE mail_attempts SET state = @state, failure = sqlc.narg(failure), completed_at = @finished, updated_at = @finished
WHERE business_id = @business_id AND id = @id AND state = 'sending' RETURNING id, business_id, document_id, actor_id, recipient, bcc, subject, body, expected_latest_id, confirm_copy, state, failure, deadline, completed_at, created_at, updated_at;

-- name: MailCleanupBusinesses :many
SELECT business_id::uuid AS business_id FROM solobill_expired_mail(@after_id::uuid, 100) LIMIT 100;

-- name: DeleteExpiredMail :exec
DELETE FROM mail_attempts WHERE mail_attempts.business_id = @business_id AND id IN (
    SELECT a.id FROM mail_attempts a WHERE a.business_id = @business_id AND a.created_at <= @cutoff
    ORDER BY a.created_at LIMIT 500
);
