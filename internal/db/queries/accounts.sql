-- SPDX-License-Identifier: Elastic-2.0

-- name: GetUser :one
SELECT id, email, name FROM users WHERE id = $1;

-- name: EnsureUser :exec
-- The account and the person of the records share their id.
INSERT INTO users (id, email, name) VALUES ($1, $2, '')
ON CONFLICT (id) DO UPDATE SET email = excluded.email, updated_at = now() WHERE users.email <> excluded.email;

-- name: LockUser :one
-- NO KEY UPDATE lets rows that reference the person be inserted meanwhile.
SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE;

-- name: AccountIsActive :one
SELECT EXISTS (SELECT FROM accounts_go.accounts WHERE id = $1 AND deleted_at IS NULL);

-- name: LockAccountOfIdentity :one
SELECT a.id, a.email_key FROM accounts_go.accounts a
JOIN accounts_go.oidc_identities i ON i.account_id = a.id
WHERE i.issuer = $1 AND i.subject = $2 AND a.deleted_at IS NULL
FOR UPDATE OF a;

-- name: OtherAccountOfAddress :one
SELECT id FROM accounts_go.accounts WHERE email_key = $1 AND id <> $2 AND deleted_at IS NULL;

-- name: ChangeAccountEmail :exec
UPDATE accounts_go.accounts SET email = $2, email_key = $3, email_verified_at = NULL, updated_at = sqlc.arg(now)
WHERE id = $1;

-- name: ChangeUserEmail :exec
UPDATE users SET email = $2, updated_at = now() WHERE id = $1;

-- name: LockSoleOwnerships :many
-- The businesses that would have no owner without this person. Every business of the person stays
-- locked until the transaction ends.
SELECT business_id::uuid AS business_id FROM solobill_lock_sole_ownerships(sqlc.arg(user_id)::uuid);

-- name: DeleteAccountMailTokens :exec
DELETE FROM accounts_go.account_mail_tokens WHERE account_id = $1;

-- name: EmailConfirmed :one
SELECT (email_verified_at IS NOT NULL)::boolean AS verified FROM accounts_go.accounts WHERE id = $1;

-- name: DeletionImpact :many
SELECT business_id::uuid AS business_id, name::text AS name, effect::text AS effect
FROM solobill_deletion_impact(sqlc.arg(user_id)::uuid)
WHERE business_id > sqlc.arg(after)::uuid
ORDER BY business_id
LIMIT sqlc.arg(max_rows);

-- name: SaveDeletionConfirmation :exec
INSERT INTO account_deletion_confirmations (id, user_id, business_ids) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET business_ids = excluded.business_ids, updated_at = now();

-- name: ConfirmedBusinesses :one
SELECT business_ids FROM account_deletion_confirmations WHERE user_id = $1;

-- name: RemoveDeletionConfirmation :exec
DELETE FROM account_deletion_confirmations WHERE user_id = $1;

-- name: ExpireDeletionConfirmations :exec
DELETE FROM account_deletion_confirmations c WHERE c.updated_at < sqlc.arg(cutoff)
AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = c.user_id);

-- name: HasWorkingOwner :one
SELECT EXISTS (SELECT FROM memberships m WHERE m.business_id = $1 AND m.role = 'owner' AND m.removed_at IS NULL
AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = m.user_id));

-- name: UserBankConsents :many
SELECT DISTINCT business_id::uuid AS business_id FROM solobill_user_bank_consents(sqlc.arg(user_id)::uuid)
WHERE business_id > sqlc.arg(after)::uuid
ORDER BY business_id
LIMIT sqlc.arg(max_rows);

-- name: DeleteBusiness :one
SELECT solobill_delete_business(sqlc.arg(business_id)::uuid, sqlc.arg(user_id)::uuid)::boolean AS deleted;

-- name: CountBusinessFiles :one
SELECT count(*) FROM files WHERE business_id = $1;

-- name: AnonymizeUser :exec
UPDATE users SET email = '', name = '', updated_at = now() WHERE id = $1 AND (email <> '' OR name <> '');

-- name: DeleteUserIdentities :exec
DELETE FROM user_identities WHERE user_id = $1;

-- name: DeleteUserSessions :exec
DELETE FROM web_sessions WHERE user_id = $1;

-- name: DeleteUserPushSubscriptions :exec
DELETE FROM push_subscriptions WHERE user_id = $1;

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

