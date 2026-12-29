-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertBusiness :exec
INSERT INTO businesses (id, legal_name, street, line2, postal_code, city, country_code, tax_number, vat_id,
    kleinunternehmer_id, bank_name, iban, bic, email, phone, website, footer_text, default_language, invoice_number_format,
    quote_number_format, contact_name, owner)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22);

-- name: GetBusiness :one
SELECT id, legal_name, street, line2, postal_code, city, country_code, tax_number, vat_id, kleinunternehmer_id,
    bank_name, iban, bic, email, phone, website, footer_text, default_language, invoice_number_format,
    created_at, updated_at, quote_number_format, logo_file_id, contact_name, owner
FROM businesses WHERE id = $1;

-- name: LockBusiness :one
-- NO KEY UPDATE lets rows that reference the business be inserted meanwhile.
SELECT id FROM businesses WHERE id = $1 FOR NO KEY UPDATE;

-- name: UpdateBusiness :exec
UPDATE businesses SET legal_name = $2, street = $3, line2 = $4, postal_code = $5, city = $6, country_code = $7,
    tax_number = $8, vat_id = $9, kleinunternehmer_id = $10, bank_name = $11, iban = $12, bic = $13, email = $14,
    phone = $15, website = $16, footer_text = $17, default_language = $18, invoice_number_format = $19, quote_number_format = $20,
    contact_name = $21, owner = $22,
    updated_at = now()
WHERE id = $1;

-- name: SetLogo :exec
UPDATE businesses SET logo_file_id = sqlc.arg(logo_file_id), updated_at = now() WHERE id = $1;

-- name: GetMembership :one
SELECT id, user_id, role, removed_at FROM memberships WHERE business_id = $1 AND user_id = $2;

-- name: ListMembers :many
SELECT m.id, m.user_id, m.role, u.email, u.name
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.business_id = $1 AND m.removed_at IS NULL AND m.id > sqlc.arg(after)::uuid
ORDER BY m.id
LIMIT sqlc.arg(max_rows);

-- name: GetMember :one
SELECT m.id, m.user_id, m.role, u.email, u.name
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.business_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL;

-- name: FindMemberByEmail :one
SELECT m.id FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.business_id = $1 AND lower(u.email) = sqlc.arg(email)::text AND m.removed_at IS NULL
LIMIT 1;

-- name: CountOtherOwners :one
-- An owner whose account is deleted does not count, also while the cleanup still waits.
SELECT count(*) FROM memberships m WHERE m.business_id = $1 AND m.user_id <> $2 AND m.role = 'owner' AND m.removed_at IS NULL
    AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = m.user_id);

-- name: UpsertMembership :exec
INSERT INTO memberships (id, business_id, user_id, role) VALUES ($1, $2, $3, $4)
ON CONFLICT (business_id, user_id) DO UPDATE SET role = excluded.role, removed_at = NULL, updated_at = now();

-- name: UpdateMemberRole :exec
UPDATE memberships SET role = $3, updated_at = now() WHERE business_id = $1 AND user_id = $2;

-- name: RemoveMember :exec
UPDATE memberships SET removed_at = now(), updated_at = now() WHERE business_id = $1 AND user_id = $2;

-- name: ListInvitations :many
SELECT id, email, role, created_at FROM invitations
WHERE business_id = $1 AND claimed_at IS NULL AND revoked_at IS NULL AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: InsertInvitation :one
INSERT INTO invitations (id, business_id, email, role) VALUES ($1, $2, $3, $4)
ON CONFLICT (business_id, email) WHERE claimed_at IS NULL AND revoked_at IS NULL DO NOTHING
RETURNING id, email, role, created_at;

-- name: ClaimInvitation :one
UPDATE invitations SET claimed_at = now(), updated_at = now()
WHERE business_id = $1 AND id = $2 AND claimed_at IS NULL AND revoked_at IS NULL
RETURNING role;

-- name: RevokeInvitation :one
UPDATE invitations SET revoked_at = now(), updated_at = now()
WHERE business_id = $1 AND id = $2 AND claimed_at IS NULL AND revoked_at IS NULL
RETURNING id;

-- name: ListVatPeriods :many
SELECT p.id, p.valid_from, p.regime, p.supersedes_id, p.note, p.created_at,
    EXISTS (SELECT 1 FROM vat_regime_periods s WHERE s.business_id = p.business_id AND s.supersedes_id = p.id) AS superseded
FROM vat_regime_periods p
WHERE p.business_id = $1 AND p.id < sqlc.arg(before)::uuid
ORDER BY p.id DESC
LIMIT sqlc.arg(max_rows);

-- name: InsertVatPeriod :exec
INSERT INTO vat_regime_periods (id, business_id, valid_from, regime, supersedes_id, note)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetVatPeriod :one
SELECT p.id, p.valid_from, p.regime, p.supersedes_id, p.note, p.created_at,
    EXISTS (SELECT 1 FROM vat_regime_periods s WHERE s.business_id = p.business_id AND s.supersedes_id = p.id) AS superseded
FROM vat_regime_periods p
WHERE p.business_id = $1 AND p.id = $2;

-- name: RegimeOn :one
-- The newest period that has begun and that no other one replaces. Of two with the same day, the
-- later entry wins.
SELECT p.regime FROM vat_regime_periods p
WHERE p.business_id = $1 AND p.valid_from <= sqlc.arg(day)::date
    AND NOT EXISTS (SELECT 1 FROM vat_regime_periods s WHERE s.business_id = p.business_id AND s.supersedes_id = p.id)
ORDER BY p.valid_from DESC, p.id DESC
LIMIT 1;

-- name: InsertAuditEvent :exec
INSERT INTO audit_events (id, business_id, actor_id, action, entity, entity_id, changes)
VALUES ($1, $2, $3, $4, $5, $6, $7);
