-- SPDX-License-Identifier: Elastic-2.0

-- name: ListBankImports :many
-- The opening balance is the one of the earliest file of the account that has one, and moved_cents
-- is every transaction from its first day to the closing day of the import.
SELECT i.id, i.money_account_id, i.source, i.original_name, i.account_identifier, i.added_count, i.known_count,
    i.skipped_count, i.closing_balance_cents, i.closing_date, i.created_at, a.opening_balance_cents,
    COALESCE((SELECT sum(t.amount_cents) FROM bank_transactions t
        WHERE t.business_id = i.business_id AND t.money_account_id = i.money_account_id
            AND t.booking_date BETWEEN a.first_booking_date AND i.closing_date), 0)::bigint AS moved_cents
FROM bank_imports i
LEFT JOIN bank_imports a ON a.business_id = i.business_id AND a.id = (SELECT e.id FROM bank_imports e
    WHERE e.business_id = i.business_id AND e.money_account_id = i.money_account_id
        AND e.opening_balance_cents IS NOT NULL AND e.first_booking_date <= i.closing_date
    ORDER BY e.first_booking_date, e.id LIMIT 1)
WHERE i.business_id = $1 AND i.id < sqlc.arg(before)::uuid
    AND (sqlc.narg(only_id)::uuid IS NULL OR i.id = sqlc.narg(only_id)::uuid)
ORDER BY i.id DESC
LIMIT sqlc.arg(max_rows);

-- name: HasBankImport :one
SELECT EXISTS (SELECT 1 FROM bank_imports
    WHERE business_id = $1 AND money_account_id = $2 AND content_sha256 = sqlc.arg(content_sha256)::bytea);

-- name: HasOtherBankAccount :one
-- Whether an earlier file of the money account names another account of the bank.
SELECT EXISTS (SELECT 1 FROM bank_imports
    WHERE business_id = $1 AND money_account_id = $2 AND account_identifier <> ''
        AND account_identifier <> sqlc.arg(account_identifier)::text);

-- name: InsertBankImport :exec
INSERT INTO bank_imports (id, business_id, money_account_id, source, original_name, content, content_sha256,
    account_identifier, added_count, known_count, skipped_count, first_booking_date, opening_balance_cents,
    closing_balance_cents, closing_date, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, sqlc.arg(first_booking_date), sqlc.arg(opening_balance_cents),
    sqlc.arg(closing_balance_cents), sqlc.arg(closing_date), $12);

-- name: ListStoredSourceKeys :many
SELECT source_key FROM bank_transactions
WHERE business_id = $1 AND money_account_id = $2 AND source = $3 AND source_key = ANY(sqlc.arg(source_keys)::bytea[])
LIMIT 10000;

-- name: CountOtherSourceTransactions :many
-- The transactions of the other sources of a money account, counted by day and amount.
SELECT booking_date, amount_cents, count(*) AS transactions FROM bank_transactions
WHERE business_id = $1 AND money_account_id = $2 AND source <> $3
    AND booking_date BETWEEN sqlc.arg(first_day) AND sqlc.arg(last_day)
GROUP BY booking_date, amount_cents
ORDER BY booking_date, amount_cents
LIMIT 100000;

-- name: InsertBankTransactions :batchexec
INSERT INTO bank_transactions (id, business_id, import_id, money_account_id, source, source_key, booking_date,
    value_date, amount_cents, counterparty_name, counterparty_identifier, purpose, bank_reference, bank_code)
VALUES ($1, $2, $3, $4, $5, $6, $7, sqlc.arg(value_date), $8, $9, $10, $11, $12, $13);

-- name: GetBankTransaction :one
SELECT t.id, t.import_id, t.money_account_id, t.source, t.booking_date, t.value_date, t.amount_cents,
    t.counterparty_name, t.counterparty_identifier, t.purpose, t.bank_reference, t.bank_code,
    solobill_matched_cents(t.business_id, t.id)::bigint AS matched_cents,
    COALESCE((SELECT m.mark FROM bank_transaction_marks m WHERE m.business_id = t.business_id
        AND m.transaction_id = t.id ORDER BY m.revision DESC LIMIT 1), 'none')::text AS mark
FROM bank_transactions t WHERE t.business_id = $1 AND t.id = $2;

-- name: ListBankTransactions :many
-- A transaction is settled when its bookings add up to its amount or when it has a mark.
SELECT id, import_id, money_account_id, source, booking_date, value_date, amount_cents, counterparty_name,
    counterparty_identifier, purpose, bank_reference, bank_code, matched_cents, mark
FROM (
    SELECT t.id, t.import_id, t.money_account_id, t.source, t.booking_date, t.value_date, t.amount_cents,
        t.counterparty_name, t.counterparty_identifier, t.purpose, t.bank_reference, t.bank_code,
        solobill_matched_cents(t.business_id, t.id)::bigint AS matched_cents,
        COALESCE((SELECT m.mark FROM bank_transaction_marks m WHERE m.business_id = t.business_id
            AND m.transaction_id = t.id ORDER BY m.revision DESC LIMIT 1), 'none')::text AS mark
    FROM bank_transactions t WHERE t.business_id = $1 AND t.id < sqlc.arg(before)::uuid
) AS found
WHERE sqlc.arg(state)::text = ''
    OR sqlc.arg(state)::text = CASE WHEN amount_cents = matched_cents OR mark <> 'none' THEN 'settled' ELSE 'open' END
