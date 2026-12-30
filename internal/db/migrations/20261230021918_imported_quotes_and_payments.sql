-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE documents ADD COLUMN imported_quote_status text,
    ADD CONSTRAINT documents_quote_status CHECK (
        CASE WHEN imported AND type = 'offer' THEN
            imported_quote_status IS NOT NULL AND imported_quote_status IN ('open', 'accepted', 'declined')
            AND valid_until IS NOT NULL AND valid_until >= issue_date
        ELSE imported_quote_status IS NULL END
    ) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_quote_status;
ALTER TABLE documents DROP CONSTRAINT documents_imported,
    ADD CONSTRAINT documents_imported CHECK (NOT imported OR (state = 'issued' AND type IN ('invoice', 'correction', 'offer'))) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_imported;
ALTER TABLE data_import_rows DROP CONSTRAINT data_import_rows_kind_check,
    ADD CONSTRAINT data_import_rows_kind_check CHECK (kind IN ('customer', 'invoice', 'payment', 'other_income', 'expense', 'asset', 'disposal', 'quote')) NOT VALID;
ALTER TABLE data_import_rows VALIDATE CONSTRAINT data_import_rows_kind_check;

CREATE TABLE historical_payments (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    document_id uuid NOT NULL,
    payment_date date NOT NULL CHECK (payment_date < DATE '2024-01-01'),
    amount_cents bigint NOT NULL CHECK (amount_cents > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id)
);
CREATE INDEX historical_payments_document ON historical_payments (business_id, document_id);
ALTER TABLE historical_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE historical_payments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON historical_payments USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER historical_payments_frozen BEFORE UPDATE OR DELETE ON historical_payments
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER historical_payments_no_truncate BEFORE TRUNCATE ON historical_payments
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON historical_payments TO solobill_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_delete_business(p_business uuid, p_user uuid)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    PERFORM FROM public.businesses WHERE id = p_business FOR UPDATE;
    IF NOT FOUND THEN
        RETURN true;
    END IF;
    IF NOT EXISTS (
        SELECT FROM public.account_deletion_confirmations c
        JOIN accounts_go.account_deletions d ON d.account_id = c.user_id
        WHERE c.user_id = p_user AND p_business = ANY(c.business_ids)
    ) THEN
        RAISE EXCEPTION 'business deletion is not confirmed' USING ERRCODE = 'restrict_violation';
    END IF;
    IF EXISTS (
        SELECT FROM public.memberships m WHERE m.business_id = p_business AND m.removed_at IS NULL
        AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = m.user_id)
    ) THEN
        RETURN false;
    END IF;

    PERFORM set_config('app.deleted_business', p_business::text, true);
    DELETE FROM public.mail_attempts WHERE business_id = p_business;
    DELETE FROM public.mail_templates WHERE business_id = p_business;
    DELETE FROM public.mail_settings WHERE business_id = p_business;
    DELETE FROM public.data_import_rows WHERE business_id = p_business;
    DELETE FROM public.data_imports WHERE business_id = p_business;
    DELETE FROM public.bank_matches WHERE business_id = p_business;
    DELETE FROM public.bank_transaction_marks WHERE business_id = p_business;
    DELETE FROM public.bank_transactions WHERE business_id = p_business;
    DELETE FROM public.bank_imports WHERE business_id = p_business;
    DELETE FROM public.bank_sync_runs WHERE business_id = p_business;
    DELETE FROM public.bank_connection_accounts WHERE business_id = p_business;
    DELETE FROM public.bank_connections WHERE business_id = p_business;
    DELETE FROM public.bank_applications WHERE business_id = p_business;
    DELETE FROM public.year_reopenings WHERE business_id = p_business;
    DELETE FROM public.year_closings WHERE business_id = p_business;
    DELETE FROM public.filed_statements WHERE business_id = p_business;
    DELETE FROM public.manual_amounts WHERE business_id = p_business;
    DELETE FROM public.tax_year_assignments WHERE business_id = p_business;
    DELETE FROM public.asset_disposals WHERE business_id = p_business;
    DELETE FROM public.asset_reversals WHERE business_id = p_business;
    DELETE FROM public.assets WHERE business_id = p_business;
    DELETE FROM public.write_offs WHERE business_id = p_business;
    DELETE FROM public.booking_lines WHERE business_id = p_business;
    DELETE FROM public.booking_receipt_changes WHERE business_id = p_business;
    DELETE FROM public.bookings WHERE business_id = p_business;
    DELETE FROM public.document_xmls WHERE business_id = p_business;
    DELETE FROM public.document_pdfs WHERE business_id = p_business;
    DELETE FROM public.quote_requests WHERE business_id = p_business;
    DELETE FROM public.document_lines WHERE business_id = p_business;
    DELETE FROM public.historical_payments WHERE business_id = p_business;
    DELETE FROM public.documents WHERE business_id = p_business;
    DELETE FROM public.document_numbers WHERE business_id = p_business;
    DELETE FROM public.money_accounts WHERE business_id = p_business;
    DELETE FROM public.customers WHERE business_id = p_business;
    DELETE FROM public.payment_terms WHERE business_id = p_business;
    DELETE FROM public.vat_regime_periods WHERE business_id = p_business;
    DELETE FROM public.invitations WHERE business_id = p_business;
    DELETE FROM public.audit_events WHERE business_id = p_business;
    DELETE FROM public.memberships WHERE business_id = p_business;
    UPDATE public.businesses SET logo_file_id = NULL WHERE id = p_business;
    DELETE FROM public.files WHERE business_id = p_business;
    DELETE FROM public.businesses WHERE id = p_business;
    PERFORM set_config('app.deleted_business', '', true);
    RETURN true;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM historical_payments) OR EXISTS (SELECT FROM documents WHERE imported_quote_status IS NOT NULL)
        OR EXISTS (SELECT FROM data_import_rows WHERE kind = 'quote') THEN
        RAISE EXCEPTION 'imported quotes or historical payments exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_delete_business(p_business uuid, p_user uuid)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    PERFORM FROM public.businesses WHERE id = p_business FOR UPDATE;
    IF NOT FOUND THEN
        RETURN true;
    END IF;
    IF NOT EXISTS (
        SELECT FROM public.account_deletion_confirmations c
        JOIN accounts_go.account_deletions d ON d.account_id = c.user_id
        WHERE c.user_id = p_user AND p_business = ANY(c.business_ids)
    ) THEN
        RAISE EXCEPTION 'business deletion is not confirmed' USING ERRCODE = 'restrict_violation';
    END IF;
    IF EXISTS (
        SELECT FROM public.memberships m WHERE m.business_id = p_business AND m.removed_at IS NULL
        AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = m.user_id)
    ) THEN
        RETURN false;
    END IF;

    PERFORM set_config('app.deleted_business', p_business::text, true);
    DELETE FROM public.mail_attempts WHERE business_id = p_business;
    DELETE FROM public.mail_templates WHERE business_id = p_business;
    DELETE FROM public.mail_settings WHERE business_id = p_business;
    DELETE FROM public.data_import_rows WHERE business_id = p_business;
    DELETE FROM public.data_imports WHERE business_id = p_business;
    DELETE FROM public.bank_matches WHERE business_id = p_business;
    DELETE FROM public.bank_transaction_marks WHERE business_id = p_business;
    DELETE FROM public.bank_transactions WHERE business_id = p_business;
    DELETE FROM public.bank_imports WHERE business_id = p_business;
    DELETE FROM public.bank_sync_runs WHERE business_id = p_business;
    DELETE FROM public.bank_connection_accounts WHERE business_id = p_business;
    DELETE FROM public.bank_connections WHERE business_id = p_business;
    DELETE FROM public.bank_applications WHERE business_id = p_business;
    DELETE FROM public.year_reopenings WHERE business_id = p_business;
    DELETE FROM public.year_closings WHERE business_id = p_business;
    DELETE FROM public.filed_statements WHERE business_id = p_business;
    DELETE FROM public.manual_amounts WHERE business_id = p_business;
    DELETE FROM public.tax_year_assignments WHERE business_id = p_business;
    DELETE FROM public.asset_disposals WHERE business_id = p_business;
    DELETE FROM public.asset_reversals WHERE business_id = p_business;
    DELETE FROM public.assets WHERE business_id = p_business;
    DELETE FROM public.write_offs WHERE business_id = p_business;
    DELETE FROM public.booking_lines WHERE business_id = p_business;
    DELETE FROM public.booking_receipt_changes WHERE business_id = p_business;
    DELETE FROM public.bookings WHERE business_id = p_business;
    DELETE FROM public.document_xmls WHERE business_id = p_business;
    DELETE FROM public.document_pdfs WHERE business_id = p_business;
    DELETE FROM public.quote_requests WHERE business_id = p_business;
    DELETE FROM public.document_lines WHERE business_id = p_business;
    DELETE FROM public.documents WHERE business_id = p_business;
    DELETE FROM public.document_numbers WHERE business_id = p_business;
    DELETE FROM public.money_accounts WHERE business_id = p_business;
    DELETE FROM public.customers WHERE business_id = p_business;
    DELETE FROM public.payment_terms WHERE business_id = p_business;
    DELETE FROM public.vat_regime_periods WHERE business_id = p_business;
    DELETE FROM public.invitations WHERE business_id = p_business;
    DELETE FROM public.audit_events WHERE business_id = p_business;
    DELETE FROM public.memberships WHERE business_id = p_business;
    UPDATE public.businesses SET logo_file_id = NULL WHERE id = p_business;
    DELETE FROM public.files WHERE business_id = p_business;
    DELETE FROM public.businesses WHERE id = p_business;
    PERFORM set_config('app.deleted_business', '', true);
    RETURN true;
END $$;
-- +goose StatementEnd
DROP TABLE historical_payments;
ALTER TABLE documents DROP CONSTRAINT documents_quote_status, DROP COLUMN imported_quote_status;
ALTER TABLE documents DROP CONSTRAINT documents_imported,
    ADD CONSTRAINT documents_imported CHECK (NOT imported OR (state = 'issued' AND type IN ('invoice', 'correction'))) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_imported;
ALTER TABLE data_import_rows DROP CONSTRAINT data_import_rows_kind_check,
    ADD CONSTRAINT data_import_rows_kind_check CHECK (kind IN ('customer', 'invoice', 'payment', 'other_income', 'expense', 'asset', 'disposal')) NOT VALID;
ALTER TABLE data_import_rows VALIDATE CONSTRAINT data_import_rows_kind_check;
