-- SPDX-License-Identifier: Elastic-2.0
--
-- Every table of a business, paged by id, for the export for a tax audit. The test of
-- internal/export compares the columns with the schema.

-- name: ExportBusinesses :many
SELECT id, legal_name, street, line2, postal_code, city, country_code, tax_number, vat_id, kleinunternehmer_id,
    bank_name, iban, bic, email, phone, website, footer_text, default_language, invoice_number_format,
    created_at, updated_at, quote_number_format, logo_file_id, contact_name, owner
FROM businesses WHERE id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportMemberships :many
SELECT id, business_id, user_id, role, removed_at, created_at, updated_at
FROM memberships WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportInvitations :many
SELECT id, business_id, email, role, claimed_at, revoked_at, created_at, updated_at
FROM invitations WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportVatRegimePeriods :many
SELECT id, business_id, valid_from, regime, supersedes_id, note, created_at, updated_at
FROM vat_regime_periods WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportTerms :many
SELECT id, business_id, name, text_de, text_en, kind, days, position, is_default, deleted_at, created_at, updated_at
FROM payment_terms WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: ExportCustomers :many
SELECT id, business_id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language,
    archived_at, created_at, updated_at, buyer_reference, payment_term_id
FROM customers WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDocuments :many
SELECT id, business_id, type, state, customer_id, vat_regime, language, service_date_from, service_date_to,
    due_date, payment_terms, notes, customer_reference, revision, number, number_year, display_number,
    frozen_payload_sha256, issue_date, issued_at, issued_by, created_at, updated_at, valid_until,
    source_quote_id, corrects_id, correction_base_id, correction_seq, cancellation, discount_percent_permyriad,
    discount_amount_cents, buyer_reference, tax_case, tax_exemption_reason, imported, subject, payment_term_id, payment_days, payment_date, cash_account_id, payment_text_override, payment_date_override, discount_reason, imported_quote_status, introduction
FROM documents WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDocumentLines :many
SELECT id, business_id, document_id, position, description, quantity_thousandths, unit, unit_price_cents,
    vat_rate_permyriad, created_at, updated_at, discount_percent_permyriad, discount_amount_cents, discount_reason
FROM document_lines WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDocumentNumbers :many
SELECT id, business_id, type, year, last_number, created_at, updated_at
FROM document_numbers WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDocumentPdfs :many
SELECT id, business_id, document_id, sha256, template_version, typst_version, created_at, updated_at
FROM document_pdfs WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDocumentXmls :many
SELECT id, business_id, document_id, specification, sha256, created_at, updated_at
FROM document_xmls WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportMoneyAccounts :many
SELECT id, business_id, type, name, archived_at, created_at, updated_at
FROM money_accounts WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBookings :many
SELECT id, business_id, kind, document_id, money_account_id, payment_date, service_date_from, service_date_to,
    gross_cents, line_count, description, reverses_id, created_by, created_at, updated_at, receipt_id, payee
FROM bookings WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBookingLines :many
SELECT id, business_id, booking_id, position, category, vat_rate_permyriad, net_cents, vat_cents, gross_cents,
    created_at, updated_at, description
FROM booking_lines WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportHistoricalPayments :many
SELECT id, business_id, document_id, payment_date, amount_cents, created_at, updated_at
FROM historical_payments WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportWriteOffs :many
SELECT id, business_id, document_id, amount_cents, reason, reverses_id, created_by, created_at, updated_at
FROM write_offs WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportFiles :many
SELECT id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type, original_name,
    lock_mode, retain_until, uploaded_by, created_at, updated_at
FROM files WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportAssets :many
SELECT id, business_id, name, asset_group, method, acquired_on, useful_life_months, gross_cents, vat_cents,
    cost_cents, booking_id, booking_position, opening_year, opening_value_cents, created_by, created_at,
    updated_at
FROM assets WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportAssetReversals :many
SELECT id, business_id, asset_id, created_by, created_at, updated_at
FROM asset_reversals WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportAssetDisposals :many
SELECT id, business_id, asset_id, kind, disposed_on, value_cents, reverses_id, created_by, created_at,
    updated_at
FROM asset_disposals WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportTaxYearAssignments :many
SELECT id, business_id, booking_id, revision, tax_year, created_by, created_at, updated_at
FROM tax_year_assignments WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportManualAmounts :many
SELECT id, business_id, tax_year, key, revision, amount_cents, note, created_by, created_at, updated_at
FROM manual_amounts WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportYearClosings :many
SELECT id, business_id, tax_year, revision, figures_sha256, asset_schedule_sha256, note, created_by, created_at, updated_at,
    filed_statement_id
