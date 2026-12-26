-- SPDX-License-Identifier: Elastic-2.0
--
-- Stored files that never change, the logo of a business and expenses with their receipts.

-- +goose Up
CREATE TABLE files (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    purpose        text NOT NULL CHECK (purpose IN ('receipt', 'logo')),
    object_key     text NOT NULL,
    -- Empty for a folder, which has no versions.
    object_version text NOT NULL,
    sha256         bytea NOT NULL CHECK (octet_length(sha256) = 32),
    size_bytes     bigint NOT NULL CHECK (size_bytes > 0),
    content_type   text NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png', 'application/xml')),
    original_name  text NOT NULL,
    lock_mode      text NOT NULL CHECK (lock_mode IN ('none', 'governance', 'compliance')),
    retain_until   timestamptz NOT NULL,
    uploaded_by    uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    CONSTRAINT files_key CHECK (object_key = business_id::text || '/' || id::text),
    -- A lock holds one version, so a locked file names it.
    CONSTRAINT files_locked_version CHECK (lock_mode = 'none' OR object_version <> '')
);
CREATE INDEX files_sha256_idx ON files (business_id, sha256);
CREATE INDEX files_uploaded_by_idx ON files (uploaded_by);

ALTER TABLE files ENABLE ROW LEVEL SECURITY;
ALTER TABLE files FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON files USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER files_frozen BEFORE UPDATE OR DELETE ON files
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER files_no_truncate BEFORE TRUNCATE ON files
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON files TO solobill_app;

ALTER TABLE businesses ADD COLUMN logo_file_id uuid;
ALTER TABLE businesses ADD CONSTRAINT businesses_logo FOREIGN KEY (id, logo_file_id) REFERENCES files (business_id, id);
CREATE INDEX businesses_logo_idx ON businesses (id, logo_file_id);

ALTER TABLE bookings ADD COLUMN receipt_id uuid;
ALTER TABLE bookings ADD CONSTRAINT bookings_receipt_file FOREIGN KEY (business_id, receipt_id) REFERENCES files (business_id, id);
CREATE INDEX bookings_receipt_idx ON bookings (business_id, receipt_id);
ALTER TABLE bookings DROP CONSTRAINT bookings_kind_check;
ALTER TABLE bookings ADD CONSTRAINT bookings_kind_check CHECK (kind IN ('payment', 'other_income', 'expense'));
ALTER TABLE bookings ADD CONSTRAINT bookings_receipt CHECK ((kind = 'expense') = (receipt_id IS NOT NULL));
-- Money goes out, so an expense is negative and its reversal positive.
ALTER TABLE bookings ADD CONSTRAINT bookings_expense CHECK (
    kind <> 'expense' OR (description <> '' AND (gross_cents < 0) = (reverses_id IS NULL))
);

ALTER TABLE booking_lines DROP CONSTRAINT booking_lines_category_check;
ALTER TABLE booking_lines ADD CONSTRAINT booking_lines_category_check
    CHECK (category IN ('small_business_income', 'taxable_income', 'tax_free_income', 'vat_refund',
        'asset_sale', 'goods', 'external_services', 'staff', 'rent', 'double_household',
        'other_property_costs', 'telecommunication', 'travel', 'training', 'legal_and_tax_advice',
        'equipment_leasing', 'maintenance', 'fees_and_insurance', 'it_costs', 'work_equipment',
        'waste_disposal', 'packaging_and_transport', 'advertising', 'interest_on_assets', 'other_interest',
        'vat_payment', 'other_expenses', 'gifts_non_deductible', 'gifts_deductible', 'meals_non_deductible',
        'meals_deductible', 'home_office_non_deductible', 'home_office_deductible',
        'other_limited_non_deductible', 'other_limited_deductible', 'car_leasing', 'car_taxes_and_insurance',
        'other_travel_costs'));

-- The command verify-files reads the files of every business, and row-level security shows one at
-- a time. This returns the ids of the businesses that have files and nothing else.
-- +goose StatementBegin
CREATE FUNCTION solobill_businesses_with_files()
    RETURNS TABLE (business_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$ SELECT DISTINCT f.business_id FROM public.files f $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_businesses_with_files() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_businesses_with_files() TO solobill_app;

-- +goose Down
-- A stored file is never deleted, and every expense has one, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM files) THEN
        RAISE EXCEPTION 'stored files exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION solobill_businesses_with_files();
ALTER TABLE booking_lines DROP CONSTRAINT booking_lines_category_check;
ALTER TABLE booking_lines ADD CONSTRAINT booking_lines_category_check
    CHECK (category IN ('small_business_income', 'taxable_income', 'tax_free_income', 'vat_refund',
        'asset_sale'));
ALTER TABLE bookings DROP CONSTRAINT bookings_expense;
ALTER TABLE bookings DROP CONSTRAINT bookings_receipt;
ALTER TABLE bookings DROP CONSTRAINT bookings_kind_check;
ALTER TABLE bookings ADD CONSTRAINT bookings_kind_check CHECK (kind IN ('payment', 'other_income'));
ALTER TABLE bookings DROP COLUMN receipt_id;
ALTER TABLE businesses DROP COLUMN logo_file_id;
DROP TABLE files;
