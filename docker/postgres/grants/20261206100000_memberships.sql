-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- Table grants of the application role for
-- 20261206100000_create_memberships.sql (issue #252). See
-- 20261113160002_base.sql for how these files are applied.
--
-- memberships needs every command. The trigger on accounts upserts into it
-- (INSERT and UPDATE, and SELECT for the conflict check) as the invoking
-- role, a role change or a disable is an UPDATE, and an account that leaves
-- a tenant is a DELETE. The last owner trigger refuses a DELETE or an
-- UPDATE that would leave a tenant without an active owner, so the grant
-- does not let the role remove the last one.
GRANT SELECT, INSERT, UPDATE, DELETE ON memberships TO solobill_app;

-- account_identities is linked (INSERT), read (SELECT) and unlinked
-- (DELETE). A row is never updated: a changed provider subject is a new
-- identity, and a raw UPDATE is refused by this grant itself (SQLSTATE
-- 42501).
GRANT SELECT, INSERT, DELETE ON account_identities TO solobill_app;
