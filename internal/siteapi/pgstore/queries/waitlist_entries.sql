-- name: GetWaitlistEntry :one
SELECT * FROM waitlist_entries WHERE key = $1;

-- name: LockWaitlistEntry :one
SELECT * FROM waitlist_entries WHERE key = $1 FOR UPDATE;

-- name: InsertWaitlistEntry :exec
INSERT INTO waitlist_entries (
    key, state, address, language, consent_version, created_at,
    confirmed_at, confirm_hash, sends, last_sent_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
);

-- name: UpdateWaitlistEntry :exec
UPDATE waitlist_entries SET
    state = $2,
    address = $3,
    language = $4,
    consent_version = $5,
    created_at = $6,
    confirmed_at = $7,
    confirm_hash = $8,
    sends = $9,
    last_sent_at = $10
WHERE key = $1;

-- name: DeleteWaitlistEntry :exec
DELETE FROM waitlist_entries WHERE key = $1;

-- name: FindWaitlistKeyByConfirmHash :one
SELECT key FROM waitlist_entries WHERE state = 1 AND confirm_hash = $1;

-- name: DeleteUnconfirmedWaitlistEntries :execrows
DELETE FROM waitlist_entries
WHERE (state = 1 AND created_at <= sqlc.arg(created_cutoff)::timestamptz)
   OR (state = 3
       AND created_at <= sqlc.arg(created_cutoff)::timestamptz
       AND (last_sent_at IS NULL OR last_sent_at <= sqlc.arg(last_sent_cutoff)::timestamptz));

-- name: DeleteConfirmedWaitlistEntries :execrows
DELETE FROM waitlist_entries WHERE state = 2 AND confirmed_at <= $1;

-- name: ListConfirmedWaitlistEntries :many
SELECT * FROM waitlist_entries WHERE state = 2 ORDER BY confirmed_at, key;
