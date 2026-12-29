-- SPDX-License-Identifier: Elastic-2.0

-- name: ListCustomers :many
SELECT id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language, archived_at, buyer_reference, payment_term_id
FROM customers
WHERE business_id = $1 AND id < sqlc.arg(before)::uuid
ORDER BY id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetCustomer :one
SELECT id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language, archived_at, buyer_reference, payment_term_id
FROM customers WHERE business_id = $1 AND id = $2;

-- name: InsertCustomer :exec
INSERT INTO customers (id, business_id, name, name_line2, street, postal_code, city, country_code, email, vat_id, language, buyer_reference, payment_term_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: UpdateCustomer :exec
UPDATE customers SET name = $3, name_line2 = $4, street = $5, postal_code = $6, city = $7, country_code = $8,
    email = $9, vat_id = $10, language = $11, buyer_reference = $12, payment_term_id = $13, updated_at = now()
WHERE business_id = $1 AND id = $2;

-- name: SetCustomerArchived :exec
UPDATE customers SET archived_at = CASE WHEN sqlc.arg(archived)::boolean THEN coalesce(archived_at, now()) END, updated_at = now()
WHERE business_id = $1 AND id = $2;
