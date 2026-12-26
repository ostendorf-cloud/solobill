-- SPDX-License-Identifier: Elastic-2.0
--
-- Money accounts, bookings with their lines, and write-offs.

-- +goose Up
CREATE TABLE money_accounts (
    id          uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    type        text NOT NULL CHECK (type IN ('bank', 'cash', 'other')),
    name        text NOT NULL CHECK (name <> ''),
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id)
);

CREATE TABLE bookings (
    id                uuid PRIMARY KEY,
    business_id       uuid NOT NULL REFERENCES businesses (id),
    kind              text NOT NULL CHECK (kind IN ('payment', 'other_income')),
    document_id       uuid,
    money_account_id  uuid NOT NULL,
    payment_date      date NOT NULL,
    service_date_from date,
    service_date_to   date,
    gross_cents       bigint NOT NULL CHECK (gross_cents <> 0),
    line_count        integer NOT NULL CHECK (line_count > 0),
    description       text NOT NULL,
    reverses_id       uuid CHECK (reverses_id <> id),
    created_by        uuid NOT NULL REFERENCES users (id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, reverses_id),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id),
    FOREIGN KEY (business_id, money_account_id) REFERENCES money_accounts (business_id, id),
    FOREIGN KEY (business_id, reverses_id) REFERENCES bookings (business_id, id),
    CONSTRAINT bookings_document CHECK ((kind = 'payment') = (document_id IS NOT NULL)),
    CONSTRAINT bookings_other_income CHECK (
        kind <> 'other_income' OR (description <> '' AND (gross_cents > 0) = (reverses_id IS NULL))
    ),
    CONSTRAINT bookings_service_dates CHECK (
        num_nulls(service_date_from, service_date_to) IN (0, 2) AND service_date_from <= service_date_to
    )
);
CREATE INDEX bookings_document_idx ON bookings (business_id, document_id);
CREATE INDEX bookings_money_account_idx ON bookings (business_id, money_account_id);
CREATE INDEX bookings_created_by_idx ON bookings (created_by);

CREATE TABLE booking_lines (
    id                 uuid PRIMARY KEY,
    business_id        uuid NOT NULL REFERENCES businesses (id),
    booking_id         uuid NOT NULL,
    position           integer NOT NULL CHECK (position > 0),
    category           text NOT NULL CHECK (category IN ('small_business_income', 'taxable_income',
        'tax_free_income', 'vat_refund', 'asset_sale')),
    vat_rate_permyriad integer NOT NULL CHECK (vat_rate_permyriad BETWEEN 0 AND 10000),
    net_cents          bigint NOT NULL,
    vat_cents          bigint NOT NULL,
    gross_cents        bigint NOT NULL CHECK (gross_cents = net_cents + vat_cents),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, booking_id, position),
    FOREIGN KEY (business_id, booking_id) REFERENCES bookings (business_id, id),
    CONSTRAINT booking_lines_no_vat CHECK (vat_rate_permyriad > 0 OR vat_cents = 0)
);

CREATE TABLE write_offs (
    id           uuid PRIMARY KEY,
    business_id  uuid NOT NULL REFERENCES businesses (id),
    document_id  uuid NOT NULL,
    amount_cents bigint NOT NULL CHECK (amount_cents <> 0),
    reason       text NOT NULL,
    reverses_id  uuid CHECK (reverses_id <> id),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, reverses_id),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id),
    FOREIGN KEY (business_id, reverses_id) REFERENCES write_offs (business_id, id),
    CONSTRAINT write_offs_reversal CHECK ((amount_cents < 0) = (reverses_id IS NOT NULL)),
    CONSTRAINT write_offs_reason CHECK (reason <> '' OR reverses_id IS NOT NULL)
);
CREATE INDEX write_offs_document_idx ON write_offs (business_id, document_id);
CREATE INDEX write_offs_created_by_idx ON write_offs (created_by);

-- A booking is whole when its transaction ends: as many lines as it says, which add up to it. As
-- neither can change afterwards, no line is ever added later.
-- +goose StatementBegin
CREATE FUNCTION solobill_check_booking() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    booking uuid;
BEGIN
    IF TG_TABLE_NAME = 'bookings' THEN
        booking := NEW.id;
    ELSE
        booking := NEW.booking_id;
    END IF;
    IF NOT EXISTS (SELECT FROM bookings b WHERE b.business_id = NEW.business_id AND b.id = booking
        AND (b.line_count, b.gross_cents) = (SELECT count(*), sum(l.gross_cents) FROM booking_lines l
            WHERE l.business_id = b.business_id AND l.booking_id = b.id)) THEN
        RAISE EXCEPTION 'the lines of a booking do not add up to it' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER bookings_whole AFTER INSERT ON bookings
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION solobill_check_booking();
CREATE CONSTRAINT TRIGGER booking_lines_whole AFTER INSERT ON booking_lines
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION solobill_check_booking();

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['bookings', 'booking_lines', 'write_offs']
    LOOP
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW '
            'EXECUTE FUNCTION solobill_refuse_change()', name || '_frozen', name);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT '
            'EXECUTE FUNCTION solobill_refuse_change()', name || '_no_truncate', name);
    END LOOP;
    FOREACH name IN ARRAY ARRAY['money_accounts', 'bookings', 'booking_lines', 'write_offs']
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', name);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', name);
        EXECUTE format('CREATE POLICY tenant ON %I USING (business_id = solobill_current_business()) '
            'WITH CHECK (business_id = solobill_current_business())', name);
    END LOOP;
END $$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE ON money_accounts TO solobill_app;
GRANT SELECT, INSERT ON bookings, booking_lines, write_offs TO solobill_app;

-- +goose Down
-- A booking is never deleted, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM money_accounts) OR EXISTS (SELECT FROM bookings) OR EXISTS (SELECT FROM write_offs) THEN
        RAISE EXCEPTION 'money accounts, bookings or write-offs exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE write_offs, booking_lines, bookings, money_accounts;
DROP FUNCTION solobill_check_booking();
