-- SPDX-License-Identifier: Elastic-2.0

-- name: DeleteExpiredLoginAttempts :exec
DELETE FROM login_attempts WHERE expires_at < sqlc.arg(now);

-- name: InsertLoginAttempt :exec
INSERT INTO login_attempts (id, state_hash, nonce_hash, cookie_hash, locale, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: TakeLoginAttempt :one
DELETE FROM login_attempts WHERE state_hash = $1
RETURNING nonce_hash, cookie_hash, locale, expires_at;

-- name: FindIdentity :one
SELECT user_id FROM user_identities WHERE issuer = $1 AND subject = $2;

-- name: InsertUser :exec
INSERT INTO users (id, email, name) VALUES ($1, $2, $3);

-- name: UpdateUser :exec
UPDATE users SET email = $2, name = $3, updated_at = now() WHERE id = $1;

-- name: InsertIdentity :exec
INSERT INTO user_identities (id, user_id, issuer, subject) VALUES ($1, $2, $3, $4);

-- name: DeleteExpiredSessions :exec
DELETE FROM web_sessions WHERE expires_at < sqlc.arg(now);

-- name: InsertSession :exec
INSERT INTO web_sessions (id, token_hash, user_id, expires_at) VALUES ($1, $2, $3, $4);

-- name: GetSession :one
SELECT s.id, s.user_id, s.expires_at, u.email, u.name
FROM web_sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1;

-- name: DeleteSession :exec
DELETE FROM web_sessions WHERE id = $1;

-- name: UserBusinesses :many
SELECT business_id::uuid AS business_id, role::text AS role FROM solobill_user_businesses(sqlc.arg(user_id)::uuid)
WHERE business_id > sqlc.arg(after)::uuid
ORDER BY business_id
LIMIT sqlc.arg(max_rows);

-- name: CountUserBusinesses :one
SELECT count(*) FROM solobill_user_businesses(sqlc.arg(user_id)::uuid);

-- name: OpenInvitations :many
SELECT business_id::uuid AS business_id, invitation_id::uuid AS invitation_id, role::text AS role
FROM solobill_open_invitations(sqlc.arg(email)::text)
ORDER BY business_id
LIMIT 100;
