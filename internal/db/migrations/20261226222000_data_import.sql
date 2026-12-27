-- SPDX-License-Identifier: Elastic-2.0
--
-- The import of earlier years: imported documents, what a second run compares with, and the figures
-- of the filed income surplus statements.

-- +goose Up
-- The default keeps the previous version of the program working.
ALTER TABLE documents ADD COLUMN imported boolean NOT NULL DEFAULT false;
ALTER TABLE documents ADD CONSTRAINT documents_imported
    CHECK (NOT imported OR (state = 'issued' AND type IN ('invoice', 'correction'))) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_imported;

CREATE TABLE data_imports (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    original_name  text NOT NULL,
    content_sha256 bytea NOT NULL CHECK (octet_length(content_sha256) = 32),
    added_count    integer NOT NULL CHECK (added_count > 0),
    known_count    integer NOT NULL CHECK (known_count >= 0),
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id)
);
CREATE INDEX data_imports_created_by_idx ON data_imports (created_by);

-- What a second run compares with. content is the normalized row as JSON.
CREATE TABLE data_import_rows (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    data_import_id uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('customer', 'invoice', 'payment', 'other_income', 'expense', 'asset', 'disposal')),
    reference      text NOT NULL CHECK (reference <> ''),
    content        text NOT NULL,
    file_sha256    bytea CHECK (octet_length(file_sha256) = 32),
    -- The row it became: a customer, document, booking or asset. A disposal names its asset.
    entity_id      uuid NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, kind, reference),
    -- Checked at commit: the row of the import is written after its rows, when its counts are known.
    FOREIGN KEY (business_id, data_import_id) REFERENCES data_imports (business_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX data_import_rows_import_idx ON data_import_rows (business_id, data_import_id);

CREATE TABLE filed_statements (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    tax_year       integer NOT NULL CHECK (tax_year BETWEEN 2000 AND 2999),
    revision       integer NOT NULL CHECK (revision > 0),
    figures        bytea NOT NULL,
    figures_sha256 bytea NOT NULL CHECK (figures_sha256 = sha256(figures)),
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, tax_year, revision)
);
CREATE INDEX filed_statements_created_by_idx ON filed_statements (created_by);

-- NULL: the year was closed without filed figures.
ALTER TABLE year_closings ADD COLUMN filed_statement_id uuid,
    ADD CONSTRAINT year_closings_filed_fkey FOREIGN KEY (business_id, filed_statement_id)
        REFERENCES filed_statements (business_id, id);
CREATE INDEX year_closings_filed_idx ON year_closings (business_id, filed_statement_id);

-- The same as before, with filed_statements beside manual_amounts.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_year() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    y integer;
BEGIN
    CASE TG_TABLE_NAME
    WHEN 'bookings' THEN
        IF NEW.reverses_id IS NULL THEN
            y := extract(year FROM NEW.payment_date);
        ELSE
            PERFORM 1 FROM businesses WHERE id = NEW.business_id FOR SHARE;
            y := solobill_tax_year(NEW.business_id, NEW.reverses_id);
        END IF;
        PERFORM solobill_require_open(NEW.business_id, y, y);
    WHEN 'tax_year_assignments' THEN
        PERFORM 1 FROM businesses WHERE id = NEW.business_id FOR SHARE;
        y := solobill_tax_year(NEW.business_id, NEW.booking_id);
        PERFORM solobill_require_open(NEW.business_id, y, y);
        PERFORM solobill_require_open(NEW.business_id, NEW.tax_year, NEW.tax_year);
    WHEN 'manual_amounts', 'year_closings', 'filed_statements' THEN
        PERFORM solobill_require_open(NEW.business_id, NEW.tax_year, NEW.tax_year);
    WHEN 'assets' THEN
        PERFORM solobill_require_open(NEW.business_id,
            COALESCE(NEW.opening_year, extract(year FROM NEW.acquired_on)::integer), 2999);
    WHEN 'asset_reversals' THEN
        SELECT COALESCE(a.opening_year, extract(year FROM a.acquired_on)::integer) INTO y
            FROM assets a WHERE a.business_id = NEW.business_id AND a.id = NEW.asset_id;
        PERFORM solobill_require_open(NEW.business_id, y, 2999);
    WHEN 'asset_disposals' THEN
        PERFORM solobill_require_open(NEW.business_id, extract(year FROM NEW.disposed_on)::integer, 2999);
    END CASE;
    RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER filed_statements_open_year BEFORE INSERT ON filed_statements
    FOR EACH ROW EXECUTE FUNCTION solobill_guard_year();

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['data_imports', 'data_import_rows', 'filed_statements']
    LOOP
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW '
            'EXECUTE FUNCTION solobill_refuse_change()', name || '_frozen', name);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT '
            'EXECUTE FUNCTION solobill_refuse_change()', name || '_no_truncate', name);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', name);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', name);
        EXECUTE format('CREATE POLICY tenant ON %I USING (business_id = solobill_current_business()) '
            'WITH CHECK (business_id = solobill_current_business())', name);
    END LOOP;
END $$;
-- +goose StatementEnd

GRANT SELECT, INSERT ON data_imports, data_import_rows, filed_statements TO solobill_app;

-- +goose Down
-- An import, filed figures and an issued document are never deleted, so this refuses instead of
-- losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM data_imports) OR EXISTS (SELECT FROM filed_statements)
        OR EXISTS (SELECT FROM documents WHERE imported) THEN
        RAISE EXCEPTION 'imports, filed figures or imported documents exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION solobill_guard_year() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    y integer;
BEGIN
    CASE TG_TABLE_NAME
    WHEN 'bookings' THEN
        IF NEW.reverses_id IS NULL THEN
            y := extract(year FROM NEW.payment_date);
        ELSE
            PERFORM 1 FROM businesses WHERE id = NEW.business_id FOR SHARE;
            y := solobill_tax_year(NEW.business_id, NEW.reverses_id);
        END IF;
        PERFORM solobill_require_open(NEW.business_id, y, y);
    WHEN 'tax_year_assignments' THEN
        PERFORM 1 FROM businesses WHERE id = NEW.business_id FOR SHARE;
        y := solobill_tax_year(NEW.business_id, NEW.booking_id);
        PERFORM solobill_require_open(NEW.business_id, y, y);
        PERFORM solobill_require_open(NEW.business_id, NEW.tax_year, NEW.tax_year);
    WHEN 'manual_amounts', 'year_closings' THEN
        PERFORM solobill_require_open(NEW.business_id, NEW.tax_year, NEW.tax_year);
    WHEN 'assets' THEN
        PERFORM solobill_require_open(NEW.business_id,
            COALESCE(NEW.opening_year, extract(year FROM NEW.acquired_on)::integer), 2999);
    WHEN 'asset_reversals' THEN
        SELECT COALESCE(a.opening_year, extract(year FROM a.acquired_on)::integer) INTO y
            FROM assets a WHERE a.business_id = NEW.business_id AND a.id = NEW.asset_id;
        PERFORM solobill_require_open(NEW.business_id, y, 2999);
    WHEN 'asset_disposals' THEN
        PERFORM solobill_require_open(NEW.business_id, extract(year FROM NEW.disposed_on)::integer, 2999);
    END CASE;
    RETURN NEW;
END $$;
-- +goose StatementEnd
ALTER TABLE year_closings DROP COLUMN filed_statement_id;
DROP TABLE filed_statements, data_import_rows, data_imports;
ALTER TABLE documents DROP COLUMN imported;
