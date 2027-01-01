-- SPDX-License-Identifier: Elastic-2.0

-- name: ListDocuments :many
-- An issued document is superseded when a correction of the same original with a higher sequence
-- is issued. Its two cases are apart because a COALESCE in the comparison keeps the row-level policy
-- from using the index, and each document would then read all the others.
SELECT d.id, d.type, d.state, d.cancellation, d.display_number, d.customer_id, c.name AS customer_name,
    d.issue_date, d.valid_until, d.due_date, d.corrects_id, d.vat_regime, d.discount_percent_permyriad, d.discount_amount_cents,
    d.frozen_payload, d.created_at, d.updated_at, d.imported, d.imported_quote_status, d.subject, d.payment_term_id,
    d.payment_days, d.payment_date_override,
    (d.state = 'issued' AND (
        (d.corrects_id IS NULL AND EXISTS (SELECT 1 FROM documents s WHERE s.business_id = d.business_id
            AND s.corrects_id = d.id AND s.state = 'issued'))
        OR EXISTS (SELECT 1 FROM documents s WHERE s.business_id = d.business_id
            AND s.corrects_id = d.corrects_id AND s.state = 'issued' AND s.correction_seq > d.correction_seq)
    ))::boolean AS superseded
FROM documents d JOIN customers c ON c.business_id = d.business_id AND c.id = d.customer_id
WHERE d.business_id = $1 AND d.type = ANY(sqlc.arg(types)::text[]) AND d.id < sqlc.arg(before)::uuid
ORDER BY d.id DESC
LIMIT sqlc.arg(max_rows);

-- name: DraftInvoices :one
-- The drafts of invoices and corrections, with the customers of the newest edits.
WITH drafts AS (
    SELECT d.customer_id, max(d.updated_at) AS edited_at, count(*) AS documents
    FROM documents d WHERE d.business_id = $1 AND d.state = 'draft' AND d.type IN ('invoice', 'correction')
    GROUP BY d.customer_id
)
SELECT COALESCE(sum(f.documents), 0)::bigint AS documents, count(*) AS customers,
    ARRAY(SELECT c.name FROM drafts n JOIN customers c ON c.business_id = $1 AND c.id = n.customer_id
        ORDER BY n.edited_at DESC, c.id LIMIT 3)::text[] AS customer_names
FROM drafts f;

-- name: ListLinesOfDocuments :many
SELECT document_id, position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad,
    discount_percent_permyriad, discount_amount_cents
FROM document_lines
WHERE business_id = $1 AND document_id = ANY(sqlc.arg(document_ids)::uuid[])
ORDER BY document_id, position
LIMIT 40000;

-- name: GetDocument :one
SELECT id, type, state, customer_id, vat_regime, language, service_date_from, service_date_to, due_date, payment_terms,
    notes, customer_reference, revision, display_number, frozen_payload, frozen_payload_sha256, issue_date,
    number, number_year, valid_until, source_quote_id, corrects_id, correction_base_id, correction_seq, cancellation,
    discount_percent_permyriad, discount_amount_cents, discount_reason, buyer_reference, tax_case, tax_exemption_reason, imported, imported_quote_status, subject, payment_term_id, payment_days, payment_date, cash_account_id, payment_text_override, payment_date_override, introduction
FROM documents WHERE business_id = $1 AND id = $2 AND type = ANY(sqlc.arg(types)::text[]);

-- name: LockDocument :one
SELECT id, type, state, customer_id, vat_regime, language, service_date_from, service_date_to, due_date, payment_terms,
    notes, customer_reference, revision, display_number, frozen_payload, frozen_payload_sha256, issue_date,
    number, number_year, valid_until, source_quote_id, corrects_id, correction_base_id, correction_seq, cancellation,
    discount_percent_permyriad, discount_amount_cents, discount_reason, buyer_reference, tax_case, tax_exemption_reason, imported, imported_quote_status, subject, payment_term_id, payment_days, payment_date, cash_account_id, payment_text_override, payment_date_override, introduction
FROM documents WHERE business_id = $1 AND id = $2 AND type = ANY(sqlc.arg(types)::text[])
FOR UPDATE;

-- name: ListLines :many
SELECT position, description, quantity_thousandths, unit, unit_price_cents, vat_rate_permyriad,
    discount_percent_permyriad, discount_amount_cents, discount_reason
FROM document_lines WHERE business_id = $1 AND document_id = $2
ORDER BY position
LIMIT 200;

-- name: InsertDocument :exec
INSERT INTO documents (id, business_id, type, state, customer_id, vat_regime, language, service_date_from,
    service_date_to, due_date, payment_terms, notes, customer_reference, revision, valid_until, source_quote_id,
    corrects_id, correction_base_id, cancellation, discount_percent_permyriad, discount_amount_cents, discount_reason,
    buyer_reference, tax_case, tax_exemption_reason, subject, payment_term_id, payment_days, payment_date, cash_account_id, payment_text_override, payment_date_override, introduction)
