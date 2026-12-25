-- SPDX-License-Identifier: Elastic-2.0
--
-- The first schema. The owner of the schema runs it and needs BYPASSRLS. The role solobill_app,
-- which serves the requests, must exist before.

-- +goose Up

-- The functions that find the businesses of a person run as the owner. Without BYPASSRLS they
-- would find nothing and nobody could work, so the migration refuses to start.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = current_user AND (rolbypassrls OR rolsuper)) THEN
        RAISE EXCEPTION 'the role % that runs the migration needs BYPASSRLS', current_user;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_current_business() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.business_id', true), '')::uuid $$;
-- +goose StatementEnd

CREATE TABLE users (
    id         uuid PRIMARY KEY,
    email      text NOT NULL,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_identities (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    issuer     text NOT NULL CHECK (issuer <> ''),
    subject    text NOT NULL CHECK (subject <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);
CREATE INDEX user_identities_user_id_idx ON user_identities (user_id);

CREATE TABLE web_sessions (
    id         uuid PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE,
    user_id    uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX web_sessions_user_id_idx ON web_sessions (user_id);

CREATE TABLE login_attempts (
    id          uuid PRIMARY KEY,
    state_hash  bytea NOT NULL UNIQUE,
    nonce_hash  bytea NOT NULL,
    cookie_hash bytea NOT NULL,
    locale      text NOT NULL CHECK (locale IN ('de-DE', 'en-US')),
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE businesses (
    id                    uuid PRIMARY KEY,
    legal_name            text NOT NULL CHECK (legal_name <> ''),
    street                text NOT NULL,
    line2                 text NOT NULL,
    postal_code           text NOT NULL,
    city                  text NOT NULL,
    country_code          text NOT NULL,
    tax_number            text NOT NULL,
    vat_id                text NOT NULL,
    kleinunternehmer_id   text NOT NULL,
    bank_name             text NOT NULL,
    iban                  text NOT NULL,
    bic                   text NOT NULL,
    email                 text NOT NULL,
    phone                 text NOT NULL,
    website               text NOT NULL,
    footer_text           text NOT NULL,
    default_language      text NOT NULL CHECK (default_language IN ('de-DE', 'en-US')),
    invoice_number_format text NOT NULL CHECK (invoice_number_format <> ''),
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    user_id     uuid NOT NULL REFERENCES users (id),
    role        text NOT NULL CHECK (role IN ('owner', 'member', 'read_only')),
    removed_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, user_id)
);
CREATE INDEX memberships_user_id_idx ON memberships (user_id);

CREATE TABLE invitations (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    email       text NOT NULL CHECK (email <> '' AND email = lower(email)),
    role        text NOT NULL CHECK (role IN ('owner', 'member', 'read_only')),
    claimed_at  timestamptz,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id)
);
CREATE UNIQUE INDEX invitations_open_idx ON invitations (business_id, email)
    WHERE claimed_at IS NULL AND revoked_at IS NULL;
CREATE INDEX invitations_email_idx ON invitations (email) WHERE claimed_at IS NULL AND revoked_at IS NULL;

CREATE TABLE vat_regime_periods (
    id            uuid PRIMARY KEY,
    business_id   uuid NOT NULL REFERENCES businesses (id),
    valid_from    date NOT NULL,
    regime        text NOT NULL CHECK (regime IN ('standard', 'kleinunternehmer')),
    supersedes_id uuid,
    note          text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, supersedes_id),
    FOREIGN KEY (business_id, supersedes_id) REFERENCES vat_regime_periods (business_id, id)
);

CREATE TABLE customers (
    id           uuid PRIMARY KEY,
    business_id  uuid NOT NULL REFERENCES businesses (id),
    name         text NOT NULL CHECK (name <> ''),
    name_line2   text NOT NULL,
    street       text NOT NULL,
    postal_code  text NOT NULL,
    city         text NOT NULL,
    country_code text NOT NULL,
    email        text NOT NULL,
    vat_id       text NOT NULL,
    language     text NOT NULL CHECK (language IN ('de-DE', 'en-US')),
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id)
);

