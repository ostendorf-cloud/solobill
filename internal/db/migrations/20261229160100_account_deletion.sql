-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE account_deletion_confirmations (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL UNIQUE REFERENCES users (id),
    business_ids uuid[] NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT, INSERT, UPDATE, DELETE ON account_deletion_confirmations TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_deletion_impact(p_user uuid)
RETURNS TABLE (business_id uuid, name text, effect text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    RETURN QUERY SELECT b.id, b.legal_name, CASE
        WHEN others.members = 0 THEN 'delete'
        WHEN m.role = 'owner' AND others.owners = 0 THEN 'blocked'
        ELSE 'leave'
    END
    FROM public.memberships m
    JOIN public.businesses b ON b.id = m.business_id
    CROSS JOIN LATERAL (
        SELECT count(*) AS members, count(*) FILTER (WHERE o.role = 'owner') AS owners
        FROM public.memberships o
        WHERE o.business_id = m.business_id AND o.user_id <> p_user AND o.removed_at IS NULL
          AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = o.user_id)
    ) others
    WHERE m.user_id = p_user AND m.removed_at IS NULL
    ORDER BY b.id;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_user_bank_consents(p_user uuid)
RETURNS TABLE (id uuid, business_id uuid)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    RETURN QUERY SELECT c.id, c.business_id FROM public.bank_connections c
    WHERE c.deleted_at IS NULL AND (c.auth_state_user_id = p_user OR (c.consent_by = p_user AND c.session_id IS NOT NULL))
    ORDER BY c.business_id, c.id;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_deletes_business(p_table oid, p_business uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT p_business::text = current_setting('app.deleted_business', true)
        AND EXISTS (SELECT FROM pg_catalog.pg_class c
            WHERE c.oid = p_table AND pg_catalog.pg_get_userbyid(c.relowner) = current_user)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND TG_LEVEL = 'ROW' THEN
        IF public.solobill_deletes_business(TG_RELID, OLD.business_id) THEN
            RETURN OLD;
        END IF;
    END IF;
    RAISE EXCEPTION '% of % is not allowed', TG_OP, TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND TG_LEVEL = 'ROW' THEN
        IF public.solobill_deletes_business(TG_RELID, OLD.business_id) THEN
            RETURN OLD;
        END IF;
    END IF;
    IF OLD.state = 'issued' THEN
        RAISE EXCEPTION 'an issued document never changes' USING ERRCODE = 'restrict_violation';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- The lock of the parent row lets no line slip in while the document is being issued.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    parent_state text;
BEGIN
    IF TG_OP = 'DELETE' AND TG_LEVEL = 'ROW' THEN
        IF public.solobill_deletes_business(TG_RELID, OLD.business_id) THEN
            RETURN OLD;
        END IF;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        SELECT state INTO parent_state FROM documents WHERE id = OLD.document_id FOR SHARE;
        IF parent_state = 'issued' THEN
            RAISE EXCEPTION 'the lines of an issued document never change' USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        SELECT state INTO parent_state FROM documents WHERE id = NEW.document_id FOR SHARE;
        IF parent_state = 'issued' THEN
            RAISE EXCEPTION 'the lines of an issued document never change' USING ERRCODE = 'restrict_violation';
        END IF;
        RETURN NEW;
    END IF;
    RETURN OLD;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_number() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND TG_LEVEL = 'ROW' THEN
        IF public.solobill_deletes_business(TG_RELID, OLD.business_id) THEN
            RETURN OLD;
        END IF;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'a number counter is never deleted' USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.last_number < OLD.last_number OR NEW.business_id <> OLD.business_id
        OR NEW.type <> OLD.type OR NEW.year <> OLD.year THEN
        RAISE EXCEPTION 'a number counter only goes up' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_delete_business(p_business uuid, p_user uuid)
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

REVOKE ALL ON FUNCTION solobill_deletion_impact(uuid), solobill_user_bank_consents(uuid), solobill_delete_business(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_deletion_impact(uuid), solobill_user_bank_consents(uuid), solobill_delete_business(uuid, uuid) TO solobill_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM account_deletion_confirmations) THEN
        RAISE EXCEPTION 'account deletions are still pending';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% of % is not allowed', TG_OP, TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state = 'issued' THEN
        RAISE EXCEPTION 'an issued document never changes' USING ERRCODE = 'restrict_violation';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- The lock of the parent row lets no line slip in while the document is being issued.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    parent_state text;
BEGIN
    IF TG_OP <> 'INSERT' THEN
        SELECT state INTO parent_state FROM documents WHERE id = OLD.document_id FOR SHARE;
        IF parent_state = 'issued' THEN
            RAISE EXCEPTION 'the lines of an issued document never change' USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        SELECT state INTO parent_state FROM documents WHERE id = NEW.document_id FOR SHARE;
        IF parent_state = 'issued' THEN
            RAISE EXCEPTION 'the lines of an issued document never change' USING ERRCODE = 'restrict_violation';
        END IF;
        RETURN NEW;
    END IF;
    RETURN OLD;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_number() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'a number counter is never deleted' USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.last_number < OLD.last_number OR NEW.business_id <> OLD.business_id
        OR NEW.type <> OLD.type OR NEW.year <> OLD.year THEN
        RAISE EXCEPTION 'a number counter only goes up' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

DROP FUNCTION solobill_delete_business(uuid, uuid);
DROP FUNCTION solobill_deletes_business(oid, uuid);
DROP FUNCTION solobill_user_bank_consents(uuid);
DROP FUNCTION solobill_deletion_impact(uuid);
DROP TABLE account_deletion_confirmations;
