-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- The transaction that replaced the check has released its exclusive lock.
ALTER TABLE bookings VALIDATE CONSTRAINT bookings_receipt;

-- +goose Down
ALTER TABLE bookings DROP CONSTRAINT bookings_receipt,
    ADD CONSTRAINT bookings_receipt CHECK (kind = 'other_income' OR (kind = 'expense') = (receipt_id IS NOT NULL)) NOT VALID;
