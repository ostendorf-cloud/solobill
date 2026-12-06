-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- A tenant always keeps at least one active owner (decision of
-- 2026-12-06, docs/concepts/registration.md). The last active owner can
-- neither be downgraded to member, nor be disabled, nor be removed. The
-- rule lives here, in the database, so no code path and no raw statement
-- can break it.
--
-- It fires only when a row that is an active owner now stops being one: an
-- UPDATE that changes role away from 'owner', status away from 'active' or
-- the key, or a DELETE. Every other write passes. A tenant that has no active owner
-- today (an imported or half provisioned one) is therefore not blocked
-- from anything until somebody touches its owner, and creating the first
-- owner is a plain INSERT, which this trigger does not see.
--
-- Two owners who are downgraded at the same moment by two transactions
-- must not both succeed: each would still see the other as an owner. The
-- trigger takes an advisory lock per tenant first. The second transaction
-- waits until the first has committed. Under READ COMMITTED, the check
-- below then runs as a new statement with a new snapshot, and sees the
-- first change. A tenant maps to the lock key through hashtextextended of
-- its id, so two tenants share a key only by a 64 bit hash collision,
-- which costs a wait and nothing else.
--
-- SECURITY DEFINER, with a fixed search_path that names pg_temp last and a
-- schema qualified table, as the PostgreSQL guide "Writing SECURITY DEFINER
-- Functions Safely" asks, so a caller cannot shadow memberships or an
-- operator with an object of its own in a temporary schema. The check has to count the
-- owners of the tenant whoever runs the write. An invoker would count
-- through the policy of memberships, which shows a session scoped to an
-- account only that account's own rows, and the rule would then either
-- refuse a valid change or let an invalid one pass. The function reads one
-- count and changes nothing. It sees every row only when its owner
-- bypasses row level security, the same assumption as
-- 20261206100000_create_memberships.sql.
--
-- The refusal is SQLSTATE 23000 (integrity_constraint_violation) with the
-- constraint name memberships_last_owner, which internal/storage/postgres
-- maps to storage.ErrLastOwner. A DELETE that comes from the cascade of a
-- deleted account fires it too: the last owner's account cannot be
-- deleted either, until the tenant has another owner.
CREATE FUNCTION memberships_keep_last_owner() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF OLD.role <> 'owner' OR OLD.status <> 'active' THEN
        -- Not an active owner before, so nothing is lost.
        IF TG_OP = 'DELETE' THEN
            RETURN OLD;
        END IF;

        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' AND NEW.role = 'owner' AND NEW.status = 'active'
        AND NEW.tenant_id = OLD.tenant_id AND NEW.account_id = OLD.account_id THEN
        -- Still the same active owner. A moved key counts as a removal
        -- from the old tenant and falls through to the check.
        RETURN NEW;
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended('memberships_last_owner:' || OLD.tenant_id::text, 0));

    IF NOT EXISTS (
        SELECT 1
        FROM public.memberships m
        WHERE m.tenant_id = OLD.tenant_id
          AND m.role = 'owner'
          AND m.status = 'active'
          AND m.account_id <> OLD.account_id
    ) THEN
        RAISE EXCEPTION 'a tenant keeps at least one active owner'
            USING ERRCODE = '23000', CONSTRAINT = 'memberships_last_owner';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;

    RETURN NEW;
END
$$;

CREATE TRIGGER memberships_keep_last_owner
    BEFORE UPDATE OR DELETE ON memberships
    FOR EACH ROW EXECUTE FUNCTION memberships_keep_last_owner();

-- migrate:down

DROP TRIGGER memberships_keep_last_owner ON memberships;
DROP FUNCTION memberships_keep_last_owner();
