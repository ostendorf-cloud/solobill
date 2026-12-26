-- SPDX-License-Identifier: Elastic-2.0
--
-- The register of assets. An entry, its reversal and a disposal are never changed. The schedules are
-- computed and not stored.

-- +goose Up
CREATE TABLE assets (
    id                  uuid PRIMARY KEY,
    business_id         uuid NOT NULL REFERENCES businesses (id),
    name                text NOT NULL CHECK (name <> ''),
    asset_group         text NOT NULL CHECK (asset_group IN ('intangible', 'vehicle', 'office_equipment', 'other_movable')),
    method              text NOT NULL CHECK (method IN ('linear', 'degressive', 'low_value', 'pool', 'one_year')),
    acquired_on         date NOT NULL,
    useful_life_months  integer CHECK (useful_life_months BETWEEN 1 AND 600),
    gross_cents         bigint NOT NULL CHECK (gross_cents > 0),
    vat_cents           bigint NOT NULL CHECK (vat_cents >= 0 AND vat_cents < gross_cents),
    cost_cents          bigint NOT NULL,
    booking_id          uuid,
    booking_position    integer,
    opening_year        integer,
    opening_value_cents bigint,
    created_by          uuid NOT NULL REFERENCES users (id),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    FOREIGN KEY (business_id, booking_id, booking_position) REFERENCES booking_lines (business_id, booking_id, position),
    CONSTRAINT assets_cost CHECK (cost_cents IN (gross_cents, gross_cents - vat_cents)),
    CONSTRAINT assets_life CHECK ((method IN ('linear', 'degressive')) = (useful_life_months IS NOT NULL)),
    CONSTRAINT assets_movable CHECK (asset_group <> 'intangible' OR method IN ('linear', 'one_year')),
    CONSTRAINT assets_source CHECK (num_nonnulls(booking_id, booking_position) = 2 AND num_nulls(opening_year, opening_value_cents) = 2
        OR num_nulls(booking_id, booking_position) = 2 AND num_nonnulls(opening_year, opening_value_cents) = 2),
    CONSTRAINT assets_opening CHECK (opening_value_cents BETWEEN 0 AND cost_cents
        AND opening_year > extract(year FROM acquired_on))
);
CREATE INDEX assets_booking_idx ON assets (business_id, booking_id, booking_position);
CREATE INDEX assets_created_by_idx ON assets (created_by);

CREATE TABLE asset_reversals (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    asset_id    uuid NOT NULL,
    created_by  uuid NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, asset_id),
    FOREIGN KEY (business_id, asset_id) REFERENCES assets (business_id, id)
);
CREATE INDEX asset_reversals_created_by_idx ON asset_reversals (created_by);

CREATE TABLE asset_disposals (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    asset_id    uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('sale', 'loss', 'withdrawal')),
    disposed_on date NOT NULL,
    value_cents bigint CHECK (value_cents >= 0),
    reverses_id uuid CHECK (reverses_id <> id),
    created_by  uuid NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, reverses_id),
    FOREIGN KEY (business_id, asset_id) REFERENCES assets (business_id, id),
    FOREIGN KEY (business_id, reverses_id) REFERENCES asset_disposals (business_id, id),
    CONSTRAINT asset_disposals_value CHECK ((kind = 'withdrawal') = (value_cents IS NOT NULL))
);
CREATE INDEX asset_disposals_asset_idx ON asset_disposals (business_id, asset_id);
CREATE INDEX asset_disposals_created_by_idx ON asset_disposals (created_by);

ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON assets USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER assets_frozen BEFORE UPDATE OR DELETE ON assets
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER assets_no_truncate BEFORE TRUNCATE ON assets
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON assets TO solobill_app;

ALTER TABLE asset_reversals ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_reversals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_reversals USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER asset_reversals_frozen BEFORE UPDATE OR DELETE ON asset_reversals
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER asset_reversals_no_truncate BEFORE TRUNCATE ON asset_reversals
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON asset_reversals TO solobill_app;

ALTER TABLE asset_disposals ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_disposals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_disposals USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER asset_disposals_frozen BEFORE UPDATE OR DELETE ON asset_disposals
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER asset_disposals_no_truncate BEFORE TRUNCATE ON asset_disposals
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON asset_disposals TO solobill_app;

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
        'other_travel_costs', 'asset_purchase'));

-- +goose Down
-- An entry and the line of a purchase are never deleted, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM assets) OR EXISTS (SELECT FROM booking_lines WHERE category = 'asset_purchase') THEN
        RAISE EXCEPTION 'assets exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE asset_disposals;
DROP TABLE asset_reversals;
DROP TABLE assets;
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
