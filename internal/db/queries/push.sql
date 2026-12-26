-- SPDX-License-Identifier: Elastic-2.0

-- name: UpsertPushSubscription :one
INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
VALUES (@id, @user_id, @endpoint, @p256dh, @auth, @locale)
ON CONFLICT (user_id, endpoint) DO UPDATE
SET p256dh = excluded.p256dh, auth = excluded.auth, locale = excluded.locale, updated_at = now()
RETURNING id;

-- name: DeleteOldPushSubscriptions :exec
-- Keeps the newest devices of a person.
DELETE FROM push_subscriptions p
WHERE p.user_id = @user_id AND p.id NOT IN (
    SELECT s.id FROM push_subscriptions s WHERE s.user_id = @user_id
    ORDER BY s.updated_at DESC, s.id DESC LIMIT @kept
);

-- name: DeletePushSubscription :execrows
DELETE FROM push_subscriptions WHERE user_id = @user_id AND id = @id;

-- name: ListBusinessesToNotify :many
-- Without a business: which ones have an owner with a device and a connection to report on.
SELECT business_id::uuid AS business_id
FROM solobill_businesses_to_notify(sqlc.arg(after)::uuid, sqlc.arg(max_rows)::integer)
LIMIT 1000;

-- name: ListOwnerDevices :many
-- The devices of the people who own the business now.
SELECT s.id, s.user_id, s.endpoint, s.p256dh, s.auth, s.locale
FROM push_subscriptions s
JOIN memberships m ON m.user_id = s.user_id
WHERE m.business_id = @business_id AND m.role = 'owner' AND m.removed_at IS NULL
ORDER BY s.id
LIMIT 1000;

-- name: ClaimConsentEndingNotices :many
UPDATE bank_connections c SET consent_ending_notified_at = sqlc.arg(now)::timestamptz, updated_at = now()
WHERE c.business_id = @business_id AND c.deleted_at IS NULL AND c.consent_ending_notified_at IS NULL
  AND c.state = 'active'
  AND c.consent_expires_at > sqlc.arg(now)::timestamptz AND c.consent_expires_at <= sqlc.arg(warn_until)::timestamptz
  AND EXISTS (SELECT 1 FROM memberships m WHERE m.business_id = c.business_id AND m.user_id = c.consent_by
      AND m.removed_at IS NULL)
RETURNING c.id;

-- name: ReleaseConsentEndingNotices :exec
UPDATE bank_connections SET consent_ending_notified_at = NULL, updated_at = now()
WHERE business_id = @business_id AND id = ANY(@ids::uuid[]);

-- name: ClaimConsentEndedNotices :many
-- Every consent that needs a renewal. Without the person of the consent as a member nothing is read.
UPDATE bank_connections c SET consent_ended_notified_at = sqlc.arg(now)::timestamptz, updated_at = now()
WHERE c.business_id = @business_id AND c.deleted_at IS NULL AND c.consent_ended_notified_at IS NULL
  AND c.state <> 'pending'
  AND (c.state IN ('expired', 'revoked') OR c.consent_expires_at <= sqlc.arg(now)::timestamptz
    OR NOT EXISTS (SELECT 1 FROM memberships m WHERE m.business_id = c.business_id AND m.user_id = c.consent_by
      AND m.removed_at IS NULL))
RETURNING c.id;

-- name: ReleaseConsentEndedNotices :exec
UPDATE bank_connections SET consent_ended_notified_at = NULL, updated_at = now()
WHERE business_id = @business_id AND id = ANY(@ids::uuid[]);

-- name: ClaimSyncFailingNotices :many
-- A run that a renewal ended says nothing about the bank. While a sync waits or runs, its result is
-- not known yet.
UPDATE bank_connections c SET sync_failing_notified_at = sqlc.arg(now)::timestamptz, updated_at = now()
WHERE c.business_id = @business_id AND c.deleted_at IS NULL AND c.sync_failing_notified_at IS NULL
  AND c.state = 'active'
  AND (c.consent_expires_at IS NULL OR c.consent_expires_at > sqlc.arg(now)::timestamptz)
  AND EXISTS (SELECT 1 FROM memberships m WHERE m.business_id = c.business_id AND m.user_id = c.consent_by
      AND m.removed_at IS NULL)
  AND COALESCE(c.last_synced_at, c.created_at) <= sqlc.arg(no_success_since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM bank_sync_runs a WHERE a.business_id = c.business_id AND a.bank_connection_id = c.id
      AND a.state IN ('queued', 'running'))
  AND 3 = (
    SELECT count(*) FROM (
        SELECT r.state FROM bank_sync_runs r
        WHERE r.business_id = c.business_id AND r.bank_connection_id = c.id AND r.state IN ('succeeded', 'failed')
          AND r.error_code IS DISTINCT FROM sqlc.arg(renewed_code)::text
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 3
    ) latest
    WHERE latest.state = 'failed'
  )
RETURNING c.id;

-- name: ReleaseSyncFailingNotices :exec
UPDATE bank_connections SET sync_failing_notified_at = NULL, updated_at = now()
WHERE business_id = @business_id AND id = ANY(@ids::uuid[]);
