-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertFile :one
INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name,
    lock_mode, retain_until, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING created_at;

-- name: GetFile :one
SELECT id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name, lock_mode, retain_until,
    created_at
FROM files WHERE business_id = $1 AND id = $2;

-- name: ListReceipts :many
-- A receipt is booked while an expense of it is not reversed. booked narrows the list to one of the
-- two, and NULL lists every receipt.
SELECT f.id, f.purpose, f.object_key, f.object_version, f.sha256, f.size_bytes, f.content_type, f.original_name,
    f.lock_mode, f.retain_until, f.created_at, b.booked
FROM files f
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM bookings e
        WHERE e.business_id = f.business_id AND (SELECT cr.receipt_id FROM current_booking_receipts cr WHERE cr.business_id = e.business_id AND cr.id = e.id) = f.id AND e.reverses_id IS NULL
            AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = e.business_id AND r.reverses_id = e.id)
    ) AS booked
) b
WHERE f.business_id = $1 AND f.purpose = 'receipt' AND f.id < sqlc.arg(before)::uuid
    AND (sqlc.narg(booked)::boolean IS NULL OR b.booked = sqlc.narg(booked)::boolean)
ORDER BY f.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ReceiptBooked :one
SELECT EXISTS (
    SELECT 1 FROM bookings e
    WHERE e.business_id = $1 AND (SELECT cr.receipt_id FROM current_booking_receipts cr WHERE cr.business_id = e.business_id AND cr.id = e.id) = sqlc.arg(receipt_id)::uuid AND e.reverses_id IS NULL
        AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = e.business_id AND r.reverses_id = e.id)
);

-- name: ListFilesToVerify :many
SELECT id, object_key, object_version, sha256, size_bytes, lock_mode, retain_until
FROM files
WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: BusinessesWithFiles :many
SELECT business_id::uuid AS business_id FROM solobill_businesses_with_files()
ORDER BY business_id
LIMIT 100000;

-- name: GetLogoByHash :one
-- The logo an issued document names. Two uploads of one image have the same bytes, so any of them
-- does.
SELECT id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name, lock_mode, retain_until,
    created_at
FROM files WHERE business_id = $1 AND sha256 = $2 AND purpose = 'logo'
ORDER BY id DESC
LIMIT 1;
