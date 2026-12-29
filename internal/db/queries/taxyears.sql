-- SPDX-License-Identifier: Elastic-2.0

-- name: SumLinesOfTaxYear :many
-- What is booked in a year, per category, reversals included.
SELECT l.category, sum(l.net_cents)::bigint AS net_cents, sum(l.vat_cents)::bigint AS vat_cents
FROM booking_lines l JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
WHERE l.business_id = $1 AND solobill_tax_year(b.business_id, b.id) = sqlc.arg(tax_year)::integer
GROUP BY l.category
ORDER BY l.category
LIMIT 200;

-- name: ListTaxYearEntries :many
-- The booking lines behind a sum of a year, the newest first. with_vat leaves out lines without tax.
SELECT l.id, l.booking_id, l.category, l.vat_rate_permyriad, l.net_cents, l.vat_cents, b.kind, b.payment_date,
    b.description, b.document_id, b.reverses_id, d.display_number
FROM booking_lines l
JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
LEFT JOIN documents d ON d.business_id = b.business_id AND d.id = b.document_id
WHERE l.business_id = $1 AND solobill_tax_year(b.business_id, b.id) = sqlc.arg(tax_year)::integer
    AND l.category = ANY(sqlc.arg(categories)::text[])
    AND (NOT sqlc.arg(with_vat)::boolean OR l.vat_cents <> 0)
    AND l.id < sqlc.arg(before)::uuid
ORDER BY l.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListTurnOfYearBookings :many
-- The bookings of the two windows around a year that are neither a reversal nor reversed.
SELECT b.id, b.kind, b.payment_date, b.description, b.gross_cents, b.document_id, d.display_number,
    solobill_tax_year(b.business_id, b.id)::integer AS tax_year,
    EXISTS (SELECT 1 FROM tax_year_assignments a WHERE a.business_id = b.business_id AND a.booking_id = b.id) AS reviewed
FROM bookings b
LEFT JOIN documents d ON d.business_id = b.business_id AND d.id = b.document_id
WHERE b.business_id = $1 AND b.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND (b.payment_date BETWEEN sqlc.arg(first_from)::date AND sqlc.arg(first_to)::date
        OR b.payment_date BETWEEN sqlc.arg(second_from)::date AND sqlc.arg(second_to)::date)
    AND b.id < sqlc.arg(before)::uuid
ORDER BY b.id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountUnreviewedTurnOfYear :one
SELECT count(*) FROM bookings b
WHERE b.business_id = $1 AND b.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND (b.payment_date BETWEEN sqlc.arg(first_from)::date AND sqlc.arg(first_to)::date
        OR b.payment_date BETWEEN sqlc.arg(second_from)::date AND sqlc.arg(second_to)::date)
    AND NOT EXISTS (SELECT 1 FROM tax_year_assignments a WHERE a.business_id = b.business_id AND a.booking_id = b.id);

-- name: NextAssignmentRevision :one
SELECT (COALESCE(max(revision), 0) + 1)::integer FROM tax_year_assignments WHERE business_id = $1 AND booking_id = $2;

