-- SPDX-License-Identifier: Elastic-2.0

-- name: ListMoneyAccounts :many
SELECT id, type, name, archived_at FROM money_accounts
WHERE business_id = $1 AND id < sqlc.arg(before)::uuid
ORDER BY id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetMoneyAccount :one
SELECT id, type, name, archived_at FROM money_accounts WHERE business_id = $1 AND id = $2;

-- name: InsertMoneyAccount :exec
INSERT INTO money_accounts (id, business_id, type, name) VALUES ($1, $2, $3, $4);

-- name: UpdateMoneyAccount :exec
UPDATE money_accounts SET type = $3, name = $4, updated_at = now() WHERE business_id = $1 AND id = $2;

-- name: SetMoneyAccountArchived :exec
UPDATE money_accounts SET archived_at = CASE WHEN sqlc.arg(archived)::boolean THEN COALESCE(archived_at, now()) END,
    updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: InsertBooking :execrows
-- A booking that is reversed already gets no second reversal: then no row is written.
INSERT INTO bookings (id, business_id, kind, document_id, money_account_id, payment_date, service_date_from,
    service_date_to, gross_cents, line_count, description, reverses_id, created_by, receipt_id, payee)
VALUES ($1, $2, $3, sqlc.arg(document_id), $4, $5, sqlc.arg(service_date_from), sqlc.arg(service_date_to), $6, $7, $8,
    sqlc.arg(reverses_id), $9, sqlc.arg(receipt_id), sqlc.narg(payee))
ON CONFLICT (business_id, reverses_id) DO NOTHING;

-- name: InsertBookingLine :exec
INSERT INTO booking_lines (id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents, vat_cents,
    gross_cents, description)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, sqlc.narg(description));

-- name: GetBooking :one
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from, b.service_date_to,
    b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed
FROM bookings b
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE b.business_id = $1 AND b.id = $2;

-- name: ListPayments :many
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from, b.service_date_to,
    b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed
FROM bookings b
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE b.business_id = $1 AND b.document_id = sqlc.arg(original_id)::uuid AND b.id < sqlc.arg(before)::uuid
ORDER BY b.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListOtherIncome :many
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from, b.service_date_to,
    b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed
FROM bookings b
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE b.business_id = $1 AND b.kind = 'other_income' AND b.id < sqlc.arg(before)::uuid
ORDER BY b.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListExpenses :many
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from, b.service_date_to,
    b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed
FROM bookings b
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE b.business_id = $1 AND b.kind = 'expense' AND b.id < sqlc.arg(before)::uuid
ORDER BY b.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListLinesOfBookings :many
SELECT booking_id, position, description, category, vat_rate_permyriad, net_cents, vat_cents, gross_cents
FROM booking_lines
WHERE business_id = $1 AND booking_id = ANY(sqlc.arg(booking_ids)::uuid[])
ORDER BY booking_id DESC, position
LIMIT 10000;

-- name: ListHistoricalPayments :many
SELECT id, business_id, document_id, payment_date, amount_cents, created_at, updated_at
FROM historical_payments WHERE business_id = $1 AND document_id = $2
ORDER BY payment_date, id LIMIT 10001;

