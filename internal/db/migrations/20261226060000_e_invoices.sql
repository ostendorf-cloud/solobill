-- SPDX-License-Identifier: Elastic-2.0
--
-- The tax case of a document, the data of an e-invoice and the stored XRechnung. Every new column
-- has a default, so the previous program keeps working.

-- +goose Up
ALTER TABLE businesses ADD COLUMN contact_name text NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN buyer_reference text NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN buyer_reference text NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN tax_case text NOT NULL DEFAULT 'domestic';
ALTER TABLE documents ADD COLUMN tax_exemption_reason text NOT NULL DEFAULT '';
ALTER TABLE documents ADD CONSTRAINT documents_tax_case
    CHECK (tax_case IN ('domestic', 'reverse_charge', 'eu_service', 'third_country_service', 'exempt'));
ALTER TABLE documents ADD CONSTRAINT documents_tax_exemption_reason
    CHECK (tax_exemption_reason = '' OR tax_case = 'exempt');
ALTER TABLE documents ADD CONSTRAINT documents_tax_case_regime
    CHECK (vat_regime = 'standard' OR tax_case IN ('domestic', 'eu_service', 'third_country_service'));

CREATE TABLE document_xmls (
    id            uuid PRIMARY KEY,
    business_id   uuid NOT NULL REFERENCES businesses (id),
    document_id   uuid NOT NULL,
    -- The specification identifier of the XML (BT-24).
    specification text NOT NULL CHECK (specification <> ''),
    content       bytea NOT NULL,
    sha256        bytea NOT NULL CHECK (sha256 = sha256(content)),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, id),
    UNIQUE (business_id, document_id),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id)
);

ALTER TABLE document_xmls ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_xmls FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON document_xmls USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
CREATE TRIGGER document_xmls_frozen BEFORE UPDATE OR DELETE ON document_xmls
    FOR EACH ROW EXECUTE FUNCTION solobill_refuse_change();
CREATE TRIGGER document_xmls_no_truncate BEFORE TRUNCATE ON document_xmls
    FOR EACH STATEMENT EXECUTE FUNCTION solobill_refuse_change();
GRANT SELECT, INSERT ON document_xmls TO solobill_app;

-- +goose Down
-- A stored XML never goes away, and a previous program would print VAT columns for another tax
-- case, so this refuses instead. The count sees every business: the owner of the schema runs it.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM document_xmls) OR EXISTS (SELECT FROM documents WHERE tax_case <> 'domestic') THEN
        RAISE EXCEPTION 'e-invoices or other tax cases exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE document_xmls;
ALTER TABLE documents DROP COLUMN tax_exemption_reason, DROP COLUMN tax_case, DROP COLUMN buyer_reference;
ALTER TABLE customers DROP COLUMN buyer_reference;
ALTER TABLE businesses DROP COLUMN contact_name;
