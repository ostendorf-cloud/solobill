-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
BEGIN;
ALTER TABLE businesses ADD COLUMN owner text NOT NULL DEFAULT '',
    ADD CONSTRAINT owner_length CHECK (char_length(owner) <= 80) NOT VALID;
CREATE TABLE payment_terms (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    business_id uuid NOT NULL REFERENCES businesses(id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    text_de text NOT NULL CHECK (btrim(text_de) <> '' AND char_length(text_de) <= 1000),
    text_en text NOT NULL CHECK (btrim(text_en) <> '' AND char_length(text_en) <= 1000),
    kind text NOT NULL CHECK (kind IN ('days','paid')),
    days integer CHECK (days >= 0),
    position integer NOT NULL CHECK (position >= 0),
    is_default boolean NOT NULL,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id,id),
    CHECK ((kind = 'days') = (days IS NOT NULL))
);
CREATE INDEX payment_terms_order ON payment_terms (business_id,position,id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX payment_terms_default ON payment_terms (business_id) WHERE is_default AND deleted_at IS NULL;
ALTER TABLE payment_terms ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_terms FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payment_terms USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
GRANT SELECT, INSERT, UPDATE ON payment_terms TO solobill_app;

CREATE VIEW solobill_initial_terms (name,text_de,text_en,kind,days,position,is_default) AS VALUES
    ('14 Tage','Zahlbar innerhalb von {days} Tagen bis zum {due_date}.','Pay within {days} days by {due_date}.','days',14,0,true),
    ('7 Tage','Zahlbar innerhalb von {days} Tagen bis zum {due_date}.','Pay within {days} days by {due_date}.','days',7,1,false),
    ('30 Tage','Zahlbar innerhalb von {days} Tagen bis zum {due_date}.','Pay within {days} days by {due_date}.','days',30,2,false),
    ('Sofort','Sofort zahlbar.','Due immediately.','days',0,3,false),
    ('Bar','Bereits bar erhalten.','Already received in cash.','paid',NULL,4,false);
GRANT SELECT ON solobill_initial_terms TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_seed_terms() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payment_terms (business_id,name,text_de,text_en,kind,days,position,is_default)
    SELECT NEW.id,name,text_de,text_en,kind,days,position,is_default FROM solobill_initial_terms;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER seed_terms AFTER INSERT ON businesses FOR EACH ROW EXECUTE FUNCTION solobill_seed_terms();
INSERT INTO payment_terms (business_id,name,text_de,text_en,kind,days,position,is_default)
SELECT b.id,name,text_de,text_en,kind,days,position,is_default FROM businesses b CROSS JOIN solobill_initial_terms;

ALTER TABLE customers ADD COLUMN payment_term_id uuid,
    ADD CONSTRAINT customer_term FOREIGN KEY (business_id,payment_term_id) REFERENCES payment_terms(business_id,id) NOT VALID;
ALTER TABLE documents ADD COLUMN subject text NOT NULL DEFAULT '',
    ADD COLUMN payment_term_id uuid, ADD COLUMN payment_days integer, ADD COLUMN payment_date date,
    ADD COLUMN cash_account_id uuid, ADD COLUMN payment_text_override boolean NOT NULL DEFAULT false,
    ADD COLUMN payment_date_override boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT document_term FOREIGN KEY (business_id,payment_term_id) REFERENCES payment_terms(business_id,id) NOT VALID,
    ADD CONSTRAINT document_cash FOREIGN KEY (business_id,cash_account_id) REFERENCES money_accounts(business_id,id) NOT VALID,
    ADD CONSTRAINT document_choices CHECK (char_length(subject) <= 200 AND payment_days >= 0
        AND (payment_term_id IS NULL OR type = 'invoice')
        AND (payment_term_id IS NOT NULL OR (payment_days IS NULL AND NOT payment_text_override AND NOT payment_date_override))
        AND CASE WHEN payment_term_id IS NOT NULL AND payment_days IS NULL THEN due_date IS NULL
            ELSE payment_date IS NULL AND cash_account_id IS NULL END) NOT VALID;
COMMIT;
CREATE INDEX CONCURRENTLY customer_term ON customers (business_id,payment_term_id);
CREATE INDEX CONCURRENTLY document_term ON documents (business_id,payment_term_id);
CREATE INDEX CONCURRENTLY document_cash ON documents (business_id,cash_account_id);
ALTER TABLE businesses VALIDATE CONSTRAINT owner_length;
ALTER TABLE customers VALIDATE CONSTRAINT customer_term;
ALTER TABLE documents VALIDATE CONSTRAINT document_term, VALIDATE CONSTRAINT document_cash, VALIDATE CONSTRAINT document_choices;

-- +goose Down
BEGIN;
LOCK TABLE businesses, customers, documents, payment_terms IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM businesses WHERE owner <> '')
        OR EXISTS (SELECT FROM customers WHERE payment_term_id IS NOT NULL)
        OR EXISTS (SELECT FROM documents WHERE subject <> '' OR payment_term_id IS NOT NULL OR
            CASE WHEN convert_from(frozen_payload,'UTF8') IS JSON OBJECT THEN convert_from(frozen_payload,'UTF8')::jsonb->>'version' = '3' ELSE false END)
        OR EXISTS (SELECT FROM payment_terms WHERE deleted_at IS NOT NULL)
        OR EXISTS (SELECT business_id,name,text_de,text_en,kind,days,position,is_default FROM payment_terms
            EXCEPT ALL SELECT b.id,name,text_de,text_en,kind,days,position,is_default FROM businesses b CROSS JOIN solobill_initial_terms)
    THEN RAISE EXCEPTION 'document settings or version 3 payloads exist';
    END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER seed_terms ON businesses;
DROP FUNCTION solobill_seed_terms();
DROP VIEW solobill_initial_terms;
ALTER TABLE businesses DROP COLUMN owner;
ALTER TABLE customers DROP COLUMN payment_term_id;
ALTER TABLE documents DROP COLUMN subject, DROP COLUMN payment_term_id, DROP COLUMN payment_days, DROP COLUMN payment_date, DROP COLUMN cash_account_id, DROP COLUMN payment_text_override, DROP COLUMN payment_date_override;
DROP TABLE payment_terms;
COMMIT;