-- name: CountUnimportedUsers :one
-- A person has an account, or had one that was deleted. Anyone else waits for the import.
SELECT count(*) FROM users u
WHERE NOT EXISTS (SELECT FROM accounts_go.accounts a WHERE a.id = u.id)
    AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = u.id);

-- name: LockLegacyAccounts :exec
LOCK TABLE users, user_identities, web_sessions, login_attempts, accounts_go.accounts, accounts_go.oidc_identities
    IN SHARE ROW EXCLUSIVE MODE;

-- name: UnimportedUsers :many
SELECT u.id, u.email,
    (SELECT count(*) FROM user_identities i WHERE i.user_id = u.id) AS identities
FROM users u
WHERE NOT EXISTS (SELECT FROM accounts_go.accounts a WHERE a.id = u.id)
    AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = u.id)
ORDER BY u.id; -- Every row: the import takes all people or none.

-- name: TakenEmailKeys :many
SELECT email_key FROM accounts_go.accounts WHERE email_key = ANY(sqlc.arg(email_keys)::text[]) ORDER BY email_key;

-- name: TakenIdentities :many
SELECT i.user_id FROM user_identities i
JOIN accounts_go.oidc_identities o ON o.issuer = i.issuer AND o.subject = i.subject
WHERE i.user_id = ANY(sqlc.arg(user_ids)::uuid[]) ORDER BY i.user_id;

-- name: ImportAccounts :execrows
INSERT INTO accounts_go.accounts (id, email, email_key, password_hash, email_verified_at, created_at, updated_at)
SELECT u.id, u.email, k.email_key, NULL, NULL, u.created_at, u.updated_at
FROM users u
JOIN (SELECT unnest(sqlc.arg(user_ids)::uuid[]) AS id, unnest(sqlc.arg(email_keys)::text[]) AS email_key) k ON k.id = u.id;

-- name: ImportIdentities :execrows
INSERT INTO accounts_go.oidc_identities (issuer, subject, account_id, created_at)
SELECT issuer, subject, user_id, created_at FROM user_identities WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: CountImportDifferences :one
-- Compares both ways: what is missing or different among the accounts, and what they have too much.
SELECT (
    (SELECT count(*) FROM users u
        LEFT JOIN accounts_go.accounts a ON a.id = u.id AND a.email = u.email AND a.password_hash IS NULL
            AND a.email_verified_at IS NULL AND a.deleted_at IS NULL AND a.created_at = u.created_at AND a.updated_at = u.updated_at
        WHERE u.id = ANY(sqlc.arg(user_ids)::uuid[]) AND a.id IS NULL)
    + (SELECT count(*) FROM user_identities i
        LEFT JOIN accounts_go.oidc_identities o ON o.issuer = i.issuer AND o.subject = i.subject
            AND o.account_id = i.user_id AND o.created_at = i.created_at
        WHERE i.user_id = ANY(sqlc.arg(user_ids)::uuid[]) AND o.account_id IS NULL)
    + (SELECT count(*) FROM accounts_go.oidc_identities o
        LEFT JOIN user_identities i ON i.issuer = o.issuer AND i.subject = o.subject AND i.user_id = o.account_id
        WHERE o.account_id = ANY(sqlc.arg(user_ids)::uuid[]) AND i.id IS NULL)
)::bigint AS differences;

-- name: ProviderChallenge :one
-- accounts-go 0.4 binds a provider challenge to the issuer, subject and time of linking.
-- Only the address current at the start of this challenge can take an invitation.
SELECT EXISTS (
    SELECT FROM accounts_go.totp_challenges c
    JOIN accounts_go.totp_enrollments e ON e.id = c.enrollment_id
    JOIN accounts_go.accounts a ON a.id = e.account_id
    JOIN accounts_go.oidc_identities i ON i.account_id = a.id
    WHERE c.challenge_hash = $1 AND a.id = $2 AND a.email = $3
      AND a.updated_at <= c.created_at
      AND c.password_digest = sha256(
          convert_to('oidc', 'UTF8') || decode('00', 'hex') ||
          convert_to(i.issuer, 'UTF8') || decode('00', 'hex') ||
          convert_to(i.subject, 'UTF8') || decode('00', 'hex') ||
          convert_to(rtrim(rtrim(to_char(i.created_at AT TIME ZONE 'UTC',
              'YYYY-MM-DD"T"HH24:MI:SS.US'), '0'), '.') || 'Z', 'UTF8')
      )
);

-- name: ActiveKeyScope :one
SELECT scope FROM accounts_go.api_keys WHERE account_id = $1 AND id = $2 AND revoked_at IS NULL;
