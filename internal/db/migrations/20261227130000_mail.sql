-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE mail_settings (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    host text NOT NULL CHECK (char_length(host) <= 253),
    port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    encryption text NOT NULL CHECK (encryption IN ('starttls', 'tls')),
    username text NOT NULL CHECK (char_length(username) <= 254),
    sender_name text NOT NULL CHECK (char_length(sender_name) <= 200),
    sender text NOT NULL CHECK (char_length(sender) <= 254),
    reply_to text NOT NULL CHECK (char_length(reply_to) <= 254),
    bcc text NOT NULL CHECK (char_length(bcc) <= 254),
    sealed_password bytea NOT NULL,
    key_id text NOT NULL CHECK (char_length(key_id) <= 128),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id)
);
ALTER TABLE mail_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON mail_settings
    USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
GRANT SELECT, INSERT, UPDATE ON mail_settings TO solobill_app;

CREATE TABLE mail_templates (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    kind text NOT NULL CHECK (kind IN ('invoice', 'quote')),
    locale text NOT NULL CHECK (locale IN ('de-DE', 'en-US')),
    subject text NOT NULL CHECK (char_length(subject) <= 200),
    body text NOT NULL CHECK (char_length(body) <= 10000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (business_id, kind, locale)
);
ALTER TABLE mail_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON mail_templates
    USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
GRANT SELECT, INSERT, UPDATE ON mail_templates TO solobill_app;

CREATE TABLE mail_attempts (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    document_id uuid NOT NULL,
    actor_id uuid NOT NULL REFERENCES users (id),
    recipient text NOT NULL CHECK (char_length(recipient) <= 254),
    bcc text NOT NULL CHECK (char_length(bcc) <= 254),
    subject text NOT NULL CHECK (char_length(subject) <= 200),
    body text NOT NULL CHECK (char_length(body) <= 10000),
    expected_latest_id uuid,
    confirm_copy boolean NOT NULL,
    state text NOT NULL CHECK (state IN ('sending', 'accepted', 'failed', 'unknown')),
    failure text CHECK (failure IN ('dns', 'connection', 'tls', 'authentication', 'refused', 'attachment')),
    deadline timestamptz NOT NULL,
    completed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (business_id, document_id) REFERENCES documents (business_id, id)
);
CREATE INDEX mail_history ON mail_attempts (business_id, document_id, created_at, id);
CREATE INDEX mail_expiry ON mail_attempts (business_id, created_at);
CREATE INDEX mail_actor ON mail_attempts (actor_id);
ALTER TABLE mail_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON mail_attempts
    USING (business_id = solobill_current_business())
    WITH CHECK (business_id = solobill_current_business());
GRANT SELECT, INSERT, UPDATE, DELETE ON mail_attempts TO solobill_app;

-- +goose StatementBegin
CREATE FUNCTION solobill_expired_mail(p_after uuid, p_limit integer)
    RETURNS TABLE (business_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
    SELECT DISTINCT a.business_id FROM public.mail_attempts a
    WHERE a.business_id > p_after AND a.created_at <= now() - interval '2160 hours'
    ORDER BY a.business_id LIMIT p_limit
    $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_expired_mail(uuid, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_expired_mail(uuid, integer) TO solobill_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM mail_settings) OR EXISTS (SELECT FROM mail_templates) OR EXISTS (SELECT FROM mail_attempts) THEN
        RAISE EXCEPTION 'mail data exists, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION solobill_expired_mail(uuid, integer);
DROP TABLE mail_attempts, mail_templates, mail_settings;
