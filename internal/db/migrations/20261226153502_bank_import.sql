-- SPDX-License-Identifier: Elastic-2.0
--
-- Imported bank transactions, the bookings they are matched with, and their marks.

-- +goose Up
CREATE TABLE bank_imports (
    id                    uuid PRIMARY KEY,
    business_id           uuid NOT NULL REFERENCES businesses (id),
    money_account_id      uuid NOT NULL,
    source                text NOT NULL CHECK (source IN ('n26_csv', 'camt053')),
    original_name         text NOT NULL,
    content               bytea NOT NULL,
    content_sha256        bytea NOT NULL CHECK (content_sha256 = sha256(content)),
    -- Empty when the source names no account.
    account_identifier    text NOT NULL,
    added_count           integer NOT NULL CHECK (added_count >= 0),
    known_count           integer NOT NULL CHECK (known_count >= 0),
    skipped_count         integer NOT NULL CHECK (skipped_count >= 0),
    first_booking_date    date,
    opening_balance_cents bigint,
    closing_balance_cents bigint,
    closing_date          date,
    created_by            uuid NOT NULL REFERENCES users (id),
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, money_account_id, content_sha256),
    FOREIGN KEY (business_id, money_account_id) REFERENCES money_accounts (business_id, id),
    CONSTRAINT bank_imports_closing CHECK (num_nulls(closing_balance_cents, closing_date) IN (0, 2))
);
CREATE INDEX bank_imports_created_by_idx ON bank_imports (created_by);

CREATE TABLE bank_transactions (
    id                      uuid PRIMARY KEY,
    business_id             uuid NOT NULL REFERENCES businesses (id),
    import_id               uuid NOT NULL,
    money_account_id        uuid NOT NULL,
    source                  text NOT NULL CHECK (source IN ('n26_csv', 'camt053')),
    -- What makes the transaction the same as one of an earlier import of this source.
    source_key              bytea NOT NULL CHECK (octet_length(source_key) = 32),
    booking_date            date NOT NULL,
    value_date              date,
    amount_cents            bigint NOT NULL CHECK (amount_cents <> 0),
    counterparty_name       text NOT NULL,
    counterparty_identifier text NOT NULL,
    purpose                 text NOT NULL,
    bank_reference          text NOT NULL,
    bank_code               text NOT NULL,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, money_account_id, source, source_key),
    FOREIGN KEY (business_id, import_id) REFERENCES bank_imports (business_id, id),
    FOREIGN KEY (business_id, money_account_id) REFERENCES money_accounts (business_id, id)
);
CREATE INDEX bank_transactions_import_idx ON bank_transactions (business_id, import_id);
CREATE INDEX bank_transactions_day_idx ON bank_transactions (business_id, money_account_id, booking_date);

-- The newest revision of a booking says which transaction it belongs to. NULL is none.
CREATE TABLE bank_matches (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    booking_id     uuid NOT NULL,
    revision       integer NOT NULL CHECK (revision > 0),
    transaction_id uuid,
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, booking_id, revision),
    FOREIGN KEY (business_id, booking_id) REFERENCES bookings (business_id, id),
    FOREIGN KEY (business_id, transaction_id) REFERENCES bank_transactions (business_id, id)
);
CREATE INDEX bank_matches_transaction_idx ON bank_matches (business_id, transaction_id);
CREATE INDEX bank_matches_created_by_idx ON bank_matches (created_by);

-- The newest revision says what the part of a transaction without a booking is.
CREATE TABLE bank_transaction_marks (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    transaction_id uuid NOT NULL,
    revision       integer NOT NULL CHECK (revision > 0),
    mark           text NOT NULL CHECK (mark IN ('none', 'transfer', 'private')),
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, transaction_id, revision),
    FOREIGN KEY (business_id, transaction_id) REFERENCES bank_transactions (business_id, id)
);
CREATE INDEX bank_transaction_marks_created_by_idx ON bank_transaction_marks (created_by);

-- What the bookings of a transaction add up to. A reversed booking does not count.
-- +goose StatementBegin
CREATE FUNCTION solobill_matched_cents(p_business uuid, p_transaction uuid) RETURNS bigint LANGUAGE sql STABLE AS $$
    SELECT COALESCE(sum(b.gross_cents), 0)::bigint
    FROM bank_matches m JOIN bookings b ON b.business_id = m.business_id AND b.id = m.booking_id
    WHERE m.business_id = p_business AND m.transaction_id = p_transaction
        AND NOT EXISTS (SELECT FROM bank_matches n WHERE n.business_id = m.business_id
            AND n.booking_id = m.booking_id AND n.revision > m.revision)
        AND NOT EXISTS (SELECT FROM bookings r WHERE r.business_id = b.business_id AND r.reverses_id = b.id)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['bank_imports', 'bank_transactions', 'bank_matches', 'bank_transaction_marks']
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

GRANT SELECT, INSERT ON bank_imports, bank_transactions, bank_matches, bank_transaction_marks TO solobill_app;

-- +goose Down
-- An imported transaction is never deleted, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM bank_imports) THEN
        RAISE EXCEPTION 'imported bank transactions exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION solobill_matched_cents(uuid, uuid);
DROP TABLE bank_transaction_marks, bank_matches, bank_transactions, bank_imports;