FROM year_closings WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportYearReopenings :many
SELECT id, business_id, closing_id, reason, created_by, created_at, updated_at
FROM year_reopenings WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportAuditEvents :many
SELECT id, business_id, actor_id, action, entity, entity_id, changes, created_at, updated_at
FROM audit_events WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportUsers :many
-- The people of this business and those its rows name, without their identities and sessions.
SELECT id, email, name, created_at, updated_at FROM users u
WHERE u.id > sqlc.arg(after)::uuid AND u.id IN (
    SELECT m.user_id FROM memberships m WHERE m.business_id = $1
    UNION SELECT e.actor_id FROM audit_events e WHERE e.business_id = $1
    UNION SELECT d.issued_by FROM documents d WHERE d.business_id = $1 AND d.issued_by IS NOT NULL
    UNION SELECT c.created_by FROM booking_receipt_changes c WHERE c.business_id = $1
    UNION SELECT b.created_by FROM bookings b WHERE b.business_id = $1
    UNION SELECT w.created_by FROM write_offs w WHERE w.business_id = $1
    UNION SELECT f.uploaded_by FROM files f WHERE f.business_id = $1
    UNION SELECT a.created_by FROM assets a WHERE a.business_id = $1
    UNION SELECT r.created_by FROM asset_reversals r WHERE r.business_id = $1
    UNION SELECT s.created_by FROM asset_disposals s WHERE s.business_id = $1
    UNION SELECT t.created_by FROM tax_year_assignments t WHERE t.business_id = $1
    UNION SELECT n.created_by FROM manual_amounts n WHERE n.business_id = $1
    UNION SELECT c.created_by FROM year_closings c WHERE c.business_id = $1
    UNION SELECT o.created_by FROM year_reopenings o WHERE o.business_id = $1
    UNION SELECT i.created_by FROM bank_imports i WHERE i.business_id = $1
    UNION SELECT x.created_by FROM bank_matches x WHERE x.business_id = $1
    UNION SELECT k.created_by FROM bank_transaction_marks k WHERE k.business_id = $1)
ORDER BY u.id
LIMIT sqlc.arg(max_rows);

-- name: ExportPDFContent :one
SELECT content FROM document_pdfs WHERE business_id = $1 AND id = $2;

-- name: ExportXMLContent :one
SELECT content FROM document_xmls WHERE business_id = $1 AND id = $2;

-- name: ExportPayload :one
SELECT frozen_payload FROM documents WHERE business_id = $1 AND id = $2;

-- name: ExportClosingFigures :one
SELECT figures FROM year_closings WHERE business_id = $1 AND id = $2;

-- name: ExportClosingAssetSchedule :one
SELECT asset_schedule FROM year_closings WHERE business_id = $1 AND id = $2;

-- name: ExportTaxYears :many
-- The year each booking counts in.
SELECT id, solobill_tax_year(business_id, id)::integer AS tax_year, receipt_id FROM current_booking_receipts
WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBankImports :many
-- The file itself is read one by one.
SELECT id, business_id, money_account_id, source, original_name, content_sha256, account_identifier, added_count,
    known_count, skipped_count, first_booking_date, opening_balance_cents, closing_balance_cents, closing_date,
    created_by, created_at, updated_at
FROM bank_imports WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBankTransactions :many
SELECT id, business_id, import_id, money_account_id, source, source_key, booking_date, value_date, amount_cents,
    counterparty_name, counterparty_identifier, purpose, bank_reference, bank_code, created_at, updated_at
FROM bank_transactions WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBankMatches :many
SELECT id, business_id, booking_id, revision, transaction_id, created_by, created_at, updated_at
FROM bank_matches WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBankTransactionMarks :many
SELECT id, business_id, transaction_id, revision, mark, created_by, created_at, updated_at
FROM bank_transaction_marks WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportBankFileContent :one
SELECT content FROM bank_imports WHERE business_id = $1 AND id = $2;

-- name: ExportDataImports :many
SELECT id, business_id, original_name, content_sha256, added_count, known_count, created_by, created_at, updated_at
FROM data_imports WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportDataImportRows :many
SELECT id, business_id, data_import_id, kind, reference, content, file_sha256, entity_id, created_at, updated_at
FROM data_import_rows WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportFiledStatements :many
SELECT id, business_id, tax_year, revision, figures_sha256, created_by, created_at, updated_at
FROM filed_statements WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportFiledFigures :one
SELECT figures FROM filed_statements WHERE business_id = $1 AND id = $2;

-- name: ExportBookingReceiptChanges :many
SELECT id, business_id, booking_id, revision, receipt_id, created_by, created_at, updated_at
FROM booking_receipt_changes WHERE business_id = $1 AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);
