-- Tenants carry no row level security: a tenant is the scope, not
-- something scoped. These queries run against the pool directly, never
-- inside a WithTenant transaction.
--
-- Every query returns the whole row, the terms record included, so sqlc
-- keeps returning the Tenant model. The domain type does not carry the
-- record yet: the tenant creation step of the registration work writes it.

-- name: CreateTenant :one
INSERT INTO tenants (slug, name)
VALUES ($1, $2)
RETURNING id, slug, name, created_at, updated_at, terms_version, privacy_version, terms_accepted_at;

-- name: GetTenantByID :one
SELECT id, slug, name, created_at, updated_at, terms_version, privacy_version, terms_accepted_at
FROM tenants
WHERE id = $1;

-- name: GetTenantBySlug :one
SELECT id, slug, name, created_at, updated_at, terms_version, privacy_version, terms_accepted_at
FROM tenants
WHERE slug = $1;
