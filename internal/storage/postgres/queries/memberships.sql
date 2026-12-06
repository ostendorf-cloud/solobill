-- Tenant isolation here follows the same two layers as accounts.sql: every
-- query names tenant_id from app.tenant_id in its own WHERE clause (or as
-- the column value of the insert), and row level security enforces the same
-- scope below it. The policy of memberships also admits the rows of the own
-- account in other tenants (app.account_id), which these queries never ask
-- for: the explicit tenant filter keeps each of them to the active tenant.

-- name: CreateMembership :one
INSERT INTO memberships (tenant_id, account_id, role, status)
VALUES ($1, $2, $3, $4)
RETURNING tenant_id, account_id, role, status, created_at, updated_at;

-- name: GetMembership :one
SELECT tenant_id, account_id, role, status, created_at, updated_at
FROM memberships
WHERE account_id = $1 AND tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid;

-- name: ListMemberships :many
SELECT tenant_id, account_id, role, status, created_at, updated_at
FROM memberships
WHERE tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
ORDER BY created_at, account_id;

-- name: UpdateMembership :one
UPDATE memberships
SET role = $2,
    status = $3,
    updated_at = now()
WHERE account_id = $1 AND tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
RETURNING tenant_id, account_id, role, status, created_at, updated_at;

-- name: DeleteMembership :execrows
DELETE FROM memberships
WHERE account_id = $1 AND tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid;
