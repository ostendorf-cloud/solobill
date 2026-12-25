-- SPDX-License-Identifier: Elastic-2.0

-- name: ListDocuments :many
SELECT d.id, d.state, d.display_number, d.customer_id, c.name AS customer_name, d.issue_date, d.vat_regime,
    d.frozen_payload, d.created_at
FROM documents d JOIN customers c ON c.business_id = d.business_id AND c.id = d.customer_id
WHERE d.business_id = $1 AND d.type = 'invoice' AND d.id < sqlc.arg(before)::uuid
ORDER BY d.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListLinesOfDocuments :many
SELECT document_id, position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad
FROM document_lines
WHERE business_id = $1 AND document_id = ANY(sqlc.arg(document_ids)::uuid[])
ORDER BY document_id, position
LIMIT 40000;

-- name: GetDocument :one
SELECT id, state, customer_id, vat_regime, language, service_date_from, service_date_to, due_date, payment_terms,
    notes, customer_reference, revision, display_number, frozen_payload, frozen_payload_sha256, issue_date
FROM documents WHERE business_id = $1 AND id = $2 AND type = 'invoice';

-- name: LockDocument :one
SELECT id, state, customer_id, vat_regime, language, service_date_from, service_date_to, due_date, payment_terms,
    notes, customer_reference, revision, display_number, frozen_payload, frozen_payload_sha256, issue_date
FROM documents WHERE business_id = $1 AND id = $2 AND type = 'invoice'
FOR UPDATE;

-- name: ListLines :many
SELECT position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad
FROM document_lines WHERE business_id = $1 AND document_id = $2
ORDER BY position
LIMIT 200;

-- name: InsertDocument :exec
INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, service_date_from,
    service_date_to, due_date, payment_terms, notes, customer_reference, revision)
VALUES ($1, $2, 'invoice', 'draft', $3, $4, $5, $6, $7, $8, $9, $10, $11, 1);

-- name: UpdateDraft :exec
UPDATE documents SET customer_id = $3, vat_regime = $4, language = $5, service_date_from = $6, service_date_to = $7,
    due_date = $8, payment_terms = $9, notes = $10, customer_reference = $11, revision = revision + 1, updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: InsertLine :exec
INSERT INTO document_lines (id, business_id, document_id, position, description, quantity_thousandths, unit,
    unit_price_cents, vat_rate_permyriad)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: DeleteLines :exec
DELETE FROM document_lines WHERE business_id = $1 AND document_id = $2;

-- name: DeleteDraft :exec
DELETE FROM documents WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: IssueDocument :exec
UPDATE documents SET state = 'issued', number = $3, number_year = $4, display_number = $5, frozen_payload = $6,
    frozen_payload_sha256 = $7, issue_date = $8, issued_at = $9, issued_by = $10, updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: DisplayNumberTaken :one
SELECT EXISTS (SELECT 1 FROM documents WHERE business_id = $1 AND display_number = sqlc.arg(display_number)::text);

-- name: HasIssuedDocument :one
SELECT EXISTS (SELECT 1 FROM documents WHERE business_id = $1 AND type = 'invoice' AND state = 'issued');

-- name: CountIssuedInYear :one
SELECT count(*) FROM documents
WHERE business_id = $1 AND type = 'invoice' AND state = 'issued' AND number_year = sqlc.arg(year)::integer;

-- name: NextNumber :one
INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES ($1, $2, 'invoice', $3, 1)
ON CONFLICT (business_id, type, year) DO UPDATE SET last_number = document_numbers.last_number + 1, updated_at = now()
RETURNING last_number;

-- name: GetCounter :one
SELECT last_number FROM document_numbers WHERE business_id = $1 AND type = 'invoice' AND year = $2;

-- name: RaiseCounter :one
INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES ($1, $2, 'invoice', $3, $4)
ON CONFLICT (business_id, type, year) DO UPDATE SET last_number = excluded.last_number, updated_at = now()
    WHERE document_numbers.last_number <= excluded.last_number
RETURNING last_number;

-- name: ListCounters :many
SELECT n.year, n.last_number,
    (SELECT count(*) FROM documents d WHERE d.business_id = n.business_id AND d.type = 'invoice'
        AND d.state = 'issued' AND d.number_year = n.year) AS issued_count
FROM document_numbers n
WHERE n.business_id = $1 AND n.type = 'invoice' AND n.year < sqlc.arg(before)::integer
ORDER BY n.year DESC
LIMIT sqlc.arg(max_rows);

-- name: GetPDF :one
SELECT content, sha256 FROM document_pdfs WHERE business_id = $1 AND document_id = $2;

-- name: InsertPDF :execrows
INSERT INTO document_pdfs (id, business_id, document_id, content, sha256, template_version, typst_version)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (business_id, document_id) DO NOTHING;