ORDER BY id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListOpenBankTransactions :many
-- The open transactions, as ListBankTransactions has them. It adds the bookings up once for all
-- rows, so it is the one for a whole business. Take large pages: each one adds them up again.
WITH matched AS MATERIALIZED (
    SELECT m.transaction_id, sum(b.gross_cents)::bigint AS cents
    FROM bank_matches m JOIN bookings b ON b.business_id = m.business_id AND b.id = m.booking_id
    WHERE m.business_id = $1 AND m.transaction_id IS NOT NULL
        AND NOT EXISTS (SELECT FROM bank_matches n WHERE n.business_id = m.business_id
            AND n.booking_id = m.booking_id AND n.revision > m.revision)
        AND NOT EXISTS (SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    GROUP BY m.transaction_id
), marks AS MATERIALIZED (
    SELECT DISTINCT ON (transaction_id) transaction_id, mark FROM bank_transaction_marks
    WHERE business_id = $1 ORDER BY transaction_id, revision DESC
)
SELECT t.id, t.import_id, t.money_account_id, t.source, t.booking_date, t.value_date, t.amount_cents,
    t.counterparty_name, t.counterparty_identifier, t.purpose, t.bank_reference, t.bank_code,
    COALESCE(s.cents, 0)::bigint AS matched_cents, 'none'::text AS mark
FROM bank_transactions t
LEFT JOIN matched s ON s.transaction_id = t.id
LEFT JOIN marks k ON k.transaction_id = t.id
WHERE t.business_id = $1 AND t.id < sqlc.arg(before)::uuid
    AND t.amount_cents <> COALESCE(s.cents, 0) AND COALESCE(k.mark, 'none') = 'none'
ORDER BY t.id DESC
LIMIT sqlc.arg(max_rows);

-- name: NewestBankMark :one
SELECT revision, mark FROM bank_transaction_marks WHERE business_id = $1 AND transaction_id = $2
ORDER BY revision DESC
LIMIT 1;

-- name: InsertBankMark :exec
INSERT INTO bank_transaction_marks (id, business_id, transaction_id, revision, mark, created_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: NewestBankMatch :one
SELECT revision, transaction_id FROM bank_matches WHERE business_id = $1 AND booking_id = $2
ORDER BY revision DESC
LIMIT 1;

-- name: InsertBankMatch :exec
INSERT INTO bank_matches (id, business_id, booking_id, revision, transaction_id, created_by)
VALUES ($1, $2, $3, $4, sqlc.arg(transaction_id), $5);

-- name: ListBookingsOfTransaction :many
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from, b.service_date_to,
    b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id,
    EXISTS (SELECT 1 FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id) AS reversed
FROM bank_matches m JOIN bookings b ON b.business_id = m.business_id AND b.id = m.booking_id
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE m.business_id = $1 AND m.transaction_id = sqlc.arg(transaction_id)::uuid
    AND NOT EXISTS (SELECT FROM bank_matches n WHERE n.business_id = m.business_id
        AND n.booking_id = m.booking_id AND n.revision > m.revision)
ORDER BY b.id DESC
LIMIT 1000;

-- name: ListUnmatchedBookings :many
-- The bookings that the rest of a transaction may stand for: the same money account and amount, at
-- most max_days apart, the nearest day first and at most 10.
WITH rest AS MATERIALIZED (
    SELECT t.money_account_id, t.booking_date,
        t.amount_cents - solobill_matched_cents(t.business_id, t.id) AS rest_cents
    FROM bank_transactions t WHERE t.business_id = $1 AND t.id = sqlc.arg(transaction_id)
)
SELECT b.id, b.kind, b.document_id, b.money_account_id, b.payment_date, b.service_date_from,
    b.service_date_to, b.gross_cents, b.description, b.payee, b.reverses_id, b.created_at, cr.receipt_id, false AS reversed
FROM rest t
JOIN bookings b ON b.business_id = $1 AND b.money_account_id = t.money_account_id AND b.gross_cents = t.rest_cents
JOIN current_booking_receipts cr ON cr.business_id = b.business_id AND cr.id = b.id
WHERE b.reverses_id IS NULL
    AND b.payment_date BETWEEN t.booking_date - sqlc.arg(max_days)::integer AND t.booking_date + sqlc.arg(max_days)::integer
    AND NOT EXISTS (SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND (SELECT m.transaction_id FROM bank_matches m WHERE m.business_id = b.business_id AND m.booking_id = b.id
        ORDER BY m.revision DESC LIMIT 1) IS NULL
ORDER BY abs(b.payment_date - t.booking_date), b.id DESC
LIMIT 10;

-- name: ListUnmatchedBookingsOfDays :many
-- The bookings of ListUnmatchedBookings for any transaction of the business, the newest first. It
-- reads each booking once, however many transactions have its amount.
SELECT b.id, b.money_account_id, b.payment_date, b.gross_cents
FROM bookings b
WHERE b.business_id = $1 AND b.id < sqlc.arg(before)::uuid AND b.reverses_id IS NULL
    AND b.payment_date BETWEEN sqlc.arg(first_day)::date AND sqlc.arg(last_day)::date
    AND NOT EXISTS (SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
    AND (SELECT m.transaction_id FROM bank_matches m WHERE m.business_id = b.business_id AND m.booking_id = b.id
        ORDER BY m.revision DESC LIMIT 1) IS NULL
ORDER BY b.id DESC
LIMIT sqlc.arg(max_rows);
