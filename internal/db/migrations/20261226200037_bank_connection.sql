-- SPDX-License-Identifier: Elastic-2.0
--
-- The bank connection: the application of a business at Enable Banking, its connections to banks,
-- the accounts of a consent and the syncs that read them. The key of an application and the session
-- of a consent are sealed with a key that the database does not hold.

-- +goose Up
CREATE TABLE bank_applications (
    id             uuid PRIMARY KEY,
    business_id    uuid NOT NULL REFERENCES businesses (id),
    application_id text NOT NULL CHECK (application_id <> ''),
    private_key    bytea NOT NULL,
    key_id         text NOT NULL,
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id),
    UNIQUE (business_id, id)
);
CREATE INDEX bank_applications_created_by_idx ON bank_applications (created_by);

CREATE TABLE bank_connections (
    id                    uuid PRIMARY KEY,
    business_id           uuid NOT NULL REFERENCES businesses (id),
    bank_application_id   uuid,
    bank_name             text NOT NULL CHECK (bank_name <> ''),
    bank_country          text NOT NULL CHECK (bank_country ~ '^[A-Z]{2}$'),
    psu_type              text NOT NULL CHECK (psu_type IN ('business', 'personal')),
    state                 text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'active', 'expired', 'revoked')),
    session_id            bytea,
    key_id                text,
    consent_by            uuid REFERENCES users (id),
    consent_expires_at    timestamptz,
    last_synced_at        timestamptz,
    auth_state_hash       bytea UNIQUE,
    auth_state_user_id    uuid REFERENCES users (id),
    auth_state_expires_at timestamptz,
    -- A removed connection stays for its syncs.
    deleted_at            timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    FOREIGN KEY (business_id, bank_application_id) REFERENCES bank_applications (business_id, id)
        ON DELETE SET NULL (bank_application_id),
    CONSTRAINT bank_connections_session CHECK (num_nulls(session_id, key_id) IN (0, 2)),
    CONSTRAINT bank_connections_active CHECK (state <> 'active' OR num_nulls(session_id, consent_by) = 0)
);
CREATE INDEX bank_connections_application_idx ON bank_connections (business_id, bank_application_id);
CREATE INDEX bank_connections_consent_by_idx ON bank_connections (consent_by);
CREATE INDEX bank_connections_auth_state_user_idx ON bank_connections (auth_state_user_id);

-- The accounts of a consent and the money account each one goes to. NULL is not read.
CREATE TABLE bank_connection_accounts (
    id                  uuid PRIMARY KEY,
    business_id         uuid NOT NULL REFERENCES businesses (id),
    bank_connection_id  uuid NOT NULL,
    -- Valid in one session only.
    provider_uid        text NOT NULL,
    -- Empty when the bank gives none.
    identification_hash text NOT NULL,
    iban                text NOT NULL,
    name                text NOT NULL,
    currency            text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    money_account_id    uuid,
    synced_until        date,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, money_account_id),
    FOREIGN KEY (business_id, bank_connection_id) REFERENCES bank_connections (business_id, id),
    FOREIGN KEY (business_id, money_account_id) REFERENCES money_accounts (business_id, id),
    CONSTRAINT bank_connection_accounts_euro CHECK (money_account_id IS NULL OR currency = 'EUR')
);
CREATE INDEX bank_connection_accounts_connection_idx ON bank_connection_accounts (business_id, bank_connection_id);

CREATE TABLE bank_sync_runs (
    id                 uuid PRIMARY KEY,
    business_id        uuid NOT NULL REFERENCES businesses (id),
    bank_connection_id uuid NOT NULL,
    state              text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'succeeded', 'failed')),
    scheduled          boolean NOT NULL DEFAULT false,
    lease_expires_at   timestamptz,
    error_code         text,
    added_count        integer NOT NULL DEFAULT 0 CHECK (added_count >= 0),
    started_at         timestamptz,
    finished_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    FOREIGN KEY (business_id, bank_connection_id) REFERENCES bank_connections (business_id, id)
);
CREATE INDEX bank_sync_runs_connection_idx ON bank_sync_runs (business_id, bank_connection_id, created_at DESC);
CREATE UNIQUE INDEX bank_sync_runs_active_idx ON bank_sync_runs (bank_connection_id) WHERE state IN ('queued', 'running');
CREATE INDEX bank_sync_runs_queue_idx ON bank_sync_runs (created_at) WHERE state IN ('queued', 'running');

