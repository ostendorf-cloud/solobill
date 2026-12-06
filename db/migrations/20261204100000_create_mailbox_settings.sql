-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- mailbox_settings holds the one mailbox of a tenant (issue #46): the IMAP
-- server solobill reads incoming invoices from and the SMTP server it sends
-- documents through. The tenant id is the primary key, so a second mailbox
-- for a tenant cannot exist and the application upserts on it.
--
-- Each server is optional on its own. A tenant that only sends sets the SMTP
-- group, a tenant that only receives sets the IMAP group, and a tenant
-- without its own SMTP server sends through the installation's service. A
-- group is all or nothing: host, port, TLS mode, user name and password are
-- either all NULL or all set, so no half configured server can exist.
--
-- The passwords are never stored in plain text. The application encrypts
-- them with AES-256-GCM under a key from a secret file before the INSERT
-- (internal/mailbox), and the column holds the sealed bytes: a format
-- version, the id of the key, the nonce and the ciphertext. The database
-- never sees a key or a plain password. The sealed value also binds the
-- tenant id and the column, so a value copied to another row does not open.
--
-- TLS is required: the TLS mode is 'tls' (implicit TLS) or 'starttls', and
-- there is no value for a plain text connection. Certificates are always
-- verified; there is no column to turn that off.
--
-- processed_action has no default on purpose. What happens to a processed
-- mail is the tenant's choice and the application must state it.
CREATE TABLE mailbox_settings (
    tenant_id uuid PRIMARY KEY REFERENCES tenants (id),

    imap_host text,
    imap_port integer,
    imap_tls_mode text,
    imap_username text,
    imap_password_sealed bytea,

    smtp_host text,
    smtp_port integer,
    smtp_tls_mode text,
    smtp_username text,
    smtp_password_sealed bytea,

    -- The From address and display name of every mail solobill sends for
    -- the tenant. NULL while no SMTP server is set.
    sender_address text,
    sender_name text,

    -- The folder solobill reads, and where a processed or a failed mail
    -- goes when processed_action is 'move'.
    folder text NOT NULL DEFAULT 'INBOX',
    processed_folder text,
    failed_folder text,
    processed_action text NOT NULL,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT mailbox_settings_imap_group CHECK (
        (imap_host IS NULL AND imap_port IS NULL AND imap_tls_mode IS NULL AND imap_username IS NULL AND imap_password_sealed IS NULL)
        OR (imap_host IS NOT NULL AND imap_port IS NOT NULL AND imap_tls_mode IS NOT NULL AND imap_username IS NOT NULL
            AND imap_password_sealed IS NOT NULL)
    ),
    CONSTRAINT mailbox_settings_smtp_group CHECK (
        (smtp_host IS NULL AND smtp_port IS NULL AND smtp_tls_mode IS NULL AND smtp_username IS NULL AND smtp_password_sealed IS NULL)
        OR (smtp_host IS NOT NULL AND smtp_port IS NOT NULL AND smtp_tls_mode IS NOT NULL AND smtp_username IS NOT NULL
            AND smtp_password_sealed IS NOT NULL)
    ),
    CONSTRAINT mailbox_settings_sender_group CHECK (
        (smtp_host IS NULL AND sender_address IS NULL AND sender_name IS NULL)
        OR (smtp_host IS NOT NULL AND sender_address IS NOT NULL)
    ),
    CONSTRAINT mailbox_settings_imap_port_check CHECK (imap_port IS NULL OR imap_port BETWEEN 1 AND 65535),
    CONSTRAINT mailbox_settings_smtp_port_check CHECK (smtp_port IS NULL OR smtp_port BETWEEN 1 AND 65535),
    CONSTRAINT mailbox_settings_imap_tls_mode_check CHECK (imap_tls_mode IS NULL OR imap_tls_mode IN ('tls', 'starttls')),
    CONSTRAINT mailbox_settings_smtp_tls_mode_check CHECK (smtp_tls_mode IS NULL OR smtp_tls_mode IN ('tls', 'starttls')),
    CONSTRAINT mailbox_settings_processed_action_check CHECK (processed_action IN ('move', 'delete', 'mark_read', 'leave')),
    -- Moving needs both target folders. The failed folder is also where a
    -- failed mail goes, and a failed mail is never deleted.
    CONSTRAINT mailbox_settings_move_folders CHECK (processed_action <> 'move' OR (processed_folder IS NOT NULL AND failed_folder IS NOT NULL)),
    CONSTRAINT mailbox_settings_imap_host_not_empty CHECK (imap_host IS NULL OR imap_host <> ''),
    CONSTRAINT mailbox_settings_smtp_host_not_empty CHECK (smtp_host IS NULL OR smtp_host <> ''),
    CONSTRAINT mailbox_settings_imap_username_not_empty CHECK (imap_username IS NULL OR imap_username <> ''),
    CONSTRAINT mailbox_settings_smtp_username_not_empty CHECK (smtp_username IS NULL OR smtp_username <> ''),
    CONSTRAINT mailbox_settings_sender_address_not_empty CHECK (sender_address IS NULL OR sender_address <> ''),
    CONSTRAINT mailbox_settings_sender_name_not_empty CHECK (sender_name IS NULL OR sender_name <> ''),
    CONSTRAINT mailbox_settings_folder_not_empty CHECK (folder <> ''),
    CONSTRAINT mailbox_settings_processed_folder_not_empty CHECK (processed_folder IS NULL OR processed_folder <> ''),
    CONSTRAINT mailbox_settings_failed_folder_not_empty CHECK (failed_folder IS NULL OR failed_folder <> '')
);

-- Row level security is the actual multi-tenancy guarantee, with the same
-- shape as every other tenant scoped table: see
-- 20261113150832_create_customers.sql for why ENABLE and FORCE are both
-- needed and why NULLIF folds a reverted setting to NULL.
ALTER TABLE mailbox_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE mailbox_settings FORCE ROW LEVEL SECURITY;

CREATE POLICY mailbox_settings_tenant_isolation ON mailbox_settings
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- migrate:down

DROP TABLE mailbox_settings;
