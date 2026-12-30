-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertDataImport :one
INSERT INTO data_imports (id, business_id, original_name, content_sha256, added_count, known_count, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING created_at;

-- name: ListDataImports :many
SELECT i.id, i.original_name, i.added_count, i.known_count, i.created_at, COALESCE(NULLIF(u.name, ''), u.email)::text AS created_by_name
FROM data_imports i JOIN users u ON u.id = i.created_by
WHERE i.business_id = $1 AND i.id < sqlc.arg(before)::uuid
ORDER BY i.id DESC
LIMIT sqlc.arg(max_rows);

-- name: InsertDataImportRow :exec
INSERT INTO data_import_rows (id, business_id, data_import_id, kind, reference, content, file_sha256, entity_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListKnownImportRows :many
SELECT reference, content, file_sha256, entity_id
FROM data_import_rows
WHERE business_id = $1 AND kind = $2 AND reference = ANY(sqlc.arg(refs)::text[])
ORDER BY reference
LIMIT 10000;

-- name: FindCustomerByAddress :one
-- A customer who is not archived and has the same name and address.
SELECT id FROM customers
WHERE business_id = $1 AND archived_at IS NULL AND name = $2 AND street = $3 AND postal_code = $4 AND city = $5
ORDER BY id
LIMIT 1;

-- name: FindMoneyAccountByName :one
-- Of two accounts with one name, one that is not archived, then the older one.
SELECT id FROM money_accounts
WHERE business_id = $1 AND name = $2 AND archived_at IS NULL
ORDER BY id
LIMIT 1;

-- name: ListDocumentsByNumbers :many
SELECT id, type, state, display_number, number, number_year, corrects_id, imported, issue_date, frozen_payload,
    frozen_payload_sha256
FROM documents
WHERE business_id = $1 AND display_number = ANY(sqlc.arg(numbers)::text[])
ORDER BY display_number
LIMIT 20000;

-- name: MatchingIncome :many
SELECT b.id, b.description, solobill_tax_year(b.business_id, b.id)::integer AS tax_year,
    ((SELECT m.transaction_id FROM bank_matches m WHERE m.business_id=b.business_id AND m.booking_id=b.id
     ORDER BY m.revision DESC LIMIT 1) IS NOT NULL)::boolean AS reconciled
FROM bookings b JOIN current_booking_receipts c ON c.business_id=b.business_id AND c.id=b.id
WHERE b.business_id=$1 AND b.payment_date=$2 AND b.gross_cents=$3 AND b.kind='other_income' AND c.active
ORDER BY b.id LIMIT 501;

-- name: ListClosedYears :many
SELECT c.tax_year FROM year_closings c
WHERE c.business_id = $1
    AND NOT EXISTS (SELECT 1 FROM year_reopenings r WHERE r.business_id = c.business_id AND r.closing_id = c.id)
ORDER BY c.tax_year
LIMIT 1000;

-- name: InsertImportedDocument :exec
-- An imported document is issued from the start: it has no draft.
INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, service_date_from,
    service_date_to, due_date, payment_terms, notes, customer_reference, revision, number, number_year, display_number,
    frozen_payload, frozen_payload_sha256, issue_date, issued_at, issued_by, corrects_id, correction_base_id,
    correction_seq, cancellation, tax_case, tax_exemption_reason, imported, valid_until, imported_quote_status, source_quote_id)
VALUES ($1, $2, sqlc.arg(type), 'issued', $3, $4, $5, $6, $7, $8, '', '', '', 1, $9, $10, $11, $12, $13, $14, $15, $16,
    sqlc.arg(corrects_id), sqlc.arg(correction_base_id), sqlc.arg(correction_seq), sqlc.arg(cancellation),
    sqlc.arg(tax_case), sqlc.arg(tax_exemption_reason), true, sqlc.arg(valid_until), sqlc.arg(imported_quote_status), sqlc.arg(source_quote_id));

-- name: AcceptedQuote :one
SELECT id FROM documents WHERE business_id = $1 AND display_number = $2 AND customer_id = $3
    AND imported_quote_status = 'accepted';

-- name: RaiseImportedCounter :exec
INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (business_id, type, year) DO UPDATE SET last_number = excluded.last_number, updated_at = now()
    WHERE document_numbers.last_number < excluded.last_number;
