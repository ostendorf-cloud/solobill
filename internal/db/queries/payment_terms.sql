-- SPDX-License-Identifier: Elastic-2.0

-- name: ListTerms :many
SELECT id, business_id, name, text_de, text_en, kind, days, position, is_default, deleted_at, created_at, updated_at FROM payment_terms
WHERE business_id = $1 AND deleted_at IS NULL ORDER BY position,id LIMIT 100;

-- name: ClearPreferences :exec
UPDATE customers SET payment_term_id = NULL, updated_at = now()
WHERE business_id = $1 AND payment_term_id <> ALL(sqlc.arg(keep)::uuid[]);

-- name: RetireTerms :exec
UPDATE payment_terms SET deleted_at = now(), updated_at = now() WHERE business_id = $1 AND deleted_at IS NULL;

-- name: SaveTerms :exec
INSERT INTO payment_terms (business_id,id,name,text_de,text_en,kind,days,position,is_default)
SELECT $1,t.id,t.name,t.text_de,t.text_en,t.kind,t.days,t.position,t.is_default
FROM jsonb_to_recordset(sqlc.arg(terms)::jsonb) AS t(id uuid,name text,text_de text,text_en text,kind text,days integer,position integer,is_default boolean)
ON CONFLICT (business_id,id) DO UPDATE SET deleted_at = NULL, name = excluded.name, text_de = excluded.text_de,
    text_en = excluded.text_en, kind = excluded.kind, days = excluded.days, position = excluded.position,
    is_default = excluded.is_default, updated_at = now();

-- name: LockCashAccount :one
SELECT id FROM money_accounts
WHERE business_id = $1 AND id = $2 AND type = 'cash' AND archived_at IS NULL
FOR SHARE;