-- name: HistoricalHeadroom :many
-- Include the proposed day even if no money moved then. Only payments can
-- raise the balance, so a later refund cannot hide an earlier peak.
WITH movements AS (
    SELECT id, payment_date, amount_cents AS amount FROM historical_payments
    WHERE business_id = $1 AND document_id = $2
    UNION ALL
    SELECT id, payment_date, gross_cents FROM bookings b
    WHERE b.business_id = $1 AND b.document_id = $2 AND b.reverses_id IS NULL
      AND NOT EXISTS (SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    UNION ALL
    SELECT DISTINCT NULL::uuid, unnest(sqlc.arg(proposed)::date[]), 0
), balances AS (
    SELECT id, payment_date, amount, sum(amount) OVER (ORDER BY payment_date, id) AS settled
    FROM movements
), limits AS (
    SELECT unnest(sqlc.arg(issue_dates)::date[]) AS day, unnest(sqlc.arg(totals)::bigint[]) AS ceiling,
           generate_subscripts(sqlc.arg(issue_dates)::date[], 1) AS priority
), periods AS (
    SELECT day, ceiling, lead(day) OVER (ORDER BY day) AS next_day
    FROM (SELECT DISTINCT ON (day) day, ceiling FROM limits ORDER BY day, priority) dates
), room AS (
    SELECT b.id, b.payment_date, p.ceiling - b.settled AS available,
        min(p.ceiling - b.settled) FILTER (WHERE b.amount > 0) OVER (
            ORDER BY b.payment_date DESC
        ) AS future
    FROM periods p JOIN balances b ON b.payment_date >= p.day AND (p.next_day IS NULL OR b.payment_date < p.next_day)
)
SELECT payment_date::date AS proposed_day, least(available, future)::bigint AS remaining,
    (SELECT count(*) FROM historical_payments h WHERE h.business_id = $1 AND h.document_id = $2) AS entries
FROM room WHERE id IS NULL ORDER BY payment_date
LIMIT 10000;

-- name: InsertHistoricalPayment :exec
INSERT INTO historical_payments (id,business_id,document_id,payment_date,amount_cents)
VALUES ($1,$2,$3,$4,$5);

-- name: InvoiceBalance :many
-- What is booked for one invoice, per category and rate, reversals included.
SELECT l.category, l.vat_rate_permyriad, sum(l.vat_cents)::bigint AS vat_cents, sum(l.gross_cents)::bigint AS gross_cents
FROM booking_lines l JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
WHERE l.business_id = $1 AND b.document_id = sqlc.arg(original_id)::uuid
GROUP BY l.category, l.vat_rate_permyriad
ORDER BY l.vat_rate_permyriad, l.category
LIMIT 100;

-- name: InvoiceSums :many
-- What is paid and what is entered as written off, for each of the original invoices.
SELECT d.id,
    (COALESCE((SELECT sum(b.gross_cents) FROM bookings b
        WHERE b.business_id = d.business_id AND b.document_id = d.id), 0)
     + COALESCE((SELECT sum(h.amount_cents) FROM historical_payments h
        WHERE h.business_id = d.business_id AND h.document_id = d.id), 0))::bigint AS paid_cents,
    COALESCE((SELECT sum(w.amount_cents) FROM write_offs w
        WHERE w.business_id = d.business_id AND w.document_id = d.id), 0)::bigint AS written_off_cents
FROM documents d
WHERE d.business_id = $1 AND d.id = ANY(sqlc.arg(original_ids)::uuid[])
ORDER BY d.id DESC
LIMIT 200;

-- name: ListIssuedOfInvoice :many
-- The issued documents of one invoice, the one that counts first.
SELECT id, correction_seq, cancellation, issue_date, due_date, frozen_payload, frozen_payload_sha256
FROM documents
WHERE business_id = $1 AND state = 'issued'
    AND (id = sqlc.arg(original_id)::uuid OR corrects_id = sqlc.arg(original_id)::uuid)
ORDER BY correction_seq DESC NULLS LAST, id DESC
LIMIT 1000;

-- name: InsertWriteOff :execrows
INSERT INTO write_offs (id, business_id, document_id, amount_cents, reason, reverses_id, created_by)
VALUES ($1, $2, $3, $4, $5, sqlc.arg(reverses_id), $6)
ON CONFLICT (business_id, reverses_id) DO NOTHING;

-- name: GetWriteOff :one
SELECT w.id, w.document_id, w.amount_cents, w.reason, w.reverses_id, w.created_at,
    EXISTS (SELECT 1 FROM write_offs r WHERE r.business_id = w.business_id AND r.reverses_id = w.id) AS reversed
FROM write_offs w WHERE w.business_id = $1 AND w.id = $2;

-- name: ListWriteOffs :many
SELECT w.id, w.document_id, w.amount_cents, w.reason, w.reverses_id, w.created_at,
    EXISTS (SELECT 1 FROM write_offs r WHERE r.business_id = w.business_id AND r.reverses_id = w.id) AS reversed
FROM write_offs w
WHERE w.business_id = $1 AND w.document_id = sqlc.arg(original_id)::uuid AND w.id < sqlc.arg(before)::uuid
ORDER BY w.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ChangeBookingReceipt :exec
INSERT INTO booking_receipt_changes (id, business_id, booking_id, revision, receipt_id, created_by)
SELECT $1, $2, $3, COALESCE(max(revision), 0) + 1, sqlc.narg(receipt_id), $4
FROM booking_receipt_changes WHERE business_id = $2 AND booking_id = $3;

-- name: SumCashByQuarter :many
-- What moved in the calendar quarters of the days, by the payment date, per category. A reversal is a
-- booking of its own on the day of the one it reverses, so both together add nothing.
SELECT extract(quarter FROM b.payment_date)::integer AS quarter, l.category, sum(l.gross_cents)::bigint AS gross_cents
FROM booking_lines l JOIN bookings b ON b.business_id = l.business_id AND b.id = l.booking_id
WHERE l.business_id = $1 AND b.payment_date BETWEEN sqlc.arg(first_day)::date AND sqlc.arg(last_day)::date
GROUP BY 1, l.category
ORDER BY 1, l.category
LIMIT 1000;
