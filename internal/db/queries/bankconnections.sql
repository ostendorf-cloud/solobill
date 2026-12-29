-- SPDX-License-Identifier: Elastic-2.0

-- name: GetBankApplication :one
SELECT id, application_id, private_key, key_id, created_at FROM bank_applications WHERE business_id = $1;

-- name: InsertBankApplication :one
INSERT INTO bank_applications (id, business_id, application_id, private_key, key_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING created_at;

-- name: DeleteBankApplication :execrows
DELETE FROM bank_applications WHERE business_id = $1;

-- name: CountBankConnections :one
SELECT count(*) FROM bank_connections WHERE business_id = $1 AND deleted_at IS NULL;

-- name: InsertBankConnection :exec
INSERT INTO bank_connections (id, business_id, bank_application_id, bank_name, bank_country, psu_type)
VALUES ($1, $2, sqlc.arg(bank_application_id), $3, $4, $5);

-- name: ListBankConnections :many
SELECT c.id, c.bank_application_id, c.bank_name, c.bank_country, c.psu_type, c.state, c.session_id, c.key_id,
    c.consent_by, c.consent_expires_at, c.last_synced_at, c.created_at,
    EXISTS (SELECT 1 FROM memberships m WHERE m.business_id = c.business_id AND m.user_id = c.consent_by
        AND m.removed_at IS NULL) AS consent_by_member
FROM bank_connections c
WHERE c.business_id = $1 AND c.deleted_at IS NULL AND (sqlc.narg(only_id)::uuid IS NULL OR c.id = sqlc.narg(only_id)::uuid)
ORDER BY c.id
LIMIT 100;

-- name: SetBankAuthState :exec
UPDATE bank_connections SET auth_state_hash = sqlc.arg(auth_state_hash), auth_state_user_id = sqlc.arg(auth_state_user_id),
    auth_state_expires_at = sqlc.arg(auth_state_expires_at), updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: TakeBankAuthState :one
-- A state works once, and only for the person who started the consent.
WITH found AS (
    SELECT c.id, c.auth_state_expires_at FROM bank_connections c
    WHERE c.business_id = $1 AND c.auth_state_hash = sqlc.arg(auth_state_hash)
        AND c.auth_state_user_id = sqlc.arg(auth_state_user_id)::uuid AND c.deleted_at IS NULL
    FOR UPDATE
)
UPDATE bank_connections b SET auth_state_hash = NULL, auth_state_user_id = NULL, auth_state_expires_at = NULL,
    updated_at = now()
FROM found
WHERE b.id = found.id
RETURNING b.id, found.auth_state_expires_at;

-- name: ActivateBankConnection :exec
UPDATE bank_connections SET state = 'active', session_id = sqlc.arg(session_id), key_id = sqlc.arg(key_id),
    consent_by = sqlc.arg(consent_by), consent_expires_at = sqlc.arg(consent_expires_at),
    consent_ending_notified_at = NULL, consent_ended_notified_at = NULL, updated_at = now()
WHERE business_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: SetBankConnectionState :exec
UPDATE bank_connections SET state = $3, updated_at = now() WHERE business_id = $1 AND id = $2;

-- name: SetBankConnectionSynced :exec
-- A sync also runs again when the person of the consent left and came back, so a later end of the
-- consent is announced again.
UPDATE bank_connections SET last_synced_at = sqlc.arg(last_synced_at), consent_ended_notified_at = NULL,
    sync_failing_notified_at = NULL, updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: RemoveBankConnection :exec
UPDATE bank_connections SET state = 'revoked', session_id = NULL, key_id = NULL, auth_state_hash = NULL,
    auth_state_user_id = NULL, auth_state_expires_at = NULL, deleted_at = now(), updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: ListBankConnectionAccounts :many
SELECT a.id, a.bank_connection_id, a.provider_uid, a.identification_hash, a.iban, a.name, a.currency, a.money_account_id,
    a.synced_until, (m.archived_at IS NOT NULL)::boolean AS money_account_archived
FROM bank_connection_accounts a
LEFT JOIN money_accounts m ON m.business_id = a.business_id AND m.id = a.money_account_id
WHERE a.business_id = $1 AND (sqlc.narg(bank_connection_id)::uuid IS NULL OR a.bank_connection_id = sqlc.narg(bank_connection_id)::uuid)
ORDER BY a.bank_connection_id, a.id
LIMIT 2000;

-- name: InsertBankConnectionAccount :exec
INSERT INTO bank_connection_accounts (id, business_id, bank_connection_id, provider_uid, identification_hash, iban, name, currency)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpdateBankConnectionAccount :exec
-- An account that is no longer in euros is read no more.
UPDATE bank_connection_accounts SET provider_uid = sqlc.arg(provider_uid), identification_hash = sqlc.arg(identification_hash),
    iban = sqlc.arg(iban), name = sqlc.arg(name), currency = sqlc.arg(currency),
    money_account_id = CASE WHEN sqlc.arg(currency) = 'EUR' THEN money_account_id END, updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: AssignBankConnectionAccount :exec
-- Another money account is read from the start again.
UPDATE bank_connection_accounts SET money_account_id = sqlc.narg(money_account_id), synced_until = NULL, updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: SetBankConnectionAccountSynced :exec
UPDATE bank_connection_accounts SET synced_until = sqlc.arg(synced_until), updated_at = now() WHERE business_id = $1 AND id = $2;

-- name: DeleteBankConnectionAccounts :exec
-- The accounts of a connection that are not kept.
DELETE FROM bank_connection_accounts
WHERE business_id = $1 AND bank_connection_id = $2 AND NOT (id = ANY(sqlc.arg(kept)::uuid[]));

-- name: InsertBankSyncRun :execrows
INSERT INTO bank_sync_runs (id, business_id, bank_connection_id, scheduled)
VALUES ($1, $2, $3, $4)
ON CONFLICT (bank_connection_id) WHERE state IN ('queued', 'running') DO NOTHING;

-- name: ListRecentBankSyncRuns :many
SELECT created_at, scheduled, state, error_code, finished_at FROM bank_sync_runs
WHERE business_id = $1 AND bank_connection_id = $2
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListLatestBankSyncRuns :many
SELECT DISTINCT ON (bank_connection_id) bank_connection_id, state, error_code, added_count, created_at, finished_at
FROM bank_sync_runs
WHERE business_id = $1
ORDER BY bank_connection_id, created_at DESC, id DESC
LIMIT 1000;

-- name: ClaimBankSync :one
SELECT id::uuid AS id, business_id::uuid AS business_id FROM solobill_claim_bank_sync(sqlc.arg(lease_seconds)::integer);

-- name: ListIdleBankConnections :many
SELECT id::uuid AS id, business_id::uuid AS business_id FROM solobill_idle_bank_connections(sqlc.arg(idle_seconds)::integer)
LIMIT 100;

-- name: GetRunningBankSync :one
SELECT bank_connection_id FROM bank_sync_runs WHERE business_id = $1 AND id = $2 AND state = 'running';

-- name: ExtendBankSyncLease :execrows
UPDATE bank_sync_runs SET lease_expires_at = sqlc.arg(lease_expires_at), added_count = added_count + sqlc.arg(added),
    updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'running';

-- name: FinishBankSync :execrows
-- Only a sync that still runs has a result to store.
UPDATE bank_sync_runs SET state = $3, error_code = sqlc.narg(error_code), lease_expires_at = NULL, finished_at = now(),
    updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'running';

-- name: EndRunningBankSync :execrows
-- The session the sync reads with is replaced or removed, so it writes nothing more.
UPDATE bank_sync_runs SET state = 'failed', error_code = sqlc.arg(error_code), lease_expires_at = NULL, finished_at = now(),
    updated_at = now()
WHERE business_id = $1 AND bank_connection_id = $2 AND state = 'running';

-- name: ClearBankAuthorization :exec
UPDATE bank_connections SET auth_state_hash = NULL, auth_state_user_id = NULL, auth_state_expires_at = NULL, updated_at = now()
WHERE business_id = $1 AND id = $2 AND auth_state_user_id = $3;

-- name: RevokeBankConsent :execrows
UPDATE bank_connections SET state = 'revoked', session_id = NULL, key_id = NULL, updated_at = now()
WHERE business_id = $1 AND id = $2 AND consent_by = $3 AND session_id = $4 AND deleted_at IS NULL;

-- name: EndQueuedBankSync :exec
UPDATE bank_sync_runs SET state = 'failed', error_code = $3, finished_at = now(), updated_at = now()
WHERE business_id = $1 AND bank_connection_id = $2 AND state = 'queued';
