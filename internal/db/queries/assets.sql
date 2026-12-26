-- SPDX-License-Identifier: Elastic-2.0

-- name: CountAssets :one
SELECT count(*) FROM assets WHERE business_id = $1;

-- name: InsertAsset :exec
INSERT INTO assets (id, business_id, name, asset_group, method, acquired_on, useful_life_months, gross_cents, vat_cents,
    cost_cents, booking_id, booking_position, opening_year, opening_value_cents, created_by)
VALUES ($1, $2, $3, $4, $5, $6, sqlc.arg(useful_life_months), $7, $8, $9, sqlc.arg(booking_id),
    sqlc.arg(booking_position), sqlc.arg(opening_year), sqlc.arg(opening_value_cents), $10);

-- name: GetAsset :one
-- The entry with its reversal and its disposal that counts: one that is neither a reversal nor reversed.
SELECT a.id, a.name, a.asset_group, a.method, a.acquired_on, a.useful_life_months, a.gross_cents, a.vat_cents,
    a.cost_cents, a.booking_id, a.booking_position, a.opening_year, a.opening_value_cents, a.created_at,
    (r.id IS NOT NULL)::boolean AS reversed,
    d.id AS disposal_id, d.kind AS disposal_kind, d.disposed_on, d.value_cents AS disposal_value_cents
FROM assets a
LEFT JOIN asset_reversals r ON r.business_id = a.business_id AND r.asset_id = a.id
LEFT JOIN asset_disposals d ON d.business_id = a.business_id AND d.asset_id = a.id AND d.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM asset_disposals x WHERE x.business_id = d.business_id AND x.reverses_id = d.id)
WHERE a.business_id = $1 AND a.id = $2;

-- name: ListAssets :many
SELECT a.id, a.name, a.asset_group, a.method, a.acquired_on, a.useful_life_months, a.gross_cents, a.vat_cents,
    a.cost_cents, a.booking_id, a.booking_position, a.opening_year, a.opening_value_cents, a.created_at,
    (r.id IS NOT NULL)::boolean AS reversed,
    d.id AS disposal_id, d.kind AS disposal_kind, d.disposed_on, d.value_cents AS disposal_value_cents
FROM assets a
LEFT JOIN asset_reversals r ON r.business_id = a.business_id AND r.asset_id = a.id
LEFT JOIN asset_disposals d ON d.business_id = a.business_id AND d.asset_id = a.id AND d.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM asset_disposals x WHERE x.business_id = d.business_id AND x.reverses_id = d.id)
WHERE a.business_id = $1 AND a.id < sqlc.arg(before)::uuid
ORDER BY a.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListCountingAssets :many
-- Every entry that is not reversed, for the figures of a year and the pools.
SELECT a.id, a.name, a.asset_group, a.method, a.acquired_on, a.useful_life_months, a.gross_cents, a.vat_cents,
    a.cost_cents, a.booking_id, a.booking_position, a.opening_year, a.opening_value_cents, a.created_at,
    false::boolean AS reversed,
    d.id AS disposal_id, d.kind AS disposal_kind, d.disposed_on, d.value_cents AS disposal_value_cents
FROM assets a
LEFT JOIN asset_disposals d ON d.business_id = a.business_id AND d.asset_id = a.id AND d.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM asset_disposals x WHERE x.business_id = d.business_id AND x.reverses_id = d.id)
WHERE a.business_id = $1
    AND NOT EXISTS (SELECT 1 FROM asset_reversals r WHERE r.business_id = a.business_id AND r.asset_id = a.id)
ORDER BY a.id
LIMIT 5000;

-- name: InsertAssetReversal :exec
INSERT INTO asset_reversals (id, business_id, asset_id, created_by) VALUES ($1, $2, $3, $4);

-- name: InsertAssetDisposal :exec
INSERT INTO asset_disposals (id, business_id, asset_id, kind, disposed_on, value_cents, reverses_id, created_by)
VALUES ($1, $2, $3, $4, $5, sqlc.arg(value_cents), sqlc.arg(reverses_id), $6);

-- name: GetPurchaseLine :one
-- One line of an expense with what its entries use of it.
SELECT l.category, l.vat_rate_permyriad, l.vat_cents, l.gross_cents, b.reverses_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed,
    u.used_gross_cents, u.used_vat_cents
FROM booking_lines l
JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
CROSS JOIN LATERAL (
    SELECT COALESCE(sum(a.gross_cents), 0)::bigint AS used_gross_cents, COALESCE(sum(a.vat_cents), 0)::bigint AS used_vat_cents
    FROM assets a
    WHERE a.business_id = l.business_id AND a.booking_id = l.booking_id AND a.booking_position = l.position
        AND NOT EXISTS (SELECT 1 FROM asset_reversals v WHERE v.business_id = a.business_id AND v.asset_id = a.id)
) u
WHERE l.business_id = $1 AND l.booking_id = $2 AND l.position = $3;

-- name: ListAssetPurchases :many
-- The lines of purchases that entries do not cover, the newest first.
SELECT l.id, l.booking_id, l.position, l.vat_rate_permyriad, l.vat_cents, l.gross_cents, b.payment_date, b.description,
    u.used_gross_cents, u.used_vat_cents
FROM booking_lines l
JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
CROSS JOIN LATERAL (
    SELECT COALESCE(sum(a.gross_cents), 0)::bigint AS used_gross_cents, COALESCE(sum(a.vat_cents), 0)::bigint AS used_vat_cents
    FROM assets a
    WHERE a.business_id = l.business_id AND a.booking_id = l.booking_id AND a.booking_position = l.position
        AND NOT EXISTS (SELECT 1 FROM asset_reversals v WHERE v.business_id = a.business_id AND v.asset_id = a.id)
) u
WHERE l.business_id = $1 AND l.category = 'asset_purchase' AND b.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND u.used_gross_cents < -l.gross_cents
    AND (sqlc.narg(booking_id)::uuid IS NULL OR l.booking_id = sqlc.narg(booking_id)::uuid)
    AND l.id < sqlc.arg(before)::uuid
ORDER BY l.id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountAssetsOfBooking :one
SELECT count(*) FROM assets a
WHERE a.business_id = $1 AND a.booking_id = sqlc.arg(booking_id)::uuid
    AND NOT EXISTS (SELECT 1 FROM asset_reversals v WHERE v.business_id = a.business_id AND v.asset_id = a.id);

-- name: HasPoolMix :one
-- Whether an entry of the method that is not reversed was bought in the year and costs above the
-- limit without VAT.
SELECT EXISTS (
    SELECT 1 FROM assets a
    WHERE a.business_id = $1 AND a.method = $2
        AND a.acquired_on BETWEEN sqlc.arg(first_day)::date AND sqlc.arg(last_day)::date
        AND a.gross_cents - a.vat_cents > sqlc.arg(above_net)::bigint
        AND NOT EXISTS (SELECT 1 FROM asset_reversals v WHERE v.business_id = a.business_id AND v.asset_id = a.id)
);
