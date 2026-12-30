-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE bookings DROP CONSTRAINT bookings_receipt,
    ADD CONSTRAINT bookings_receipt CHECK (kind = 'other_income' OR (kind = 'expense') = (receipt_id IS NOT NULL)) NOT VALID;

CREATE TABLE booking_receipt_changes (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    booking_id uuid NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    receipt_id uuid,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (business_id, booking_id) REFERENCES bookings (business_id, id),
    FOREIGN KEY (business_id, receipt_id) REFERENCES files (business_id, id),
    UNIQUE (business_id, booking_id, revision)
);
CREATE INDEX booking_receipt_changes_file ON booking_receipt_changes (business_id, receipt_id);
CREATE INDEX booking_receipt_changes_actor ON booking_receipt_changes (created_by);
ALTER TABLE booking_receipt_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_receipt_changes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_receipt_changes USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER booking_receipt_changes_frozen BEFORE UPDATE OR DELETE ON booking_receipt_changes
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER booking_receipt_changes_no_truncate BEFORE TRUNCATE ON booking_receipt_changes
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON booking_receipt_changes TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_guard_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    y integer;
BEGIN
    PERFORM FROM businesses WHERE id = NEW.business_id FOR NO KEY UPDATE;
    IF NEW.receipt_id IS NOT NULL AND EXISTS (
        SELECT FROM files WHERE business_id = NEW.business_id AND id = NEW.receipt_id AND purpose <> 'receipt'
    ) THEN
        RAISE EXCEPTION 'expected a receipt' USING ERRCODE = 'check_violation';
    END IF;
    IF TG_TABLE_NAME = 'booking_receipt_changes' THEN
        IF NOT EXISTS (
            SELECT FROM bookings b WHERE b.business_id = NEW.business_id AND b.id = NEW.booking_id
                AND (b.kind = 'other_income' OR (b.kind = 'expense' AND NEW.receipt_id IS NOT NULL))
                AND b.reverses_id IS NULL AND NOT EXISTS (
                    SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
        ) THEN
            RAISE EXCEPTION 'cannot change this receipt' USING ERRCODE = 'check_violation';
        END IF;
        y := solobill_tax_year(NEW.business_id, NEW.booking_id);
        PERFORM solobill_require_open(NEW.business_id, y, y);
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER booking_receipt_changes_guard BEFORE INSERT ON booking_receipt_changes
    FOR EACH ROW EXECUTE FUNCTION solobill_guard_receipt();
CREATE TRIGGER bookings_receipt_guard BEFORE INSERT ON bookings
    FOR EACH ROW WHEN (NEW.receipt_id IS NOT NULL) EXECUTE FUNCTION solobill_guard_receipt();

-- A missing revision and a revision that removed the receipt are different.
CREATE VIEW current_booking_receipts WITH (security_invoker = true) AS
SELECT b.business_id, b.id,
    (b.reverses_id IS NULL AND NOT EXISTS (
        SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id
    ))::boolean AS active,
    CASE WHEN c.revision IS NULL THEN b.receipt_id ELSE c.receipt_id END::uuid AS receipt_id
FROM bookings b LEFT JOIN LATERAL (
    SELECT revision, receipt_id FROM booking_receipt_changes
    WHERE business_id = b.business_id AND booking_id = b.id ORDER BY revision DESC LIMIT 1
) c ON true;
GRANT SELECT ON current_booking_receipts TO solobill_app;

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

-- +goose Down
LOCK TABLE bookings, booking_receipt_changes IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM booking_receipt_changes) OR EXISTS (
        SELECT FROM bookings WHERE kind = 'other_income' AND receipt_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'receipt links exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP VIEW current_booking_receipts;
DROP TRIGGER bookings_receipt_guard ON bookings;
DROP TABLE booking_receipt_changes;
DROP FUNCTION solobill_guard_receipt();
ALTER TABLE bookings DROP CONSTRAINT bookings_receipt,
    ADD CONSTRAINT bookings_receipt CHECK ((kind = 'expense') = (receipt_id IS NOT NULL));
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
