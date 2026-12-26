-- SPDX-License-Identifier: Elastic-2.0
--
-- The tax year of a booking near the turn of the year, amounts entered by hand, and closed years.

-- +goose Up
CREATE TABLE tax_year_assignments (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    booking_id  uuid NOT NULL,
    revision    integer NOT NULL CHECK (revision > 0),
    tax_year    integer NOT NULL CHECK (tax_year BETWEEN 2000 AND 2999),
    created_by  uuid NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, booking_id, revision),
    FOREIGN KEY (business_id, booking_id) REFERENCES bookings (business_id, id)
);
CREATE INDEX tax_year_assignments_created_by_idx ON tax_year_assignments (created_by);

CREATE TABLE manual_amounts (
    id           uuid PRIMARY KEY,
    business_id  uuid NOT NULL REFERENCES businesses (id),
    tax_year     integer NOT NULL CHECK (tax_year BETWEEN 2000 AND 2999),
    key          text NOT NULL CHECK (key IN ('private_car_use', 'other_withdrawals', 'withdrawal_vat',
        'meal_allowances', 'home_office_day_rate', 'home_office_lump_sum', 'private_vehicle_trips', 'commute_costs',
        'commute_allowance')),
    revision     integer NOT NULL CHECK (revision > 0),
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 0 AND 1000000000000),
    note         text NOT NULL CHECK (note <> ''),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, tax_year, key, revision)
);
CREATE INDEX manual_amounts_created_by_idx ON manual_amounts (created_by);

CREATE TABLE year_closings (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    tax_year       integer NOT NULL CHECK (tax_year BETWEEN 2000 AND 2999),
    revision       integer NOT NULL CHECK (revision > 0),
    figures        bytea NOT NULL,
    figures_sha256 bytea NOT NULL CHECK (figures_sha256 = sha256(figures)),
    note           text NOT NULL,
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, tax_year, revision)
);
CREATE INDEX year_closings_created_by_idx ON year_closings (created_by);

CREATE TABLE year_reopenings (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    closing_id  uuid NOT NULL,
    reason      text NOT NULL CHECK (reason <> ''),
    created_by  uuid NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, closing_id),
    FOREIGN KEY (business_id, closing_id) REFERENCES year_closings (business_id, id)
);
CREATE INDEX year_reopenings_created_by_idx ON year_reopenings (created_by);

-- The year a booking counts in: the newest assignment, or the year of the payment. A reversal
-- counts in the year of the booking it reverses.
-- +goose StatementBegin
CREATE FUNCTION solobill_tax_year(p_business uuid, p_booking uuid) RETURNS integer LANGUAGE sql STABLE AS $$
    SELECT COALESCE(
        (SELECT a.tax_year FROM tax_year_assignments a
            WHERE a.business_id = b.business_id AND a.booking_id = COALESCE(b.reverses_id, b.id)
            ORDER BY a.revision DESC LIMIT 1),
        extract(year FROM b.payment_date)::integer)
    FROM bookings b WHERE b.business_id = p_business AND b.id = p_booking
$$;
-- +goose StatementEnd

-- Refuses when a year from p_from to p_to is closed. The lock on the business waits for a closing
-- that is running, and the query after it sees what that closing wrote.
-- +goose StatementBegin
CREATE FUNCTION solobill_require_open(p_business uuid, p_from integer, p_to integer) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    closed integer;
BEGIN
    PERFORM 1 FROM businesses WHERE id = p_business FOR SHARE;
    SELECT min(c.tax_year) INTO closed FROM year_closings c
        WHERE c.business_id = p_business AND c.tax_year BETWEEN p_from AND p_to
            AND NOT EXISTS (SELECT FROM year_reopenings r WHERE r.business_id = c.business_id AND r.closing_id = c.id);
    IF closed IS NOT NULL THEN
        RAISE EXCEPTION 'the year % is closed', closed USING ERRCODE = 'SB001', DETAIL = closed::text;
    END IF;
END $$;
-- +goose StatementEnd

-- An asset and a disposal change every year from their first one on: the schedule goes on, and a
-- pool is released over years. So no year from there on may be closed.
-- +goose StatementBegin
CREATE FUNCTION solobill_guard_year() RETURNS trigger LANGUAGE plpgsql AS $$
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

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['tax_year_assignments', 'manual_amounts', 'year_closings', 'year_reopenings']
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
    FOREACH name IN ARRAY ARRAY['bookings', 'tax_year_assignments', 'manual_amounts', 'year_closings', 'assets',
        'asset_reversals', 'asset_disposals']
    LOOP
        EXECUTE format('CREATE TRIGGER %I BEFORE INSERT ON %I FOR EACH ROW '
            'EXECUTE FUNCTION solobill_guard_year()', name || '_open_year', name);
    END LOOP;
END $$;
-- +goose StatementEnd

GRANT SELECT, INSERT ON tax_year_assignments, manual_amounts, year_closings, year_reopenings TO solobill_app;

-- +goose Down
-- A closed year, an assignment and an amount are never deleted, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM year_closings) OR EXISTS (SELECT FROM tax_year_assignments) OR EXISTS (SELECT FROM manual_amounts) THEN
        RAISE EXCEPTION 'closed years, assignments or amounts exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER bookings_open_year ON bookings;
DROP TRIGGER assets_open_year ON assets;
DROP TRIGGER asset_reversals_open_year ON asset_reversals;
DROP TRIGGER asset_disposals_open_year ON asset_disposals;
DROP TABLE year_reopenings, year_closings, manual_amounts, tax_year_assignments;
DROP FUNCTION solobill_guard_year();
DROP FUNCTION solobill_require_open(uuid, integer, integer);
DROP FUNCTION solobill_tax_year(uuid, uuid);