-- name: InsertTaxYearAssignment :exec
INSERT INTO tax_year_assignments (id, business_id, booking_id, revision, tax_year, created_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListNewestManualAmounts :many
SELECT DISTINCT ON (key) key, amount_cents
FROM manual_amounts WHERE business_id = $1 AND tax_year = $2
ORDER BY key, revision DESC
LIMIT 100;

-- name: NextManualRevision :one
SELECT (COALESCE(max(revision), 0) + 1)::integer FROM manual_amounts WHERE business_id = $1 AND tax_year = $2 AND key = $3;

-- name: InsertManualAmount :one
INSERT INTO manual_amounts (id, business_id, tax_year, key, revision, amount_cents, note, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING created_at;

-- name: ListManualAmounts :many
SELECT m.id, m.key, m.revision, m.amount_cents, m.note, m.created_at, COALESCE(NULLIF(u.name, ''), u.email)::text AS created_by_name
FROM manual_amounts m JOIN users u ON u.id = m.created_by
WHERE m.business_id = $1 AND m.tax_year = $2 AND m.id < sqlc.arg(before)::uuid
ORDER BY m.id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetOpenClosing :one
-- The closing of a year that is not reopened, when the year is closed.
SELECT c.id, c.revision, c.figures, c.figures_sha256, c.asset_schedule, c.asset_schedule_sha256, c.created_at,
    c.filed_statement_id
FROM year_closings c
WHERE c.business_id = $1 AND c.tax_year = $2
    AND NOT EXISTS (SELECT 1 FROM year_reopenings r WHERE r.business_id = c.business_id AND r.closing_id = c.id)
ORDER BY c.revision DESC
LIMIT 1;

-- name: NextClosingRevision :one
SELECT (COALESCE(max(revision), 0) + 1)::integer FROM year_closings WHERE business_id = $1 AND tax_year = $2;

-- name: InsertClosing :exec
INSERT INTO year_closings (id, business_id, tax_year, revision, figures, figures_sha256, asset_schedule, asset_schedule_sha256, note, created_by,
    filed_statement_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, sqlc.arg(filed_statement_id));

-- name: InsertReopening :exec
INSERT INTO year_reopenings (id, business_id, closing_id, reason, created_by) VALUES ($1, $2, $3, $4, $5);

-- name: ListClosings :many
-- The closes of a year with what reopened them, the newest first. With only_id, one of them.
SELECT c.id, c.revision, c.figures, c.figures_sha256, c.asset_schedule, c.asset_schedule_sha256, c.note, c.created_at,
    COALESCE(NULLIF(u.name, ''), u.email)::text AS created_by_name,
    r.reason AS reopen_reason, r.created_at AS reopened_at, COALESCE(NULLIF(ru.name, ''), ru.email, '')::text AS reopened_by_name, f.figures AS filed_figures
FROM year_closings c
JOIN users u ON u.id = c.created_by
LEFT JOIN year_reopenings r ON r.business_id = c.business_id AND r.closing_id = c.id
LEFT JOIN users ru ON ru.id = r.created_by
LEFT JOIN filed_statements f ON f.business_id = c.business_id AND f.id = c.filed_statement_id
WHERE c.business_id = $1 AND c.tax_year = $2 AND c.id < sqlc.arg(before)::uuid
    AND (sqlc.narg(only_id)::uuid IS NULL OR c.id = sqlc.narg(only_id)::uuid)
ORDER BY c.id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountIncompletePurchases :one
-- The lines of purchases that count in a year and that the register does not cover.
SELECT count(*)
FROM booking_lines l
JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
WHERE l.business_id = $1 AND l.category = 'asset_purchase' AND b.reverses_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND solobill_tax_year(b.business_id, b.id) = sqlc.arg(tax_year)::integer
    AND (SELECT COALESCE(sum(a.gross_cents), 0) FROM assets a
        WHERE a.business_id = l.business_id AND a.booking_id = l.booking_id AND a.booking_position = l.position
            AND NOT EXISTS (SELECT 1 FROM asset_reversals v WHERE v.business_id = a.business_id AND v.asset_id = a.id)
    ) < -l.gross_cents;

-- name: HasEarlierOpenYear :one
-- Whether a year before this one has a booking or an amount and is not closed.
SELECT EXISTS (
    SELECT 1 FROM (
        SELECT solobill_tax_year(b.business_id, b.id)::integer AS tax_year FROM bookings b WHERE b.business_id = $1
        UNION
        SELECT m.tax_year FROM manual_amounts m WHERE m.business_id = $1
    ) e
    WHERE e.tax_year < sqlc.arg(tax_year)::integer AND NOT EXISTS (
        SELECT 1 FROM year_closings c WHERE c.business_id = $1 AND c.tax_year = e.tax_year
            AND NOT EXISTS (SELECT 1 FROM year_reopenings r WHERE r.business_id = c.business_id AND r.closing_id = c.id))
);

-- name: CountUnbookedReceipts :one
SELECT count(*) FROM files f
WHERE f.business_id = $1 AND f.purpose = 'receipt' AND NOT EXISTS (
    SELECT 1 FROM bookings e
    WHERE e.business_id = f.business_id AND (SELECT cr.receipt_id FROM current_booking_receipts cr WHERE cr.business_id = e.business_id AND cr.id = e.id) = f.id AND e.reverses_id IS NULL
        AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = e.business_id AND r.reverses_id = e.id));

-- name: GetNewestFiledStatement :one
SELECT id, revision, figures, figures_sha256, created_at
FROM filed_statements WHERE business_id = $1 AND tax_year = $2
ORDER BY revision DESC
LIMIT 1;

-- name: InsertFiledStatement :exec
INSERT INTO filed_statements (id, business_id, tax_year, revision, figures, figures_sha256, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: HasImportedBookings :one
-- Whether an imported booking that is not reversed counts in the year.
SELECT EXISTS (
    SELECT 1 FROM data_import_rows i
    JOIN bookings b ON b.business_id = i.business_id AND b.id = i.entity_id
    WHERE i.business_id = $1 AND i.kind IN ('payment', 'other_income', 'expense')
        AND solobill_tax_year(b.business_id, b.id) = sqlc.arg(tax_year)::integer
        AND NOT EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
);
