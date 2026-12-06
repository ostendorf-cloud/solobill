-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- Expand step of the global account model (issue #252, ADR 0006 and
-- docs/concepts/registration.md, "Account model"). An account stops
-- belonging to exactly one tenant: it becomes a global login, and a
-- membership says which tenants it may open and in which role.
--
-- This migration only adds. accounts keeps tenant_id, role and
-- oidc_subject, so every query and every foreign key that exists today
-- keeps working while the new tables fill. The destructive rest (copying
-- oidc_subject, moving the passkey tables, dropping the old columns, the
-- global email index) is the contract step, tracked as issue #254.

-- The copy below reads every account row. accounts is under FORCE ROW LEVEL
-- SECURITY, and a role that neither is a superuser nor has BYPASSRLS sees
-- zero rows of it without a tenant scope. The copy would then insert
-- nothing and report success, and every account would lose its tenant
-- access once the contract step lands. So a role that cannot see every row
-- stops the migration here, before anything is created. CI and
-- docker-compose run the migrations as a superuser. A deployment that runs
-- them as an owner role needs BYPASSRLS on it for this one migration.
DO $$
BEGIN
    IF NOT (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user) THEN
        RAISE EXCEPTION 'memberships migration needs a superuser or a BYPASSRLS role, current_user is %', current_user
            USING HINT = 'Row level security would hide every account from the copy below.';
    END IF;
END
$$;

-- memberships says that an account may open a tenant. One row per pair, so
-- the primary key is the pair. tenant_id comes first because every read is
-- "the members of this tenant". The account side has its own index.
--
-- Role and status:
--   * role is 'owner' or 'member', the same two values accounts.role holds.
--   * status is 'active' or 'disabled'. accounts.status also knows
--     'pending', an invitee who has not set both factors yet. That state
--     belongs to the account, not to the access of a tenant, so a pending
--     account maps to an active membership. The account's own status keeps
--     saying that the login is not usable yet.
--
-- The account foreign key is plain, not the composite (tenant_id, id): an
-- account no longer has one tenant, so no such pair is left to point at
-- once the contract step has dropped accounts.tenant_id. ON DELETE CASCADE
-- takes the memberships with their account.
--
-- Nothing deletes a tenant today, so the tenant foreign key has no
-- cascade: removing a tenant that still has members is refused.
CREATE TABLE memberships (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    account_id uuid NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    role text NOT NULL,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, account_id),
    CONSTRAINT memberships_role_check CHECK (role IN ('owner', 'member')),
    CONSTRAINT memberships_status_check CHECK (status IN ('active', 'disabled'))
);

-- "Which tenants may this account open", the tenant list after a login.
CREATE INDEX memberships_account_id_idx ON memberships (account_id);

-- The last owner rule (20261206100001) asks "does this tenant have another
-- active owner" on every change of an owner. The partial index answers it
-- without reading the members.
CREATE INDEX memberships_active_owner_idx ON memberships (tenant_id) WHERE role = 'owner' AND status = 'active';

-- Row level security with the same shape as every other tenant table: see
-- 20261113150832_create_customers.sql for why ENABLE and FORCE are both
-- needed and why NULLIF folds a reverted setting to NULL. This is the
-- plain tenant policy. 20261206100002 widens it by the rows of the own
-- account, once app.account_id exists as a setting. Until then no row of
-- another tenant is visible, which is the safe default.
ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;

CREATE POLICY memberships_tenant_isolation ON memberships
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Copy every existing account into a membership of its own tenant. The
-- account id stays, so sessions and foreign keys keep their meaning. An
-- account that was pending becomes an active membership, see above.
INSERT INTO memberships (tenant_id, account_id, role, status, created_at, updated_at)
SELECT tenant_id, id, role, CASE status WHEN 'disabled' THEN 'disabled' ELSE 'active' END, created_at, updated_at
FROM accounts;

-- A copy that lost a row would show up much later as an account that
-- cannot open its tenant. Count both sides and stop the migration, which
-- dbmate runs in one transaction, so nothing of it is left behind.
DO $$
DECLARE
    account_count bigint;
    membership_count bigint;
BEGIN
    SELECT count(*) INTO account_count FROM accounts;
    SELECT count(*) INTO membership_count FROM memberships;

    IF account_count <> membership_count THEN
        RAISE EXCEPTION 'membership copy is incomplete: % accounts, % memberships', account_count, membership_count;
    END IF;
END
$$;

