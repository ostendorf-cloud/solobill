-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE documents ADD COLUMN introduction text NOT NULL DEFAULT '',
    ADD CONSTRAINT documents_introduction CHECK (char_length(introduction) <= 1000) NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_introduction;

-- +goose Down
LOCK TABLE documents IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM documents WHERE introduction <> '' OR
        CASE WHEN convert_from(frozen_payload, 'UTF8') IS JSON OBJECT
            THEN convert_from(frozen_payload, 'UTF8')::jsonb->>'version' = '5' ELSE false END)
    THEN RAISE EXCEPTION 'documents with an introduction exist';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE documents DROP COLUMN introduction;
