-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- Three tables name the account that wrote a row: invites.created_by,
-- files.uploaded_by and euer_assignments.created_by. Each references
-- accounts through the composite (tenant_id, id), so a row cannot name an
-- account of another tenant: see 20261112233253_create_invites.sql for why
-- a single column reference would be an existence oracle across tenants.
--
-- Once accounts are global, accounts (tenant_id, id) has no meaning, and
-- the contract step (issue #254) drops that column and its unique
-- constraint. The pair that still says "this account belongs to this
-- tenant" is memberships (tenant_id, account_id), its primary key. This
-- migration re-points the three keys to it now, while both sides exist, so
-- the contract step finds nothing left that depends on accounts.tenant_id
-- except the two passkey tables, which it moves itself.
--
-- The effect for a row is the same as before: the writer must be an
-- account with a membership in the row's own tenant. A disabled membership
-- still satisfies the key, as a disabled account did: the key records who
-- wrote a row, not who may write today.
--
-- Every account has a membership since 20261206100000 copied them and the
-- trigger on accounts keeps them in step, so the new keys validate against
-- the existing rows. They are added NOT VALID and validated in a second
-- statement. A validation failure then names the constraint and the
-- migration stops, instead of the ADD failing midway through a rewrite of
-- the key.
--
-- The names stay, since tests and error mapping may refer to them. The
-- actions stay the default NO ACTION, as before.
ALTER TABLE invites DROP CONSTRAINT invites_tenant_id_created_by_fkey;
ALTER TABLE invites
    ADD CONSTRAINT invites_tenant_id_created_by_fkey FOREIGN KEY (tenant_id, created_by)
        REFERENCES memberships (tenant_id, account_id) NOT VALID;
ALTER TABLE invites VALIDATE CONSTRAINT invites_tenant_id_created_by_fkey;

ALTER TABLE files DROP CONSTRAINT files_uploaded_by_fkey;
ALTER TABLE files
    ADD CONSTRAINT files_uploaded_by_fkey FOREIGN KEY (tenant_id, uploaded_by)
        REFERENCES memberships (tenant_id, account_id) NOT VALID;
ALTER TABLE files VALIDATE CONSTRAINT files_uploaded_by_fkey;

ALTER TABLE euer_assignments DROP CONSTRAINT euer_assignments_created_by_fkey;
ALTER TABLE euer_assignments
    ADD CONSTRAINT euer_assignments_created_by_fkey FOREIGN KEY (tenant_id, created_by)
        REFERENCES memberships (tenant_id, account_id) NOT VALID;
ALTER TABLE euer_assignments VALIDATE CONSTRAINT euer_assignments_created_by_fkey;

-- migrate:down

ALTER TABLE euer_assignments DROP CONSTRAINT euer_assignments_created_by_fkey;
ALTER TABLE euer_assignments
    ADD CONSTRAINT euer_assignments_created_by_fkey FOREIGN KEY (tenant_id, created_by)
        REFERENCES accounts (tenant_id, id);

ALTER TABLE files DROP CONSTRAINT files_uploaded_by_fkey;
ALTER TABLE files
    ADD CONSTRAINT files_uploaded_by_fkey FOREIGN KEY (tenant_id, uploaded_by)
        REFERENCES accounts (tenant_id, id);

ALTER TABLE invites DROP CONSTRAINT invites_tenant_id_created_by_fkey;
ALTER TABLE invites
    ADD CONSTRAINT invites_tenant_id_created_by_fkey FOREIGN KEY (tenant_id, created_by)
        REFERENCES accounts (tenant_id, id);