CREATE TABLE documents (
    id                    uuid PRIMARY KEY,
    business_id           uuid NOT NULL REFERENCES businesses (id),
    type                  text NOT NULL CHECK (type IN ('invoice')),
    state                 text NOT NULL CHECK (state IN ('draft', 'issued')),
    customer_id           uuid NOT NULL,
    vat_regime            text NOT NULL CHECK (vat_regime IN ('standard', 'kleinunternehmer')),
    language              text NOT NULL CHECK (language IN ('de-DE', 'en-US')),
    service_date_from     date,
    service_date_to       date,
    due_date              date,
    payment_terms         text NOT NULL,
    notes                 text NOT NULL,
    customer_reference    text NOT NULL,
    revision              bigint NOT NULL CHECK (revision > 0),
    number                bigint CHECK (number > 0),
    number_year           integer,
    display_number        text,
    frozen_payload        bytea,
    frozen_payload_sha256 bytea,
    issue_date            date,
    issued_at             timestamptz,
    issued_by             uuid REFERENCES users (id),
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, display_number),
    FOREIGN KEY (business_id, customer_id) REFERENCES customers (business_id, id),
    CONSTRAINT documents_issued_fields CHECK (
        (state = 'issued' AND num_nulls(number, number_year, display_number, frozen_payload,
            frozen_payload_sha256, issue_date, issued_at, issued_by) = 0)
        OR (state = 'draft' AND num_nonnulls(number, number_year, display_number, frozen_payload,
            frozen_payload_sha256, issue_date, issued_at, issued_by) = 0)
    ),
    CONSTRAINT documents_payload_hash CHECK (frozen_payload_sha256 = sha256(frozen_payload))
);
CREATE INDEX documents_customer_idx ON documents (business_id, customer_id);
CREATE INDEX documents_issued_by_idx ON documents (issued_by);

CREATE TABLE document_lines (
    id                  uuid PRIMARY KEY,
    business_id         uuid NOT NULL REFERENCES businesses (id),
    document_id         uuid NOT NULL,
    position            integer NOT NULL CHECK (position > 0),
    description         text NOT NULL,
    quantity_thousandths bigint NOT NULL CHECK (quantity_thousandths > 0),
    unit                text NOT NULL CHECK (unit IN ('piece', 'hour', 'day', 'month', 'kilometer', 'flat_rate')),
    unit_price_cents    bigint NOT NULL CHECK (unit_price_cents >= 0),
    vat_rate_permyriad  integer NOT NULL CHECK (vat_rate_permyriad BETWEEN 0 AND 10000),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, document_id, position),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id)
);

CREATE TABLE document_numbers (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    type        text NOT NULL CHECK (type IN ('invoice')),
    year        integer NOT NULL,
    last_number bigint NOT NULL CHECK (last_number > 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, type, year)
);

CREATE TABLE document_pdfs (
    id               uuid PRIMARY KEY,
    business_id      uuid NOT NULL REFERENCES businesses (id),
    document_id      uuid NOT NULL,
    content          bytea NOT NULL,
    sha256           bytea NOT NULL CHECK (sha256 = sha256(content)),
    template_version text NOT NULL,
    typst_version    text NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, document_id),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id)
);

CREATE TABLE audit_events (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    actor_id    uuid NOT NULL REFERENCES users (id),
    action      text NOT NULL,
    entity      text NOT NULL,
    entity_id   uuid NOT NULL,
    changes     jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id)
);
CREATE INDEX audit_events_actor_id_idx ON audit_events (actor_id);

-- Guards of what never changes. They bind the owner of the schema too.

-- +goose StatementBegin
CREATE FUNCTION solobill_refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% of % is not allowed', TG_OP, TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_guard_document() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE FUNCTION solobill_guard_line() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE FUNCTION solobill_guard_number() RETURNS trigger LANGUAGE plpgsql AS $$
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

