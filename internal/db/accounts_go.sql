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