-- The application still writes accounts.role and accounts.status, since
-- the old code paths (invite accept, account update) have not moved to
-- memberships yet. This trigger mirrors those two columns into the
-- membership of the account's own tenant, so the two never drift while
-- both exist. It runs as the invoking role, under the policy of
-- memberships, which every one of those writes satisfies: they run in the
-- tenant scope of the account they write.
--
-- The upsert also covers an account created after this migration, which
-- has no membership yet. The contract step (issue #254) drops this trigger
-- together with accounts.role.
CREATE FUNCTION memberships_sync_from_accounts() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO memberships (tenant_id, account_id, role, status)
    VALUES (NEW.tenant_id, NEW.id, NEW.role, CASE NEW.status WHEN 'disabled' THEN 'disabled' ELSE 'active' END)
    ON CONFLICT (tenant_id, account_id) DO UPDATE
    SET role = EXCLUDED.role,
        status = EXCLUDED.status,
        updated_at = now();

    RETURN NULL;
END
$$;

CREATE TRIGGER accounts_sync_membership
    AFTER INSERT OR UPDATE OF role, status ON accounts
    FOR EACH ROW EXECUTE FUNCTION memberships_sync_from_accounts();

-- account_identities replaces accounts.oidc_subject. One identity of a
-- provider names one account, whatever tenant it is in: the pair issuer
-- and subject is unique, and it is the primary key. An account may hold
-- several identities, one per provider.
--
-- The issuer comes from OIDC_ISSUER_URL, which a migration cannot read.
-- That is why the rows of oidc_subject are copied by a one off step of the
-- contract issue (#254), and why this table starts empty.
--
-- There is no tenant_id: the table belongs to the account. It is
-- allowlisted in tablesWithoutTenantID of the integration test, and its
-- policy (20261206100002) follows the own account.
CREATE TABLE account_identities (
    issuer text NOT NULL,
    subject text NOT NULL,
    account_id uuid NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issuer, subject),
    CONSTRAINT account_identities_issuer_not_empty CHECK (issuer <> ''),
    CONSTRAINT account_identities_subject_not_empty CHECK (subject <> '')
);

CREATE INDEX account_identities_account_id_idx ON account_identities (account_id);

ALTER TABLE account_identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE account_identities FORCE ROW LEVEL SECURITY;

-- Until 20261206100002 adds the policy for the own account, a policy that
-- admits no row keeps the table closed: with row level security on and no
-- policy, every command is refused, and this says so explicitly.
CREATE POLICY account_identities_closed ON account_identities
    USING (false)
    WITH CHECK (false);

-- The terms record of a tenant: which versions of the terms and the privacy
-- notice its creator accepted, and when. Recorded at tenant creation, with
-- no IP address. A tenant that exists before this migration has no record,
-- and the three columns stay NULL for it. They are all set or all NULL, so
-- a half record cannot exist.
ALTER TABLE tenants
    ADD COLUMN terms_version text,
    ADD COLUMN privacy_version text,
    ADD COLUMN terms_accepted_at timestamptz,
    ADD CONSTRAINT tenants_terms_record_group CHECK (
        (terms_version IS NULL AND privacy_version IS NULL AND terms_accepted_at IS NULL)
        OR (terms_version IS NOT NULL AND privacy_version IS NOT NULL AND terms_accepted_at IS NOT NULL)
    ),
    ADD CONSTRAINT tenants_terms_version_not_empty CHECK (terms_version IS NULL OR terms_version <> ''),
    ADD CONSTRAINT tenants_privacy_version_not_empty CHECK (privacy_version IS NULL OR privacy_version <> '');

-- The pre check of the contract step: one row per address that has an
-- account in more than one tenant, with the number of tenants. Such an
-- address cannot get the global unique email index, so a person merges the
-- accounts by hand first (decision of 2026-12-06).
--
-- Defined here and called by nothing: local databases may hold such
-- addresses today, and a migration that failed on them would block this
-- expand step for no gain. The contract migration calls it and stops on any
-- row.
--
-- It runs as the invoker, so it sees every account only for a role that
-- bypasses row level security, which is the migration role. The application
-- role sees its own tenant only. EXECUTE is taken from PUBLIC for that
-- reason: the answer is a list of addresses.
CREATE FUNCTION account_email_conflicts() RETURNS TABLE (email text, tenant_count bigint)
LANGUAGE sql STABLE AS $$
    SELECT lower(a.email), count(DISTINCT a.tenant_id)
    FROM accounts a
    GROUP BY lower(a.email)
    HAVING count(DISTINCT a.tenant_id) > 1
    ORDER BY lower(a.email)
$$;

REVOKE ALL ON FUNCTION account_email_conflicts() FROM PUBLIC;

-- migrate:down

DROP FUNCTION account_email_conflicts();

ALTER TABLE tenants
    DROP CONSTRAINT tenants_privacy_version_not_empty,
    DROP CONSTRAINT tenants_terms_version_not_empty,
    DROP CONSTRAINT tenants_terms_record_group,
    DROP COLUMN terms_accepted_at,
    DROP COLUMN privacy_version,
    DROP COLUMN terms_version;

DROP TABLE account_identities;

DROP TRIGGER accounts_sync_membership ON accounts;
DROP FUNCTION memberships_sync_from_accounts();

DROP TABLE memberships;
