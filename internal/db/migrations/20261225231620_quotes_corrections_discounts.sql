-- SPDX-License-Identifier: Elastic-2.0
--
-- Quotes, corrections with cancellations, and discounts. No new table: the policies, grants and
-- guards of the first schema cover the new types of documents.

-- +goose Up
-- The default keeps the previous version of the program working.
ALTER TABLE businesses ADD COLUMN quote_number_format text NOT NULL DEFAULT 'AN-{year}{seq:4}'
    CHECK (quote_number_format <> '');
-- The prefixes of the two formats must not overlap. Another first character is enough.
UPDATE businesses SET quote_number_format = 'Q-{year}{seq:4}' WHERE invoice_number_format LIKE 'A%';

ALTER TABLE documents
    ADD COLUMN valid_until date,
    ADD COLUMN source_quote_id uuid,
    ADD COLUMN corrects_id uuid,
    ADD COLUMN correction_base_id uuid,
    ADD COLUMN correction_seq integer CHECK (correction_seq BETWEEN 1 AND 999),
    ADD COLUMN cancellation boolean NOT NULL DEFAULT false,
    ADD COLUMN discount_percent_permyriad integer CHECK (discount_percent_permyriad BETWEEN 1 AND 10000),
    ADD COLUMN discount_amount_cents bigint CHECK (discount_amount_cents > 0),
    DROP CONSTRAINT documents_type_check,
    ADD CONSTRAINT documents_type_check CHECK (type IN ('invoice', 'correction', 'offer')),
    ADD CONSTRAINT documents_one_discount CHECK (num_nonnulls(discount_percent_permyriad, discount_amount_cents) <= 1),
    ADD CONSTRAINT documents_quote_fields CHECK (
        (type = 'offer' AND num_nonnulls(service_date_from, service_date_to, due_date) = 0 AND payment_terms = '')
        OR (type <> 'offer' AND valid_until IS NULL)
    ),
    ADD CONSTRAINT documents_source_quote CHECK (source_quote_id IS NULL OR type = 'invoice'),
    ADD CONSTRAINT documents_correction_fields CHECK (
        (type = 'correction' AND num_nulls(corrects_id, correction_base_id) = 0
            AND (correction_seq IS NOT NULL) = (state = 'issued'))
        OR (type <> 'correction' AND num_nonnulls(corrects_id, correction_base_id, correction_seq) = 0
            AND NOT cancellation)
    ),
    ADD CONSTRAINT documents_correction_seq_key UNIQUE (business_id, corrects_id, correction_seq),
    ADD CONSTRAINT documents_source_quote_fkey FOREIGN KEY (business_id, source_quote_id) REFERENCES documents (business_id, id),
    ADD CONSTRAINT documents_corrects_fkey FOREIGN KEY (business_id, corrects_id) REFERENCES documents (business_id, id),
    ADD CONSTRAINT documents_correction_base_fkey FOREIGN KEY (business_id, correction_base_id) REFERENCES documents (business_id, id);
CREATE INDEX documents_source_quote_idx ON documents (business_id, source_quote_id);
CREATE INDEX documents_correction_base_idx ON documents (business_id, correction_base_id);

ALTER TABLE document_lines
    ADD COLUMN discount_percent_permyriad integer CHECK (discount_percent_permyriad BETWEEN 1 AND 10000),
    ADD COLUMN discount_amount_cents bigint CHECK (discount_amount_cents > 0),
    ADD CONSTRAINT document_lines_one_discount CHECK (num_nonnulls(discount_percent_permyriad, discount_amount_cents) <= 1);

ALTER TABLE document_numbers
    DROP CONSTRAINT document_numbers_type_check,
    ADD CONSTRAINT document_numbers_type_check CHECK (type IN ('invoice', 'offer'));

-- +goose Down
-- An issued document is never deleted, so this refuses instead of losing one.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM documents WHERE type <> 'invoice'
            OR num_nonnulls(discount_percent_permyriad, discount_amount_cents) > 0)
        OR EXISTS (SELECT FROM document_lines WHERE num_nonnulls(discount_percent_permyriad, discount_amount_cents) > 0)
        OR EXISTS (SELECT FROM document_numbers WHERE type <> 'invoice') THEN
        RAISE EXCEPTION 'quotes, corrections or discounts exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE document_numbers
    DROP CONSTRAINT document_numbers_type_check,
    ADD CONSTRAINT document_numbers_type_check CHECK (type IN ('invoice'));
ALTER TABLE document_lines DROP COLUMN discount_percent_permyriad, DROP COLUMN discount_amount_cents;
ALTER TABLE documents
    DROP CONSTRAINT documents_type_check,
    ADD CONSTRAINT documents_type_check CHECK (type IN ('invoice')),
    DROP CONSTRAINT documents_quote_fields,
    DROP CONSTRAINT documents_source_quote,
    DROP CONSTRAINT documents_correction_fields,
    DROP COLUMN valid_until, DROP COLUMN source_quote_id, DROP COLUMN corrects_id, DROP COLUMN correction_base_id,
    DROP COLUMN correction_seq, DROP COLUMN cancellation, DROP COLUMN discount_percent_permyriad,
    DROP COLUMN discount_amount_cents;
ALTER TABLE businesses DROP COLUMN quote_number_format;
