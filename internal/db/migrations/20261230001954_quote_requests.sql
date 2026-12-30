-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE quote_requests (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    request_key uuid NOT NULL,
    request_digest bytea NOT NULL CHECK (octet_length(request_digest) = 32),
    document_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, request_key),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id) ON DELETE SET NULL (document_id)
);
CREATE INDEX quote_requests_document ON quote_requests (business_id, document_id);
ALTER TABLE quote_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE quote_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON quote_requests USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
GRANT SELECT, INSERT ON quote_requests TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_clear_reason() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.discount_percent_permyriad IS NULL AND NEW.discount_amount_cents IS NULL
        AND NEW.discount_reason IS NOT DISTINCT FROM OLD.discount_reason THEN
        NEW.discount_reason := NULL;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

ALTER TABLE documents ADD COLUMN discount_reason text,
    ADD CONSTRAINT documents_reason CHECK (discount_reason IS NULL OR
        (discount_reason ~ '[^[:space:]]' AND num_nonnulls(discount_percent_permyriad, discount_amount_cents) = 1)) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_reason;
CREATE TRIGGER clear_reason BEFORE UPDATE ON documents FOR EACH ROW EXECUTE FUNCTION solobill_clear_reason();

ALTER TABLE document_lines ADD COLUMN discount_reason text,
    ADD CONSTRAINT document_lines_reason CHECK (discount_reason IS NULL OR
        (discount_reason ~ '[^[:space:]]' AND num_nonnulls(discount_percent_permyriad, discount_amount_cents) = 1)) NOT VALID;
ALTER TABLE document_lines VALIDATE CONSTRAINT document_lines_reason;
CREATE TRIGGER clear_reason BEFORE UPDATE ON document_lines FOR EACH ROW EXECUTE FUNCTION solobill_clear_reason();

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('solobill_handover.requests') IS NOT NULL THEN
        INSERT INTO quote_requests (id, business_id, request_key, request_digest, document_id, created_at, updated_at)
        SELECT r.id, r.business_id, r.request_key, r.request_digest, d.id, r.created_at, r.updated_at
        FROM solobill_handover.requests r
        JOIN businesses b ON b.id = r.business_id
        LEFT JOIN documents d ON d.business_id = r.business_id AND d.id = r.document_id AND d.type = 'offer';
        ALTER TABLE documents DISABLE TRIGGER documents_guard;
        UPDATE documents d SET discount_reason = r.discount_reason FROM solobill_handover.documents r
        WHERE (d.business_id, d.id) = (r.business_id, r.id)
            AND d.discount_percent_permyriad IS NOT DISTINCT FROM r.discount_percent_permyriad
            AND d.discount_amount_cents IS NOT DISTINCT FROM r.discount_amount_cents;
        ALTER TABLE documents ENABLE TRIGGER documents_guard;
        ALTER TABLE document_lines DISABLE TRIGGER document_lines_guard;
        UPDATE document_lines d SET discount_reason = r.discount_reason FROM solobill_handover.document_lines r
        WHERE (d.business_id, d.id) = (r.business_id, r.id)
            AND d.discount_percent_permyriad IS NOT DISTINCT FROM r.discount_percent_permyriad
            AND d.discount_amount_cents IS NOT DISTINCT FROM r.discount_amount_cents;
        ALTER TABLE document_lines ENABLE TRIGGER document_lines_guard;
        DROP TABLE solobill_handover.documents, solobill_handover.document_lines, solobill_handover.requests;
        DROP SCHEMA solobill_handover;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_check_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT FROM documents WHERE business_id = NEW.business_id AND id = NEW.document_id
        AND type = 'offer' AND state = 'draft' FOR SHARE) THEN
        RAISE EXCEPTION 'a new request needs a draft quote' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER check_request BEFORE INSERT ON quote_requests FOR EACH ROW EXECUTE FUNCTION solobill_check_request();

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

-- +goose Down
LOCK TABLE documents, document_lines, quote_requests IN ACCESS EXCLUSIVE MODE;
CREATE SCHEMA solobill_handover;
REVOKE ALL ON SCHEMA solobill_handover FROM PUBLIC, solobill_app;
CREATE TABLE solobill_handover.requests AS
    SELECT id, business_id, request_key, request_digest, document_id, created_at, updated_at FROM quote_requests;
CREATE TABLE solobill_handover.documents AS
    SELECT id, business_id, discount_percent_permyriad, discount_amount_cents, discount_reason
    FROM documents WHERE discount_reason IS NOT NULL;
DROP TRIGGER clear_reason ON documents;
ALTER TABLE documents DROP COLUMN discount_reason;
CREATE TABLE solobill_handover.document_lines AS
    SELECT id, business_id, discount_percent_permyriad, discount_amount_cents, discount_reason
    FROM document_lines WHERE discount_reason IS NOT NULL;
DROP TRIGGER clear_reason ON document_lines;
ALTER TABLE document_lines DROP COLUMN discount_reason;
ALTER TABLE solobill_handover.requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE solobill_handover.requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON solobill_handover.requests USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE INDEX ON solobill_handover.requests (business_id);
ALTER TABLE solobill_handover.documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE solobill_handover.documents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON solobill_handover.documents USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE INDEX ON solobill_handover.documents (business_id);
ALTER TABLE solobill_handover.document_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE solobill_handover.document_lines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON solobill_handover.document_lines USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE INDEX ON solobill_handover.document_lines (business_id);
-- Empty installations must still support a rollback all the way to an empty database.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM solobill_handover.requests) OR EXISTS (SELECT FROM solobill_handover.documents)
        OR EXISTS (SELECT FROM solobill_handover.document_lines) THEN
        ALTER TABLE solobill_handover.requests ADD FOREIGN KEY (business_id) REFERENCES public.businesses (id) ON DELETE CASCADE;
        ALTER TABLE solobill_handover.documents ADD FOREIGN KEY (business_id) REFERENCES public.businesses (id) ON DELETE CASCADE;
        ALTER TABLE solobill_handover.document_lines ADD FOREIGN KEY (business_id) REFERENCES public.businesses (id) ON DELETE CASCADE;
    ELSE
        DROP TABLE solobill_handover.documents, solobill_handover.document_lines, solobill_handover.requests;
        DROP SCHEMA solobill_handover;
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE quote_requests;
DROP FUNCTION solobill_check_request(), solobill_clear_reason();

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
    DELETE FROM public.bookings WHERE business_id = p_business;
    DELETE FROM public.document_xmls WHERE business_id = p_business;
    DELETE FROM public.document_pdfs WHERE business_id = p_business;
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