CREATE TRIGGER documents_guard BEFORE UPDATE OR DELETE ON documents
    FOR EACH ROW EXECUTE FUNCTION solobill_guard_document();
CREATE TRIGGER documents_no_truncate BEFORE TRUNCATE ON documents
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER document_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON document_lines
    FOR EACH ROW EXECUTE FUNCTION solobill_guard_line();
CREATE TRIGGER document_lines_no_truncate BEFORE TRUNCATE ON document_lines
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER document_numbers_guard BEFORE UPDATE OR DELETE ON document_numbers
    FOR EACH ROW EXECUTE FUNCTION solobill_guard_number();
CREATE TRIGGER document_numbers_no_truncate BEFORE TRUNCATE ON document_numbers
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER document_pdfs_frozen BEFORE UPDATE OR DELETE ON document_pdfs
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER document_pdfs_no_truncate BEFORE TRUNCATE ON document_pdfs
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER vat_regime_periods_frozen BEFORE UPDATE OR DELETE ON vat_regime_periods
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER vat_regime_periods_no_truncate BEFORE TRUNCATE ON vat_regime_periods
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER audit_events_frozen BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER audit_events_no_truncate BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();

-- Row level security: a request sees the rows of one business.

ALTER TABLE businesses ENABLE ROW LEVEL SECURITY;
ALTER TABLE businesses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON businesses
    USING (id = solobill_current_business()) WITH CHECK (id = solobill_current_business());

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['memberships', 'invitations', 'vat_regime_periods', 'customers', 'documents',
        'document_lines', 'document_numbers', 'document_pdfs', 'audit_events']
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', name);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', name);
        EXECUTE format('CREATE POLICY tenant ON %I USING (business_id = solobill_current_business()) '
            'WITH CHECK (business_id = solobill_current_business())', name);
    END LOOP;
END $$;
-- +goose StatementEnd

-- The lookups before a business is known. They run with the rights of the owner of the schema.

-- +goose StatementBegin
CREATE FUNCTION solobill_user_businesses(p_user uuid)
    RETURNS TABLE (business_id uuid, role text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$ SELECT m.business_id, m.role FROM public.memberships m WHERE m.user_id = p_user AND m.removed_at IS NULL $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION solobill_open_invitations(p_email text)
    RETURNS TABLE (business_id uuid, invitation_id uuid, role text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$ SELECT i.business_id, i.id, i.role FROM public.invitations i
          WHERE i.email = lower(p_email) AND i.claimed_at IS NULL AND i.revoked_at IS NULL $$;
-- +goose StatementEnd

-- What the role of the server may do.

GRANT USAGE ON SCHEMA public TO solobill_app;
GRANT SELECT, INSERT, UPDATE ON users, user_identities, businesses, memberships, invitations, customers,
    document_numbers TO solobill_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON documents, document_lines TO solobill_app;
GRANT SELECT, INSERT, DELETE ON web_sessions, login_attempts TO solobill_app;
GRANT SELECT, INSERT ON audit_events, document_pdfs, vat_regime_periods TO solobill_app;
REVOKE ALL ON FUNCTION solobill_user_businesses(uuid), solobill_open_invitations(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_user_businesses(uuid), solobill_open_invitations(text) TO solobill_app;

-- +goose Down

DROP FUNCTION solobill_open_invitations(text);
DROP FUNCTION solobill_user_businesses(uuid);
DROP TABLE audit_events, document_pdfs, document_numbers, document_lines, documents, customers,
    vat_regime_periods, invitations, memberships, businesses, login_attempts, web_sessions,
    user_identities, users;
DROP FUNCTION solobill_guard_number();
DROP FUNCTION solobill_guard_line();
DROP FUNCTION solobill_guard_document();
DROP FUNCTION solobill_refuse_change();
DROP FUNCTION solobill_current_business();
REVOKE USAGE ON SCHEMA public FROM solobill_app;
