-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- Row level security for the global account model (issue #252,
-- docs/concepts/registration.md, "Row level security"). Every tenant table
-- keeps its policy on app.tenant_id, unchanged. This migration only widens
-- the three tables that now also belong to an account.
--
-- A second setting, app.account_id, names the signed in account. Like
-- app.tenant_id it is read with current_setting(..., true) and NULLIF, so a
-- connection that never set it, or one that reverted it to the empty
-- string, sees NULL and therefore no row: see
-- 20261112233249_create_accounts.sql for why NULLIF is needed. Nothing sets
-- app.account_id yet. The scope that does is part of the login issue, and
-- until then these policies behave exactly like the tenant policies they
-- replace.

-- memberships: the members of the active tenant, and the rows of the own
-- account in every tenant (the tenant list after a login).
--
-- One policy per command, because the own account branch is a read branch
-- for everything but a DELETE. SELECT and DELETE admit it: a DELETE through
-- it is how an account leaves a tenant, and the last owner trigger still
-- decides whether that is allowed. INSERT and UPDATE name the active tenant
-- only, so a role or a status of a membership in another tenant cannot be
-- changed from an account scope. A single FOR ALL policy would apply its
-- USING clause to an UPDATE and let the own account branch through.
DROP POLICY memberships_tenant_isolation ON memberships;

CREATE POLICY memberships_select ON memberships FOR SELECT
    USING (
        tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        OR account_id = NULLIF(current_setting('app.account_id', true), '')::uuid
    );

CREATE POLICY memberships_delete ON memberships FOR DELETE
    USING (
        tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        OR account_id = NULLIF(current_setting('app.account_id', true), '')::uuid
    );

CREATE POLICY memberships_insert ON memberships FOR INSERT
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY memberships_update ON memberships FOR UPDATE
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- account_identities: the identities of the own account, nothing else. It
-- has no tenant_id, so an active tenant opens none of it. Both clauses name
-- the account: an identity can only be linked to the signed in account.
DROP POLICY account_identities_closed ON account_identities;

CREATE POLICY account_identities_own_account ON account_identities
    USING (account_id = NULLIF(current_setting('app.account_id', true), '')::uuid)
    WITH CHECK (account_id = NULLIF(current_setting('app.account_id', true), '')::uuid);

-- accounts: the own account, and the accounts that are members of the
-- active tenant. While accounts.tenant_id still exists, the old condition
-- on it stays as the first branch, so every query that works today keeps
-- working. The membership branch is what lets a tenant see an account
-- whose own tenant_id names another tenant, which the old policy hid.
--
-- The EXISTS reads memberships through its policy. That policy does not
-- read accounts, so the two policies cannot recurse into each other.
--
-- WITH CHECK is unchanged: an insert or an update still has to name the
-- active tenant. The contract step (issue #254) simplifies this policy
-- once tenant_id is gone.
DROP POLICY accounts_tenant_isolation ON accounts;

CREATE POLICY accounts_visibility ON accounts
    USING (
        tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        OR id = NULLIF(current_setting('app.account_id', true), '')::uuid
        OR EXISTS (
            SELECT 1
            FROM memberships m
            WHERE m.account_id = accounts.id
              AND m.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
        )
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- migrate:down

DROP POLICY accounts_visibility ON accounts;

CREATE POLICY accounts_tenant_isolation ON accounts
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

DROP POLICY account_identities_own_account ON account_identities;

CREATE POLICY account_identities_closed ON account_identities
    USING (false)
    WITH CHECK (false);

DROP POLICY memberships_update ON memberships;
DROP POLICY memberships_insert ON memberships;
DROP POLICY memberships_delete ON memberships;
DROP POLICY memberships_select ON memberships;

CREATE POLICY memberships_tenant_isolation ON memberships
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
