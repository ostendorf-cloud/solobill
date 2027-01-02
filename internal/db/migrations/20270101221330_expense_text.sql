-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
ALTER TABLE bookings ADD COLUMN payee text,
    ADD CONSTRAINT bookings_payee CHECK (length(payee) BETWEEN 1 AND 500 AND payee ~ '[^[:space:]]') NOT VALID;
ALTER TABLE booking_lines ADD COLUMN description text,
    ADD CONSTRAINT booking_lines_description CHECK (length(description) BETWEEN 1 AND 500 AND description ~ '[^[:space:]]') NOT VALID;
ALTER TABLE bookings VALIDATE CONSTRAINT bookings_payee;
ALTER TABLE booking_lines VALIDATE CONSTRAINT booking_lines_description;

-- +goose Down
-- Validate across all tenants under the table locks before dropping either column.
ALTER TABLE bookings ADD CONSTRAINT no_payee CHECK (payee IS NULL);
ALTER TABLE booking_lines ADD CONSTRAINT no_description CHECK (description IS NULL);
ALTER TABLE booking_lines DROP COLUMN description;
ALTER TABLE bookings DROP COLUMN payee;