VALUES ($1, $2, sqlc.arg(type), 'draft', $3, $4, $5, $6, $7, $8, $9, $10, $11, 1, sqlc.arg(valid_until),
    sqlc.arg(source_quote_id), sqlc.arg(corrects_id), sqlc.arg(correction_base_id), sqlc.arg(cancellation),
    sqlc.arg(discount_percent_permyriad), sqlc.arg(discount_amount_cents), sqlc.arg(discount_reason), sqlc.arg(buyer_reference), sqlc.arg(tax_case),
    sqlc.arg(tax_exemption_reason), sqlc.arg(subject), sqlc.arg(payment_term_id), sqlc.arg(payment_days), sqlc.arg(payment_date), sqlc.arg(cash_account_id), sqlc.arg(payment_text_override), sqlc.arg(payment_date_override), sqlc.arg(introduction));

-- name: UpdateDraft :exec
UPDATE documents SET customer_id = $3, vat_regime = $4, language = $5, service_date_from = $6, service_date_to = $7,
    due_date = $8, payment_terms = $9, notes = $10, customer_reference = $11, valid_until = sqlc.arg(valid_until),
    discount_percent_permyriad = sqlc.arg(discount_percent_permyriad),
    discount_amount_cents = sqlc.arg(discount_amount_cents), discount_reason = sqlc.arg(discount_reason), buyer_reference = sqlc.arg(buyer_reference),
    tax_case = sqlc.arg(tax_case), tax_exemption_reason = sqlc.arg(tax_exemption_reason), subject = sqlc.arg(subject), payment_term_id = sqlc.arg(payment_term_id), payment_days = sqlc.arg(payment_days), payment_date = sqlc.arg(payment_date), cash_account_id = sqlc.arg(cash_account_id), payment_text_override = sqlc.arg(payment_text_override), payment_date_override = sqlc.arg(payment_date_override), introduction = sqlc.arg(introduction), revision = revision + 1, updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: InsertLine :exec
INSERT INTO document_lines (id, business_id, document_id, position, description, quantity_thousandths, unit,
    unit_price_cents, vat_rate_permyriad, discount_percent_permyriad, discount_amount_cents, discount_reason)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: DeleteLines :exec
DELETE FROM document_lines WHERE business_id = $1 AND document_id = $2;

-- name: DeleteDraft :exec
DELETE FROM documents WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: IssueDocument :exec
UPDATE documents SET state = 'issued', number = $3, number_year = $4, display_number = $5, frozen_payload = $6,
    frozen_payload_sha256 = $7, issue_date = $8, issued_at = $9, issued_by = $10,
    correction_seq = sqlc.arg(correction_seq), payment_terms = sqlc.arg(payment_terms), due_date = sqlc.arg(due_date), payment_date = sqlc.arg(payment_date), updated_at = now()
WHERE business_id = $1 AND id = $2 AND state = 'draft';

-- name: DisplayNumberTaken :one
SELECT EXISTS (SELECT 1 FROM documents WHERE business_id = $1 AND display_number = sqlc.arg(display_number)::text);

-- name: HasIssuedDocument :one
SELECT EXISTS (SELECT 1 FROM documents WHERE business_id = $1 AND type = sqlc.arg(type) AND state = 'issued');

-- name: CountIssuedInYear :one
SELECT count(*) FROM documents
WHERE business_id = $1 AND type = 'invoice' AND state = 'issued' AND number_year = sqlc.arg(year)::integer;

-- name: NextNumber :one
INSERT INTO document_numbers (id, business_id, type, year, last_number) VALUES ($1, $2, sqlc.arg(type), $3, 1)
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

-- name: GetDocumentXML :one
SELECT specification, content, sha256 FROM document_xmls WHERE business_id = $1 AND document_id = $2;

-- name: InsertDocumentXML :execrows
INSERT INTO document_xmls (id, business_id, document_id, specification, content, sha256)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (business_id, document_id) DO NOTHING;

-- name: NewestInChain :one
-- The issued document of a chain that counts: the original or its newest correction.
SELECT id, cancellation, correction_seq, display_number, issue_date FROM documents
WHERE business_id = $1 AND state = 'issued' AND (id = sqlc.arg(original_id)::uuid OR corrects_id = sqlc.arg(original_id)::uuid)
ORDER BY correction_seq DESC NULLS LAST
LIMIT 1;

-- name: ListInvoicesOfQuote :many
SELECT id, display_number, issue_date FROM documents
WHERE business_id = $1 AND source_quote_id = sqlc.arg(quote_id)::uuid
ORDER BY id DESC
LIMIT 50;

-- name: QuoteRequest :one
SELECT request_digest, document_id FROM quote_requests WHERE business_id = $1 AND request_key = $2;

-- name: ReserveQuote :execrows
INSERT INTO quote_requests (id, business_id, request_key, request_digest, document_id)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT (business_id, request_key) DO NOTHING;