ALTER TABLE bank_imports DROP CONSTRAINT bank_imports_source_check;
ALTER TABLE bank_imports ADD CONSTRAINT bank_imports_source_check
    CHECK (source IN ('n26_csv', 'camt053', 'enable_banking')) NOT VALID;
ALTER TABLE bank_imports VALIDATE CONSTRAINT bank_imports_source_check;
ALTER TABLE bank_transactions DROP CONSTRAINT bank_transactions_source_check;
ALTER TABLE bank_transactions ADD CONSTRAINT bank_transactions_source_check
    CHECK (source IN ('n26_csv', 'camt053', 'enable_banking')) NOT VALID;
ALTER TABLE bank_transactions VALIDATE CONSTRAINT bank_transactions_source_check;

-- +goose StatementBegin
DO $$
DECLARE
    name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['bank_applications', 'bank_connections', 'bank_connection_accounts', 'bank_sync_runs']
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', name);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', name);
        EXECUTE format('CREATE POLICY tenant ON %I USING (business_id = solobill_current_business()) '
            'WITH CHECK (business_id = solobill_current_business())', name);
    END LOOP;
END $$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE ON bank_applications, bank_connections, bank_connection_accounts, bank_sync_runs TO solobill_app;
GRANT DELETE ON bank_applications, bank_connection_accounts TO solobill_app;

-- The worker knows no business before it has a sync to run, and row-level security shows the rows of
-- one business at a time. These two functions return the ids and nothing else.
-- +goose StatementBegin
CREATE FUNCTION solobill_claim_bank_sync(p_lease_seconds integer)
    RETURNS TABLE (id uuid, business_id uuid)
    LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
    UPDATE public.bank_sync_runs r
    SET state = 'running', lease_expires_at = now() + make_interval(secs => p_lease_seconds),
        started_at = COALESCE(r.started_at, now()), updated_at = now()
    WHERE r.id = (
        SELECT q.id FROM public.bank_sync_runs q
        WHERE q.state = 'queued' OR (q.state = 'running' AND q.lease_expires_at < now())
        ORDER BY q.created_at, q.id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    )
    RETURNING r.id, r.business_id
    $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_claim_bank_sync(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_claim_bank_sync(integer) TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_idle_bank_connections(p_idle_seconds integer)
    RETURNS TABLE (id uuid, business_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
    SELECT c.id, c.business_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at FROM public.bank_sync_runs r
        WHERE r.business_id = c.business_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
        AND (latest.state IS NULL OR (latest.state IN ('succeeded', 'failed')
            AND latest.created_at <= now() - make_interval(secs => p_idle_seconds)))
        AND EXISTS (SELECT FROM public.memberships m
            WHERE m.business_id = c.business_id AND m.user_id = c.consent_by AND m.removed_at IS NULL)
        AND EXISTS (SELECT FROM public.bank_connection_accounts a
            JOIN public.money_accounts ma ON ma.business_id = a.business_id AND ma.id = a.money_account_id
            WHERE a.business_id = c.business_id AND a.bank_connection_id = c.id AND ma.archived_at IS NULL)
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
    $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_idle_bank_connections(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_idle_bank_connections(integer) TO solobill_app;

-- +goose Down
-- An imported transaction is never deleted and a removed connection keeps its syncs, so this refuses
-- instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM bank_connections) OR EXISTS (SELECT FROM bank_imports WHERE source = 'enable_banking') THEN
        RAISE EXCEPTION 'bank connections or fetched transactions exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE bank_imports DROP CONSTRAINT bank_imports_source_check;
ALTER TABLE bank_imports ADD CONSTRAINT bank_imports_source_check CHECK (source IN ('n26_csv', 'camt053')) NOT VALID;
ALTER TABLE bank_imports VALIDATE CONSTRAINT bank_imports_source_check;
ALTER TABLE bank_transactions DROP CONSTRAINT bank_transactions_source_check;
ALTER TABLE bank_transactions ADD CONSTRAINT bank_transactions_source_check CHECK (source IN ('n26_csv', 'camt053')) NOT VALID;
ALTER TABLE bank_transactions VALIDATE CONSTRAINT bank_transactions_source_check;
DROP FUNCTION solobill_idle_bank_connections(integer);
DROP FUNCTION solobill_claim_bank_sync(integer);
DROP TABLE bank_sync_runs, bank_connection_accounts, bank_connections, bank_applications;
