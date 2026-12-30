-- SPDX-License-Identifier: Elastic-2.0
--
-- The tables of accounts-go that the queries of solobill read or write, for sqlc only. Nothing runs
-- this file: the library migrates its own schema. A test compares it with the pinned version.
CREATE SCHEMA accounts_go;

CREATE TABLE accounts_go.accounts (
    id                uuid PRIMARY KEY,
    email             text NOT NULL,
    email_key         text NOT NULL,
    password_hash     text,
    email_verified_at timestamptz,
    deleted_at        timestamptz,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL
);

CREATE TABLE accounts_go.oidc_identities (
    issuer     text NOT NULL,
    subject    text NOT NULL,
    account_id uuid NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE TABLE accounts_go.account_deletions (
    account_id   uuid PRIMARY KEY,
    requested_at timestamptz NOT NULL,
    completed_at timestamptz
);

CREATE TABLE accounts_go.totp_enrollments (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL,
    session_id uuid,
    key_version text NOT NULL,
    secret_ciphertext bytea NOT NULL,
    pending_expires_at timestamptz NOT NULL,
    confirmed_at timestamptz,
    retired_at timestamptz,
    last_used_step bigint NOT NULL,
    failed_attempts integer NOT NULL,
    locked_until timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE accounts_go.totp_challenges (
    id uuid PRIMARY KEY,
    enrollment_id uuid NOT NULL,
    challenge_hash bytea NOT NULL,
    password_digest bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE accounts_go.account_mail_tokens (
    account_id uuid NOT NULL,
    purpose text NOT NULL,
    email_key text NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, purpose)
);

CREATE TABLE accounts_go.api_keys (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL,
    name text NOT NULL,
    scope text NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    expires_at timestamptz
);
